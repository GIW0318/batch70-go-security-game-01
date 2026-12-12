package task

import (
	"errors"
	"sync"
	"testing"

	impl "gsb/batch70-go-game-particle-budget-ledger"
)

func testBudgetLimits() impl.BudgetLimits {
	return impl.BudgetLimits{
		MaxEmitters:         8,
		MaxLanesPerEmitter:  4,
		MaxBudgetPerEmitter: 1000,
		MaxBatchSize:        64,
		MaxOutstandingBatch: 16,
		MaxTombstones:       8,
	}
}

func newTestLedger() *impl.ParticleBudgetLedger {
	return impl.NewParticleBudgetLedger(testBudgetLimits())
}

func openEmitter(t *testing.T, ledger *impl.ParticleBudgetLedger, id string, generation uint64, budget int) impl.EmitterView {
	t.Helper()
	view, err := ledger.Open(id, generation, budget)
	if err != nil {
		t.Fatalf("Open(%q, %d, %d) failed: %v", id, generation, budget, err)
	}
	return view
}

func attachLane(t *testing.T, ledger *impl.ParticleBudgetLedger, id, material string, weight int) impl.LaneView {
	t.Helper()
	lane, err := ledger.Attach(id, material, weight)
	if err != nil {
		t.Fatalf("Attach(%q, %q, %d) failed: %v", id, material, weight, err)
	}
	return lane
}

func commitBatch(t *testing.T, ledger *impl.ParticleBudgetLedger, id, material string, batch uint64, count int) impl.BatchView {
	t.Helper()
	settled, err := ledger.Commit(id, material, batch, count)
	if err != nil {
		t.Fatalf("Commit(%q, %q, %d, %d) failed: %v", id, material, batch, count, err)
	}
	return settled
}

// Construction and limits.

func TestNewLedgerStartsEmptyAndOpensEmitter(t *testing.T) {
	ledger := newTestLedger()
	if got := len(ledger.EmitterIDs()); got != 0 {
		t.Fatalf("len(EmitterIDs()) = %d, want 0", got)
	}
	if got := ledger.Borrowed("emitter-a"); got != 0 {
		t.Fatalf("Borrowed() = %d, want 0", got)
	}
	view := openEmitter(t, ledger, "emitter-a", 1, 40)
	if view.ID != "emitter-a" || view.Generation != 1 || view.Budget != 40 || view.Borrowed != 0 || view.Lanes != 0 || view.Retired {
		t.Fatalf("emitter view = %+v, want generation 1 with a budget of 40", view)
	}
	if got := ledger.Generation("emitter-a"); got != 1 {
		t.Fatalf("Generation() = %d, want 1", got)
	}
	if got := ledger.Remaining("emitter-a"); got != 40 {
		t.Fatalf("Remaining() = %d, want 40", got)
	}
	if stats := ledger.Stats(); stats.Emitters != 1 || stats.Borrowed != 0 || stats.Settled != 0 {
		t.Fatalf("stats = %+v, want one emitter with no settlements", stats)
	}
}

