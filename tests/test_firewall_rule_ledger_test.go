package task

import (
	"errors"
	"testing"

	impl "gsb/batch70-go-security-firewall-rule-ledger"
)

func testRuleLimits() impl.RuleLimits {
	return impl.RuleLimits{
		MaxZones:            8,
		MaxRulesPerZone:     4,
		MaxHitsPerZone:      1000,
		MaxBatchSize:        64,
		MaxOutstandingBatch: 16,
		MaxTombstones:       8,
	}
}

func newTestLedger() *impl.FirewallRuleLedger {
	return impl.NewFirewallRuleLedger(testRuleLimits())
}

func openZone(t *testing.T, ledger *impl.FirewallRuleLedger, id string, generation uint64, budget int) impl.ZoneView {
	t.Helper()
	view, err := ledger.Open(id, generation, budget)
	if err != nil {
		t.Fatalf("Open(%q, %d, %d) failed: %v", id, generation, budget, err)
	}
	return view
}

func attachRule(t *testing.T, ledger *impl.FirewallRuleLedger, zoneID, ruleID, verdict string, priority int) impl.RuleView {
	t.Helper()
	view, err := ledger.Attach(zoneID, ruleID, verdict, priority)
	if err != nil {
		t.Fatalf("Attach(%q, %q, %q, %d) failed: %v", zoneID, ruleID, verdict, priority, err)
	}
	return view
}

func commitHits(t *testing.T, ledger *impl.FirewallRuleLedger, zoneID, ruleID string, batch uint64, hits int) impl.HitView {
	t.Helper()
	sealed, err := ledger.Commit(zoneID, ruleID, batch, hits)
	if err != nil {
		t.Fatalf("Commit(%q, %q, %d, %d) failed: %v", zoneID, ruleID, batch, hits, err)
	}
	return sealed
}

// Construction and limits.

func TestNewLedgerStartsEmptyAndOpensZone(t *testing.T) {
	ledger := newTestLedger()
	if got := len(ledger.ZoneIDs()); got != 0 {
		t.Fatalf("len(ZoneIDs()) = %d, want 0", got)
	}
	if got := ledger.Hits("zone-a"); got != 0 {
		t.Fatalf("Hits() = %d, want 0", got)
	}
	view := openZone(t, ledger, "zone-a", 1, 40)
	if view.ID != "zone-a" || view.Generation != 1 || view.Budget != 40 || view.Hits != 0 || view.Rules != 0 || view.Retired {
		t.Fatalf("zone view = %+v, want generation 1 with a budget of 40", view)
	}
	if got := ledger.Generation("zone-a"); got != 1 {
		t.Fatalf("Generation() = %d, want 1", got)
	}
	stored, ok := ledger.Zone("zone-a")
	if !ok || stored.Budget != 40 {
		t.Fatalf("Zone() = %+v/%v, want the registered zone", stored, ok)
	}
	if stats := ledger.Stats(); stats.Zones != 1 || stats.Hits != 0 || stats.Sealed != 0 {
		t.Fatalf("stats = %+v, want one zone without hit batches", stats)
	}
}

func TestApplyLimitsReplacesAndRejectsInvalid(t *testing.T) {
	ledger := newTestLedger()
	limits := impl.RuleLimits{
		MaxZones:            3,
		MaxRulesPerZone:     2,
		MaxHitsPerZone:      50,
		MaxBatchSize:        8,
		MaxOutstandingBatch: 4,
		MaxTombstones:       2,
	}
	applied, err := ledger.ApplyLimits(limits)
	if err != nil {
		t.Fatalf("ApplyLimits failed: %v", err)
	}
	if applied != limits {
		t.Fatalf("applied limits = %+v, want %+v", applied, limits)
	}
	if got := ledger.Limits(); got != limits {
		t.Fatalf("Limits() = %+v, want %+v", got, limits)
	}
	cases := []impl.RuleLimits{
		{MaxZones: 0, MaxRulesPerZone: 2, MaxHitsPerZone: 50, MaxBatchSize: 8, MaxOutstandingBatch: 4, MaxTombstones: 2},
		{MaxZones: 3, MaxRulesPerZone: 0, MaxHitsPerZone: 50, MaxBatchSize: 8, MaxOutstandingBatch: 4, MaxTombstones: 2},
		{MaxZones: 3, MaxRulesPerZone: 2, MaxHitsPerZone: 0, MaxBatchSize: 8, MaxOutstandingBatch: 4, MaxTombstones: 2},
		{MaxZones: 3, MaxRulesPerZone: 2, MaxHitsPerZone: 50, MaxBatchSize: 0, MaxOutstandingBatch: 4, MaxTombstones: 2},
		{MaxZones: 3, MaxRulesPerZone: 2, MaxHitsPerZone: 50, MaxBatchSize: 8, MaxOutstandingBatch: 0, MaxTombstones: 2},
		{MaxZones: 3, MaxRulesPerZone: 2, MaxHitsPerZone: 50, MaxBatchSize: 8, MaxOutstandingBatch: 4, MaxTombstones: 0},
	}
	for i, invalid := range cases {
		if _, err := ledger.ApplyLimits(invalid); !errors.Is(err, impl.ErrInvalidArgument) {
			t.Fatalf("case %d: ApplyLimits error = %v, want ErrInvalidArgument", i, err)
		}
	}
	if got := ledger.Limits(); got != limits {
		t.Fatalf("Limits() = %+v, want the accepted bounds", got)
	}
}

