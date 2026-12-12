package task

import (
	"errors"
	"sync"
	"testing"

	impl "gsb/batch70-go-security-patch-state-generation"
)

func testPatchLimits() impl.PatchLimits {
	return impl.PatchLimits{
		MaxPatches:          8,
		MaxTargetsPerPatch:  4,
		MaxBatchTargets:     64,
		MaxOutstandingBatch: 16,
		MaxTombstones:       8,
	}
}

func newTestBook() *impl.PatchStateBook {
	return impl.NewPatchStateBook(testPatchLimits())
}

func openPatch(t *testing.T, book *impl.PatchStateBook, id string, generation uint64, targets int) impl.PatchView {
	t.Helper()
	view, err := book.Open(id, generation, targets)
	if err != nil {
		t.Fatalf("Open(%q, %d, %d) failed: %v", id, generation, targets, err)
	}
	return view
}

func attachTarget(t *testing.T, book *impl.PatchStateBook, id, host string, weight int) impl.TargetView {
	t.Helper()
	view, err := book.Attach(id, host, weight)
	if err != nil {
		t.Fatalf("Attach(%q, %q, %d) failed: %v", id, host, weight, err)
	}
	return view
}

func pushState(t *testing.T, book *impl.PatchStateBook, id, host string, batch uint64) impl.StateView {
	t.Helper()
	state, err := book.Commit(id, host, batch)
	if err != nil {
		t.Fatalf("Commit(%q, %q, %d) failed: %v", id, host, batch, err)
	}
	return state
}

// Construction and limits.

func TestNewBookStartsEmptyAndOpensPatch(t *testing.T) {
	book := newTestBook()
	if got := len(book.PatchIDs()); got != 0 {
		t.Fatalf("len(PatchIDs()) = %d, want 0", got)
	}
	if got := book.Version("patch-a"); got != 0 {
		t.Fatalf("Version() = %d, want 0", got)
	}
	view := openPatch(t, book, "patch-a", 1, 40)
	if view.ID != "patch-a" || view.Generation != 1 || view.Targets != 40 || view.Version != 0 || view.Pushed != 0 || view.Retired {
		t.Fatalf("patch view = %+v, want generation 1 with forty targets", view)
	}
	if got := book.Version("patch-a"); got != 0 {
		t.Fatalf("Version() = %d, want 0", got)
	}
	if stats := book.Stats(); stats.Patches != 1 || stats.Pushed != 0 || stats.States != 0 {
		t.Fatalf("stats = %+v, want one patch without states", stats)
	}
}

func TestApplyLimitsReplacesAndRejectsInvalid(t *testing.T) {
	book := newTestBook()
	limits := impl.PatchLimits{
		MaxPatches:          3,
		MaxTargetsPerPatch:  2,
		MaxBatchTargets:     8,
		MaxOutstandingBatch: 4,
		MaxTombstones:       2,
	}
	applied, err := book.ApplyLimits(limits)
	if err != nil {
		t.Fatalf("ApplyLimits failed: %v", err)
	}
	if applied != limits {
		t.Fatalf("applied limits = %+v, want %+v", applied, limits)
	}
	if got := book.Limits(); got != limits {
		t.Fatalf("Limits() = %+v, want %+v", got, limits)
	}
	cases := []impl.PatchLimits{
		{MaxPatches: 0, MaxTargetsPerPatch: 2, MaxBatchTargets: 8, MaxOutstandingBatch: 4, MaxTombstones: 2},
		{MaxPatches: 3, MaxTargetsPerPatch: 0, MaxBatchTargets: 8, MaxOutstandingBatch: 4, MaxTombstones: 2},
		{MaxPatches: 3, MaxTargetsPerPatch: 2, MaxBatchTargets: 0, MaxOutstandingBatch: 4, MaxTombstones: 2},
		{MaxPatches: 3, MaxTargetsPerPatch: 2, MaxBatchTargets: 8, MaxOutstandingBatch: 0, MaxTombstones: 2},
		{MaxPatches: 3, MaxTargetsPerPatch: 2, MaxBatchTargets: 8, MaxOutstandingBatch: 4, MaxTombstones: 0},
	}
	for i, invalid := range cases {
		if _, err := book.ApplyLimits(invalid); !errors.Is(err, impl.ErrInvalidArgument) {
			t.Fatalf("case %d: ApplyLimits error = %v, want ErrInvalidArgument", i, err)
		}
	}
	if got := book.Limits(); got != limits {
		t.Fatalf("Limits() = %+v, want the accepted bounds", got)
	}
}

