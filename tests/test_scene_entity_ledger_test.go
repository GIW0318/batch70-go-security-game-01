package task

import (
	"errors"
	"sync"
	"testing"

	impl "gsb/batch70-go-game-scene-entity-ledger"
)

func testSceneLimits() impl.SceneLimits {
	return impl.SceneLimits{
		MaxEntities:            8,
		MaxComponentsPerEntity: 4,
		MaxBudgetPerEntity:     1000,
		MaxBatchSize:           64,
		MaxOutstandingBatch:    16,
		MaxTombstones:          8,
	}
}

func newTestLedger() *impl.SceneEntityLedger {
	return impl.NewSceneEntityLedger(testSceneLimits())
}

func openEntity(t *testing.T, ledger *impl.SceneEntityLedger, id string, generation uint64, budget int) impl.EntityView {
	t.Helper()
	view, err := ledger.Open(id, generation, budget)
	if err != nil {
		t.Fatalf("Open(%q, %d, %d) failed: %v", id, generation, budget, err)
	}
	return view
}

func attachComponent(t *testing.T, ledger *impl.SceneEntityLedger, id, component string, cost int) impl.ComponentView {
	t.Helper()
	mounted, err := ledger.Attach(id, component, cost)
	if err != nil {
		t.Fatalf("Attach(%q, %q, %d) failed: %v", id, component, cost, err)
	}
	return mounted
}

func commitBatch(t *testing.T, ledger *impl.SceneEntityLedger, id, component string, batch uint64, count int) impl.BatchView {
	t.Helper()
	committed, err := ledger.Commit(id, component, batch, count)
	if err != nil {
		t.Fatalf("Commit(%q, %q, %d, %d) failed: %v", id, component, batch, count, err)
	}
	return committed
}

// Construction and limits.

func TestNewLedgerStartsEmptyAndOpensEntity(t *testing.T) {
	ledger := newTestLedger()
	if got := len(ledger.EntityIDs()); got != 0 {
		t.Fatalf("len(EntityIDs()) = %d, want 0", got)
	}
	if got := ledger.Consumed("entity-a"); got != 0 {
		t.Fatalf("Consumed() = %d, want 0", got)
	}
	view := openEntity(t, ledger, "entity-a", 1, 40)
	if view.ID != "entity-a" || view.Generation != 1 || view.Budget != 40 || view.Consumed != 0 || view.Components != 0 || view.Retired {
		t.Fatalf("entity view = %+v, want generation 1 with a budget of 40", view)
	}
	if got := ledger.Generation("entity-a"); got != 1 {
		t.Fatalf("Generation() = %d, want 1", got)
	}
	if got := ledger.Remaining("entity-a"); got != 40 {
		t.Fatalf("Remaining() = %d, want 40", got)
	}
	if stats := ledger.Stats(); stats.Entities != 1 || stats.Consumed != 0 || stats.Committed != 0 {
		t.Fatalf("stats = %+v, want one entity with no committed batches", stats)
	}
}

