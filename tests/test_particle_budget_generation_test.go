package task

import (
	"errors"
	"testing"

	impl "gsb/batch70-go-game-particle-budget-ledger"
)

// Generation and tombstone lifecycle.

func TestOpenNextGenerationClearsOutstanding(t *testing.T) {
	ledger := newTestLedger()
	openEmitter(t, ledger, "emitter-a", 1, 50)
	attachLane(t, ledger, "emitter-a", "spark", 1)
	commitBatch(t, ledger, "emitter-a", "spark", 1, 5)
	commitBatch(t, ledger, "emitter-a", "spark", 2, 5)
	if got := ledger.Borrowed("emitter-a"); got != 10 {
		t.Fatalf("Borrowed() = %d, want 10", got)
	}
	next := openEmitter(t, ledger, "emitter-a", 2, 80)
	if next.Generation != 2 || next.Budget != 80 || next.Borrowed != 0 || next.Lanes != 1 {
		t.Fatalf("emitter view = %+v, want generation 2 with a budget of 80 and one lane", next)
	}
	if got := ledger.Borrowed("emitter-a"); got != 0 {
		t.Fatalf("Borrowed() after the switch = %d, want 0", got)
	}
	if got := ledger.Remaining("emitter-a"); got != 80 {
		t.Fatalf("Remaining() after the switch = %d, want 80", got)
	}
	if got := ledger.Outstanding("emitter-a"); got != 0 {
		t.Fatalf("Outstanding() after the switch = %d, want 0", got)
	}
	if _, ok := ledger.Batch("emitter-a", 1); ok {
		t.Fatalf("Batch() still reports a batch of the old generation")
	}
	if lanes := ledger.Lanes("emitter-a"); len(lanes) != 1 {
		t.Fatalf("Lanes() = %+v, want the material lane to survive the switch", lanes)
	}
	commitBatch(t, ledger, "emitter-a", "spark", 3, 4)
	if got := ledger.Remaining("emitter-a"); got != 76 {
		t.Fatalf("Remaining() = %d, want 76", got)
	}
}

