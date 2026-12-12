package task

import (
	"errors"
	"sync"
	"testing"

	impl "gsb/batch70-go-game-status-effect-ledger"
)

func testStatusLimits() impl.StatusLimits {
	return impl.StatusLimits{
		MaxEffects:          8,
		MaxTargetsPerEffect: 4,
		MaxStacksPerEffect:  1000,
		MaxBatchStacks:      64,
		MaxOutstandingBatch: 16,
		MaxTombstones:       8,
	}
}

func newTestLedger() *impl.StatusEffectLedger {
	return impl.NewStatusEffectLedger(testStatusLimits())
}

func openEffect(t *testing.T, ledger *impl.StatusEffectLedger, id string, generation uint64, ceiling int) impl.EffectView {
	t.Helper()
	view, err := ledger.Open(id, generation, ceiling)
	if err != nil {
		t.Fatalf("Open(%q, %d, %d) failed: %v", id, generation, ceiling, err)
	}
	return view
}

func attachTarget(t *testing.T, ledger *impl.StatusEffectLedger, id, target string, weight int) impl.TargetView {
	t.Helper()
	mounted, err := ledger.Attach(id, target, weight)
	if err != nil {
		t.Fatalf("Attach(%q, %q, %d) failed: %v", id, target, weight, err)
	}
	return mounted
}

func commitStacks(t *testing.T, ledger *impl.StatusEffectLedger, id, target string, batch uint64, count int) impl.StackView {
	t.Helper()
	committed, err := ledger.Commit(id, target, batch, count)
	if err != nil {
		t.Fatalf("Commit(%q, %q, %d, %d) failed: %v", id, target, batch, count, err)
	}
	return committed
}

// Construction and limits.

func TestNewLedgerStartsEmptyAndOpensEffect(t *testing.T) {
	ledger := newTestLedger()
	if got := len(ledger.EffectIDs()); got != 0 {
		t.Fatalf("len(EffectIDs()) = %d, want 0", got)
	}
	if got := ledger.Stacks("effect-a"); got != 0 {
		t.Fatalf("Stacks() = %d, want 0", got)
	}
	view := openEffect(t, ledger, "effect-a", 1, 40)
	if view.ID != "effect-a" || view.Generation != 1 || view.Ceiling != 40 || view.Stacks != 0 || view.Targets != 0 || view.Retired {
		t.Fatalf("effect view = %+v, want generation 1 with a ceiling of 40", view)
	}
	if got := ledger.Generation("effect-a"); got != 1 {
		t.Fatalf("Generation() = %d, want 1", got)
	}
	if got := ledger.Remaining("effect-a"); got != 40 {
		t.Fatalf("Remaining() = %d, want 40", got)
	}
	if stats := ledger.Stats(); stats.Effects != 1 || stats.Stacks != 0 || stats.Committed != 0 {
		t.Fatalf("stats = %+v, want one effect with no committed stacks", stats)
	}
}

