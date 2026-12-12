package task

import (
	"errors"
	"sync"
	"testing"

	impl "gsb/batch70-go-infra-schedule-slot-ledger"
)

func testScheduleLimits() impl.ScheduleLimits {
	return impl.ScheduleLimits{
		MaxTasks:            8,
		MaxSlotsPerTask:     4,
		MaxBudgetPerTask:    1000,
		MaxBatchSize:        64,
		MaxOutstandingBatch: 16,
		MaxTombstones:       8,
	}
}

func newTestSchedule() *impl.ScheduleSlotLedger {
	return impl.NewScheduleSlotLedger(testScheduleLimits())
}

func openTask(t *testing.T, ledger *impl.ScheduleSlotLedger, id string, generation uint64, budget int) impl.TaskView {
	t.Helper()
	view, err := ledger.Open(id, generation, budget)
	if err != nil {
		t.Fatalf("Open(%q, %d, %d) failed: %v", id, generation, budget, err)
	}
	return view
}

func attachSlot(t *testing.T, ledger *impl.ScheduleSlotLedger, id, slot string, weight int) impl.SlotView {
	t.Helper()
	view, err := ledger.Attach(id, slot, weight)
	if err != nil {
		t.Fatalf("Attach(%q, %q, %d) failed: %v", id, slot, weight, err)
	}
	return view
}

func commitBatch(t *testing.T, ledger *impl.ScheduleSlotLedger, id, slot string, batch uint64, rounds int) impl.TriggerView {
	t.Helper()
	sealed, err := ledger.Commit(id, slot, batch, rounds)
	if err != nil {
		t.Fatalf("Commit(%q, %q, %d, %d) failed: %v", id, slot, batch, rounds, err)
	}
	return sealed
}

// Construction and limits.

func TestNewLedgerStartsEmptyAndOpensTask(t *testing.T) {
	ledger := newTestSchedule()
	if got := len(ledger.TaskIDs()); got != 0 {
		t.Fatalf("len(TaskIDs()) = %d, want 0", got)
	}
	if got := ledger.Used("task-a"); got != 0 {
		t.Fatalf("Used() = %d, want 0", got)
	}
	view := openTask(t, ledger, "task-a", 1, 40)
	if view.ID != "task-a" || view.Generation != 1 || view.Budget != 40 || view.Used != 0 || view.Slots != 0 || view.Retired {
		t.Fatalf("task view = %+v, want generation 1 with a budget of 40", view)
	}
	if got := ledger.Generation("task-a"); got != 1 {
		t.Fatalf("Generation() = %d, want 1", got)
	}
	if got := ledger.Remaining("task-a"); got != 40 {
		t.Fatalf("Remaining() = %d, want 40", got)
	}
	if stats := ledger.Stats(); stats.Tasks != 1 || stats.Used != 0 || stats.Committed != 0 {
		t.Fatalf("stats = %+v, want one task with no batches", stats)
	}
}