func TestApplyLimitsReplacesAndReportsLimits(t *testing.T) {
	ledger := newTestLedger()
	limits := impl.SceneLimits{
		MaxEntities:            3,
		MaxComponentsPerEntity: 2,
		MaxBudgetPerEntity:     50,
		MaxBatchSize:           8,
		MaxOutstandingBatch:    4,
		MaxTombstones:          2,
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
	openEntity(t, ledger, "entity-a", 1, 50)
	if got := ledger.Remaining("entity-a"); got != 50 {
		t.Fatalf("Remaining() = %d, want 50", got)
	}
}

func TestApplyLimitsRejectsInvalidAndKeepsOld(t *testing.T) {
	ledger := newTestLedger()
	base := testSceneLimits()
	cases := []impl.SceneLimits{
		{MaxEntities: 0, MaxComponentsPerEntity: base.MaxComponentsPerEntity, MaxBudgetPerEntity: base.MaxBudgetPerEntity, MaxBatchSize: base.MaxBatchSize, MaxOutstandingBatch: base.MaxOutstandingBatch, MaxTombstones: base.MaxTombstones},
		{MaxEntities: 3, MaxComponentsPerEntity: 0, MaxBudgetPerEntity: base.MaxBudgetPerEntity, MaxBatchSize: base.MaxBatchSize, MaxOutstandingBatch: base.MaxOutstandingBatch, MaxTombstones: base.MaxTombstones},
		{MaxEntities: 3, MaxComponentsPerEntity: 2, MaxBudgetPerEntity: 0, MaxBatchSize: base.MaxBatchSize, MaxOutstandingBatch: base.MaxOutstandingBatch, MaxTombstones: base.MaxTombstones},
		{MaxEntities: 3, MaxComponentsPerEntity: 2, MaxBudgetPerEntity: 50, MaxBatchSize: 0, MaxOutstandingBatch: base.MaxOutstandingBatch, MaxTombstones: base.MaxTombstones},
		{MaxEntities: 3, MaxComponentsPerEntity: 2, MaxBudgetPerEntity: 50, MaxBatchSize: 8, MaxOutstandingBatch: 0, MaxTombstones: base.MaxTombstones},
		{MaxEntities: 3, MaxComponentsPerEntity: 2, MaxBudgetPerEntity: 50, MaxBatchSize: 8, MaxOutstandingBatch: 4, MaxTombstones: 0},
	}
	for i, limits := range cases {
		if _, err := ledger.ApplyLimits(limits); !errors.Is(err, impl.ErrInvalidArgument) {
			t.Fatalf("case %d: ApplyLimits error = %v, want ErrInvalidArgument", i, err)
		}
	}
	if got := ledger.Limits(); got != base {
		t.Fatalf("Limits() = %+v, want the original bounds", got)
	}
}

// Main lifecycle.

func TestOpenRegistersEntityBudget(t *testing.T) {
	ledger := newTestLedger()
	view := openEntity(t, ledger, "entity-a", 1, 60)
	if view.ID != "entity-a" || view.Generation != 1 || view.Budget != 60 || view.Consumed != 0 || view.Components != 0 || view.Retired {
		t.Fatalf("entity view = %+v, want generation 1 with a budget of 60", view)
	}
	if stored, ok := ledger.Entity("entity-a"); !ok || stored.Budget != 60 || stored.Generation != 1 {
		t.Fatalf("Entity() = %+v/%v, want the registered entity", stored, ok)
	}
	if got := ledger.Generation("entity-a"); got != 1 {
		t.Fatalf("Generation() = %d, want 1", got)
	}
	if stats := ledger.Stats(); stats.Entities != 1 || stats.Components != 0 || stats.Consumed != 0 {
		t.Fatalf("stats = %+v, want one entity without components", stats)
	}
}

func TestAttachMountsComponentCost(t *testing.T) {
	ledger := newTestLedger()
	openEntity(t, ledger, "entity-a", 1, 60)
	mounted := attachComponent(t, ledger, "entity-a", "mesh", 3)
	if mounted.Entity != "entity-a" || mounted.Name != "mesh" || mounted.Cost != 3 || mounted.Generation != 1 {
		t.Fatalf("component = %+v, want the mesh component with cost 3", mounted)
	}
	components := ledger.Components("entity-a")
	if len(components) != 1 || components[0].Name != "mesh" || components[0].Cost != 3 {
		t.Fatalf("Components() = %+v, want one mesh component", components)
	}
	if stats := ledger.Stats(); stats.Components != 1 {
		t.Fatalf("stats = %+v, want one mounted component", stats)
	}
}

func TestCommitChargesBatchCost(t *testing.T) {
	ledger := newTestLedger()
	openEntity(t, ledger, "entity-a", 1, 100)
	attachComponent(t, ledger, "entity-a", "mesh", 3)
	committed := commitBatch(t, ledger, "entity-a", "mesh", 7, 5)
	if committed.Entity != "entity-a" || committed.Component != "mesh" || committed.Batch != 7 || committed.Count != 5 || committed.Cost != 15 || committed.Generation != 1 {
		t.Fatalf("batch = %+v, want 5 instances of mesh costing 15", committed)
	}
	if got := ledger.Consumed("entity-a"); got != 15 {
		t.Fatalf("Consumed() = %d, want 15", got)
	}
	if got := ledger.Remaining("entity-a"); got != 85 {
		t.Fatalf("Remaining() = %d, want 85", got)
	}
	if stored, ok := ledger.Batch("entity-a", 7); !ok || stored.Cost != 15 {
		t.Fatalf("Batch() = %+v/%v, want the committed batch", stored, ok)
	}
	if batches := ledger.Batches("entity-a"); len(batches) != 1 || batches[0].Batch != 7 {
		t.Fatalf("Batches() = %+v, want batch 7", batches)
	}
	if stats := ledger.Stats(); stats.Committed != 1 || stats.Consumed != 15 {
		t.Fatalf("stats = %+v, want one commit holding 15", stats)
	}
}

func TestRollbackReleasesBatchCost(t *testing.T) {
	ledger := newTestLedger()
	openEntity(t, ledger, "entity-a", 1, 100)
	attachComponent(t, ledger, "entity-a", "mesh", 2)
	commitBatch(t, ledger, "entity-a", "mesh", 4, 6)
	if err := ledger.Rollback("entity-a", 4); err != nil {
		t.Fatalf("Rollback failed: %v", err)
	}
	if _, ok := ledger.Batch("entity-a", 4); ok {
		t.Fatalf("Batch() still reports the rolled back batch")
	}
	if got := ledger.Consumed("entity-a"); got != 0 {
		t.Fatalf("Consumed() = %d, want 0", got)
	}
	if got := ledger.Remaining("entity-a"); got != 100 {
		t.Fatalf("Remaining() = %d, want 100", got)
	}
	if got := len(ledger.Batches("entity-a")); got != 0 {
		t.Fatalf("len(Batches()) = %d, want 0", got)
	}
	if stats := ledger.Stats(); stats.RolledBack != 1 || stats.Committed != 1 {
		t.Fatalf("stats = %+v, want one rollback after one commit", stats)
	}
}

// Rejections.

func TestOpenRejectsDuplicateAndStaleGeneration(t *testing.T) {
	ledger := newTestLedger()
	openEntity(t, ledger, "entity-a", 1, 50)
	if _, err := ledger.Open("entity-a", 1, 50); !errors.Is(err, impl.ErrEntityExists) {
		t.Fatalf("duplicate generation error = %v, want ErrEntityExists", err)
	}
	if _, err := ledger.Open("entity-a", 0, 50); !errors.Is(err, impl.ErrInvalidArgument) {
		t.Fatalf("zero generation error = %v, want ErrInvalidArgument", err)
	}
	next := openEntity(t, ledger, "entity-a", 2, 60)
	if next.Generation != 2 {
		t.Fatalf("next generation = %d, want 2", next.Generation)
	}
	if _, err := ledger.Open("entity-a", 1, 50); !errors.Is(err, impl.ErrStaleGeneration) {
		t.Fatalf("stale generation error = %v, want ErrStaleGeneration", err)
	}
}

func TestAttachRejectsDuplicateAndZeroCost(t *testing.T) {
	ledger := newTestLedger()
	openEntity(t, ledger, "entity-a", 1, 60)
	attachComponent(t, ledger, "entity-a", "mesh", 2)
	if _, err := ledger.Attach("entity-a", "mesh", 2); !errors.Is(err, impl.ErrComponentExists) {
		t.Fatalf("duplicate component error = %v, want ErrComponentExists", err)
	}
	if _, err := ledger.Attach("entity-a", "light", 0); !errors.Is(err, impl.ErrInvalidArgument) {
		t.Fatalf("zero cost error = %v, want ErrInvalidArgument", err)
	}
	if _, err := ledger.Attach("entity-missing", "mesh", 1); !errors.Is(err, impl.ErrEntityNotFound) {
		t.Fatalf("unknown entity error = %v, want ErrEntityNotFound", err)
	}
	if components := ledger.Components("entity-a"); len(components) != 1 {
		t.Fatalf("Components() = %+v, want one component", components)
	}
}

func TestCommitRejectsDuplicateBatch(t *testing.T) {
	ledger := newTestLedger()
	openEntity(t, ledger, "entity-a", 1, 100)
	attachComponent(t, ledger, "entity-a", "mesh", 1)
	commitBatch(t, ledger, "entity-a", "mesh", 7, 4)
	if _, err := ledger.Commit("entity-a", "mesh", 7, 4); !errors.Is(err, impl.ErrBatchExists) {
		t.Fatalf("duplicate batch error = %v, want ErrBatchExists", err)
	}
	if got := ledger.Consumed("entity-a"); got != 4 {
		t.Fatalf("Consumed() = %d, want 4", got)
	}
	if got := len(ledger.Batches("entity-a")); got != 1 {
		t.Fatalf("len(Batches()) = %d, want 1", got)
	}
	if stats := ledger.Stats(); stats.Committed != 1 {
		t.Fatalf("stats = %+v, want one commit", stats)
	}
}

func TestCommitRejectsOverdraft(t *testing.T) {
	ledger := newTestLedger()
	openEntity(t, ledger, "entity-a", 1, 10)
	attachComponent(t, ledger, "entity-a", "mesh", 2)
	if _, err := ledger.Commit("entity-a", "mesh", 1, 6); !errors.Is(err, impl.ErrBudgetExhausted) {
		t.Fatalf("over budget error = %v, want ErrBudgetExhausted", err)
	}
	if got := ledger.Consumed("entity-a"); got != 0 {
		t.Fatalf("Consumed() after rejection = %d, want 0", got)
	}
	if stats := ledger.Stats(); stats.Committed != 0 || stats.Rejected == 0 {
		t.Fatalf("stats = %+v, want a recorded rejection", stats)
	}
	commitBatch(t, ledger, "entity-a", "mesh", 1, 5)
	if got := ledger.Remaining("entity-a"); got != 0 {
		t.Fatalf("Remaining() = %d, want 0", got)
	}
	if _, err := ledger.Commit("entity-a", "mesh", 2, 1); !errors.Is(err, impl.ErrBudgetExhausted) {
		t.Fatalf("exhausted budget error = %v, want ErrBudgetExhausted", err)
	}
	if _, err := ledger.Commit("entity-a", "mesh", 3, 65); !errors.Is(err, impl.ErrBatchTooLarge) {
		t.Fatalf("oversized batch error = %v, want ErrBatchTooLarge", err)
	}
}

// Quotas.

func TestQuotasRejectExtraEntityComponentAndBatch(t *testing.T) {
	limits := testSceneLimits()
	limits.MaxEntities = 2
	limits.MaxComponentsPerEntity = 2
	limits.MaxOutstandingBatch = 2
	ledger := impl.NewSceneEntityLedger(limits)
	openEntity(t, ledger, "entity-a", 1, 500)
	openEntity(t, ledger, "entity-b", 1, 500)
	if _, err := ledger.Open("entity-c", 1, 500); !errors.Is(err, impl.ErrEntityCap) {
		t.Fatalf("entity over capacity error = %v, want ErrEntityCap", err)
	}
	attachComponent(t, ledger, "entity-a", "mesh", 1)
	attachComponent(t, ledger, "entity-a", "light", 1)
	if _, err := ledger.Attach("entity-a", "decal", 1); !errors.Is(err, impl.ErrComponentCap) {
		t.Fatalf("component over capacity error = %v, want ErrComponentCap", err)
	}
	commitBatch(t, ledger, "entity-a", "mesh", 1, 1)
	commitBatch(t, ledger, "entity-a", "light", 2, 1)
	if _, err := ledger.Commit("entity-a", "mesh", 3, 1); !errors.Is(err, impl.ErrBatchCap) {
		t.Fatalf("batch over capacity error = %v, want ErrBatchCap", err)
	}
	if got := len(ledger.EntityIDs()); got != 2 {
		t.Fatalf("len(EntityIDs()) = %d, want 2", got)
	}
	if got := len(ledger.Batches("entity-a")); got != 2 {
		t.Fatalf("len(Batches()) = %d, want 2", got)
	}
}

// Generation and tombstones.

func TestOpenNextGenerationClearsOutstanding(t *testing.T) {
	ledger := newTestLedger()
	openEntity(t, ledger, "entity-a", 1, 50)
	attachComponent(t, ledger, "entity-a", "mesh", 1)
	commitBatch(t, ledger, "entity-a", "mesh", 1, 5)
	commitBatch(t, ledger, "entity-a", "mesh", 2, 5)
	if got := ledger.Consumed("entity-a"); got != 10 {
		t.Fatalf("Consumed() = %d, want 10", got)
	}
	next := openEntity(t, ledger, "entity-a", 2, 80)
	if next.Generation != 2 || next.Budget != 80 || next.Consumed != 0 || next.Components != 1 {
		t.Fatalf("entity view = %+v, want generation 2 with a budget of 80 and one component", next)
	}
	if got := ledger.Consumed("entity-a"); got != 0 {
		t.Fatalf("Consumed() after the switch = %d, want 0", got)
	}
	if got := ledger.Remaining("entity-a"); got != 80 {
		t.Fatalf("Remaining() after the switch = %d, want 80", got)
	}
	if got := len(ledger.Batches("entity-a")); got != 0 {
		t.Fatalf("len(Batches()) after the switch = %d, want 0", got)
	}
	if _, ok := ledger.Batch("entity-a", 1); ok {
		t.Fatalf("Batch() still reports a batch of the old generation")
	}
	if components := ledger.Components("entity-a"); len(components) != 1 {
		t.Fatalf("Components() = %+v, want the component to survive the switch", components)
	}
	commitBatch(t, ledger, "entity-a", "mesh", 3, 4)
	if got := ledger.Remaining("entity-a"); got != 76 {
		t.Fatalf("Remaining() = %d, want 76", got)
	}
}

func TestRetireWritesTombstoneAndPrunes(t *testing.T) {
	ledger := newTestLedger()
	openEntity(t, ledger, "entity-a", 1, 20)
	attachComponent(t, ledger, "entity-a", "mesh", 1)
	commitBatch(t, ledger, "entity-a", "mesh", 1, 2)
	if err := ledger.Retire("entity-a"); !errors.Is(err, impl.ErrEntityBusy) {
		t.Fatalf("retire with a committed batch error = %v, want ErrEntityBusy", err)
	}
	if err := ledger.Rollback("entity-a", 1); err != nil {
		t.Fatalf("Rollback failed: %v", err)
	}
	if err := ledger.Retire("entity-a"); err != nil {
		t.Fatalf("Retire failed: %v", err)
	}
	if !ledger.Retired("entity-a") {
		t.Fatalf("Retired() = false, want true")
	}
	if view, ok := ledger.Entity("entity-a"); !ok || !view.Retired {
		t.Fatalf("Entity() = %+v/%v, want a retired entity", view, ok)
	}
	tombstone, ok := ledger.Tombstone("entity-a")
	if !ok || tombstone.ID != "entity-a" || tombstone.Generation != 1 || tombstone.Consumed != 0 {
		t.Fatalf("Tombstone() = %+v/%v, want a clean tombstone of generation 1", tombstone, ok)
	}
	if got := len(ledger.Tombstones()); got != 1 {
		t.Fatalf("len(Tombstones()) = %d, want 1", got)
	}
	if _, err := ledger.Commit("entity-a", "mesh", 2, 1); !errors.Is(err, impl.ErrEntityRetired) {
		t.Fatalf("commit after retire error = %v, want ErrEntityRetired", err)
	}
	if _, err := ledger.Attach("entity-a", "light", 1); !errors.Is(err, impl.ErrEntityRetired) {
		t.Fatalf("attach after retire error = %v, want ErrEntityRetired", err)
	}
	for _, id := range []string{"entity-b", "entity-c"} {
		openEntity(t, ledger, id, 1, 20)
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
	if _, ok := ledger.Tombstone("entity-a"); ok {
		t.Fatalf("Tombstone() still reports the pruned entity")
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
	openEntity(t, ledger, "entity-a", 1, 60)
	attachComponent(t, ledger, "entity-a", "mesh", 2)
	commitBatch(t, ledger, "entity-a", "mesh", 5, 4)
	openEntity(t, ledger, "entity-b", 1, 30)
	attachComponent(t, ledger, "entity-b", "light", 1)
	commitBatch(t, ledger, "entity-b", "light", 6, 3)
	if err := ledger.Rollback("entity-b", 6); err != nil {
		t.Fatalf("Rollback failed: %v", err)
	}
	if err := ledger.Retire("entity-b"); err != nil {
		t.Fatalf("Retire failed: %v", err)
	}
	snapshot, err := ledger.ExportLedger()
	if err != nil {
		t.Fatalf("ExportLedger failed: %v", err)
	}
	restored := impl.NewSceneEntityLedger(testSceneLimits())
	if err := restored.LoadLedger(snapshot); err != nil {
		t.Fatalf("LoadLedger failed: %v", err)
	}
	if got := restored.Limits(); got != testSceneLimits() {
		t.Fatalf("restored Limits() = %+v, want %+v", got, testSceneLimits())
	}
	if got := restored.Generation("entity-a"); got != 1 {
		t.Fatalf("restored Generation() = %d, want 1", got)
	}
	if got := restored.Consumed("entity-a"); got != 8 {
		t.Fatalf("restored Consumed() = %d, want 8", got)
	}
	if got := restored.Remaining("entity-a"); got != 52 {
		t.Fatalf("restored Remaining() = %d, want 52", got)
	}
	if batch, ok := restored.Batch("entity-a", 5); !ok || batch.Cost != 8 {
		t.Fatalf("restored Batch() = %+v/%v, want the eight-point batch", batch, ok)
	}
	if tombstones := restored.Tombstones(); len(tombstones) != 1 || tombstones[0] != "entity-b" {
		t.Fatalf("restored Tombstones() = %+v, want [entity-b]", tombstones)
	}
	if stats := restored.Stats(); stats.Consumed != 8 || stats.Tombstones != 1 {
		t.Fatalf("restored stats = %+v, want eight consumed and one tombstone", stats)
	}
	commitBatch(t, restored, "entity-a", "mesh", 7, 2)
	if got := restored.Consumed("entity-a"); got != 12 {
		t.Fatalf("Consumed() after restore and commit = %d, want 12", got)
	}
}

// Concurrency.

func TestConcurrentDistinctBatchesAllCommitted(t *testing.T) {
	ledger := newTestLedger()
	openEntity(t, ledger, "entity-a", 1, 1000)
	attachComponent(t, ledger, "entity-a", "mesh", 1)
	const workers = 8
	var wg sync.WaitGroup
	errs := make([]error, workers)
	wg.Add(workers)
	for i := 0; i < workers; i++ {
		go func(i int) {
			defer wg.Done()
			_, errs[i] = ledger.Commit("entity-a", "mesh", uint64(i+1), 1)
		}(i)
	}
	wg.Wait()
	for i, err := range errs {
		if err != nil {
			t.Fatalf("batch %d failed: %v", i, err)
		}
	}
	if got := ledger.Consumed("entity-a"); got != workers {
		t.Fatalf("Consumed() = %d, want %d", got, workers)
	}
	if got := len(ledger.Batches("entity-a")); got != workers {
		t.Fatalf("len(Batches()) = %d, want %d", got, workers)
	}
	if stats := ledger.Stats(); stats.Committed != workers {
		t.Fatalf("stats = %+v, want %d commits", stats, workers)
	}
	for i := 0; i < workers; i++ {
		if _, ok := ledger.Batch("entity-a", uint64(i+1)); !ok {
			t.Fatalf("batch %d missing from the ledger", i+1)
		}
	}
}
