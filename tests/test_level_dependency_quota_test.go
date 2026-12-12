package task

import (
	"errors"
	"sync"
	"testing"

	impl "gsb/batch70-go-game-level-dependency-quota"
)

func testDependencyLimits() impl.DependencyLimits {
	return impl.DependencyLimits{
		MaxLevels:         8,
		MaxDependencies:   4,
		MaxBudgetPerLevel: 1000,
		MaxBatchUnits:     64,
		MaxOutstanding:    16,
		MaxTombstones:     8,
	}
}

func newTestLedger() *impl.LevelDependencyLedger {
	return impl.NewLevelDependencyLedger(testDependencyLimits())
}

func openLevel(t *testing.T, ledger *impl.LevelDependencyLedger, id string, generation uint64, budget int) impl.LevelView {
	t.Helper()
	view, err := ledger.Open(id, generation, budget)
	if err != nil {
		t.Fatalf("Open(%q, %d, %d) failed: %v", id, generation, budget, err)
	}
	return view
}

func attachDependency(t *testing.T, ledger *impl.LevelDependencyLedger, id, dependency string, weight int) impl.DependencyView {
	t.Helper()
	dep, err := ledger.Attach(id, dependency, weight)
	if err != nil {
		t.Fatalf("Attach(%q, %q, %d) failed: %v", id, dependency, weight, err)
	}
	return dep
}

func commitBatch(t *testing.T, ledger *impl.LevelDependencyLedger, id, dependency string, batch uint64, units int) impl.BatchView {
	t.Helper()
	committed, err := ledger.Commit(id, dependency, batch, units)
	if err != nil {
		t.Fatalf("Commit(%q, %q, %d, %d) failed: %v", id, dependency, batch, units, err)
	}
	return committed
}

// Construction.

func TestNewLedgerStartsEmptyAndHoldsLimits(t *testing.T) {
	ledger := newTestLedger()
	if got := len(ledger.LevelIDs()); got != 0 {
		t.Fatalf("len(LevelIDs()) = %d, want 0", got)
	}
	if got := ledger.Borrowed("level-a"); got != 0 {
		t.Fatalf("Borrowed() = %d, want 0", got)
	}
	if got := ledger.Limits(); got != testDependencyLimits() {
		t.Fatalf("Limits() = %+v, want the construction bounds", got)
	}
	view := openLevel(t, ledger, "level-a", 1, 40)
	if view.ID != "level-a" || view.Generation != 1 || view.Budget != 40 || view.Borrowed != 0 || view.Deps != 0 || view.Retired {
		t.Fatalf("level view = %+v, want generation 1 with a budget of 40", view)
	}
}