func TestApplyLimitsReplacesAndRejectsInvalid(t *testing.T) {
	ledger := newTestSchedule()
	limits := impl.ScheduleLimits{
		MaxTasks:            3,
		MaxSlotsPerTask:     2,
		MaxBudgetPerTask:    50,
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
	cases := []impl.ScheduleLimits{
		{MaxTasks: 0, MaxSlotsPerTask: 2, MaxBudgetPerTask: 50, MaxBatchSize: 8, MaxOutstandingBatch: 4, MaxTombstones: 2},
		{MaxTasks: 3, MaxSlotsPerTask: 0, MaxBudgetPerTask: 50, MaxBatchSize: 8, MaxOutstandingBatch: 4, MaxTombstones: 2},
		{MaxTasks: 3, MaxSlotsPerTask: 2, MaxBudgetPerTask: 0, MaxBatchSize: 8, MaxOutstandingBatch: 4, MaxTombstones: 2},
		{MaxTasks: 3, MaxSlotsPerTask: 2, MaxBudgetPerTask: 50, MaxBatchSize: 0, MaxOutstandingBatch: 4, MaxTombstones: 2},
		{MaxTasks: 3, MaxSlotsPerTask: 2, MaxBudgetPerTask: 50, MaxBatchSize: 8, MaxOutstandingBatch: 0, MaxTombstones: 2},
		{MaxTasks: 3, MaxSlotsPerTask: 2, MaxBudgetPerTask: 50, MaxBatchSize: 8, MaxOutstandingBatch: 4, MaxTombstones: 0},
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

func TestOpenRegistersTaskBudget(t *testing.T) {
	ledger := newTestSchedule()
	view := openTask(t, ledger, "task-a", 1, 60)
	if view.ID != "task-a" || view.Generation != 1 || view.Budget != 60 || view.Used != 0 || view.Slots != 0 || view.Retired {
		t.Fatalf("task view = %+v, want generation 1 with a budget of 60", view)
	}
	if stored, ok := ledger.Task("task-a"); !ok || stored.Budget != 60 || stored.Generation != 1 {
		t.Fatalf("Task() = %+v/%v, want the registered task", stored, ok)
	}
	if got := ledger.Generation("task-a"); got != 1 {
		t.Fatalf("Generation() = %d, want 1", got)
	}
	if stats := ledger.Stats(); stats.Tasks != 1 || stats.Slots != 0 || stats.Used != 0 {
		t.Fatalf("stats = %+v, want one task without slots", stats)
	}
}

func TestAttachRegistersSlotWeight(t *testing.T) {
	ledger := newTestSchedule()
	openTask(t, ledger, "task-a", 1, 60)
	view := attachSlot(t, ledger, "task-a", "tick", 3)
	if view.Task != "task-a" || view.Slot != "tick" || view.Weight != 3 || view.Generation != 1 {
		t.Fatalf("slot = %+v, want tick with weight 3", view)
	}
	if stored, ok := ledger.Slot("task-a", "tick"); !ok || stored.Weight != 3 {
		t.Fatalf("Slot() = %+v/%v, want the attached slot", stored, ok)
	}
	if slots := ledger.Slots("task-a"); len(slots) != 1 || slots[0].Slot != "tick" {
		t.Fatalf("Slots() = %+v, want one tick slot", slots)
	}
	if got := ledger.Used("task-a"); got != 3 {
		t.Fatalf("Used() = %d, want the three reserved units", got)
	}
	if got := ledger.Remaining("task-a"); got != 57 {
		t.Fatalf("Remaining() = %d, want 57", got)
	}
	if stats := ledger.Stats(); stats.Slots != 1 || stats.Used != 3 {
		t.Fatalf("stats = %+v, want one slot reserving three units", stats)
	}
}

func TestCommitSealsBatchAndConsumesBudget(t *testing.T) {
	ledger := newTestSchedule()
	openTask(t, ledger, "task-a", 1, 100)
	attachSlot(t, ledger, "task-a", "tick", 3)
	sealed := commitBatch(t, ledger, "task-a", "tick", 7, 5)
	if sealed.Task != "task-a" || sealed.Slot != "tick" || sealed.Batch != 7 || sealed.Rounds != 5 || sealed.Cost != 15 || sealed.Generation != 1 {
		t.Fatalf("trigger = %+v, want five rounds costing 15", sealed)
	}
	if got := ledger.Used("task-a"); got != 18 {
		t.Fatalf("Used() = %d, want 18", got)
	}
	if got := ledger.Remaining("task-a"); got != 82 {
		t.Fatalf("Remaining() = %d, want 82", got)
	}
	if stats := ledger.Stats(); stats.Committed != 1 || stats.Used != 18 {
		t.Fatalf("stats = %+v, want one committed batch holding 18", stats)
	}
}

func TestRollbackReturnsBudget(t *testing.T) {
	ledger := newTestSchedule()
	openTask(t, ledger, "task-a", 1, 100)
	attachSlot(t, ledger, "task-a", "tick", 2)
	commitBatch(t, ledger, "task-a", "tick", 4, 6)
	if err := ledger.Rollback("task-a", 4); err != nil {
		t.Fatalf("Rollback failed: %v", err)
	}
	if got := ledger.Used("task-a"); got != 2 {
		t.Fatalf("Used() = %d, want the two reserved units", got)
	}
	if got := ledger.Remaining("task-a"); got != 98 {
		t.Fatalf("Remaining() = %d, want 98", got)
	}
	if stats := ledger.Stats(); stats.RolledBack != 1 || stats.Committed != 1 {
		t.Fatalf("stats = %+v, want one rollback after one commit", stats)
	}
}

// Rejections.

func TestOpenRejectsStaleAndDuplicateGeneration(t *testing.T) {
	ledger := newTestSchedule()
	openTask(t, ledger, "task-a", 1, 50)
	if _, err := ledger.Open("task-a", 1, 50); !errors.Is(err, impl.ErrTaskExists) {
		t.Fatalf("duplicate generation error = %v, want ErrTaskExists", err)
	}
	if _, err := ledger.Open("task-a", 0, 50); !errors.Is(err, impl.ErrInvalidArgument) {
		t.Fatalf("zero generation error = %v, want ErrInvalidArgument", err)
	}
	next := openTask(t, ledger, "task-a", 2, 60)
	if next.Generation != 2 {
		t.Fatalf("next generation = %d, want 2", next.Generation)
	}
	if _, err := ledger.Open("task-a", 1, 50); !errors.Is(err, impl.ErrStaleGeneration) {
		t.Fatalf("stale generation error = %v, want ErrStaleGeneration", err)
	}
}

func TestAttachRejectsDuplicateAndZeroWeight(t *testing.T) {
	ledger := newTestSchedule()
	openTask(t, ledger, "task-a", 1, 60)
	attachSlot(t, ledger, "task-a", "tick", 2)
	if _, err := ledger.Attach("task-a", "tick", 2); !errors.Is(err, impl.ErrSlotExists) {
		t.Fatalf("duplicate slot error = %v, want ErrSlotExists", err)
	}
	if _, err := ledger.Attach("task-a", "backoff", 0); !errors.Is(err, impl.ErrInvalidArgument) {
		t.Fatalf("zero weight error = %v, want ErrInvalidArgument", err)
	}
	if _, err := ledger.Attach("task-missing", "tick", 1); !errors.Is(err, impl.ErrTaskNotFound) {
		t.Fatalf("unknown task error = %v, want ErrTaskNotFound", err)
	}
	if slots := ledger.Slots("task-a"); len(slots) != 1 {
		t.Fatalf("Slots() = %+v, want one slot", slots)
	}
}

func TestCommitRejectsDuplicateAndExhausted(t *testing.T) {
	ledger := newTestSchedule()
	openTask(t, ledger, "task-a", 1, 10)
	attachSlot(t, ledger, "task-a", "tick", 2)
	commitBatch(t, ledger, "task-a", "tick", 1, 4)
	if _, err := ledger.Commit("task-a", "tick", 1, 4); !errors.Is(err, impl.ErrBatchExists) {
		t.Fatalf("duplicate batch error = %v, want ErrBatchExists", err)
	}
	if _, err := ledger.Commit("task-a", "tick", 2, 1); !errors.Is(err, impl.ErrBudgetExhausted) {
		t.Fatalf("exhausted budget error = %v, want ErrBudgetExhausted", err)
	}
	if got := ledger.Used("task-a"); got != 10 {
		t.Fatalf("Used() after rejections = %d, want 10", got)
	}
	if stats := ledger.Stats(); stats.Committed != 1 || stats.Rejected == 0 {
		t.Fatalf("stats = %+v, want one commit and recorded rejections", stats)
	}
}

func TestCommitRejectsOversizedBatch(t *testing.T) {
	limits := testScheduleLimits()
	limits.MaxBatchSize = 4
	ledger := impl.NewScheduleSlotLedger(limits)
	openTask(t, ledger, "task-a", 1, 100)
	attachSlot(t, ledger, "task-a", "tick", 1)
	if _, err := ledger.Commit("task-a", "tick", 1, 5); !errors.Is(err, impl.ErrBatchTooLarge) {
		t.Fatalf("oversized batch error = %v, want ErrBatchTooLarge", err)
	}
	if _, err := ledger.Commit("task-a", "tick", 2, 0); !errors.Is(err, impl.ErrInvalidArgument) {
		t.Fatalf("zero rounds error = %v, want ErrInvalidArgument", err)
	}
	if got := ledger.Used("task-a"); got != 1 {
		t.Fatalf("Used() after rejections = %d, want the one reserved unit", got)
	}
}

// Quotas.

func TestTaskQuotaRejectsExtraTask(t *testing.T) {
	limits := testScheduleLimits()
	limits.MaxTasks = 2
	ledger := impl.NewScheduleSlotLedger(limits)
	openTask(t, ledger, "task-a", 1, 20)
	openTask(t, ledger, "task-b", 1, 20)
	if _, err := ledger.Open("task-c", 1, 20); !errors.Is(err, impl.ErrTaskCap) {
		t.Fatalf("task over capacity error = %v, want ErrTaskCap", err)
	}
	if got := len(ledger.TaskIDs()); got != 2 {
		t.Fatalf("len(TaskIDs()) = %d, want 2", got)
	}
}

func TestSlotAndBatchQuotaRejectsExtra(t *testing.T) {
	limits := testScheduleLimits()
	limits.MaxSlotsPerTask = 2
	limits.MaxOutstandingBatch = 2
	ledger := impl.NewScheduleSlotLedger(limits)
	openTask(t, ledger, "task-a", 1, 100)
	attachSlot(t, ledger, "task-a", "tick", 1)
	attachSlot(t, ledger, "task-a", "backoff", 1)
	if _, err := ledger.Attach("task-a", "retry", 1); !errors.Is(err, impl.ErrSlotCap) {
		t.Fatalf("slot over capacity error = %v, want ErrSlotCap", err)
	}
	commitBatch(t, ledger, "task-a", "tick", 1, 1)
	commitBatch(t, ledger, "task-a", "backoff", 2, 1)
	if _, err := ledger.Commit("task-a", "tick", 3, 1); !errors.Is(err, impl.ErrBatchCap) {
		t.Fatalf("batch over capacity error = %v, want ErrBatchCap", err)
	}
	if stats := ledger.Stats(); stats.Committed != 2 {
		t.Fatalf("stats = %+v, want two committed batches", stats)
	}
}

// Concurrency.

func TestConcurrentCommitDifferentBatches(t *testing.T) {
	ledger := newTestSchedule()
	openTask(t, ledger, "task-a", 1, 1000)
	attachSlot(t, ledger, "task-a", "tick", 1)
	const workers = 8
	var wg sync.WaitGroup
	errs := make([]error, workers)
	wg.Add(workers)
	for i := 0; i < workers; i++ {
		go func(i int) {
			defer wg.Done()
			_, errs[i] = ledger.Commit("task-a", "tick", uint64(i+1), 1)
		}(i)
	}
	wg.Wait()
	for i, err := range errs {
		if err != nil {
			t.Fatalf("batch %d failed: %v", i, err)
		}
	}
	if got := ledger.Used("task-a"); got != 9 {
		t.Fatalf("Used() = %d, want 9", got)
	}
	if stats := ledger.Stats(); stats.Committed != workers {
		t.Fatalf("stats = %+v, want %d commits", stats, workers)
	}
	if got := ledger.Remaining("task-a"); got != 991 {
		t.Fatalf("Remaining() = %d, want 991", got)
	}
}

// Generation, tombstone, export and load.

func TestOpenNextGenerationClearsOutstanding(t *testing.T) {
	ledger := newTestSchedule()
	openTask(t, ledger, "task-a", 1, 50)
	attachSlot(t, ledger, "task-a", "tick", 1)
	commitBatch(t, ledger, "task-a", "tick", 1, 5)
	commitBatch(t, ledger, "task-a", "tick", 2, 5)
	if got := ledger.Used("task-a"); got != 11 {
		t.Fatalf("Used() = %d, want 11", got)
	}
	next := openTask(t, ledger, "task-a", 2, 80)
	if next.Generation != 2 || next.Budget != 80 || next.Used != 1 || next.Slots != 1 {
		t.Fatalf("task view = %+v, want generation 2 with a budget of 80 and one slot", next)
	}
	if got := ledger.Used("task-a"); got != 1 {
		t.Fatalf("Used() after the switch = %d, want the surviving reservation", got)
	}
	if got := ledger.Remaining("task-a"); got != 79 {
		t.Fatalf("Remaining() after the switch = %d, want 79", got)
	}
	if slots := ledger.Slots("task-a"); len(slots) != 1 {
		t.Fatalf("Slots() = %+v, want the slot to survive the switch", slots)
	}
	commitBatch(t, ledger, "task-a", "tick", 3, 4)
	if got := ledger.Remaining("task-a"); got != 75 {
		t.Fatalf("Remaining() = %d, want 75", got)
	}
}

func TestRetireWritesTombstoneAndPrune(t *testing.T) {
	ledger := newTestSchedule()
	openTask(t, ledger, "task-a", 1, 20)
	attachSlot(t, ledger, "task-a", "tick", 1)
	commitBatch(t, ledger, "task-a", "tick", 1, 2)
	if err := ledger.Retire("task-a"); !errors.Is(err, impl.ErrScheduleBusy) {
		t.Fatalf("retire with committed batches error = %v, want ErrScheduleBusy", err)
	}
	if err := ledger.Rollback("task-a", 1); err != nil {
		t.Fatalf("Rollback failed: %v", err)
	}
	if err := ledger.Retire("task-a"); err != nil {
		t.Fatalf("Retire failed: %v", err)
	}
	if !ledger.Retired("task-a") {
		t.Fatalf("Retired() = false, want true")
	}
	if view, ok := ledger.Task("task-a"); !ok || !view.Retired {
		t.Fatalf("Task() = %+v/%v, want a retired task", view, ok)
	}
	tombstone, ok := ledger.Tombstone("task-a")
	if !ok || tombstone.ID != "task-a" || tombstone.Generation != 1 || tombstone.Used != 0 {
		t.Fatalf("Tombstone() = %+v/%v, want a clean tombstone of generation 1", tombstone, ok)
	}
	if got := len(ledger.Tombstones()); got != 1 {
		t.Fatalf("len(Tombstones()) = %d, want 1", got)
	}
	if _, err := ledger.Commit("task-a", "tick", 2, 1); !errors.Is(err, impl.ErrTaskRetired) {
		t.Fatalf("commit after retire error = %v, want ErrTaskRetired", err)
	}
	for _, id := range []string{"task-b", "task-c"} {
		openTask(t, ledger, id, 1, 20)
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
	if _, ok := ledger.Tombstone("task-a"); ok {
		t.Fatalf("Tombstone() still reports the pruned task")
	}
	if got := ledger.PruneTombstones(0); got != 2 {
		t.Fatalf("PruneTombstones(0) = %d, want 2", got)
	}
	if got := len(ledger.Tombstones()); got != 0 {
		t.Fatalf("len(Tombstones()) = %d, want 0", got)
	}
}

func TestExportLoadRoundTripRestoresLedger(t *testing.T) {
	ledger := newTestSchedule()
	openTask(t, ledger, "task-a", 1, 60)
	attachSlot(t, ledger, "task-a", "tick", 2)
	commitBatch(t, ledger, "task-a", "tick", 5, 4)
	openTask(t, ledger, "task-b", 1, 30)
	attachSlot(t, ledger, "task-b", "backoff", 1)
	commitBatch(t, ledger, "task-b", "backoff", 6, 3)
	if err := ledger.Rollback("task-b", 6); err != nil {
		t.Fatalf("Rollback failed: %v", err)
	}
	if err := ledger.Retire("task-b"); err != nil {
		t.Fatalf("Retire failed: %v", err)
	}
	snapshot, err := ledger.ExportLedger()
	if err != nil {
		t.Fatalf("ExportLedger failed: %v", err)
	}
	if got := ledger.CachedBytes(); got <= 0 {
		t.Fatalf("CachedBytes() = %d, want a positive byte count", got)
	}
	restored := impl.NewScheduleSlotLedger(testScheduleLimits())
	if err := restored.LoadLedger(snapshot); err != nil {
		t.Fatalf("LoadLedger failed: %v", err)
	}
	if got := restored.Limits(); got != testScheduleLimits() {
		t.Fatalf("restored Limits() = %+v, want %+v", got, testScheduleLimits())
	}
	if got := restored.Generation("task-a"); got != 1 {
		t.Fatalf("restored Generation() = %d, want 1", got)
	}
	if got := restored.Used("task-a"); got != 10 {
		t.Fatalf("restored Used() = %d, want 10", got)
	}
	if got := restored.Remaining("task-a"); got != 50 {
		t.Fatalf("restored Remaining() = %d, want 50", got)
	}
	if tombstones := restored.Tombstones(); len(tombstones) != 1 || tombstones[0] != "task-b" {
		t.Fatalf("restored Tombstones() = %+v, want [task-b]", tombstones)
	}
	if stats := restored.Stats(); stats.Used != 10 || stats.Tombstones != 1 {
		t.Fatalf("restored stats = %+v, want ten used and one tombstone", stats)
	}
	commitBatch(t, restored, "task-a", "tick", 7, 2)
	if got := restored.Used("task-a"); got != 14 {
		t.Fatalf("Used() after restore and commit = %d, want 14", got)
	}
}

func TestLoadLedgerRejectsMalformedAndKeepsState(t *testing.T) {
	ledger := newTestSchedule()
	openTask(t, ledger, "task-a", 1, 40)
	attachSlot(t, ledger, "task-a", "tick", 1)
	commitBatch(t, ledger, "task-a", "tick", 1, 2)
	if err := ledger.LoadLedger(impl.ScheduleSnapshot{}); !errors.Is(err, impl.ErrBadSnapshot) {
		t.Fatalf("empty snapshot error = %v, want ErrBadSnapshot", err)
	}
	if got := ledger.Used("task-a"); got != 3 {
		t.Fatalf("Used() after rejected load = %d, want 3", got)
	}
	if got := len(ledger.TaskIDs()); got != 1 {
		t.Fatalf("len(TaskIDs()) after rejected load = %d, want 1", got)
	}
	if slots := ledger.Slots("task-a"); len(slots) != 1 {
		t.Fatalf("Slots() after rejected load = %+v, want one slot", slots)
	}
}
