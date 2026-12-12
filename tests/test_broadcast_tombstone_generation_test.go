package task

import (
	"errors"
	"testing"

	impl "gsb/batch70-go-game-broadcast-tombstone"
)

// Generation and tombstone.

func TestRetireRefusesBusyAndWritesTombstone(t *testing.T) {
	ledger := newTestLedger()
	openBroadcast(t, ledger, "broadcast-a", "world", 20)
	commitReclaim(t, ledger, "broadcast-a", 1, 2)
	if err := ledger.Retire("broadcast-a"); !errors.Is(err, impl.ErrBroadcastBusy) {
		t.Fatalf("retire with reclaimed replicas error = %v, want ErrBroadcastBusy", err)
	}
	if err := ledger.Rollback("broadcast-a", 1); err != nil {
		t.Fatalf("Rollback failed: %v", err)
	}
	if err := ledger.Retire("broadcast-a"); err != nil {
		t.Fatalf("Retire failed: %v", err)
	}
	if !ledger.Retired("broadcast-a") {
		t.Fatalf("Retired() = false, want true")
	}
	if view, ok := ledger.Broadcast("broadcast-a"); !ok || !view.Retired {
		t.Fatalf("Broadcast() = %+v/%v, want a retired broadcast", view, ok)
	}
	tombstone, ok := ledger.Tombstone("broadcast-a")
	if !ok || tombstone.ID != "broadcast-a" || tombstone.Generation != 2 || tombstone.Reclaims != 0 || tombstone.Reclaimed != 0 {
		t.Fatalf("Tombstone() = %+v/%v, want a clean tombstone of generation 2", tombstone, ok)
	}
	if got := len(ledger.Tombstones()); got != 1 {
		t.Fatalf("len(Tombstones()) = %d, want 1", got)
	}
	if _, err := ledger.Commit("broadcast-a", 2, 1); !errors.Is(err, impl.ErrBroadcastRetired) {
		t.Fatalf("commit after retire error = %v, want ErrBroadcastRetired", err)
	}
	for _, id := range []string{"broadcast-b", "broadcast-c"} {
		openBroadcast(t, ledger, id, "world", 20)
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
	if _, ok := ledger.Tombstone("broadcast-a"); ok {
		t.Fatalf("Tombstone() still reports the pruned broadcast")
	}
	if got := ledger.PruneTombstones(0); got != 2 {
		t.Fatalf("PruneTombstones(0) = %d, want 2", got)
	}
	if got := len(ledger.Tombstones()); got != 0 {
		t.Fatalf("len(Tombstones()) = %d, want 0", got)
	}
	if got := ledger.TombstoneBytes(); got != 0 {
		t.Fatalf("TombstoneBytes() = %d, want 0 after pruning", got)
	}
	if stats := ledger.Stats(); stats.Retired != 3 || stats.Tombstones != 0 {
		t.Fatalf("stats = %+v, want three retired broadcasts and no tombstone", stats)
	}
}

func TestRetireRejectsTombstoneCap(t *testing.T) {
	limits := testBroadcastLimits()
	limits.MaxBroadcasts = 2
	limits.MaxTombstones = 1
	ledger := impl.NewBroadcastTombstoneLedger(limits)
	openBroadcast(t, ledger, "broadcast-a", "world", 10)
	openBroadcast(t, ledger, "broadcast-b", "world", 10)
	if err := ledger.Retire("broadcast-a"); err != nil {
		t.Fatalf("Retire failed: %v", err)
	}
	openBroadcast(t, ledger, "broadcast-c", "world", 10)
	if err := ledger.Retire("broadcast-b"); !errors.Is(err, impl.ErrTombstoneCap) {
		t.Fatalf("tombstone over capacity error = %v, want ErrTombstoneCap", err)
	}
	if ledger.Retired("broadcast-b") {
		t.Fatalf("Retired() = true after a rejected retire")
	}
	if got := ledger.PruneTombstones(0); got != 1 {
		t.Fatalf("PruneTombstones(0) = %d, want 1", got)
	}
	if err := ledger.Retire("broadcast-b"); err != nil {
		t.Fatalf("Retire after pruning failed: %v", err)
	}
	if got := len(ledger.Tombstones()); got != 1 {
		t.Fatalf("len(Tombstones()) = %d, want the newer tombstone", got)
	}
}

// Export and load.

func TestExportLoadRoundTripRestoresLedger(t *testing.T) {
	ledger := newTestLedger()
	openBroadcast(t, ledger, "broadcast-a", "world", 60)
	attachTarget(t, ledger, "broadcast-a", "edge-a", 2)
	commitReclaim(t, ledger, "broadcast-a", 5, 4)
	openBroadcast(t, ledger, "broadcast-b", "guild", 30)
	attachTarget(t, ledger, "broadcast-b", "edge-b", 1)
	commitReclaim(t, ledger, "broadcast-b", 6, 3)
	if err := ledger.Rollback("broadcast-b", 6); err != nil {
		t.Fatalf("Rollback failed: %v", err)
	}
	if err := ledger.Retire("broadcast-b"); err != nil {
		t.Fatalf("Retire failed: %v", err)
	}
	snapshot, err := ledger.ExportLedger()
	if err != nil {
		t.Fatalf("ExportLedger failed: %v", err)
	}
	if got := ledger.EncodedSize(); got <= 0 {
		t.Fatalf("EncodedSize() = %d, want a positive byte count", got)
	}
	if got := ledger.CachedBytes(); got <= 0 {
		t.Fatalf("CachedBytes() = %d, want a positive byte count", got)
	}
	restored := impl.NewBroadcastTombstoneLedger(testBroadcastLimits())
	if err := restored.LoadLedger(snapshot); err != nil {
		t.Fatalf("LoadLedger failed: %v", err)
	}
	if got := restored.Limits(); got != testBroadcastLimits() {
		t.Fatalf("restored Limits() = %+v, want %+v", got, testBroadcastLimits())
	}
	if got := restored.Generation("broadcast-a"); got != 2 {
		t.Fatalf("restored Generation() = %d, want 2", got)
	}
	if got := restored.Reclaimed("broadcast-a"); got != 4 {
		t.Fatalf("restored Reclaimed() = %d, want 4", got)
	}
	if view, ok := restored.Broadcast("broadcast-a"); !ok || view.Payload != 60 || view.Reclaimed != 4 || view.Targets != 1 {
		t.Fatalf("restored Broadcast() = %+v/%v, want four of sixty replicas reclaimed with one target", view, ok)
	}
	if mark, ok := restored.Reclaim("broadcast-a", 5); !ok || mark.Replicas != 4 {
		t.Fatalf("restored Reclaim() = %+v/%v, want the four-replica batch", mark, ok)
	}
	if tombstones := restored.Tombstones(); len(tombstones) != 1 || tombstones[0] != "broadcast-b" {
		t.Fatalf("restored Tombstones() = %+v, want [broadcast-b]", tombstones)
	}
	if stats := restored.Stats(); stats.Reclaimed != 4 || stats.Tombstones != 1 {
		t.Fatalf("restored stats = %+v, want four reclaimed and one tombstone", stats)
	}
	commitReclaim(t, restored, "broadcast-a", 7, 2)
	if got := restored.Reclaimed("broadcast-a"); got != 6 {
		t.Fatalf("Reclaimed() after restore and commit = %d, want 6", got)
	}
	if got := restored.Generation("broadcast-a"); got != 3 {
		t.Fatalf("Generation() after restore and commit = %d, want 3", got)
	}
}

func TestLoadLedgerRejectsMalformedAndKeepsState(t *testing.T) {
	ledger := newTestLedger()
	openBroadcast(t, ledger, "broadcast-a", "world", 40)
	attachTarget(t, ledger, "broadcast-a", "edge-a", 1)
	commitReclaim(t, ledger, "broadcast-a", 1, 2)
	if err := ledger.LoadLedger(impl.BroadcastSnapshot{}); !errors.Is(err, impl.ErrBadSnapshot) {
		t.Fatalf("empty snapshot error = %v, want ErrBadSnapshot", err)
	}
	if got := ledger.Reclaimed("broadcast-a"); got != 2 {
		t.Fatalf("Reclaimed() after rejected load = %d, want 2", got)
	}
	if _, ok := ledger.Reclaim("broadcast-a", 1); !ok {
		t.Fatalf("Reclaim() missing after rejected load")
	}
	if got := len(ledger.BroadcastIDs()); got != 1 {
		t.Fatalf("len(BroadcastIDs()) after rejected load = %d, want 1", got)
	}
	if stats := ledger.Stats(); stats.Commits != 1 || stats.Reclaimed != 2 {
		t.Fatalf("stats = %+v, want the original reclaim to survive", stats)
	}
}