func TestApplyLimitsReplacesAndReportsLimits(t *testing.T) {
	ledger := newTestLedger()
	limits := impl.StatusLimits{
		MaxEffects:          3,
		MaxTargetsPerEffect: 2,
		MaxStacksPerEffect:  50,
		MaxBatchStacks:      8,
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
	openEffect(t, ledger, "effect-a", 1, 50)
	if got := ledger.Remaining("effect-a"); got != 50 {
		t.Fatalf("Remaining() = %d, want 50", got)
	}
}

func TestApplyLimitsRejectsInvalidAndKeepsOld(t *testing.T) {
	ledger := newTestLedger()
	base := testStatusLimits()
	cases := []impl.StatusLimits{
		{MaxEffects: 0, MaxTargetsPerEffect: base.MaxTargetsPerEffect, MaxStacksPerEffect: base.MaxStacksPerEffect, MaxBatchStacks: base.MaxBatchStacks, MaxOutstandingBatch: base.MaxOutstandingBatch, MaxTombstones: base.MaxTombstones},
		{MaxEffects: 3, MaxTargetsPerEffect: 0, MaxStacksPerEffect: base.MaxStacksPerEffect, MaxBatchStacks: base.MaxBatchStacks, MaxOutstandingBatch: base.MaxOutstandingBatch, MaxTombstones: base.MaxTombstones},
		{MaxEffects: 3, MaxTargetsPerEffect: 2, MaxStacksPerEffect: 0, MaxBatchStacks: base.MaxBatchStacks, MaxOutstandingBatch: base.MaxOutstandingBatch, MaxTombstones: base.MaxTombstones},
		{MaxEffects: 3, MaxTargetsPerEffect: 2, MaxStacksPerEffect: 50, MaxBatchStacks: 0, MaxOutstandingBatch: base.MaxOutstandingBatch, MaxTombstones: base.MaxTombstones},
		{MaxEffects: 3, MaxTargetsPerEffect: 2, MaxStacksPerEffect: 50, MaxBatchStacks: 8, MaxOutstandingBatch: 0, MaxTombstones: base.MaxTombstones},
		{MaxEffects: 3, MaxTargetsPerEffect: 2, MaxStacksPerEffect: 50, MaxBatchStacks: 8, MaxOutstandingBatch: 4, MaxTombstones: 0},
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

func TestOpenRegistersEffectCeiling(t *testing.T) {
	ledger := newTestLedger()
	view := openEffect(t, ledger, "effect-a", 1, 60)
	if view.ID != "effect-a" || view.Generation != 1 || view.Ceiling != 60 || view.Stacks != 0 || view.Targets != 0 || view.Retired {
		t.Fatalf("effect view = %+v, want generation 1 with a ceiling of 60", view)
	}
	if stored, ok := ledger.Effect("effect-a"); !ok || stored.Ceiling != 60 || stored.Generation != 1 {
		t.Fatalf("Effect() = %+v/%v, want the registered effect", stored, ok)
	}
	if got := ledger.Generation("effect-a"); got != 1 {
		t.Fatalf("Generation() = %d, want 1", got)
	}
	if stats := ledger.Stats(); stats.Effects != 1 || stats.Targets != 0 || stats.Stacks != 0 {
		t.Fatalf("stats = %+v, want one effect without targets", stats)
	}
}

func TestAttachAddsTargetWeight(t *testing.T) {
	ledger := newTestLedger()
	openEffect(t, ledger, "effect-a", 1, 60)
	mounted := attachTarget(t, ledger, "effect-a", "target-a", 3)
	if mounted.Effect != "effect-a" || mounted.Target != "target-a" || mounted.Weight != 3 || mounted.Generation != 1 {
		t.Fatalf("target = %+v, want target-a with weight 3", mounted)
	}
	targets := ledger.Targets("effect-a")
	if len(targets) != 1 || targets[0].Target != "target-a" || targets[0].Weight != 3 {
		t.Fatalf("Targets() = %+v, want one target with weight 3", targets)
	}
	if stats := ledger.Stats(); stats.Targets != 1 {
		t.Fatalf("stats = %+v, want one attached target", stats)
	}
}

func TestCommitAccumulatesStacks(t *testing.T) {
	ledger := newTestLedger()
	openEffect(t, ledger, "effect-a", 1, 100)
	attachTarget(t, ledger, "effect-a", "target-a", 3)
	committed := commitStacks(t, ledger, "effect-a", "target-a", 7, 5)
	if committed.Effect != "effect-a" || committed.Target != "target-a" || committed.Batch != 7 || committed.Count != 5 || committed.Stacks != 15 || committed.Generation != 1 {
		t.Fatalf("stack batch = %+v, want 5 stacks of weight 3 costing 15", committed)
	}
	if got := ledger.Stacks("effect-a"); got != 15 {
		t.Fatalf("Stacks() = %d, want 15", got)
	}
	if got := ledger.Remaining("effect-a"); got != 85 {
		t.Fatalf("Remaining() = %d, want 85", got)
	}
	if stats := ledger.Stats(); stats.Committed != 1 || stats.Stacks != 15 {
		t.Fatalf("stats = %+v, want one commit holding 15 stacks", stats)
	}
}

func TestRollbackReleasesStacks(t *testing.T) {
	ledger := newTestLedger()
	openEffect(t, ledger, "effect-a", 1, 100)
	attachTarget(t, ledger, "effect-a", "target-a", 2)
	commitStacks(t, ledger, "effect-a", "target-a", 4, 6)
	if err := ledger.Rollback("effect-a", 4); err != nil {
		t.Fatalf("Rollback failed: %v", err)
	}
	if got := ledger.Stacks("effect-a"); got != 0 {
		t.Fatalf("Stacks() = %d, want 0", got)
	}
	if got := ledger.Remaining("effect-a"); got != 100 {
		t.Fatalf("Remaining() = %d, want 100", got)
	}
	if stats := ledger.Stats(); stats.RolledBack != 1 || stats.Committed != 1 {
		t.Fatalf("stats = %+v, want one rollback after one commit", stats)
	}
}

// Rejections.

func TestOpenRejectsDuplicateAndStaleGeneration(t *testing.T) {
	ledger := newTestLedger()
	openEffect(t, ledger, "effect-a", 1, 50)
	if _, err := ledger.Open("effect-a", 1, 50); !errors.Is(err, impl.ErrEffectExists) {
		t.Fatalf("duplicate generation error = %v, want ErrEffectExists", err)
	}
	if _, err := ledger.Open("effect-a", 0, 50); !errors.Is(err, impl.ErrInvalidArgument) {
		t.Fatalf("zero generation error = %v, want ErrInvalidArgument", err)
	}
	next := openEffect(t, ledger, "effect-a", 2, 60)
	if next.Generation != 2 {
		t.Fatalf("next generation = %d, want 2", next.Generation)
	}
	if _, err := ledger.Open("effect-a", 1, 50); !errors.Is(err, impl.ErrStaleGeneration) {
		t.Fatalf("stale generation error = %v, want ErrStaleGeneration", err)
	}
}

func TestAttachRejectsDuplicateAndZeroWeight(t *testing.T) {
	ledger := newTestLedger()
	openEffect(t, ledger, "effect-a", 1, 60)
	attachTarget(t, ledger, "effect-a", "target-a", 2)
	if _, err := ledger.Attach("effect-a", "target-a", 2); !errors.Is(err, impl.ErrTargetExists) {
		t.Fatalf("duplicate target error = %v, want ErrTargetExists", err)
	}
	if _, err := ledger.Attach("effect-a", "target-b", 0); !errors.Is(err, impl.ErrInvalidArgument) {
		t.Fatalf("zero weight error = %v, want ErrInvalidArgument", err)
	}
	if _, err := ledger.Attach("effect-missing", "target-a", 1); !errors.Is(err, impl.ErrEffectNotFound) {
		t.Fatalf("unknown effect error = %v, want ErrEffectNotFound", err)
	}
	if targets := ledger.Targets("effect-a"); len(targets) != 1 {
		t.Fatalf("Targets() = %+v, want one target", targets)
	}
}

func TestCommitRejectsDuplicateBatch(t *testing.T) {
	ledger := newTestLedger()
	openEffect(t, ledger, "effect-a", 1, 100)
	attachTarget(t, ledger, "effect-a", "target-a", 1)
	commitStacks(t, ledger, "effect-a", "target-a", 7, 4)
	if _, err := ledger.Commit("effect-a", "target-a", 7, 4); !errors.Is(err, impl.ErrBatchExists) {
		t.Fatalf("duplicate batch error = %v, want ErrBatchExists", err)
	}
	if got := ledger.Stacks("effect-a"); got != 4 {
		t.Fatalf("Stacks() = %d, want 4", got)
	}
	if stats := ledger.Stats(); stats.Committed != 1 {
		t.Fatalf("stats = %+v, want one commit", stats)
	}
}

func TestCommitRejectsCeilingOverflow(t *testing.T) {
	ledger := newTestLedger()
	openEffect(t, ledger, "effect-a", 1, 10)
	attachTarget(t, ledger, "effect-a", "target-a", 2)
	if _, err := ledger.Commit("effect-a", "target-a", 1, 6); !errors.Is(err, impl.ErrStacksExhausted) {
		t.Fatalf("over ceiling error = %v, want ErrStacksExhausted", err)
	}
	if got := ledger.Stacks("effect-a"); got != 0 {
		t.Fatalf("Stacks() after rejection = %d, want 0", got)
	}
	if stats := ledger.Stats(); stats.Committed != 0 || stats.Rejected == 0 {
		t.Fatalf("stats = %+v, want a recorded rejection", stats)
	}
	commitStacks(t, ledger, "effect-a", "target-a", 1, 5)
	if got := ledger.Remaining("effect-a"); got != 0 {
		t.Fatalf("Remaining() = %d, want 0", got)
	}
	if _, err := ledger.Commit("effect-a", "target-a", 2, 1); !errors.Is(err, impl.ErrStacksExhausted) {
		t.Fatalf("exhausted ceiling error = %v, want ErrStacksExhausted", err)
	}
	if _, err := ledger.Commit("effect-a", "target-a", 3, 65); !errors.Is(err, impl.ErrBatchTooLarge) {
		t.Fatalf("oversized batch error = %v, want ErrBatchTooLarge", err)
	}
}

// Quotas.

func TestQuotasRejectExtraEffectTargetAndBatch(t *testing.T) {
	limits := testStatusLimits()
	limits.MaxEffects = 2
	limits.MaxTargetsPerEffect = 2
	limits.MaxOutstandingBatch = 2
	ledger := impl.NewStatusEffectLedger(limits)
	openEffect(t, ledger, "effect-a", 1, 500)
	openEffect(t, ledger, "effect-b", 1, 500)
	if _, err := ledger.Open("effect-c", 1, 500); !errors.Is(err, impl.ErrEffectCap) {
		t.Fatalf("effect over capacity error = %v, want ErrEffectCap", err)
	}
	attachTarget(t, ledger, "effect-a", "target-a", 1)
	attachTarget(t, ledger, "effect-a", "target-b", 1)
	if _, err := ledger.Attach("effect-a", "target-c", 1); !errors.Is(err, impl.ErrTargetCap) {
		t.Fatalf("target over capacity error = %v, want ErrTargetCap", err)
	}
	commitStacks(t, ledger, "effect-a", "target-a", 1, 1)
	commitStacks(t, ledger, "effect-a", "target-b", 2, 1)
	if _, err := ledger.Commit("effect-a", "target-a", 3, 1); !errors.Is(err, impl.ErrBatchCap) {
		t.Fatalf("batch over capacity error = %v, want ErrBatchCap", err)
	}
	if got := len(ledger.EffectIDs()); got != 2 {
		t.Fatalf("len(EffectIDs()) = %d, want 2", got)
	}
	if got := ledger.Stacks("effect-a"); got != 2 {
		t.Fatalf("Stacks() = %d, want 2", got)
	}
}

// Generation and tombstones.

func TestOpenNextGenerationClearsStacks(t *testing.T) {
	ledger := newTestLedger()
	openEffect(t, ledger, "effect-a", 1, 50)
	attachTarget(t, ledger, "effect-a", "target-a", 1)
	commitStacks(t, ledger, "effect-a", "target-a", 1, 5)
	commitStacks(t, ledger, "effect-a", "target-a", 2, 5)
	if got := ledger.Stacks("effect-a"); got != 10 {
		t.Fatalf("Stacks() = %d, want 10", got)
	}
	next := openEffect(t, ledger, "effect-a", 2, 80)
	if next.Generation != 2 || next.Ceiling != 80 || next.Stacks != 0 || next.Targets != 1 {
		t.Fatalf("effect view = %+v, want generation 2 with a ceiling of 80 and one target", next)
	}
	if got := ledger.Stacks("effect-a"); got != 0 {
		t.Fatalf("Stacks() after the switch = %d, want 0", got)
	}
	if got := ledger.Remaining("effect-a"); got != 80 {
		t.Fatalf("Remaining() after the switch = %d, want 80", got)
	}
	commitStacks(t, ledger, "effect-a", "target-a", 3, 4)
	if got := ledger.Remaining("effect-a"); got != 76 {
		t.Fatalf("Remaining() = %d, want 76", got)
	}
}

func TestRetireWritesTombstoneAndPrunes(t *testing.T) {
	limits := testStatusLimits()
	limits.MaxTombstones = 1
	ledger := impl.NewStatusEffectLedger(limits)
	openEffect(t, ledger, "effect-a", 1, 20)
	attachTarget(t, ledger, "effect-a", "target-a", 1)
	commitStacks(t, ledger, "effect-a", "target-a", 1, 2)
	if err := ledger.Retire("effect-a"); !errors.Is(err, impl.ErrEffectBusy) {
		t.Fatalf("retire with a committed batch error = %v, want ErrEffectBusy", err)
	}
	if err := ledger.Rollback("effect-a", 1); err != nil {
		t.Fatalf("Rollback failed: %v", err)
	}
	if err := ledger.Retire("effect-a"); err != nil {
		t.Fatalf("Retire failed: %v", err)
	}
	if !ledger.Retired("effect-a") {
		t.Fatalf("Retired() = false, want true")
	}
	if view, ok := ledger.Effect("effect-a"); !ok || !view.Retired {
		t.Fatalf("Effect() = %+v/%v, want a retired effect", view, ok)
	}
	tombstone, ok := ledger.Tombstone("effect-a")
	if !ok || tombstone.ID != "effect-a" || tombstone.Generation != 1 || tombstone.Stacks != 0 {
		t.Fatalf("Tombstone() = %+v/%v, want a clean tombstone of generation 1", tombstone, ok)
	}
	if got := len(ledger.Tombstones()); got != 1 {
		t.Fatalf("len(Tombstones()) = %d, want 1", got)
	}
	openEffect(t, ledger, "effect-b", 1, 20)
	if err := ledger.Retire("effect-b"); !errors.Is(err, impl.ErrTombstoneCap) {
		t.Fatalf("tombstone over capacity error = %v, want ErrTombstoneCap", err)
	}
	if got := ledger.PruneTombstones(0); got != 1 {
		t.Fatalf("PruneTombstones(0) = %d, want 1", got)
	}
	if err := ledger.Retire("effect-b"); err != nil {
		t.Fatalf("Retire after pruning failed: %v", err)
	}
}

func TestRetiredEffectRejectsAttachAndCommit(t *testing.T) {
	ledger := newTestLedger()
	openEffect(t, ledger, "effect-a", 1, 20)
	attachTarget(t, ledger, "effect-a", "target-a", 1)
	if err := ledger.Retire("effect-a"); err != nil {
		t.Fatalf("Retire failed: %v", err)
	}
	if _, err := ledger.Attach("effect-a", "target-b", 1); !errors.Is(err, impl.ErrEffectRetired) {
		t.Fatalf("attach after retire error = %v, want ErrEffectRetired", err)
	}
	if _, err := ledger.Commit("effect-a", "target-a", 2, 1); !errors.Is(err, impl.ErrEffectRetired) {
		t.Fatalf("commit after retire error = %v, want ErrEffectRetired", err)
	}
	if got := ledger.Stacks("effect-a"); got != 0 {
		t.Fatalf("Stacks() = %d, want 0", got)
	}
}

// Export and load.

func TestExportLoadRoundTripRestoresLedger(t *testing.T) {
	ledger := newTestLedger()
	openEffect(t, ledger, "effect-a", 1, 60)
	attachTarget(t, ledger, "effect-a", "target-a", 2)
	commitStacks(t, ledger, "effect-a", "target-a", 5, 4)
	openEffect(t, ledger, "effect-b", 1, 30)
	attachTarget(t, ledger, "effect-b", "target-b", 1)
	commitStacks(t, ledger, "effect-b", "target-b", 6, 3)
	if err := ledger.Rollback("effect-b", 6); err != nil {
		t.Fatalf("Rollback failed: %v", err)
	}
	if err := ledger.Retire("effect-b"); err != nil {
		t.Fatalf("Retire failed: %v", err)
	}
	snapshot, err := ledger.ExportLedger()
	if err != nil {
		t.Fatalf("ExportLedger failed: %v", err)
	}
	restored := impl.NewStatusEffectLedger(testStatusLimits())
	if err := restored.LoadLedger(snapshot); err != nil {
		t.Fatalf("LoadLedger failed: %v", err)
	}
	if got := restored.Limits(); got != testStatusLimits() {
		t.Fatalf("restored Limits() = %+v, want %+v", got, testStatusLimits())
	}
	if got := restored.Generation("effect-a"); got != 1 {
		t.Fatalf("restored Generation() = %d, want 1", got)
	}
	if got := restored.Stacks("effect-a"); got != 8 {
		t.Fatalf("restored Stacks() = %d, want 8", got)
	}
	if got := restored.Remaining("effect-a"); got != 52 {
		t.Fatalf("restored Remaining() = %d, want 52", got)
	}
	if targets := restored.Targets("effect-a"); len(targets) != 1 || targets[0].Weight != 2 {
		t.Fatalf("restored Targets() = %+v, want the weight-2 target", targets)
	}
	if tombstones := restored.Tombstones(); len(tombstones) != 1 || tombstones[0] != "effect-b" {
		t.Fatalf("restored Tombstones() = %+v, want [effect-b]", tombstones)
	}
	if stats := restored.Stats(); stats.Stacks != 8 || stats.Tombstones != 1 {
		t.Fatalf("restored stats = %+v, want eight stacks and one tombstone", stats)
	}
	commitStacks(t, restored, "effect-a", "target-a", 7, 2)
	if got := restored.Stacks("effect-a"); got != 12 {
		t.Fatalf("Stacks() after restore and commit = %d, want 12", got)
	}
}

func TestLoadLedgerRejectsMalformedAndKeepsState(t *testing.T) {
	ledger := newTestLedger()
	openEffect(t, ledger, "effect-a", 1, 40)
	attachTarget(t, ledger, "effect-a", "target-a", 1)
	commitStacks(t, ledger, "effect-a", "target-a", 1, 2)
	if err := ledger.LoadLedger(impl.StatusSnapshot{}); !errors.Is(err, impl.ErrBadSnapshot) {
		t.Fatalf("empty snapshot error = %v, want ErrBadSnapshot", err)
	}
	if got := ledger.Stacks("effect-a"); got != 2 {
		t.Fatalf("Stacks() after rejected load = %d, want 2", got)
	}
	if got := len(ledger.EffectIDs()); got != 1 {
		t.Fatalf("len(EffectIDs()) after rejected load = %d, want 1", got)
	}
}

// Concurrency.

func TestConcurrentDistinctBatchesAllCommitted(t *testing.T) {
	ledger := newTestLedger()
	openEffect(t, ledger, "effect-a", 1, 1000)
	attachTarget(t, ledger, "effect-a", "target-a", 1)
	const workers = 8
	var wg sync.WaitGroup
	errs := make([]error, workers)
	wg.Add(workers)
	for i := 0; i < workers; i++ {
		go func(i int) {
			defer wg.Done()
			_, errs[i] = ledger.Commit("effect-a", "target-a", uint64(i+1), 1)
		}(i)
	}
	wg.Wait()
	for i, err := range errs {
		if err != nil {
			t.Fatalf("batch %d failed: %v", i, err)
		}
	}
	if got := ledger.Stacks("effect-a"); got != workers {
		t.Fatalf("Stacks() = %d, want %d", got, workers)
	}
	if stats := ledger.Stats(); stats.Committed != workers {
		t.Fatalf("stats = %+v, want %d commits", stats, workers)
	}
}
