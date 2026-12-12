package task

import (
	"errors"
	"sync"
	"testing"

	impl "gsb/batch70-go-security-firewall-rule-ledger"
)

// Generation, tombstone, export and load.

func TestOpenNextGenerationClearsOutstanding(t *testing.T) {
	ledger := newTestLedger()
	openZone(t, ledger, "zone-a", 1, 50)
	attachRule(t, ledger, "zone-a", "r-ssh", impl.VerdictAllow, 1)
	commitHits(t, ledger, "zone-a", "r-ssh", 1, 5)
	commitHits(t, ledger, "zone-a", "r-ssh", 2, 5)
	if got := ledger.Hits("zone-a"); got != 10 {
		t.Fatalf("Hits() = %d, want 10", got)
	}
	next := openZone(t, ledger, "zone-a", 2, 80)
	if next.Generation != 2 || next.Budget != 80 || next.Hits != 0 || next.Rules != 1 {
		t.Fatalf("zone view = %+v, want generation 2 with a budget of 80 and one rule", next)
	}
	if got := ledger.Hits("zone-a"); got != 0 {
		t.Fatalf("Hits() after the switch = %d, want 0", got)
	}
	if got := ledger.Remaining("zone-a"); got != 80 {
		t.Fatalf("Remaining() after the switch = %d, want 80", got)
	}
	if got := ledger.Outstanding("zone-a"); got != 0 {
		t.Fatalf("Outstanding() after the switch = %d, want 0", got)
	}
	if stored, ok := ledger.Rule("zone-a", "r-ssh"); !ok || stored.Hits != 0 {
		t.Fatalf("Rule() = %+v/%v, want the rule to survive the switch without hits", stored, ok)
	}
	commitHits(t, ledger, "zone-a", "r-ssh", 3, 4)
	if got := ledger.Hits("zone-a"); got != 4 {
		t.Fatalf("Hits() after the new batch = %d, want 4", got)
	}
	if got := ledger.Remaining("zone-a"); got != 76 {
		t.Fatalf("Remaining() = %d, want 76", got)
	}
}

func TestRetireWritesTombstoneAndPrunes(t *testing.T) {
	ledger := newTestLedger()
	openZone(t, ledger, "zone-a", 1, 20)
	attachRule(t, ledger, "zone-a", "r-ssh", impl.VerdictAllow, 1)
	commitHits(t, ledger, "zone-a", "r-ssh", 1, 2)
	if err := ledger.Retire("zone-a"); !errors.Is(err, impl.ErrZoneBusy) {
		t.Fatalf("retire with sealed batches error = %v, want ErrZoneBusy", err)
	}
	if err := ledger.Rollback("zone-a", 1); err != nil {
		t.Fatalf("Rollback failed: %v", err)
	}
	if err := ledger.Retire("zone-a"); err != nil {
		t.Fatalf("Retire failed: %v", err)
	}
	if !ledger.Retired("zone-a") {
		t.Fatalf("Retired() = false, want true")
	}
	if view, ok := ledger.Zone("zone-a"); !ok || !view.Retired {
		t.Fatalf("Zone() = %+v/%v, want a retired zone", view, ok)
	}
	tombstone, ok := ledger.Tombstone("zone-a")
	if !ok || tombstone.ID != "zone-a" || tombstone.Generation != 1 || tombstone.Rules != 1 || tombstone.Hits != 0 {
		t.Fatalf("Tombstone() = %+v/%v, want a clean tombstone with one rule", tombstone, ok)
	}
	if _, err := ledger.Commit("zone-a", "r-ssh", 2, 1); !errors.Is(err, impl.ErrZoneRetired) {
		t.Fatalf("commit after retire error = %v, want ErrZoneRetired", err)
	}
	for _, id := range []string{"zone-b", "zone-c"} {
		openZone(t, ledger, id, 1, 20)
		if err := ledger.Retire(id); err != nil {
			t.Fatalf("Retire(%q) failed: %v", id, err)
		}
	}
	if got := len(ledger.Tombstones()); got != 3 {
		t.Fatalf("len(Tombstones()) = %d, want 3", got)
	}
	if got := ledger.PruneTombstones(2); got != 1 {
		t.Fatalf("PruneTombstones(2) = %d, want 1", got)
	}
	if got := len(ledger.Tombstones()); got != 2 {
		t.Fatalf("len(Tombstones()) = %d, want 2", got)
	}
	if _, ok := ledger.Tombstone("zone-a"); ok {
		t.Fatalf("Tombstone() still reports the pruned zone")
	}
	if got := ledger.PruneTombstones(0); got != 2 {
		t.Fatalf("PruneTombstones(0) = %d, want 2", got)
	}
	if got := len(ledger.Tombstones()); got != 0 {
		t.Fatalf("len(Tombstones()) = %d, want 0", got)
	}
}