// Main lifecycle.

func TestAttachRegistersTargetWeight(t *testing.T) {
	book := newTestBook()
	openPatch(t, book, "patch-a", 1, 60)
	view := attachTarget(t, book, "patch-a", "host-17", 3)
	if view.Patch != "patch-a" || view.Host != "host-17" || view.Weight != 3 || view.Generation != 1 {
		t.Fatalf("target = %+v, want host-17 with weight 3", view)
	}
	if stored, ok := book.Target("patch-a", "host-17"); !ok || stored.Weight != 3 {
		t.Fatalf("Target() = %+v/%v, want the attached target", stored, ok)
	}
	if targets := book.Targets("patch-a"); len(targets) != 1 || targets[0].Host != "host-17" {
		t.Fatalf("Targets() = %+v, want one host-17 target", targets)
	}
	if stored, ok := book.Patch("patch-a"); !ok || stored.Targets != 1 {
		t.Fatalf("Patch() = %+v/%v, want one target", stored, ok)
	}
	if stats := book.Stats(); stats.Targets != 1 {
		t.Fatalf("stats = %+v, want one target", stats)
	}
}

func TestCommitPushesStateVersion(t *testing.T) {
	book := newTestBook()
	openPatch(t, book, "patch-a", 1, 60)
	attachTarget(t, book, "patch-a", "host-17", 2)
	state := pushState(t, book, "patch-a", "host-17", 7)
	if state.Patch != "patch-a" || state.Host != "host-17" || state.Batch != 7 || state.Version != 1 || state.Generation != 1 {
		t.Fatalf("state = %+v, want batch 7 at version 1", state)
	}
	if got := book.Version("patch-a"); got != 1 {
		t.Fatalf("Version() = %d, want 1", got)
	}
	if stored, ok := book.State("patch-a", 7); !ok || stored.Version != 1 {
		t.Fatalf("State() = %+v/%v, want the pushed state", stored, ok)
	}
	if states := book.States("patch-a"); len(states) != 1 || states[0].Batch != 7 {
		t.Fatalf("States() = %+v, want batch 7", states)
	}
	if got := book.Outstanding("patch-a"); got != 1 {
		t.Fatalf("Outstanding() = %d, want 1", got)
	}
	if stats := book.Stats(); stats.Pushed != 1 || stats.States != 1 {
		t.Fatalf("stats = %+v, want one pushed state", stats)
	}
}

func TestRollbackReturnsPreviousVersion(t *testing.T) {
	book := newTestBook()
	openPatch(t, book, "patch-a", 1, 60)
	attachTarget(t, book, "patch-a", "host-17", 2)
	pushState(t, book, "patch-a", "host-17", 4)
	pushState(t, book, "patch-a", "host-17", 5)
	if err := book.Rollback("patch-a", 5); err != nil {
		t.Fatalf("Rollback failed: %v", err)
	}
	if _, ok := book.State("patch-a", 5); ok {
		t.Fatalf("State() still reports the rolled back batch")
	}
	if got := book.Version("patch-a"); got != 1 {
		t.Fatalf("Version() = %d, want 1", got)
	}
	if got := book.Outstanding("patch-a"); got != 1 {
		t.Fatalf("Outstanding() = %d, want 1", got)
	}
	if stats := book.Stats(); stats.RolledBack != 1 || stats.Pushed != 2 {
		t.Fatalf("stats = %+v, want one rollback after two pushes", stats)
	}
}

// Rejections.

func TestOpenRejectsDuplicateAndStaleGeneration(t *testing.T) {
	book := newTestBook()
	openPatch(t, book, "patch-a", 1, 50)
	if _, err := book.Open("patch-a", 1, 50); !errors.Is(err, impl.ErrPatchExists) {
		t.Fatalf("duplicate generation error = %v, want ErrPatchExists", err)
	}
	if _, err := book.Open("patch-a", 0, 50); !errors.Is(err, impl.ErrInvalidArgument) {
		t.Fatalf("zero generation error = %v, want ErrInvalidArgument", err)
	}
	next := openPatch(t, book, "patch-a", 2, 60)
	if next.Generation != 2 {
		t.Fatalf("next generation = %d, want 2", next.Generation)
	}
	if _, err := book.Open("patch-a", 1, 50); !errors.Is(err, impl.ErrStaleGeneration) {
		t.Fatalf("stale generation error = %v, want ErrStaleGeneration", err)
	}
}