func TestApplyLimitsReplacesAndReportsLimits(t *testing.T) {
	ledger := newTestLedger()
	limits := impl.BudgetLimits{
		MaxEmitters:         3,
		MaxLanesPerEmitter:  2,
		MaxBudgetPerEmitter: 50,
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
	openEmitter(t, ledger, "emitter-a", 1, 50)
	if got := ledger.Remaining("emitter-a"); got != 50 {
		t.Fatalf("Remaining() = %d, want 50", got)
	}
}

func TestApplyLimitsRejectsInvalidAndKeepsOld(t *testing.T) {
	ledger := newTestLedger()
	cases := []impl.BudgetLimits{
		{MaxEmitters: 0, MaxLanesPerEmitter: 2, MaxBudgetPerEmitter: 50, MaxBatchSize: 8, MaxOutstandingBatch: 4, MaxTombstones: 2},
		{MaxEmitters: 3, MaxLanesPerEmitter: 0, MaxBudgetPerEmitter: 50, MaxBatchSize: 8, MaxOutstandingBatch: 4, MaxTombstones: 2},
		{MaxEmitters: 3, MaxLanesPerEmitter: 2, MaxBudgetPerEmitter: 0, MaxBatchSize: 8, MaxOutstandingBatch: 4, MaxTombstones: 2},
		{MaxEmitters: 3, MaxLanesPerEmitter: 2, MaxBudgetPerEmitter: 50, MaxBatchSize: 0, MaxOutstandingBatch: 4, MaxTombstones: 2},
		{MaxEmitters: 3, MaxLanesPerEmitter: 2, MaxBudgetPerEmitter: 50, MaxBatchSize: 8, MaxOutstandingBatch: 0, MaxTombstones: 2},
		{MaxEmitters: 3, MaxLanesPerEmitter: 2, MaxBudgetPerEmitter: 50, MaxBatchSize: 8, MaxOutstandingBatch: 4, MaxTombstones: 0},
	}
	for i, limits := range cases {
		if _, err := ledger.ApplyLimits(limits); !errors.Is(err, impl.ErrInvalidArgument) {
			t.Fatalf("case %d: ApplyLimits error = %v, want ErrInvalidArgument", i, err)
		}
	}
	if got := ledger.Limits(); got != testBudgetLimits() {
		t.Fatalf("Limits() = %+v, want the original bounds", got)
	}
}

// Main lifecycle.

func TestOpenRegistersEmitterBudget(t *testing.T) {
	ledger := newTestLedger()
	view := openEmitter(t, ledger, "emitter-a", 1, 60)
	if view.ID != "emitter-a" || view.Generation != 1 || view.Budget != 60 || view.Borrowed != 0 || view.Lanes != 0 || view.Retired {
		t.Fatalf("emitter view = %+v, want generation 1 with a budget of 60", view)
	}
	if stored, ok := ledger.Emitter("emitter-a"); !ok || stored.Budget != 60 || stored.Generation != 1 {
		t.Fatalf("Emitter() = %+v/%v, want the registered emitter", stored, ok)
	}
	if got := ledger.Generation("emitter-a"); got != 1 {
		t.Fatalf("Generation() = %d, want 1", got)
	}
	if stats := ledger.Stats(); stats.Emitters != 1 || stats.Lanes != 0 || stats.Borrowed != 0 {
		t.Fatalf("stats = %+v, want one emitter without lanes", stats)
	}
}

func TestAttachRegistersLaneWeight(t *testing.T) {
	ledger := newTestLedger()
	openEmitter(t, ledger, "emitter-a", 1, 60)
	lane := attachLane(t, ledger, "emitter-a", "spark", 3)
	if lane.Emitter != "emitter-a" || lane.Material != "spark" || lane.Weight != 3 || lane.Generation != 1 {
		t.Fatalf("lane = %+v, want the spark lane with weight 3", lane)
	}
	if got := ledger.LaneWeight("emitter-a", "spark"); got != 3 {
		t.Fatalf("LaneWeight() = %d, want 3", got)
	}
	if stored, ok := ledger.Lane("emitter-a", "spark"); !ok || stored.Weight != 3 {
		t.Fatalf("Lane() = %+v/%v, want the attached lane", stored, ok)
	}
	if lanes := ledger.Lanes("emitter-a"); len(lanes) != 1 || lanes[0].Material != "spark" {
		t.Fatalf("Lanes() = %+v, want one spark lane", lanes)
	}
	if stats := ledger.Stats(); stats.Lanes != 1 {
		t.Fatalf("stats = %+v, want one material lane", stats)
	}
}

func TestCommitBorrowsBudgetAndSettlesBatch(t *testing.T) {
	ledger := newTestLedger()
	openEmitter(t, ledger, "emitter-a", 1, 100)
	attachLane(t, ledger, "emitter-a", "spark", 3)
	settled := commitBatch(t, ledger, "emitter-a", "spark", 7, 5)
	if settled.Emitter != "emitter-a" || settled.Material != "spark" || settled.Batch != 7 || settled.Count != 5 || settled.Cost != 15 || settled.Generation != 1 {
		t.Fatalf("batch = %+v, want 5 particles of spark costing 15", settled)
	}
	if got := ledger.Borrowed("emitter-a"); got != 15 {
		t.Fatalf("Borrowed() = %d, want 15", got)
	}
	if got := ledger.Remaining("emitter-a"); got != 85 {
		t.Fatalf("Remaining() = %d, want 85", got)
	}
	if got := ledger.Outstanding("emitter-a"); got != 1 {
		t.Fatalf("Outstanding() = %d, want 1", got)
	}
	if stored, ok := ledger.Batch("emitter-a", 7); !ok || stored.Cost != 15 {
		t.Fatalf("Batch() = %+v/%v, want the settled batch", stored, ok)
	}
	if batches := ledger.Batches("emitter-a"); len(batches) != 1 || batches[0].Batch != 7 {
		t.Fatalf("Batches() = %+v, want batch 7", batches)
	}
	if stats := ledger.Stats(); stats.Settled != 1 || stats.Borrowed != 15 {
		t.Fatalf("stats = %+v, want one settlement holding 15", stats)
	}
}

func TestRollbackReturnsBorrowedBudget(t *testing.T) {
	ledger := newTestLedger()
	openEmitter(t, ledger, "emitter-a", 1, 100)
	attachLane(t, ledger, "emitter-a", "spark", 2)
	commitBatch(t, ledger, "emitter-a", "spark", 4, 6)
	if err := ledger.Rollback("emitter-a", 4); err != nil {
		t.Fatalf("Rollback failed: %v", err)
	}
	if _, ok := ledger.Batch("emitter-a", 4); ok {
		t.Fatalf("Batch() still reports the rolled back batch")
	}
	if got := ledger.Borrowed("emitter-a"); got != 0 {
		t.Fatalf("Borrowed() = %d, want 0", got)
	}
	if got := ledger.Remaining("emitter-a"); got != 100 {
		t.Fatalf("Remaining() = %d, want 100", got)
	}
	if got := ledger.Outstanding("emitter-a"); got != 0 {
		t.Fatalf("Outstanding() = %d, want 0", got)
	}
	if stats := ledger.Stats(); stats.RolledBack != 1 || stats.Settled != 1 {
		t.Fatalf("stats = %+v, want one rollback after one settlement", stats)
	}
}

// Rejections.

func TestOpenRejectsStaleAndDuplicateGeneration(t *testing.T) {
	ledger := newTestLedger()
	openEmitter(t, ledger, "emitter-a", 1, 50)
	if _, err := ledger.Open("emitter-a", 1, 50); !errors.Is(err, impl.ErrEmitterExists) {
		t.Fatalf("duplicate generation error = %v, want ErrEmitterExists", err)
	}
	if _, err := ledger.Open("emitter-a", 0, 50); !errors.Is(err, impl.ErrInvalidArgument) {
		t.Fatalf("zero generation error = %v, want ErrInvalidArgument", err)
	}
	next := openEmitter(t, ledger, "emitter-a", 2, 60)
	if next.Generation != 2 {
		t.Fatalf("next generation = %d, want 2", next.Generation)
	}
	if _, err := ledger.Open("emitter-a", 1, 50); !errors.Is(err, impl.ErrStaleGeneration) {
		t.Fatalf("stale generation error = %v, want ErrStaleGeneration", err)
	}
}

func TestAttachRejectsDuplicateAndZeroWeight(t *testing.T) {
	ledger := newTestLedger()
	openEmitter(t, ledger, "emitter-a", 1, 60)
	attachLane(t, ledger, "emitter-a", "spark", 2)
	if _, err := ledger.Attach("emitter-a", "spark", 2); !errors.Is(err, impl.ErrLaneExists) {
		t.Fatalf("duplicate lane error = %v, want ErrLaneExists", err)
	}
	if _, err := ledger.Attach("emitter-a", "smoke", 0); !errors.Is(err, impl.ErrInvalidArgument) {
		t.Fatalf("zero weight error = %v, want ErrInvalidArgument", err)
	}
	if _, err := ledger.Attach("emitter-missing", "spark", 1); !errors.Is(err, impl.ErrEmitterNotFound) {
		t.Fatalf("unknown emitter error = %v, want ErrEmitterNotFound", err)
	}
	if lanes := ledger.Lanes("emitter-a"); len(lanes) != 1 {
		t.Fatalf("Lanes() = %+v, want one lane", lanes)
	}
}

func TestCommitRejectsDuplicateBatch(t *testing.T) {
	ledger := newTestLedger()
	openEmitter(t, ledger, "emitter-a", 1, 100)
	attachLane(t, ledger, "emitter-a", "spark", 1)
	commitBatch(t, ledger, "emitter-a", "spark", 7, 4)
	if _, err := ledger.Commit("emitter-a", "spark", 7, 4); !errors.Is(err, impl.ErrBatchExists) {
		t.Fatalf("duplicate batch error = %v, want ErrBatchExists", err)
	}
	if got := ledger.Borrowed("emitter-a"); got != 4 {
		t.Fatalf("Borrowed() = %d, want 4", got)
	}
	if got := ledger.Outstanding("emitter-a"); got != 1 {
		t.Fatalf("Outstanding() = %d, want 1", got)
	}
	if stats := ledger.Stats(); stats.Settled != 1 {
		t.Fatalf("stats = %+v, want one settlement", stats)
	}
}

func TestCommitRejectsBudgetExhaustion(t *testing.T) {
	ledger := newTestLedger()
	openEmitter(t, ledger, "emitter-a", 1, 10)
	attachLane(t, ledger, "emitter-a", "spark", 2)
	if _, err := ledger.Commit("emitter-a", "spark", 1, 6); !errors.Is(err, impl.ErrBudgetExhausted) {
		t.Fatalf("over budget error = %v, want ErrBudgetExhausted", err)
	}
	if got := ledger.Borrowed("emitter-a"); got != 0 {
		t.Fatalf("Borrowed() after rejection = %d, want 0", got)
	}
	if stats := ledger.Stats(); stats.Settled != 0 || stats.Rejected == 0 {
		t.Fatalf("stats = %+v, want a recorded rejection", stats)
	}
	commitBatch(t, ledger, "emitter-a", "spark", 1, 5)
	if got := ledger.Remaining("emitter-a"); got != 0 {
		t.Fatalf("Remaining() = %d, want 0", got)
	}
	if _, err := ledger.Commit("emitter-a", "spark", 2, 1); !errors.Is(err, impl.ErrBudgetExhausted) {
		t.Fatalf("exhausted budget error = %v, want ErrBudgetExhausted", err)
	}
}

// Quotas.

func TestEmitterQuotaRejectsExtraEmitter(t *testing.T) {
	limits := testBudgetLimits()
	limits.MaxEmitters = 2
	ledger := impl.NewParticleBudgetLedger(limits)
	openEmitter(t, ledger, "emitter-a", 1, 20)
	openEmitter(t, ledger, "emitter-b", 1, 20)
	if _, err := ledger.Open("emitter-c", 1, 20); !errors.Is(err, impl.ErrEmitterCap) {
		t.Fatalf("emitter over capacity error = %v, want ErrEmitterCap", err)
	}
	if got := len(ledger.EmitterIDs()); got != 2 {
		t.Fatalf("len(EmitterIDs()) = %d, want 2", got)
	}
}

func TestLaneAndBatchQuotaRejectsExtra(t *testing.T) {
	limits := testBudgetLimits()
	limits.MaxLanesPerEmitter = 2
	limits.MaxOutstandingBatch = 2
	ledger := impl.NewParticleBudgetLedger(limits)
	openEmitter(t, ledger, "emitter-a", 1, 100)
	attachLane(t, ledger, "emitter-a", "spark", 1)
	attachLane(t, ledger, "emitter-a", "smoke", 1)
	if _, err := ledger.Attach("emitter-a", "dust", 1); !errors.Is(err, impl.ErrLaneCap) {
		t.Fatalf("lane over capacity error = %v, want ErrLaneCap", err)
	}
	commitBatch(t, ledger, "emitter-a", "spark", 1, 1)
	commitBatch(t, ledger, "emitter-a", "smoke", 2, 1)
	if _, err := ledger.Commit("emitter-a", "spark", 3, 1); !errors.Is(err, impl.ErrBatchCap) {
		t.Fatalf("batch over capacity error = %v, want ErrBatchCap", err)
	}
	if got := ledger.Outstanding("emitter-a"); got != 2 {
		t.Fatalf("Outstanding() = %d, want 2", got)
	}
}

// Concurrency.

func TestConcurrentCommitDifferentBatches(t *testing.T) {
	ledger := newTestLedger()
	openEmitter(t, ledger, "emitter-a", 1, 1000)
	attachLane(t, ledger, "emitter-a", "spark", 1)
	const workers = 8
	var wg sync.WaitGroup
	errs := make([]error, workers)
	wg.Add(workers)
	for i := 0; i < workers; i++ {
		go func(i int) {
			defer wg.Done()
			_, errs[i] = ledger.Commit("emitter-a", "spark", uint64(i+1), 1)
		}(i)
	}
	wg.Wait()
	for i, err := range errs {
		if err != nil {
			t.Fatalf("batch %d failed: %v", i, err)
		}
	}
	if got := ledger.Borrowed("emitter-a"); got != workers {
		t.Fatalf("Borrowed() = %d, want %d", got, workers)
	}
	if got := ledger.Outstanding("emitter-a"); got != workers {
		t.Fatalf("Outstanding() = %d, want %d", got, workers)
	}
	if stats := ledger.Stats(); stats.Settled != workers {
		t.Fatalf("stats = %+v, want %d settlements", stats, workers)
	}
	for i := 0; i < workers; i++ {
		if _, ok := ledger.Batch("emitter-a", uint64(i+1)); !ok {
			t.Fatalf("batch %d missing from the ledger", i+1)
		}
	}
}