// Main lifecycle.

func TestOpenRegistersZoneBudget(t *testing.T) {
	ledger := newTestLedger()
	view := openZone(t, ledger, "zone-a", 1, 60)
	if view.ID != "zone-a" || view.Generation != 1 || view.Budget != 60 || view.Hits != 0 || view.Rules != 0 || view.Retired {
		t.Fatalf("zone view = %+v, want generation 1 with a budget of 60", view)
	}
	if got := ledger.Generation("zone-a"); got != 1 {
		t.Fatalf("Generation() = %d, want 1", got)
	}
	if got := len(ledger.ZoneIDs()); got != 1 {
		t.Fatalf("len(ZoneIDs()) = %d, want 1", got)
	}
	if stats := ledger.Stats(); stats.Zones != 1 || stats.Rules != 0 || stats.Hits != 0 {
		t.Fatalf("stats = %+v, want one zone without rules", stats)
	}
}

func TestAttachRegistersRuleVerdict(t *testing.T) {
	ledger := newTestLedger()
	openZone(t, ledger, "zone-a", 1, 60)
	view := attachRule(t, ledger, "zone-a", "r-ssh", impl.VerdictAllow, 3)
	if view.Zone != "zone-a" || view.ID != "r-ssh" || view.Verdict != impl.VerdictAllow || view.Priority != 3 || view.Hits != 0 || view.Generation != 1 {
		t.Fatalf("rule = %+v, want r-ssh allowed with priority 3", view)
	}
	if stored, ok := ledger.Rule("zone-a", "r-ssh"); !ok || stored.Verdict != impl.VerdictAllow {
		t.Fatalf("Rule() = %+v/%v, want the attached rule", stored, ok)
	}
	if stored, ok := ledger.Zone("zone-a"); !ok || stored.Rules != 1 {
		t.Fatalf("Zone() = %+v/%v, want one rule", stored, ok)
	}
	if stats := ledger.Stats(); stats.Rules != 1 {
		t.Fatalf("stats = %+v, want one rule", stats)
	}
}

func TestCommitAccumulatesHits(t *testing.T) {
	ledger := newTestLedger()
	openZone(t, ledger, "zone-a", 1, 100)
	attachRule(t, ledger, "zone-a", "r-ssh", impl.VerdictAllow, 1)
	sealed := commitHits(t, ledger, "zone-a", "r-ssh", 7, 5)
	if sealed.Zone != "zone-a" || sealed.Rule != "r-ssh" || sealed.Batch != 7 || sealed.Hits != 5 || sealed.Generation != 1 {
		t.Fatalf("hit batch = %+v, want five hits in batch 7", sealed)
	}
	if stored, ok := ledger.Zone("zone-a"); !ok || stored.Hits != 5 {
		t.Fatalf("Zone() = %+v/%v, want five hits", stored, ok)
	}
	if got := ledger.RuleHits("zone-a", "r-ssh"); got != 5 {
		t.Fatalf("RuleHits() = %d, want 5", got)
	}
	if got := ledger.Hits("zone-a"); got != 5 {
		t.Fatalf("Hits() = %d, want 5", got)
	}
	if got := ledger.Remaining("zone-a"); got != 95 {
		t.Fatalf("Remaining() = %d, want 95", got)
	}
	if got := ledger.Outstanding("zone-a"); got != 1 {
		t.Fatalf("Outstanding() = %d, want 1", got)
	}
	if stored, ok := ledger.Rule("zone-a", "r-ssh"); !ok || stored.Hits != 5 {
		t.Fatalf("Rule() = %+v/%v, want one rule with five hits", stored, ok)
	}
	if stats := ledger.Stats(); stats.Sealed != 1 || stats.Hits != 5 {
		t.Fatalf("stats = %+v, want one sealed batch holding five hits", stats)
	}
}