func TestAttachRejectsDuplicateAndZeroWeight(t *testing.T) {
	book := newTestBook()
	openPatch(t, book, "patch-a", 1, 60)
	attachTarget(t, book, "patch-a", "host-17", 2)
	if _, err := book.Attach("patch-a", "host-17", 2); !errors.Is(err, impl.ErrTargetExists) {
		t.Fatalf("duplicate target error = %v, want ErrTargetExists", err)
	}
	if _, err := book.Attach("patch-a", "host-18", 0); !errors.Is(err, impl.ErrInvalidArgument) {
		t.Fatalf("zero weight error = %v, want ErrInvalidArgument", err)
	}
	if _, err := book.Attach("patch-missing", "host-17", 1); !errors.Is(err, impl.ErrPatchNotFound) {
		t.Fatalf("unknown patch error = %v, want ErrPatchNotFound", err)
	}
	if targets := book.Targets("patch-a"); len(targets) != 1 {
		t.Fatalf("Targets() = %+v, want one target", targets)
	}
}

func TestCommitRejectsDuplicateBatchAndUnknownTarget(t *testing.T) {
	book := newTestBook()
	openPatch(t, book, "patch-a", 1, 60)
	attachTarget(t, book, "patch-a", "host-17", 2)
	pushState(t, book, "patch-a", "host-17", 1)
	if _, err := book.Commit("patch-a", "host-17", 1); !errors.Is(err, impl.ErrBatchExists) {
		t.Fatalf("duplicate batch error = %v, want ErrBatchExists", err)
	}
	if _, err := book.Commit("patch-a", "host-99", 2); !errors.Is(err, impl.ErrTargetMissing) {
		t.Fatalf("unknown target error = %v, want ErrTargetMissing", err)
	}
	if got := book.Version("patch-a"); got != 1 {
		t.Fatalf("Version() after rejections = %d, want 1", got)
	}
	if stats := book.Stats(); stats.States != 1 || stats.Rejected == 0 {
		t.Fatalf("stats = %+v, want one state and recorded rejections", stats)
	}
}

// Quotas.

func TestPatchQuotaRejectsExtraPatch(t *testing.T) {
	limits := testPatchLimits()
	limits.MaxPatches = 2
	book := impl.NewPatchStateBook(limits)
	openPatch(t, book, "patch-a", 1, 20)
	openPatch(t, book, "patch-b", 1, 20)
	if _, err := book.Open("patch-c", 1, 20); !errors.Is(err, impl.ErrPatchCap) {
		t.Fatalf("patch over capacity error = %v, want ErrPatchCap", err)
	}
	if got := len(book.PatchIDs()); got != 2 {
		t.Fatalf("len(PatchIDs()) = %d, want 2", got)
	}
}

func TestTargetQuotaRejectsExtraTarget(t *testing.T) {
	limits := testPatchLimits()
	limits.MaxTargetsPerPatch = 2
	book := impl.NewPatchStateBook(limits)
	openPatch(t, book, "patch-a", 1, 20)
	attachTarget(t, book, "patch-a", "host-17", 1)
	attachTarget(t, book, "patch-a", "host-18", 1)
	if _, err := book.Attach("patch-a", "host-19", 1); !errors.Is(err, impl.ErrTargetCap) {
		t.Fatalf("target over capacity error = %v, want ErrTargetCap", err)
	}
	if got := len(book.Targets("patch-a")); got != 2 {
		t.Fatalf("len(Targets()) = %d, want 2", got)
	}
}

// Generation, tombstone, export and load.