func TestRetireWritesTombstoneAndPrune(t *testing.T) {
	ledger := newTestLedger()
	openEmitter(t, ledger, "emitter-a", 1, 20)
	attachLane(t, ledger, "emitter-a", "spark", 1)
	commitBatch(t, ledger, "emitter-a", "spark", 1, 2)
	if err := ledger.Retire("emitter-a"); !errors.Is(err, impl.ErrBudgetBusy) {
		t.Fatalf("retire with borrowed budget error = %v, want ErrBudgetBusy", err)
	}
	if err := ledger.Rollback("emitter-a", 1); err != nil {
		t.Fatalf("Rollback failed: %v", err)
	}
	if err := ledger.Retire("emitter-a"); err != nil {
		t.Fatalf("Retire failed: %v", err)
	}
	if !ledger.Retired("emitter-a") {
		t.Fatalf("Retired() = false, want true")
	}
	if view, ok := ledger.Emitter("emitter-a"); !ok || !view.Retired {
		t.Fatalf("Emitter() = %+v/%v, want a retired emitter", view, ok)
	}
	tombstone, ok := ledger.Tombstone("emitter-a")
	if !ok || tombstone.ID != "emitter-a" || tombstone.Generation != 1 || tombstone.Borrowed != 0 {
		t.Fatalf("Tombstone() = %+v/%v, want a clean tombstone of generation 1", tombstone, ok)
	}
	if got := len(ledger.Tombstones()); got != 1 {
		t.Fatalf("len(Tombstones()) = %d, want 1", got)
	}
	if _, err := ledger.Commit("emitter-a", "spark", 2, 1); !errors.Is(err, impl.ErrEmitterRetired) {
		t.Fatalf("commit after retire error = %v, want ErrEmitterRetired", err)
	}
	for _, id := range []string{"emitter-b", "emitter-c"} {
		openEmitter(t, ledger, id, 1, 20)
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
	if _, ok := ledger.Tombstone("emitter-a"); ok {
		t.Fatalf("Tombstone() still reports the pruned emitter")
	}
	if got := ledger.PruneTombstones(0); got != 2 {
		t.Fatalf("PruneTombstones(0) = %d, want 2", got)
	}
	if got := len(ledger.Tombstones()); got != 0 {
		t.Fatalf("len(Tombstones()) = %d, want 0", got)
	}
}

// Export and load.

func TestExportLoadRoundTripRestoresLedger(t *testing.T) {
	ledger := newTestLedger()
	openEmitter(t, ledger, "emitter-a", 1, 60)
	attachLane(t, ledger, "emitter-a", "spark", 2)
	commitBatch(t, ledger, "emitter-a", "spark", 5, 4)
	openEmitter(t, ledger, "emitter-b", 1, 30)
	attachLane(t, ledger, "emitter-b", "dust", 1)
	commitBatch(t, ledger, "emitter-b", "dust", 6, 3)
	if err := ledger.Rollback("emitter-b", 6); err != nil {
		t.Fatalf("Rollback failed: %v", err)
	}
	if err := ledger.Retire("emitter-b"); err != nil {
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
	restored := impl.NewParticleBudgetLedger(testBudgetLimits())
	if err := restored.LoadLedger(snapshot); err != nil {
		t.Fatalf("LoadLedger failed: %v", err)
	}
	if got := restored.Limits(); got != testBudgetLimits() {
		t.Fatalf("restored Limits() = %+v, want %+v", got, testBudgetLimits())
	}
	if got := restored.Generation("emitter-a"); got != 1 {
		t.Fatalf("restored Generation() = %d, want 1", got)
	}
	if got := restored.Borrowed("emitter-a"); got != 8 {
		t.Fatalf("restored Borrowed() = %d, want 8", got)
	}
	if got := restored.Remaining("emitter-a"); got != 52 {
		t.Fatalf("restored Remaining() = %d, want 52", got)
	}
	if batch, ok := restored.Batch("emitter-a", 5); !ok || batch.Cost != 8 {
		t.Fatalf("restored Batch() = %+v/%v, want the eight-point batch", batch, ok)
	}
	if tombstones := restored.Tombstones(); len(tombstones) != 1 || tombstones[0] != "emitter-b" {
		t.Fatalf("restored Tombstones() = %+v, want [emitter-b]", tombstones)
	}
	if stats := restored.Stats(); stats.Borrowed != 8 || stats.Tombstones != 1 {
		t.Fatalf("restored stats = %+v, want eight borrowed and one tombstone", stats)
	}
	commitBatch(t, restored, "emitter-a", "spark", 7, 2)
	if got := restored.Borrowed("emitter-a"); got != 12 {
		t.Fatalf("Borrowed() after restore and commit = %d, want 12", got)
	}
}

func TestLoadLedgerRejectsMalformedAndKeepsState(t *testing.T) {
	ledger := newTestLedger()
	openEmitter(t, ledger, "emitter-a", 1, 40)
	attachLane(t, ledger, "emitter-a", "spark", 1)
	commitBatch(t, ledger, "emitter-a", "spark", 1, 2)
	if err := ledger.LoadLedger(impl.LedgerSnapshot{}); !errors.Is(err, impl.ErrBadSnapshot) {
		t.Fatalf("empty snapshot error = %v, want ErrBadSnapshot", err)
	}
	if got := ledger.Borrowed("emitter-a"); got != 2 {
		t.Fatalf("Borrowed() after rejected load = %d, want 2", got)
	}
	if _, ok := ledger.Batch("emitter-a", 1); !ok {
		t.Fatalf("Batch() missing after rejected load")
	}
	if got := len(ledger.EmitterIDs()); got != 1 {
		t.Fatalf("len(EmitterIDs()) after rejected load = %d, want 1", got)
	}
}