func TestRollbackReturnsHits(t *testing.T) {
	ledger := newTestLedger()
	openZone(t, ledger, "zone-a", 1, 100)
	attachRule(t, ledger, "zone-a", "r-ssh", impl.VerdictAllow, 2)
	commitHits(t, ledger, "zone-a", "r-ssh", 4, 6)
	if err := ledger.Rollback("zone-a", 4); err != nil {
		t.Fatalf("Rollback failed: %v", err)
	}
	if got := ledger.RuleHits("zone-a", "r-ssh"); got != 0 {
		t.Fatalf("RuleHits() = %d, want 0", got)
	}
	if got := ledger.Hits("zone-a"); got != 0 {
		t.Fatalf("Hits() = %d, want 0", got)
	}
	if got := ledger.Remaining("zone-a"); got != 100 {
		t.Fatalf("Remaining() = %d, want 100", got)
	}
	if got := ledger.Outstanding("zone-a"); got != 0 {
		t.Fatalf("Outstanding() = %d, want 0", got)
	}
	if stats := ledger.Stats(); stats.RolledBack != 1 || stats.Sealed != 1 {
		t.Fatalf("stats = %+v, want one rollback after one seal", stats)
	}
}

// Rejections.

func TestOpenRejectsDuplicateAndStaleGeneration(t *testing.T) {
	ledger := newTestLedger()
	openZone(t, ledger, "zone-a", 1, 50)
	if _, err := ledger.Open("zone-a", 1, 50); !errors.Is(err, impl.ErrZoneExists) {
		t.Fatalf("duplicate generation error = %v, want ErrZoneExists", err)
	}
	if _, err := ledger.Open("zone-a", 0, 50); !errors.Is(err, impl.ErrInvalidArgument) {
		t.Fatalf("zero generation error = %v, want ErrInvalidArgument", err)
	}
	next := openZone(t, ledger, "zone-a", 2, 60)
	if next.Generation != 2 || next.Budget != 60 {
		t.Fatalf("next generation = %+v, want generation 2 with a budget of 60", next)
	}
	if _, err := ledger.Open("zone-a", 1, 50); !errors.Is(err, impl.ErrStaleGeneration) {
		t.Fatalf("stale generation error = %v, want ErrStaleGeneration", err)
	}
}

func TestAttachRejectsDuplicateAndZeroPriority(t *testing.T) {
	ledger := newTestLedger()
	openZone(t, ledger, "zone-a", 1, 60)
	attachRule(t, ledger, "zone-a", "r-ssh", impl.VerdictAllow, 2)
	if _, err := ledger.Attach("zone-a", "r-ssh", impl.VerdictAllow, 2); !errors.Is(err, impl.ErrRuleExists) {
		t.Fatalf("duplicate rule error = %v, want ErrRuleExists", err)
	}
	if _, err := ledger.Attach("zone-a", "r-web", impl.VerdictAllow, 0); !errors.Is(err, impl.ErrInvalidArgument) {
		t.Fatalf("zero priority error = %v, want ErrInvalidArgument", err)
	}
	if _, err := ledger.Attach("zone-a", "r-db", impl.VerdictDeny, -1); !errors.Is(err, impl.ErrInvalidArgument) {
		t.Fatalf("negative priority error = %v, want ErrInvalidArgument", err)
	}
	if _, err := ledger.Attach("zone-a", "r-dns", "maybe", 1); !errors.Is(err, impl.ErrInvalidArgument) {
		t.Fatalf("unknown verdict error = %v, want ErrInvalidArgument", err)
	}
	if _, err := ledger.Attach("zone-missing", "r-ssh", impl.VerdictAllow, 1); !errors.Is(err, impl.ErrZoneNotFound) {
		t.Fatalf("unknown zone error = %v, want ErrZoneNotFound", err)
	}
	if stored, ok := ledger.Rule("zone-a", "r-ssh"); !ok || stored.Priority != 2 {
		t.Fatalf("Rule() = %+v/%v, want the attached rule", stored, ok)
	}
}

