package task

import (
	"errors"
	"sync"
	"testing"

	impl "gsb/batch70-go-game-animation-state-generation"
)

func testStateLimits() impl.StateLimits {
	return impl.StateLimits{
		MaxStates:              8,
		MaxTransitionsPerState: 6,
		MaxClipFrames:          120,
		MaxTransitionVersion:   50,
		MaxTombstones:          4,
	}
}

func newTestBook() *impl.AnimationStateBook {
	return impl.NewAnimationStateBook(testStateLimits())
}

func openState(t *testing.T, book *impl.AnimationStateBook, id string, generation uint64, clip string, frames int) impl.StateView {
	t.Helper()
	view, err := book.Open(id, generation, clip, frames)
	if err != nil {
		t.Fatalf("Open(%q, %d, %q, %d) failed: %v", id, generation, clip, frames, err)
	}
	return view
}

func attachTransition(t *testing.T, book *impl.AnimationStateBook, stateID, name, target string, frames int) impl.TransitionView {
	t.Helper()
	view, err := book.Attach(stateID, name, target, frames)
	if err != nil {
		t.Fatalf("Attach(%q, %q, %q, %d) failed: %v", stateID, name, target, frames, err)
	}
	return view
}

func advanceTransition(t *testing.T, book *impl.AnimationStateBook, stateID, name string, from uint64) impl.TransitionView {
	t.Helper()
	view, err := book.Commit(stateID, name, from)
	if err != nil {
		t.Fatalf("Commit(%q, %q, %d) failed: %v", stateID, name, from, err)
	}
	return view
}

// Construction and limits.

func TestNewBookStartsEmpty(t *testing.T) {
	book := newTestBook()
	if got := len(book.StateIDs()); got != 0 {
		t.Fatalf("len(StateIDs()) = %d, want 0", got)
	}
	if view, ok := book.State("state-a"); ok {
		t.Fatalf("State() = %+v, want no state", view)
	}
	if got := book.Generation("state-a"); got != 0 {
		t.Fatalf("Generation() = %d, want 0", got)
	}
	if got := book.StateCount(); got != 0 {
		t.Fatalf("StateCount() = %d, want 0", got)
	}
	if got := book.CachedBytes(); got != 0 {
		t.Fatalf("CachedBytes() = %d, want 0", got)
	}
	view := openState(t, book, "state-a", 1, "idle", 30)
	if view.Transitions != 0 || view.Committed != 0 || view.Retired {
		t.Fatalf("state view = %+v, want an empty fresh state", view)
	}
}