func TestOpenNextGenerationClearsStates(t *testing.T) {
	book := newTestBook()
	openPatch(t, book, "patch-a", 1, 50)
	attachTarget(t, book, "patch-a", "host-17", 1)
	pushState(t, book, "patch-a", "host-17", 1)
	pushState(t, book, "patch-a", "host-17", 2)
	if got := book.Version("patch-a"); got != 2 {
		t.Fatalf("Version() = %d, want 2", got)
	}
	next := openPatch(t, book, "patch-a", 2, 80)
	if next.Generation != 2 || next.Targets != 1 || next.Version != 0 || next.Pushed != 0 {
		t.Fatalf("patch view = %+v, want generation 2 without states", next)
	}
	if got := book.Version("patch-a"); got != 0 {
		t.Fatalf("Version() after the switch = %d, want 0", got)
	}
	if _, ok := book.State("patch-a", 1); ok {
		t.Fatalf("State() still reports a batch of the old generation")
	}
	if targets := book.Targets("patch-a"); len(targets) != 1 {
		t.Fatalf("Targets() = %+v, want the target to survive the switch", targets)
	}
	pushState(t, book, "patch-a", "host-17", 3)
	if got := book.Version("patch-a"); got != 1 {
		t.Fatalf("Version() = %d, want 1", got)
	}
}

func TestRetireWritesTombstone(t *testing.T) {
	book := newTestBook()
	openPatch(t, book, "patch-a", 1, 20)
	attachTarget(t, book, "patch-a", "host-17", 1)
	pushState(t, book, "patch-a", "host-17", 1)
	if err := book.Retire("patch-a"); !errors.Is(err, impl.ErrStateBusy) {
		t.Fatalf("retire with pushed states error = %v, want ErrStateBusy", err)
	}
	if err := book.Rollback("patch-a", 1); err != nil {
		t.Fatalf("Rollback failed: %v", err)
	}
	if err := book.Retire("patch-a"); err != nil {
		t.Fatalf("Retire failed: %v", err)
	}
	if !book.Retired("patch-a") {
		t.Fatalf("Retired() = false, want true")
	}
	if view, ok := book.Patch("patch-a"); !ok || !view.Retired {
		t.Fatalf("Patch() = %+v/%v, want a retired patch", view, ok)
	}
	tombstone, ok := book.Tombstone("patch-a")
	if !ok || tombstone.ID != "patch-a" || tombstone.Generation != 1 || tombstone.Version != 0 || tombstone.States != 0 {
		t.Fatalf("Tombstone() = %+v/%v, want a clean tombstone of generation 1", tombstone, ok)
	}
	if got := len(book.Tombstones()); got != 1 {
		t.Fatalf("len(Tombstones()) = %d, want 1", got)
	}
	if _, err := book.Commit("patch-a", "host-17", 2); !errors.Is(err, impl.ErrPatchRetired) {
		t.Fatalf("commit after retire error = %v, want ErrPatchRetired", err)
	}
}

func TestRetireRejectsUnknownAndRetired(t *testing.T) {
	book := newTestBook()
	if err := book.Retire("patch-missing"); !errors.Is(err, impl.ErrPatchNotFound) {
		t.Fatalf("unknown retire error = %v, want ErrPatchNotFound", err)
	}
	openPatch(t, book, "patch-a", 1, 20)
	if err := book.Retire("patch-a"); err != nil {
		t.Fatalf("Retire failed: %v", err)
	}
	if err := book.Retire("patch-a"); !errors.Is(err, impl.ErrPatchRetired) {
		t.Fatalf("repeated retire error = %v, want ErrPatchRetired", err)
	}
	if got := len(book.Tombstones()); got != 1 {
		t.Fatalf("len(Tombstones()) = %d, want 1", got)
	}
}

func TestExportLoadRoundTripRestoresBook(t *testing.T) {
	book := newTestBook()
	openPatch(t, book, "patch-a", 1, 60)
	attachTarget(t, book, "patch-a", "host-17", 2)
	pushState(t, book, "patch-a", "host-17", 5)
	openPatch(t, book, "patch-b", 1, 30)
	attachTarget(t, book, "patch-b", "host-3", 1)
	pushState(t, book, "patch-b", "host-3", 6)
	if err := book.Rollback("patch-b", 6); err != nil {
		t.Fatalf("Rollback failed: %v", err)
	}
	if err := book.Retire("patch-b"); err != nil {
		t.Fatalf("Retire failed: %v", err)
	}
	snapshot, err := book.ExportLedger()
	if err != nil {
		t.Fatalf("ExportLedger failed: %v", err)
	}
	restored := impl.NewPatchStateBook(testPatchLimits())
	if err := restored.LoadLedger(snapshot); err != nil {
		t.Fatalf("LoadLedger failed: %v", err)
	}
	if got := restored.Limits(); got != testPatchLimits() {
		t.Fatalf("restored Limits() = %+v, want %+v", got, testPatchLimits())
	}
	if got := restored.Version("patch-a"); got != 1 {
		t.Fatalf("restored Version() = %d, want 1", got)
	}
	if state, ok := restored.State("patch-a", 5); !ok || state.Version != 1 {
		t.Fatalf("restored State() = %+v/%v, want batch 5 at version 1", state, ok)
	}
	if targets := restored.Targets("patch-a"); len(targets) != 1 || targets[0].Host != "host-17" {
		t.Fatalf("restored Targets() = %+v, want host-17", targets)
	}
	if tombstones := restored.Tombstones(); len(tombstones) != 1 || tombstones[0].ID != "patch-b" {
		t.Fatalf("restored Tombstones() = %+v, want [patch-b]", tombstones)
	}
	if stats := restored.Stats(); stats.Pushed != 1 || stats.Tombstones != 1 {
		t.Fatalf("restored stats = %+v, want one pushed state and one tombstone", stats)
	}
	pushState(t, restored, "patch-a", "host-17", 7)
	if got := restored.Version("patch-a"); got != 2 {
		t.Fatalf("Version() after restore and push = %d, want 2", got)
	}
}