func TestCommitRejectsDuplicateAndOverBudget(t *testing.T) {
	ledger := newTestLedger()
	openZone(t, ledger, "zone-a", 1, 10)
	attachRule(t, ledger, "zone-a", "r-ssh", impl.VerdictAllow, 2)
	commitHits(t, ledger, "zone-a", "r-ssh", 1, 5)
	if _, err := ledger.Commit("zone-a", "r-ssh", 1, 5); !errors.Is(err, impl.ErrBatchExists) {
		t.Fatalf("duplicate batch error = %v, want ErrBatchExists", err)
	}
	if _, err := ledger.Commit("zone-a", "r-ssh", 2, 6); !errors.Is(err, impl.ErrHitBudget) {
		t.Fatalf("exhausted budget error = %v, want ErrHitBudget", err)
	}
	if _, err := ledger.Commit("zone-a", "r-ssh", 3, 0); !errors.Is(err, impl.ErrInvalidArgument) {
		t.Fatalf("zero hits error = %v, want ErrInvalidArgument", err)
	}
	if _, err := ledger.Commit("zone-a", "r-ssh", 4, 65); !errors.Is(err, impl.ErrBatchTooLarge) {
		t.Fatalf("oversized batch error = %v, want ErrBatchTooLarge", err)
	}
	if _, err := ledger.Commit("zone-a", "r-missing", 5, 1); !errors.Is(err, impl.ErrRuleNotFound) {
		t.Fatalf("unknown rule error = %v, want ErrRuleNotFound", err)
	}
	if got := ledger.Hits("zone-a"); got != 5 {
		t.Fatalf("Hits() after rejections = %d, want 5", got)
	}
	if got := ledger.Outstanding("zone-a"); got != 1 {
		t.Fatalf("Outstanding() after rejections = %d, want 1", got)
	}
	if stats := ledger.Stats(); stats.Sealed != 1 || stats.Rejected == 0 {
		t.Fatalf("stats = %+v, want one seal and recorded rejections", stats)
	}
}

// Quotas.

func TestZoneQuotaRejectsExtraZone(t *testing.T) {
	limits := testRuleLimits()
	limits.MaxZones = 2
	ledger := impl.NewFirewallRuleLedger(limits)
	openZone(t, ledger, "zone-a", 1, 20)
	openZone(t, ledger, "zone-b", 1, 20)
	if _, err := ledger.Open("zone-c", 1, 20); !errors.Is(err, impl.ErrZoneCap) {
		t.Fatalf("zone over capacity error = %v, want ErrZoneCap", err)
	}
	if got := len(ledger.ZoneIDs()); got != 2 {
		t.Fatalf("len(ZoneIDs()) = %d, want 2", got)
	}
}

func TestRuleAndBatchQuotaRejectsExtra(t *testing.T) {
	limits := testRuleLimits()
	limits.MaxRulesPerZone = 2
	limits.MaxOutstandingBatch = 2
	ledger := impl.NewFirewallRuleLedger(limits)
	openZone(t, ledger, "zone-a", 1, 100)
	attachRule(t, ledger, "zone-a", "r-ssh", impl.VerdictAllow, 1)
	attachRule(t, ledger, "zone-a", "r-web", impl.VerdictAllow, 1)
	if _, err := ledger.Attach("zone-a", "r-db", impl.VerdictDeny, 1); !errors.Is(err, impl.ErrRuleCap) {
		t.Fatalf("rule over capacity error = %v, want ErrRuleCap", err)
	}
	commitHits(t, ledger, "zone-a", "r-ssh", 1, 1)
	commitHits(t, ledger, "zone-a", "r-web", 2, 1)
	if _, err := ledger.Commit("zone-a", "r-ssh", 3, 1); !errors.Is(err, impl.ErrBatchCap) {
		t.Fatalf("batch over capacity error = %v, want ErrBatchCap", err)
	}
	if got := ledger.Outstanding("zone-a"); got != 2 {
		t.Fatalf("Outstanding() = %d, want 2", got)
	}
}