func TestRetireRejectsBusyUnknownAndQuota(t *testing.T) {
	ledger := newTestLedger()
	if err := ledger.Retire("zone-missing"); !errors.Is(err, impl.ErrZoneNotFound) {
		t.Fatalf("unknown retire error = %v, want ErrZoneNotFound", err)
	}
	openZone(t, ledger, "zone-a", 1, 20)
	if err := ledger.Retire("zone-a"); err != nil {
		t.Fatalf("Retire failed: %v", err)
	}
	if err := ledger.Retire("zone-a"); !errors.Is(err, impl.ErrZoneRetired) {
		t.Fatalf("repeated retire error = %v, want ErrZoneRetired", err)
	}
	limits := testRuleLimits()
	limits.MaxZones = 2
	limits.MaxTombstones = 1
	capped := impl.NewFirewallRuleLedger(limits)
	openZone(t, capped, "zone-a", 1, 20)
	openZone(t, capped, "zone-b", 1, 20)
	if err := capped.Retire("zone-a"); err != nil {
		t.Fatalf("Retire(zone-a) failed: %v", err)
	}
	if err := capped.Retire("zone-b"); !errors.Is(err, impl.ErrTombstoneCap) {
		t.Fatalf("tombstone over capacity error = %v, want ErrTombstoneCap", err)
	}
	if capped.Retired("zone-b") {
		t.Fatalf("Retired() = true after a rejected retire")
	}
	if got := len(capped.Tombstones()); got != 1 {
		t.Fatalf("len(Tombstones()) = %d, want 1", got)
	}
}