func TestLoadRejectsMalformedAndKeepsState(t *testing.T) {
	book := newTestBook()
	openPatch(t, book, "patch-a", 1, 40)
	attachTarget(t, book, "patch-a", "host-17", 1)
	pushState(t, book, "patch-a", "host-17", 1)
	if err := book.LoadLedger(impl.PatchSnapshot{}); !errors.Is(err, impl.ErrBadSnapshot) {
		t.Fatalf("empty snapshot error = %v, want ErrBadSnapshot", err)
	}
	if got := book.Version("patch-a"); got != 1 {
		t.Fatalf("Version() after rejected load = %d, want 1", got)
	}
	if _, ok := book.State("patch-a", 1); !ok {
		t.Fatalf("State() missing after rejected load")
	}
	if got := len(book.PatchIDs()); got != 1 {
		t.Fatalf("len(PatchIDs()) after rejected load = %d, want 1", got)
	}
}

func TestTombstoneQuotaRejectsRetire(t *testing.T) {
	limits := testPatchLimits()
	limits.MaxPatches = 2
	limits.MaxTombstones = 1
	book := impl.NewPatchStateBook(limits)
	openPatch(t, book, "patch-a", 1, 20)
	openPatch(t, book, "patch-b", 1, 20)
	if err := book.Retire("patch-a"); err != nil {
		t.Fatalf("Retire failed: %v", err)
	}
	if got := len(book.PatchIDs()); got != 1 {
		t.Fatalf("len(PatchIDs()) after retire = %d, want 1", got)
	}
	if err := book.Retire("patch-b"); !errors.Is(err, impl.ErrTombstoneCap) {
		t.Fatalf("tombstone over capacity error = %v, want ErrTombstoneCap", err)
	}
	if book.Retired("patch-b") {
		t.Fatalf("Retired() = true after a rejected retire")
	}
	if got := len(book.Tombstones()); got != 1 {
		t.Fatalf("len(Tombstones()) = %d, want 1", got)
	}
}

// Concurrency.

func TestConcurrentCommitDifferentBatches(t *testing.T) {
	book := newTestBook()
	openPatch(t, book, "patch-a", 1, 1000)
	attachTarget(t, book, "patch-a", "host-17", 1)
	const workers = 8
	var wg sync.WaitGroup
	errs := make([]error, workers)
	wg.Add(workers)
	for i := 0; i < workers; i++ {
		go func(i int) {
			defer wg.Done()
			_, errs[i] = book.Commit("patch-a", "host-17", uint64(i+1))
		}(i)
	}
	wg.Wait()
	for i, err := range errs {
		if err != nil {
			t.Fatalf("batch %d failed: %v", i, err)
		}
	}
	if got := book.Version("patch-a"); got != workers {
		t.Fatalf("Version() = %d, want %d", got, workers)
	}
	if got := book.Outstanding("patch-a"); got != workers {
		t.Fatalf("Outstanding() = %d, want %d", got, workers)
	}
	if stats := book.Stats(); stats.Pushed != workers {
		t.Fatalf("stats = %+v, want %d pushes", stats, workers)
	}
	for i := 0; i < workers; i++ {
		if _, ok := book.State("patch-a", uint64(i+1)); !ok {
			t.Fatalf("batch %d missing from the book", i+1)
		}
	}
}