func TestApplyLimitsReplacesAndReportsLimits(t *testing.T) {
	ledger := newTestLedger()
	limits := impl.DependencyLimits{
		MaxLevels:         3,
		MaxDependencies:   2,
		MaxBudgetPerLevel: 50,
		MaxBatchUnits:     8,
		MaxOutstanding:    4,
		MaxTombstones:     2,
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
	openLevel(t, ledger, "level-a", 1, 50)
	if got := ledger.Remaining("level-a"); got != 50 {
		t.Fatalf("Remaining() = %d, want 50", got)
	}
}

func TestApplyLimitsRejectsInvalidAndKeepsOld(t *testing.T) {
	ledger := newTestLedger()
	cases := []impl.DependencyLimits{
		{MaxLevels: 0, MaxDependencies: 2, MaxBudgetPerLevel: 50, MaxBatchUnits: 8, MaxOutstanding: 4, MaxTombstones: 2},
		{MaxLevels: 3, MaxDependencies: 0, MaxBudgetPerLevel: 50, MaxBatchUnits: 8, MaxOutstanding: 4, MaxTombstones: 2},
		{MaxLevels: 3, MaxDependencies: 2, MaxBudgetPerLevel: 0, MaxBatchUnits: 8, MaxOutstanding: 4, MaxTombstones: 2},
		{MaxLevels: 3, MaxDependencies: 2, MaxBudgetPerLevel: 50, MaxBatchUnits: 0, MaxOutstanding: 4, MaxTombstones: 2},
		{MaxLevels: 3, MaxDependencies: 2, MaxBudgetPerLevel: 50, MaxBatchUnits: 8, MaxOutstanding: 0, MaxTombstones: 2},
		{MaxLevels: 3, MaxDependencies: 2, MaxBudgetPerLevel: 50, MaxBatchUnits: 8, MaxOutstanding: 4, MaxTombstones: 0},
	}
	for i, limits := range cases {
		if _, err := ledger.ApplyLimits(limits); !errors.Is(err, impl.ErrInvalidArgument) {
			t.Fatalf("case %d: ApplyLimits error = %v, want ErrInvalidArgument", i, err)
		}
	}
	if got := ledger.Limits(); got != testDependencyLimits() {
		t.Fatalf("Limits() = %+v, want the original bounds", got)
	}
}

// Main lifecycle.

func TestOpenRegistersLevelBudget(t *testing.T) {
	ledger := newTestLedger()
	view := openLevel(t, ledger, "level-a", 1, 60)
	if view.ID != "level-a" || view.Generation != 1 || view.Budget != 60 || view.Borrowed != 0 || view.Deps != 0 || view.Retired {
		t.Fatalf("level view = %+v, want generation 1 with a budget of 60", view)
	}
	if stored, ok := ledger.Level("level-a"); !ok || stored.Budget != 60 || stored.Generation != 1 {
		t.Fatalf("Level() = %+v/%v, want the registered level", stored, ok)
	}
	if got := ledger.Generation("level-a"); got != 1 {
		t.Fatalf("Generation() = %d, want 1", got)
	}
	if got := ledger.Remaining("level-a"); got != 60 {
		t.Fatalf("Remaining() = %d, want 60", got)
	}
	if got := ledger.LevelIDs(); len(got) != 1 || got[0] != "level-a" {
		t.Fatalf("LevelIDs() = %+v, want [level-a]", got)
	}
	if stats := ledger.Stats(); stats.Levels != 1 || stats.Borrowed != 0 || stats.Committed != 0 {
		t.Fatalf("stats = %+v, want one level with no commits", stats)
	}
}

func TestAttachRegistersDependencyWeight(t *testing.T) {
	ledger := newTestLedger()
	openLevel(t, ledger, "level-a", 1, 60)
	dep := attachDependency(t, ledger, "level-a", "shader", 3)
	if dep.Level != "level-a" || dep.Name != "shader" || dep.Weight != 3 || dep.Generation != 1 {
		t.Fatalf("dependency = %+v, want the shader dependency with weight 3", dep)
	}
	if stored, ok := ledger.Dependency("level-a", "shader"); !ok || stored.Weight != 3 {
		t.Fatalf("Dependency() = %+v/%v, want the attached dependency", stored, ok)
	}
	if deps := ledger.Dependencies("level-a"); len(deps) != 1 || deps[0].Name != "shader" {
		t.Fatalf("Dependencies() = %+v, want one shader dependency", deps)
	}
	if stats := ledger.Stats(); stats.Deps != 1 {
		t.Fatalf("stats = %+v, want one dependency", stats)
	}
}

func TestCommitDeductsBudgetForBatch(t *testing.T) {
	ledger := newTestLedger()
	openLevel(t, ledger, "level-a", 1, 100)
	attachDependency(t, ledger, "level-a", "shader", 3)
	committed := commitBatch(t, ledger, "level-a", "shader", 7, 5)
	if committed.Level != "level-a" || committed.Dependency != "shader" || committed.Batch != 7 || committed.Units != 5 || committed.Cost != 15 || committed.Generation != 1 {
		t.Fatalf("batch = %+v, want 5 units of shader costing 15", committed)
	}
	if got := ledger.Borrowed("level-a"); got != 15 {
		t.Fatalf("Borrowed() = %d, want 15", got)
	}
	if got := ledger.Remaining("level-a"); got != 85 {
		t.Fatalf("Remaining() = %d, want 85", got)
	}
	if got := ledger.Outstanding("level-a"); got != 1 {
		t.Fatalf("Outstanding() = %d, want 1", got)
	}
	if stored, ok := ledger.Batch("level-a", 7); !ok || stored.Cost != 15 {
		t.Fatalf("Batch() = %+v/%v, want the committed batch", stored, ok)
	}
	if stats := ledger.Stats(); stats.Committed != 1 || stats.Borrowed != 15 {
		t.Fatalf("stats = %+v, want one commit holding 15", stats)
	}
}

func TestRollbackReturnsDeductedBudget(t *testing.T) {
	ledger := newTestLedger()
	openLevel(t, ledger, "level-a", 1, 100)
	attachDependency(t, ledger, "level-a", "shader", 2)
	commitBatch(t, ledger, "level-a", "shader", 4, 6)
	if err := ledger.Rollback("level-a", 4); err != nil {
		t.Fatalf("Rollback failed: %v", err)
	}
	if _, ok := ledger.Batch("level-a", 4); ok {
		t.Fatalf("Batch() still reports the rolled back batch")
	}
	if got := ledger.Borrowed("level-a"); got != 0 {
		t.Fatalf("Borrowed() = %d, want 0", got)
	}
	if got := ledger.Remaining("level-a"); got != 100 {
		t.Fatalf("Remaining() = %d, want 100", got)
	}
	if got := ledger.Outstanding("level-a"); got != 0 {
		t.Fatalf("Outstanding() = %d, want 0", got)
	}
	if stats := ledger.Stats(); stats.RolledBack != 1 || stats.Committed != 1 {
		t.Fatalf("stats = %+v, want one rollback after one commit", stats)
	}
	if err := ledger.Rollback("level-a", 99); !errors.Is(err, impl.ErrBatchNotFound) {
		t.Fatalf("rollback of unknown batch error = %v, want ErrBatchNotFound", err)
	}
}

func TestNextGenerationClearsBatchesAndRetireWritesTombstone(t *testing.T) {
	ledger := newTestLedger()
	openLevel(t, ledger, "level-a", 1, 50)
	attachDependency(t, ledger, "level-a", "shader", 1)
	commitBatch(t, ledger, "level-a", "shader", 1, 5)
	commitBatch(t, ledger, "level-a", "shader", 2, 5)
	if got := ledger.Borrowed("level-a"); got != 10 {
		t.Fatalf("Borrowed() = %d, want 10", got)
	}
	next := openLevel(t, ledger, "level-a", 2, 80)
	if next.Generation != 2 || next.Budget != 80 || next.Borrowed != 0 || next.Deps != 1 {
		t.Fatalf("level view = %+v, want generation 2 with a budget of 80 and one dependency", next)
	}
	if got := ledger.Borrowed("level-a"); got != 0 {
		t.Fatalf("Borrowed() after the switch = %d, want 0", got)
	}
	if got := ledger.Remaining("level-a"); got != 80 {
		t.Fatalf("Remaining() after the switch = %d, want 80", got)
	}
	if got := ledger.Outstanding("level-a"); got != 0 {
		t.Fatalf("Outstanding() after the switch = %d, want 0", got)
	}
	if _, ok := ledger.Batch("level-a", 1); ok {
		t.Fatalf("Batch() still reports a batch of the old generation")
	}
	if deps := ledger.Dependencies("level-a"); len(deps) != 1 || deps[0].Generation != 2 {
		t.Fatalf("Dependencies() = %+v, want the dependency carried into generation 2", deps)
	}
	commitBatch(t, ledger, "level-a", "shader", 3, 4)
	if got := ledger.Remaining("level-a"); got != 76 {
		t.Fatalf("Remaining() = %d, want 76", got)
	}
	if err := ledger.Retire("level-a"); !errors.Is(err, impl.ErrBudgetBusy) {
		t.Fatalf("retire with committed batches error = %v, want ErrBudgetBusy", err)
	}
	if err := ledger.Rollback("level-a", 3); err != nil {
		t.Fatalf("Rollback failed: %v", err)
	}
	if err := ledger.Retire("level-a"); err != nil {
		t.Fatalf("Retire failed: %v", err)
	}
	if !ledger.Retired("level-a") {
		t.Fatalf("Retired() = false, want true")
	}
	if view, ok := ledger.Level("level-a"); !ok || !view.Retired || view.Borrowed != 0 {
		t.Fatalf("Level() = %+v/%v, want a retired level without committed batches", view, ok)
	}
	tombstone, ok := ledger.Tombstone("level-a")
	if !ok || tombstone.ID != "level-a" || tombstone.Generation != 2 || tombstone.Borrowed != 0 || tombstone.Batches != 3 {
		t.Fatalf("Tombstone() = %+v/%v, want generation 2 with three commits and no borrow", tombstone, ok)
	}
	if got := ledger.Tombstones(); len(got) != 1 || got[0] != "level-a" {
		t.Fatalf("Tombstones() = %+v, want [level-a]", got)
	}
	if _, err := ledger.Commit("level-a", "shader", 4, 1); !errors.Is(err, impl.ErrLevelRetired) {
		t.Fatalf("commit after retire error = %v, want ErrLevelRetired", err)
	}
}

// Rejections.

func TestOpenRejectsDuplicateBlankAndStaleGeneration(t *testing.T) {
	ledger := newTestLedger()
	openLevel(t, ledger, "level-a", 1, 50)
	if _, err := ledger.Open("level-a", 1, 50); !errors.Is(err, impl.ErrLevelExists) {
		t.Fatalf("duplicate generation error = %v, want ErrLevelExists", err)
	}
	if _, err := ledger.Open("level-a", 0, 50); !errors.Is(err, impl.ErrInvalidArgument) {
		t.Fatalf("zero generation error = %v, want ErrInvalidArgument", err)
	}
	if _, err := ledger.Open("", 1, 50); !errors.Is(err, impl.ErrInvalidArgument) {
		t.Fatalf("blank identifier error = %v, want ErrInvalidArgument", err)
	}
	if _, err := ledger.Open("level-b", 1, 0); !errors.Is(err, impl.ErrInvalidArgument) {
		t.Fatalf("zero budget error = %v, want ErrInvalidArgument", err)
	}
	if _, err := ledger.Open("level-b", 1, 1001); !errors.Is(err, impl.ErrInvalidArgument) {
		t.Fatalf("budget over the per-level bound error = %v, want ErrInvalidArgument", err)
	}
	next := openLevel(t, ledger, "level-a", 2, 60)
	if next.Generation != 2 {
		t.Fatalf("next generation = %d, want 2", next.Generation)
	}
	if _, err := ledger.Open("level-a", 1, 50); !errors.Is(err, impl.ErrStaleGeneration) {
		t.Fatalf("stale generation error = %v, want ErrStaleGeneration", err)
	}
}

func TestAttachRejectsDuplicateUnknownAndZeroWeight(t *testing.T) {
	ledger := newTestLedger()
	openLevel(t, ledger, "level-a", 1, 60)
	attachDependency(t, ledger, "level-a", "shader", 2)
	if _, err := ledger.Attach("level-a", "shader", 2); !errors.Is(err, impl.ErrDependencyExists) {
		t.Fatalf("duplicate dependency error = %v, want ErrDependencyExists", err)
	}
	if _, err := ledger.Attach("level-a", "texture", 0); !errors.Is(err, impl.ErrInvalidArgument) {
		t.Fatalf("zero weight error = %v, want ErrInvalidArgument", err)
	}
	if _, err := ledger.Attach("level-a", "texture", -1); !errors.Is(err, impl.ErrInvalidArgument) {
		t.Fatalf("negative weight error = %v, want ErrInvalidArgument", err)
	}
	if _, err := ledger.Attach("level-a", "", 1); !errors.Is(err, impl.ErrInvalidArgument) {
		t.Fatalf("blank dependency error = %v, want ErrInvalidArgument", err)
	}
	if _, err := ledger.Attach("level-missing", "shader", 1); !errors.Is(err, impl.ErrLevelNotFound) {
		t.Fatalf("unknown level error = %v, want ErrLevelNotFound", err)
	}
	if deps := ledger.Dependencies("level-a"); len(deps) != 1 {
		t.Fatalf("Dependencies() = %+v, want one dependency", deps)
	}
}

func TestCommitRejectsDuplicateBatchAndBadInput(t *testing.T) {
	ledger := newTestLedger()
	openLevel(t, ledger, "level-a", 1, 100)
	attachDependency(t, ledger, "level-a", "shader", 1)
	commitBatch(t, ledger, "level-a", "shader", 7, 4)
	if _, err := ledger.Commit("level-a", "shader", 7, 4); !errors.Is(err, impl.ErrBatchExists) {
		t.Fatalf("duplicate batch error = %v, want ErrBatchExists", err)
	}
	if got := ledger.Borrowed("level-a"); got != 4 {
		t.Fatalf("Borrowed() = %d, want 4", got)
	}
	if got := ledger.Outstanding("level-a"); got != 1 {
		t.Fatalf("Outstanding() = %d, want 1", got)
	}
	if _, err := ledger.Commit("level-a", "ghost", 8, 1); !errors.Is(err, impl.ErrDependencyNotFound) {
		t.Fatalf("unknown dependency error = %v, want ErrDependencyNotFound", err)
	}
	if _, err := ledger.Commit("level-missing", "shader", 8, 1); !errors.Is(err, impl.ErrLevelNotFound) {
		t.Fatalf("unknown level error = %v, want ErrLevelNotFound", err)
	}
	if _, err := ledger.Commit("level-a", "shader", 0, 1); !errors.Is(err, impl.ErrInvalidArgument) {
		t.Fatalf("zero batch number error = %v, want ErrInvalidArgument", err)
	}
	if _, err := ledger.Commit("level-a", "shader", 8, 0); !errors.Is(err, impl.ErrInvalidArgument) {
		t.Fatalf("zero units error = %v, want ErrInvalidArgument", err)
	}
	if _, err := ledger.Commit("level-a", "shader", 8, 65); !errors.Is(err, impl.ErrBatchTooLarge) {
		t.Fatalf("oversized batch error = %v, want ErrBatchTooLarge", err)
	}
	if stats := ledger.Stats(); stats.Committed != 1 {
		t.Fatalf("stats = %+v, want one commit", stats)
	}
}

// Quotas.

func TestCommitRejectsBudgetExhaustion(t *testing.T) {
	limits := testDependencyLimits()
	limits.MaxBudgetPerLevel = 10
	ledger := impl.NewLevelDependencyLedger(limits)
	openLevel(t, ledger, "level-a", 1, 10)
	attachDependency(t, ledger, "level-a", "shader", 2)
	if _, err := ledger.Commit("level-a", "shader", 1, 6); !errors.Is(err, impl.ErrBudgetExhausted) {
		t.Fatalf("over budget error = %v, want ErrBudgetExhausted", err)
	}
	if got := ledger.Borrowed("level-a"); got != 0 {
		t.Fatalf("Borrowed() after rejection = %d, want 0", got)
	}
	if stats := ledger.Stats(); stats.Committed != 0 || stats.Rejected == 0 {
		t.Fatalf("stats = %+v, want a recorded rejection", stats)
	}
	commitBatch(t, ledger, "level-a", "shader", 1, 5)
	if got := ledger.Remaining("level-a"); got != 0 {
		t.Fatalf("Remaining() = %d, want 0", got)
	}
	if _, err := ledger.Commit("level-a", "shader", 2, 1); !errors.Is(err, impl.ErrBudgetExhausted) {
		t.Fatalf("exhausted budget error = %v, want ErrBudgetExhausted", err)
	}
}

func TestLevelDependencyAndOutstandingQuotaRejectsExtra(t *testing.T) {
	limits := testDependencyLimits()
	limits.MaxLevels = 2
	limits.MaxDependencies = 2
	limits.MaxOutstanding = 2
	ledger := impl.NewLevelDependencyLedger(limits)
	openLevel(t, ledger, "level-a", 1, 100)
	openLevel(t, ledger, "level-b", 1, 100)
	if _, err := ledger.Open("level-c", 1, 100); !errors.Is(err, impl.ErrLevelCap) {
		t.Fatalf("level over capacity error = %v, want ErrLevelCap", err)
	}
	if got := len(ledger.LevelIDs()); got != 2 {
		t.Fatalf("len(LevelIDs()) = %d, want 2", got)
	}
	attachDependency(t, ledger, "level-a", "shader", 1)
	attachDependency(t, ledger, "level-a", "texture", 1)
	if _, err := ledger.Attach("level-a", "audio", 1); !errors.Is(err, impl.ErrDependencyCap) {
		t.Fatalf("dependency over capacity error = %v, want ErrDependencyCap", err)
	}
	commitBatch(t, ledger, "level-a", "shader", 1, 1)
	commitBatch(t, ledger, "level-a", "texture", 2, 1)
	if _, err := ledger.Commit("level-a", "shader", 3, 1); !errors.Is(err, impl.ErrBatchCap) {
		t.Fatalf("batch over capacity error = %v, want ErrBatchCap", err)
	}
	if got := ledger.Outstanding("level-a"); got != 2 {
		t.Fatalf("Outstanding() = %d, want 2", got)
	}
}

// Export and load.

func TestExportLoadRoundTripRestoresLedger(t *testing.T) {
	ledger := newTestLedger()
	openLevel(t, ledger, "level-a", 1, 60)
	attachDependency(t, ledger, "level-a", "shader", 2)
	commitBatch(t, ledger, "level-a", "shader", 5, 4)
	openLevel(t, ledger, "level-b", 1, 30)
	attachDependency(t, ledger, "level-b", "texture", 1)
	commitBatch(t, ledger, "level-b", "texture", 6, 3)
	if err := ledger.Rollback("level-b", 6); err != nil {
		t.Fatalf("Rollback failed: %v", err)
	}
	if err := ledger.Retire("level-b"); err != nil {
		t.Fatalf("Retire failed: %v", err)
	}
	snapshot, err := ledger.ExportLedger()
	if err != nil {
		t.Fatalf("ExportLedger failed: %v", err)
	}
	restored := impl.NewLevelDependencyLedger(testDependencyLimits())
	if err := restored.LoadLedger(snapshot); err != nil {
		t.Fatalf("LoadLedger failed: %v", err)
	}
	if got := restored.Limits(); got != testDependencyLimits() {
		t.Fatalf("restored Limits() = %+v, want %+v", got, testDependencyLimits())
	}
	if got := restored.Generation("level-a"); got != 1 {
		t.Fatalf("restored Generation() = %d, want 1", got)
	}
	if got := restored.Borrowed("level-a"); got != 8 {
		t.Fatalf("restored Borrowed() = %d, want 8", got)
	}
	if got := restored.Remaining("level-a"); got != 52 {
		t.Fatalf("restored Remaining() = %d, want 52", got)
	}
	if batch, ok := restored.Batch("level-a", 5); !ok || batch.Cost != 8 {
		t.Fatalf("restored Batch() = %+v/%v, want the eight-point batch", batch, ok)
	}
	if got := restored.Outstanding("level-a"); got != 1 {
		t.Fatalf("restored Outstanding() = %d, want 1", got)
	}
	if tombstones := restored.Tombstones(); len(tombstones) != 1 || tombstones[0] != "level-b" {
		t.Fatalf("restored Tombstones() = %+v, want [level-b]", tombstones)
	}
	if stats := restored.Stats(); stats.Borrowed != 8 || stats.Tombstones != 1 || stats.Levels != 1 {
		t.Fatalf("restored stats = %+v, want eight borrowed, one tombstone and one active level", stats)
	}
	commitBatch(t, restored, "level-a", "shader", 7, 2)
	if got := restored.Borrowed("level-a"); got != 12 {
		t.Fatalf("Borrowed() after restore and commit = %d, want 12", got)
	}
	if err := restored.LoadLedger(impl.LedgerSnapshot{}); !errors.Is(err, impl.ErrBadSnapshot) {
		t.Fatalf("empty snapshot error = %v, want ErrBadSnapshot", err)
	}
	if got := restored.Borrowed("level-a"); got != 12 {
		t.Fatalf("Borrowed() after rejected load = %d, want 12", got)
	}
	if got := len(restored.LevelIDs()); got != 1 {
		t.Fatalf("len(LevelIDs()) after rejected load = %d, want 1", got)
	}
}

// Concurrency.

func TestConcurrentCommitDifferentBatches(t *testing.T) {
	ledger := newTestLedger()
	openLevel(t, ledger, "level-a", 1, 1000)
	attachDependency(t, ledger, "level-a", "shader", 1)
	const workers = 8
	var wg sync.WaitGroup
	errs := make([]error, workers)
	wg.Add(workers)
	for i := 0; i < workers; i++ {
		go func(i int) {
			defer wg.Done()
			_, errs[i] = ledger.Commit("level-a", "shader", uint64(i+1), 1)
		}(i)
	}
	wg.Wait()
	for i, err := range errs {
		if err != nil {
			t.Fatalf("batch %d failed: %v", i, err)
		}
	}
	if got := ledger.Borrowed("level-a"); got != workers {
		t.Fatalf("Borrowed() = %d, want %d", got, workers)
	}
	if got := ledger.Outstanding("level-a"); got != workers {
		t.Fatalf("Outstanding() = %d, want %d", got, workers)
	}
	if stats := ledger.Stats(); stats.Committed != workers {
		t.Fatalf("stats = %+v, want %d commits", stats, workers)
	}
	for i := 0; i < workers; i++ {
		if _, ok := ledger.Batch("level-a", uint64(i+1)); !ok {
			t.Fatalf("batch %d missing from the ledger", i+1)
		}
	}
}