func TestExportLoadRoundTripRestoresLedger(t *testing.T) {
	ledger := newTestLedger()
	openZone(t, ledger, "zone-a", 1, 60)
	attachRule(t, ledger, "zone-a", "r-ssh", impl.VerdictAllow, 2)
	commitHits(t, ledger, "zone-a", "r-ssh", 5, 4)
	openZone(t, ledger, "zone-b", 1, 30)
	attachRule(t, ledger, "zone-b", "r-db", impl.VerdictDeny, 1)
	commitHits(t, ledger, "zone-b", "r-db", 6, 3)
	if err := ledger.Rollback("zone-b", 6); err != nil {
		t.Fatalf("Rollback failed: %v", err)
	}
	if err := ledger.Retire("zone-b"); err != nil {
		t.Fatalf("Retire failed: %v", err)
	}
	snapshot, err := ledger.ExportLedger()
	if err != nil {
		t.Fatalf("ExportLedger failed: %v", err)
	}
	if got := ledger.CachedBytes(); got <= 0 {
		t.Fatalf("CachedBytes() = %d, want a positive byte count", got)
	}
	restored := impl.NewFirewallRuleLedger(testRuleLimits())
	if err := restored.LoadLedger(snapshot); err != nil {
		t.Fatalf("LoadLedger failed: %v", err)
	}
	if got := restored.Limits(); got != testRuleLimits() {
		t.Fatalf("restored Limits() = %+v, want %+v", got, testRuleLimits())
	}
	if got := restored.Generation("zone-a"); got != 1 {
		t.Fatalf("restored Generation() = %d, want 1", got)
	}
	if view, ok := restored.Zone("zone-a"); !ok || view.Hits != 4 || view.Budget != 60 {
		t.Fatalf("restored Zone() = %+v/%v, want four hits in a 60-hit zone", view, ok)
	}
	if view, ok := restored.Rule("zone-a", "r-ssh"); !ok || view.Hits != 4 {
		t.Fatalf("restored Rule() = %+v/%v, want the rule to keep four hits", view, ok)
	}
	if got := restored.RuleHits("zone-a", "r-ssh"); got != 4 {
		t.Fatalf("restored RuleHits() = %d, want 4", got)
	}
	if tombstones := restored.Tombstones(); len(tombstones) != 1 || tombstones[0] != "zone-b" {
		t.Fatalf("restored Tombstones() = %+v, want [zone-b]", tombstones)
	}
	if stats := restored.Stats(); stats.Hits != 4 || stats.Tombstones != 1 {
		t.Fatalf("restored stats = %+v, want four hits and one tombstone", stats)
	}
	commitHits(t, restored, "zone-a", "r-ssh", 7, 2)
	if got := restored.Hits("zone-a"); got != 6 {
		t.Fatalf("Hits() after restore and commit = %d, want 6", got)
	}
}

func TestLoadLedgerRejectsMalformedAndKeepsState(t *testing.T) {
	ledger := newTestLedger()
	openZone(t, ledger, "zone-a", 1, 40)
	attachRule(t, ledger, "zone-a", "r-ssh", impl.VerdictAllow, 1)
	commitHits(t, ledger, "zone-a", "r-ssh", 1, 2)
	if err := ledger.LoadLedger(impl.RuleSnapshot{}); !errors.Is(err, impl.ErrBadSnapshot) {
		t.Fatalf("empty snapshot error = %v, want ErrBadSnapshot", err)
	}
	if got := ledger.Hits("zone-a"); got != 2 {
		t.Fatalf("Hits() after rejected load = %d, want 2", got)
	}
	if got := ledger.Outstanding("zone-a"); got != 1 {
		t.Fatalf("Outstanding() after rejected load = %d, want 1", got)
	}
	if got := len(ledger.ZoneIDs()); got != 1 {
		t.Fatalf("len(ZoneIDs()) after rejected load = %d, want 1", got)
	}
}

// Concurrency.

func TestConcurrentCommitDifferentBatches(t *testing.T) {
	ledger := newTestLedger()
	openZone(t, ledger, "zone-a", 1, 1000)
	attachRule(t, ledger, "zone-a", "r-ssh", impl.VerdictAllow, 1)
	const workers = 8
	var wg sync.WaitGroup
	errs := make([]error, workers)
	wg.Add(workers)
	for i := 0; i < workers; i++ {
		go func(i int) {
			defer wg.Done()
			_, errs[i] = ledger.Commit("zone-a", "r-ssh", uint64(i+1), 1)
		}(i)
	}
	wg.Wait()
	for i, err := range errs {
		if err != nil {
			t.Fatalf("batch %d failed: %v", i, err)
		}
	}
	if got := ledger.Hits("zone-a"); got != workers {
		t.Fatalf("Hits() = %d, want %d", got, workers)
	}
	if got := ledger.RuleHits("zone-a", "r-ssh"); got != workers {
		t.Fatalf("RuleHits() = %d, want %d", got, workers)
	}
	if got := ledger.Outstanding("zone-a"); got != workers {
		t.Fatalf("Outstanding() = %d, want %d", got, workers)
	}
	if stats := ledger.Stats(); stats.Sealed != workers {
		t.Fatalf("stats = %+v, want %d seals", stats, workers)
	}
}