func TestApplyLimitsReplacesBounds(t *testing.T) {
	book := newTestBook()
	limits := impl.StateLimits{
		MaxStates:              4,
		MaxTransitionsPerState: 2,
		MaxClipFrames:          60,
		MaxTransitionVersion:   10,
		MaxTombstones:          2,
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
	openState(t, book, "state-a", 1, "idle", 60)
}

func TestApplyLimitsRejectsInvalidAndKeepsOld(t *testing.T) {
	book := newTestBook()
	cases := []impl.StateLimits{
		{MaxStates: 0, MaxTransitionsPerState: 2, MaxClipFrames: 60, MaxTransitionVersion: 10, MaxTombstones: 2},
		{MaxStates: 4, MaxTransitionsPerState: 0, MaxClipFrames: 60, MaxTransitionVersion: 10, MaxTombstones: 2},
		{MaxStates: 4, MaxTransitionsPerState: 2, MaxClipFrames: 0, MaxTransitionVersion: 10, MaxTombstones: 2},
		{MaxStates: 4, MaxTransitionsPerState: 2, MaxClipFrames: 60, MaxTransitionVersion: 0, MaxTombstones: 2},
		{MaxStates: 4, MaxTransitionsPerState: 2, MaxClipFrames: 60, MaxTransitionVersion: 10, MaxTombstones: 0},
	}
	for i, limits := range cases {
		if _, err := book.ApplyLimits(limits); !errors.Is(err, impl.ErrInvalidArgument) {
			t.Fatalf("case %d: ApplyLimits error = %v, want ErrInvalidArgument", i, err)
		}
	}
	if got := book.Limits(); got != testStateLimits() {
		t.Fatalf("Limits() = %+v, want the original bounds", got)
	}
}

// Main lifecycle.

func TestOpenRegistersStateGeneration(t *testing.T) {
	book := newTestBook()
	view := openState(t, book, "state-a", 1, "idle", 30)
	if view.ID != "state-a" || view.Generation != 1 || view.Clip != "idle" || view.Frames != 30 || view.Transitions != 0 || view.Committed != 0 || view.Retired {
		t.Fatalf("state view = %+v, want generation 1 playing idle for 30 frames", view)
	}
	stored, ok := book.State("state-a")
	if !ok || stored.Clip != "idle" || stored.Generation != 1 {
		t.Fatalf("State() = %+v/%v, want the registered state", stored, ok)
	}
	if got := book.Generation("state-a"); got != 1 {
		t.Fatalf("Generation() = %d, want 1", got)
	}
	if got := book.StateIDs(); len(got) != 1 || got[0] != "state-a" {
		t.Fatalf("StateIDs() = %v, want [state-a]", got)
	}
	if stats := book.Stats(); stats.States != 1 || stats.Transitions != 0 || stats.Versions != 0 {
		t.Fatalf("stats = %+v, want one state without transition activity", stats)
	}
}

func TestAttachAddsTransition(t *testing.T) {
	book := newTestBook()
	openState(t, book, "state-a", 1, "idle", 30)
	openState(t, book, "state-b", 1, "run", 40)
	view := attachTransition(t, book, "state-a", "to-run", "state-b", 6)
	if view.State != "state-a" || view.Name != "to-run" || view.Target != "state-b" || view.Generation != 1 || view.Version != 0 || view.Frames != 6 {
		t.Fatalf("transition = %+v, want a fresh to-run transition with 6 blend frames", view)
	}
	stored, ok := book.Transition("state-a", "to-run")
	if !ok || stored.Target != "state-b" || stored.Version != 0 {
		t.Fatalf("Transition() = %+v/%v, want the attached transition", stored, ok)
	}
	if transitions := book.Transitions("state-a"); len(transitions) != 1 || transitions[0].Name != "to-run" {
		t.Fatalf("Transitions() = %+v, want one transition", transitions)
	}
	if got := book.TransitionCount("state-a"); got != 1 {
		t.Fatalf("TransitionCount() = %d, want 1", got)
	}
	if got := book.FrameTotal("state-a"); got != 6 {
		t.Fatalf("FrameTotal() = %d, want 6", got)
	}
	if stats := book.Stats(); stats.Transitions != 1 {
		t.Fatalf("stats = %+v, want one transition", stats)
	}
}

func TestCommitAdvancesTransitionVersion(t *testing.T) {
	book := newTestBook()
	openState(t, book, "state-a", 1, "idle", 30)
	openState(t, book, "state-b", 1, "run", 40)
	attachTransition(t, book, "state-a", "to-run", "state-b", 4)
	first := advanceTransition(t, book, "state-a", "to-run", 0)
	if first.Version != 1 {
		t.Fatalf("first version = %d, want 1", first.Version)
	}
	second := advanceTransition(t, book, "state-a", "to-run", 1)
	if second.Version != 2 {
		t.Fatalf("second version = %d, want 2", second.Version)
	}
	if got := book.TransitionVersion("state-a", "to-run"); got != 2 {
		t.Fatalf("TransitionVersion() = %d, want 2", got)
	}
	if got := book.CommittedTransitions("state-a"); got != 2 {
		t.Fatalf("CommittedTransitions() = %d, want 2", got)
	}
	if view, ok := book.State("state-a"); !ok || view.Committed != 2 {
		t.Fatalf("State() = %+v/%v, want two recorded advances", view, ok)
	}
	if stats := book.Stats(); stats.Versions != 2 {
		t.Fatalf("stats = %+v, want two version advances", stats)
	}
}

func TestRollbackRewindsTransitionVersion(t *testing.T) {
	book := newTestBook()
	openState(t, book, "state-a", 1, "idle", 30)
	openState(t, book, "state-b", 1, "run", 40)
	attachTransition(t, book, "state-a", "to-run", "state-b", 4)
	advanceTransition(t, book, "state-a", "to-run", 0)
	advanceTransition(t, book, "state-a", "to-run", 1)
	if err := book.Rollback("state-a", "to-run"); err != nil {
		t.Fatalf("Rollback failed: %v", err)
	}
	if got := book.TransitionVersion("state-a", "to-run"); got != 1 {
		t.Fatalf("TransitionVersion() = %d, want 1", got)
	}
	if err := book.Rollback("state-a", "to-run"); err != nil {
		t.Fatalf("second Rollback failed: %v", err)
	}
	if got := book.TransitionVersion("state-a", "to-run"); got != 0 {
		t.Fatalf("TransitionVersion() = %d, want 0", got)
	}
	if err := book.Rollback("state-a", "to-run"); !errors.Is(err, impl.ErrVersionZero) {
		t.Fatalf("third rollback error = %v, want ErrVersionZero", err)
	}
	if stats := book.Stats(); stats.RolledBack != 2 || stats.Versions != 2 {
		t.Fatalf("stats = %+v, want two rollbacks after two advances", stats)
	}
}

func TestOpenNextGenerationRetiresOldGeneration(t *testing.T) {
	book := newTestBook()
	openState(t, book, "state-a", 1, "idle", 30)
	openState(t, book, "state-b", 1, "run", 40)
	attachTransition(t, book, "state-a", "to-run", "state-b", 4)
	advanceTransition(t, book, "state-a", "to-run", 0)
	next := openState(t, book, "state-a", 2, "aim", 50)
	if next.Generation != 2 || next.Clip != "aim" || next.Frames != 50 || next.Transitions != 0 || next.Committed != 0 {
		t.Fatalf("state view = %+v, want generation 2 with a fresh transition table", next)
	}
	if _, ok := book.Transition("state-a", "to-run"); ok {
		t.Fatalf("Transition() still reports a transition of the old generation")
	}
	if got := book.Generation("state-a"); got != 2 {
		t.Fatalf("Generation() = %d, want 2", got)
	}
	tombstone, ok := book.Tombstone("state-a")
	if !ok || tombstone.Generation != 1 || tombstone.Transitions != 1 || tombstone.Versions != 1 {
		t.Fatalf("Tombstone() = %+v/%v, want the retired first generation", tombstone, ok)
	}
	if got := book.Generation("state-b"); got != 1 {
		t.Fatalf("Generation(state-b) = %d, want 1", got)
	}
	if stats := book.Stats(); stats.Tombstones != 1 {
		t.Fatalf("stats = %+v, want one generation tombstone", stats)
	}
	attachTransition(t, book, "state-a", "to-idle", "state-b", 3)
	commit := advanceTransition(t, book, "state-a", "to-idle", 0)
	if commit.Version != 1 {
		t.Fatalf("version on the new generation = %d, want 1", commit.Version)
	}
}

// Rejections.

func TestRetireWritesTombstoneAndPrune(t *testing.T) {
	book := newTestBook()
	openState(t, book, "state-a", 1, "idle", 30)
	openState(t, book, "state-b", 1, "run", 40)
	attachTransition(t, book, "state-a", "to-run", "state-b", 4)
	advanceTransition(t, book, "state-a", "to-run", 0)
	if err := book.Retire("state-a"); !errors.Is(err, impl.ErrStateBusy) {
		t.Fatalf("retire with a live version error = %v, want ErrStateBusy", err)
	}
	if err := book.Rollback("state-a", "to-run"); err != nil {
		t.Fatalf("Rollback failed: %v", err)
	}
	if err := book.Retire("state-a"); err != nil {
		t.Fatalf("Retire failed: %v", err)
	}
	if !book.Retired("state-a") {
		t.Fatalf("Retired() = false, want true")
	}
	if view, ok := book.State("state-a"); !ok || !view.Retired {
		t.Fatalf("State() = %+v/%v, want a retired state", view, ok)
	}
	tombstone, ok := book.Tombstone("state-a")
	if !ok || tombstone.ID != "state-a" || tombstone.Generation != 1 || tombstone.Transitions != 1 || tombstone.Versions != 0 {
		t.Fatalf("Tombstone() = %+v/%v, want a clean tombstone of generation 1", tombstone, ok)
	}
	if _, err := book.Commit("state-a", "to-run", 0); !errors.Is(err, impl.ErrStateRetired) {
		t.Fatalf("commit after retire error = %v, want ErrStateRetired", err)
	}
	if err := book.Retire("state-a"); !errors.Is(err, impl.ErrStateRetired) {
		t.Fatalf("second retire error = %v, want ErrStateRetired", err)
	}
	for _, id := range []string{"state-c", "state-d"} {
		openState(t, book, id, 1, "fall", 20)
		if err := book.Retire(id); err != nil {
			t.Fatalf("Retire(%q) failed: %v", id, err)
		}
	}
	if got := len(book.Tombstones()); got != 3 {
		t.Fatalf("len(Tombstones()) = %d, want 3", got)
	}
	if got := book.PruneTombstones(2); got != 1 {
		t.Fatalf("PruneTombstones(2) = %d, want 1", got)
	}
	if got := len(book.Tombstones()); got != 2 {
		t.Fatalf("len(Tombstones()) = %d, want 2", got)
	}
	if _, ok := book.Tombstone("state-a"); ok {
		t.Fatalf("Tombstone() still reports the pruned state")
	}
	if got := book.PruneTombstones(0); got != 2 {
		t.Fatalf("PruneTombstones(0) = %d, want 2", got)
	}
	if got := len(book.Tombstones()); got != 0 {
		t.Fatalf("len(Tombstones()) = %d, want 0", got)
	}
}

func TestOpenRejectsDuplicateAndStaleGeneration(t *testing.T) {
	book := newTestBook()
	openState(t, book, "state-a", 1, "idle", 30)
	if _, err := book.Open("state-a", 1, "idle", 30); !errors.Is(err, impl.ErrStateExists) {
		t.Fatalf("duplicate generation error = %v, want ErrStateExists", err)
	}
	if _, err := book.Open("state-a", 0, "idle", 30); !errors.Is(err, impl.ErrInvalidArgument) {
		t.Fatalf("zero generation error = %v, want ErrInvalidArgument", err)
	}
	if _, err := book.Open("state-b", 1, "", 30); !errors.Is(err, impl.ErrInvalidArgument) {
		t.Fatalf("empty clip error = %v, want ErrInvalidArgument", err)
	}
	if _, err := book.Open("state-b", 1, "run", 0); !errors.Is(err, impl.ErrInvalidArgument) {
		t.Fatalf("zero frames error = %v, want ErrInvalidArgument", err)
	}
	if _, err := book.Open("state-b", 1, "run", 121); !errors.Is(err, impl.ErrClipFrames) {
		t.Fatalf("long clip error = %v, want ErrClipFrames", err)
	}
	openState(t, book, "state-a", 2, "aim", 40)
	if _, err := book.Open("state-a", 1, "idle", 30); !errors.Is(err, impl.ErrStaleGeneration) {
		t.Fatalf("stale generation error = %v, want ErrStaleGeneration", err)
	}
}

func TestAttachRejectsDuplicateTargetAndUnknownState(t *testing.T) {
	book := newTestBook()
	openState(t, book, "state-a", 1, "idle", 30)
	openState(t, book, "state-b", 1, "run", 40)
	attachTransition(t, book, "state-a", "to-run", "state-b", 4)
	if _, err := book.Attach("state-a", "to-run", "state-b", 4); !errors.Is(err, impl.ErrTransitionExists) {
		t.Fatalf("duplicate transition error = %v, want ErrTransitionExists", err)
	}
	if _, err := book.Attach("state-missing", "to-run", "state-b", 4); !errors.Is(err, impl.ErrStateNotFound) {
		t.Fatalf("unknown state error = %v, want ErrStateNotFound", err)
	}
	if _, err := book.Attach("state-a", "to-jump", "state-missing", 4); !errors.Is(err, impl.ErrStateNotFound) {
		t.Fatalf("unknown target error = %v, want ErrStateNotFound", err)
	}
	if _, err := book.Attach("state-a", "to-jump", "state-b", 0); !errors.Is(err, impl.ErrInvalidArgument) {
		t.Fatalf("zero frames error = %v, want ErrInvalidArgument", err)
	}
	if _, err := book.Attach("state-a", "to-jump", "state-b", 121); !errors.Is(err, impl.ErrClipFrames) {
		t.Fatalf("long transition error = %v, want ErrClipFrames", err)
	}
	if transitions := book.Transitions("state-a"); len(transitions) != 1 {
		t.Fatalf("Transitions() = %+v, want the single attached transition", transitions)
	}
}

func TestCommitAndRollbackRejectUnknownAndStaleVersion(t *testing.T) {
	book := newTestBook()
	openState(t, book, "state-a", 1, "idle", 30)
	openState(t, book, "state-b", 1, "run", 40)
	attachTransition(t, book, "state-a", "to-run", "state-b", 4)
	if _, err := book.Commit("state-a", "to-run", 1); !errors.Is(err, impl.ErrStaleVersion) {
		t.Fatalf("stale version error = %v, want ErrStaleVersion", err)
	}
	if _, err := book.Commit("state-a", "to-jump", 0); !errors.Is(err, impl.ErrTransitionNotFound) {
		t.Fatalf("unknown transition error = %v, want ErrTransitionNotFound", err)
	}
	if _, err := book.Commit("state-missing", "to-run", 0); !errors.Is(err, impl.ErrStateNotFound) {
		t.Fatalf("unknown state error = %v, want ErrStateNotFound", err)
	}
	if err := book.Rollback("state-a", "to-run"); !errors.Is(err, impl.ErrVersionZero) {
		t.Fatalf("zero version rollback error = %v, want ErrVersionZero", err)
	}
	if err := book.Rollback("state-a", "to-jump"); !errors.Is(err, impl.ErrTransitionNotFound) {
		t.Fatalf("unknown rollback error = %v, want ErrTransitionNotFound", err)
	}
	if got := book.TransitionVersion("state-a", "to-run"); got != 0 {
		t.Fatalf("TransitionVersion() after rejections = %d, want 0", got)
	}
}

// Quotas.

func TestStateAndTransitionQuotaRejectsExtra(t *testing.T) {
	limits := testStateLimits()
	limits.MaxStates = 2
	limits.MaxTransitionsPerState = 1
	book := impl.NewAnimationStateBook(limits)
	openState(t, book, "state-a", 1, "idle", 30)
	openState(t, book, "state-b", 1, "run", 40)
	if _, err := book.Open("state-c", 1, "jump", 20); !errors.Is(err, impl.ErrStateCap) {
		t.Fatalf("state over capacity error = %v, want ErrStateCap", err)
	}
	attachTransition(t, book, "state-a", "to-run", "state-b", 4)
	if _, err := book.Attach("state-a", "to-jump", "state-b", 4); !errors.Is(err, impl.ErrTransitionCap) {
		t.Fatalf("transition over capacity error = %v, want ErrTransitionCap", err)
	}
	if got := book.TransitionCount("state-a"); got != 1 {
		t.Fatalf("TransitionCount() = %d, want 1", got)
	}
}

// Export and load.

func TestExportLoadRoundTripRestoresBook(t *testing.T) {
	book := newTestBook()
	openState(t, book, "state-a", 1, "idle", 30)
	openState(t, book, "state-b", 1, "run", 40)
	attachTransition(t, book, "state-a", "to-run", "state-b", 6)
	advanceTransition(t, book, "state-a", "to-run", 0)
	openState(t, book, "state-c", 1, "jump", 20)
	attachTransition(t, book, "state-c", "to-idle", "state-a", 8)
	if err := book.Retire("state-c"); err != nil {
		t.Fatalf("Retire failed: %v", err)
	}
	snapshot, err := book.ExportLedger()
	if err != nil {
		t.Fatalf("ExportLedger failed: %v", err)
	}
	if got := book.EncodedSize(); got <= 0 {
		t.Fatalf("EncodedSize() = %d, want a positive byte count", got)
	}
	if got := book.CachedBytes(); got <= 0 {
		t.Fatalf("CachedBytes() = %d, want a positive byte count", got)
	}
	restored := impl.NewAnimationStateBook(testStateLimits())
	if err := restored.LoadLedger(snapshot); err != nil {
		t.Fatalf("LoadLedger failed: %v", err)
	}
	if got := restored.Limits(); got != testStateLimits() {
		t.Fatalf("restored Limits() = %+v, want %+v", got, testStateLimits())
	}
	if got := restored.Generation("state-a"); got != 1 {
		t.Fatalf("restored Generation() = %d, want 1", got)
	}
	if view, ok := restored.State("state-a"); !ok || view.Transitions != 1 || view.Committed != 1 {
		t.Fatalf("restored State() = %+v/%v, want one advanced transition", view, ok)
	}
	if view, ok := restored.Transition("state-a", "to-run"); !ok || view.Version != 1 || view.Target != "state-b" {
		t.Fatalf("restored Transition() = %+v/%v, want the exported version", view, ok)
	}
	if tombstones := restored.Tombstones(); len(tombstones) != 1 || tombstones[0] != "state-c" {
		t.Fatalf("restored Tombstones() = %+v, want [state-c]", tombstones)
	}
	if stats := restored.Stats(); stats.Versions != 1 || stats.Tombstones != 1 {
		t.Fatalf("restored stats = %+v, want one advance and one tombstone", stats)
	}
	advanceTransition(t, restored, "state-a", "to-run", 1)
	if got := restored.TransitionVersion("state-a", "to-run"); got != 2 {
		t.Fatalf("restored TransitionVersion() = %d, want 2", got)
	}
}

func TestLoadLedgerRejectsMalformedAndKeepsState(t *testing.T) {
	book := newTestBook()
	openState(t, book, "state-a", 1, "idle", 30)
	openState(t, book, "state-b", 1, "run", 40)
	attachTransition(t, book, "state-a", "to-run", "state-b", 4)
	advanceTransition(t, book, "state-a", "to-run", 0)
	if err := book.LoadLedger(impl.LedgerSnapshot{}); !errors.Is(err, impl.ErrBadSnapshot) {
		t.Fatalf("empty snapshot error = %v, want ErrBadSnapshot", err)
	}
	if got := book.Generation("state-a"); got != 1 {
		t.Fatalf("Generation() after rejected load = %d, want 1", got)
	}
	if got := book.TransitionVersion("state-a", "to-run"); got != 1 {
		t.Fatalf("TransitionVersion() after rejected load = %d, want 1", got)
	}
	if transitions := book.Transitions("state-a"); len(transitions) != 1 {
		t.Fatalf("Transitions() after rejected load = %+v, want one transition", transitions)
	}
}

// Concurrency.

func TestConcurrentCommitDifferentTransitions(t *testing.T) {
	limits := testStateLimits()
	limits.MaxStates = 2
	limits.MaxTransitionsPerState = 8
	book := impl.NewAnimationStateBook(limits)
	openState(t, book, "state-a", 1, "idle", 30)
	openState(t, book, "state-b", 1, "run", 40)
	const workers = 6
	for i := 0; i < workers; i++ {
		attachTransition(t, book, "state-a", transitionName(i), "state-b", 2)
	}
	var wg sync.WaitGroup
	errs := make([]error, workers)
	wg.Add(workers)
	for i := 0; i < workers; i++ {
		go func(i int) {
			defer wg.Done()
			_, errs[i] = book.Commit("state-a", transitionName(i), 0)
		}(i)
	}
	wg.Wait()
	for i, err := range errs {
		if err != nil {
			t.Fatalf("transition %d failed: %v", i, err)
		}
	}
	for i := 0; i < workers; i++ {
		if got := book.TransitionVersion("state-a", transitionName(i)); got != 1 {
			t.Fatalf("TransitionVersion(%d) = %d, want 1", i, got)
		}
	}
	if got := book.CommittedTransitions("state-a"); got != workers {
		t.Fatalf("CommittedTransitions() = %d, want %d", got, workers)
	}
	if stats := book.Stats(); stats.Versions != workers {
		t.Fatalf("stats = %+v, want %d version advances", stats, workers)
	}
}

func transitionName(i int) string {
	return "to-" + string(rune('a'+i))
}
