package task

import (
	"errors"
	"testing"

	impl "gsb/batch70-go-game-quest-marker-tombstone"
)

func testQuestLimits() impl.QuestLimits {
	return impl.QuestLimits{
		MaxMarkers:         12,
		MaxStagedPerMarker: 3,
		MaxBatchCount:      9,
		MaxCompletions:     6,
		MaxTombstones:      6,
		MaxProbeCompares:   20,
	}
}

func newTestIndex() *impl.QuestMarkerTombstoneIndex {
	return impl.NewQuestMarkerTombstoneIndex(testQuestLimits())
}

func openMarker(t *testing.T, x *impl.QuestMarkerTombstoneIndex, id, quest string, completions int) impl.MarkerView {
	t.Helper()
	view, err := x.Open(id, quest, completions)
	if err != nil {
		t.Fatalf("Open(%q, %q, %d) failed: %v", id, quest, completions, err)
	}
	return view
}

func attachBatch(t *testing.T, x *impl.QuestMarkerTombstoneIndex, markerID string, batch uint64, count int) impl.BatchView {
	t.Helper()
	view, err := x.Attach(markerID, batch, count)
	if err != nil {
		t.Fatalf("Attach(%q, %d, %d) failed: %v", markerID, batch, count, err)
	}
	return view
}

func commitMarker(t *testing.T, x *impl.QuestMarkerTombstoneIndex, markerID string) impl.MarkerView {
	t.Helper()
	view, err := x.Commit(markerID)
	if err != nil {
		t.Fatalf("Commit(%q) failed: %v", markerID, err)
	}
	return view
}

// Construction and limits.

func TestNewIndexStartsEmptyAndOpensMarker(t *testing.T) {
	x := newTestIndex()
	if got := len(x.MarkerIDs()); got != 0 {
		t.Fatalf("len(MarkerIDs()) = %d, want 0", got)
	}
	if got := x.Limits(); got != testQuestLimits() {
		t.Fatalf("Limits() = %+v, want %+v", got, testQuestLimits())
	}
	view := openMarker(t, x, "marker-a", "quest-a", 4)
	if view.ID != "marker-a" || view.Quest != "quest-a" || view.Generation != 1 || view.Remaining != 4 || view.Completions != 0 || view.Staged != 0 || view.Completed {
		t.Fatalf("marker view = %+v, want four remaining completions", view)
	}
	if stored, ok := x.Marker("marker-a"); !ok || stored.Remaining != 4 {
		t.Fatalf("Marker() = %+v/%v, want the registered marker", stored, ok)
	}
	if got := x.Remaining("marker-a"); got != 4 {
		t.Fatalf("Remaining() = %d, want 4", got)
	}
	if got := x.Generation("marker-a"); got != 1 {
		t.Fatalf("Generation() = %d, want 1", got)
	}
	if stats := x.Stats(); stats.Markers != 1 || stats.Completions != 0 || stats.Tombstones != 0 {
		t.Fatalf("stats = %+v, want one marker without completions", stats)
	}
}

func TestApplyLimitsReplacesAndRejectsInvalid(t *testing.T) {
	x := newTestIndex()
	limits := impl.QuestLimits{
		MaxMarkers:         16,
		MaxStagedPerMarker: 4,
		MaxBatchCount:      12,
		MaxCompletions:     8,
		MaxTombstones:      10,
		MaxProbeCompares:   24,
	}
	if err := x.ApplyLimits(limits); err != nil {
		t.Fatalf("ApplyLimits failed: %v", err)
	}
	if got := x.Limits(); got != limits {
		t.Fatalf("Limits() = %+v, want %+v", got, limits)
	}
	cases := []impl.QuestLimits{
		{MaxMarkers: 0, MaxStagedPerMarker: limits.MaxStagedPerMarker, MaxBatchCount: limits.MaxBatchCount, MaxCompletions: limits.MaxCompletions, MaxTombstones: limits.MaxTombstones, MaxProbeCompares: limits.MaxProbeCompares},
		{MaxMarkers: 2, MaxStagedPerMarker: 0, MaxBatchCount: limits.MaxBatchCount, MaxCompletions: limits.MaxCompletions, MaxTombstones: limits.MaxTombstones, MaxProbeCompares: limits.MaxProbeCompares},
		{MaxMarkers: 2, MaxStagedPerMarker: 2, MaxBatchCount: 0, MaxCompletions: limits.MaxCompletions, MaxTombstones: limits.MaxTombstones, MaxProbeCompares: limits.MaxProbeCompares},
		{MaxMarkers: 2, MaxStagedPerMarker: 2, MaxBatchCount: 2, MaxCompletions: 0, MaxTombstones: limits.MaxTombstones, MaxProbeCompares: limits.MaxProbeCompares},
		{MaxMarkers: 2, MaxStagedPerMarker: 2, MaxBatchCount: 2, MaxCompletions: 2, MaxTombstones: 0, MaxProbeCompares: limits.MaxProbeCompares},
		{MaxMarkers: 2, MaxStagedPerMarker: 2, MaxBatchCount: 2, MaxCompletions: 2, MaxTombstones: 2, MaxProbeCompares: 0},
	}
	for i, invalid := range cases {
		if err := x.ApplyLimits(invalid); !errors.Is(err, impl.ErrInvalidArgument) {
			t.Fatalf("case %d: ApplyLimits error = %v, want ErrInvalidArgument", i, err)
		}
	}
	if got := x.Limits(); got != limits {
		t.Fatalf("Limits() = %+v, want the applied bounds to survive rejected replacements", got)
	}
}

// Main lifecycle.

func TestOpenRejectsDuplicateAndBadArguments(t *testing.T) {
	x := newTestIndex()
	if _, err := x.Open("", "quest-a", 1); !errors.Is(err, impl.ErrInvalidArgument) {
		t.Fatalf("empty marker identifier error = %v, want ErrInvalidArgument", err)
	}
	if _, err := x.Open("marker-a", "", 1); !errors.Is(err, impl.ErrInvalidArgument) {
		t.Fatalf("empty quest error = %v, want ErrInvalidArgument", err)
	}
	if _, err := x.Open("marker-a", "quest-a", 0); !errors.Is(err, impl.ErrInvalidArgument) {
		t.Fatalf("zero completions error = %v, want ErrInvalidArgument", err)
	}
	if _, err := x.Open("marker-a", "quest-a", 7); !errors.Is(err, impl.ErrInvalidArgument) {
		t.Fatalf("completions over the bound error = %v, want ErrInvalidArgument", err)
	}
	openMarker(t, x, "marker-a", "quest-a", 2)
	if _, err := x.Open("marker-a", "quest-a", 2); !errors.Is(err, impl.ErrMarkerExists) {
		t.Fatalf("duplicate marker error = %v, want ErrMarkerExists", err)
	}
	openMarker(t, x, "marker-b", "quest-b", 1)
	attachBatch(t, x, "marker-b", 1, 1)
	commitMarker(t, x, "marker-b")
	if _, err := x.Open("marker-b", "quest-b", 1); !errors.Is(err, impl.ErrMarkerExists) {
		t.Fatalf("reopen completed identifier error = %v, want ErrMarkerExists", err)
	}
	if stats := x.Stats(); stats.Rejected < 5 {
		t.Fatalf("stats = %+v, want at least five rejections", stats)
	}
}

func TestAttachStagesCompletionBatch(t *testing.T) {
	x := newTestIndex()
	openMarker(t, x, "marker-a", "quest-a", 5)
	view := attachBatch(t, x, "marker-a", 10, 2)
	if view.Marker != "marker-a" || view.Batch != 10 || view.Count != 2 || view.Generation != 1 {
		t.Fatalf("batch = %+v, want batch 10 of count 2", view)
	}
	staged := x.StagedBatches("marker-a")
	if len(staged) != 1 || staged[0].Batch != 10 || staged[0].Count != 2 {
		t.Fatalf("StagedBatches() = %+v, want one staged batch", staged)
	}
	if marker, ok := x.Marker("marker-a"); !ok || marker.Staged != 1 || marker.Remaining != 5 || marker.Completions != 0 {
		t.Fatalf("Marker() = %+v/%v, want one staged batch and five remaining", marker, ok)
	}
	if got := x.Remaining("marker-a"); got != 5 {
		t.Fatalf("Remaining() = %d, want 5 before the commit", got)
	}
	if got := x.Completions("marker-a"); got != 0 {
		t.Fatalf("Completions() = %d, want 0 before the commit", got)
	}
}

func TestCommitMergesBatchesIntoCompletions(t *testing.T) {
	x := newTestIndex()
	openMarker(t, x, "marker-a", "quest-a", 5)
	attachBatch(t, x, "marker-a", 10, 1)
	attachBatch(t, x, "marker-a", 11, 2)
	view := commitMarker(t, x, "marker-a")
	if view.Generation != 2 || view.Remaining != 2 || view.Completions != 3 || view.Staged != 0 || view.Completed {
		t.Fatalf("marker after commit = %+v, want two remaining and three completions", view)
	}
	if staged := x.StagedBatches("marker-a"); len(staged) != 0 {
		t.Fatalf("StagedBatches() = %+v, want none after the commit", staged)
	}
	if got := x.Remaining("marker-a"); got != 2 {
		t.Fatalf("Remaining() = %d, want 2", got)
	}
	if got := x.Completions("marker-a"); got != 3 {
		t.Fatalf("Completions() = %d, want 3", got)
	}
	if stats := x.Stats(); stats.Committed != 1 || stats.Completions != 3 || stats.Batches != 2 {
		t.Fatalf("stats = %+v, want one commit with two batches and three completions", stats)
	}
	if x.Completed("marker-a") {
		t.Fatalf("Completed() = true, want false while two remain")
	}
}

func TestCommitCompletesMarkerAndWritesTombstone(t *testing.T) {
	x := newTestIndex()
	openMarker(t, x, "marker-a", "quest-a", 3)
	attachBatch(t, x, "marker-a", 10, 2)
	attachBatch(t, x, "marker-a", 11, 1)
	view := commitMarker(t, x, "marker-a")
	if view.Generation != 2 || view.Remaining != 0 || view.Completions != 3 || !view.Completed {
		t.Fatalf("marker after completion = %+v, want a completed generation 2", view)
	}
	if !x.Completed("marker-a") {
		t.Fatalf("Completed() = false, want true")
	}
	if ids := x.MarkerIDs(); len(ids) != 0 {
		t.Fatalf("MarkerIDs() = %v, want no active marker", ids)
	}
	if tombstones := x.Tombstones(); len(tombstones) != 1 || tombstones[0] != "marker-a" {
		t.Fatalf("Tombstones() = %v, want [marker-a]", tombstones)
	}
	record, ok := x.Tombstone("marker-a")
	if !ok || record.ID != "marker-a" || record.Quest != "quest-a" || record.Generation != 2 || record.Completions != 3 || record.Batches != 2 || record.Folded != 0 {
		t.Fatalf("Tombstone() = %+v/%v, want the completion record", record, ok)
	}
	if got := x.Remaining("marker-a"); got != 0 {
		t.Fatalf("Remaining() = %d, want 0", got)
	}
	if stats := x.Stats(); stats.Markers != 1 || stats.Completed != 1 || stats.Tombstones != 1 || stats.Completions != 3 {
		t.Fatalf("stats = %+v, want one completed marker with three completions", stats)
	}
}

func TestCommitRejectsExcessCompletion(t *testing.T) {
	x := newTestIndex()
	openMarker(t, x, "marker-a", "quest-a", 2)
	attachBatch(t, x, "marker-a", 10, 2)
	attachBatch(t, x, "marker-a", 11, 1)
	if _, err := x.Commit("marker-a"); !errors.Is(err, impl.ErrExcessCompletion) {
		t.Fatalf("excess completion error = %v, want ErrExcessCompletion", err)
	}
	if got := x.Remaining("marker-a"); got != 2 {
		t.Fatalf("Remaining() = %d, want 2 after the rejected commit", got)
	}
	if got := x.Completions("marker-a"); got != 0 {
		t.Fatalf("Completions() = %d, want 0 after the rejected commit", got)
	}
	if x.Completed("marker-a") {
		t.Fatalf("Completed() = true, want false after the rejected commit")
	}
	if staged := x.StagedBatches("marker-a"); len(staged) != 2 {
		t.Fatalf("StagedBatches() = %+v, want the two rejected batches retained", staged)
	}
	if stats := x.Stats(); stats.Committed != 0 || stats.Rejected < 1 {
		t.Fatalf("stats = %+v, want no commit and at least one rejection", stats)
	}
}

func TestCommitRejectsEmptyStaging(t *testing.T) {
	x := newTestIndex()
	openMarker(t, x, "marker-a", "quest-a", 2)
	if _, err := x.Commit("marker-a"); !errors.Is(err, impl.ErrNoBatches) {
		t.Fatalf("empty commit error = %v, want ErrNoBatches", err)
	}
	if got := x.Generation("marker-a"); got != 1 {
		t.Fatalf("Generation() = %d, want 1 after the rejected commit", got)
	}
	if stats := x.Stats(); stats.Committed != 0 || stats.Rejected < 1 {
		t.Fatalf("stats = %+v, want no commit and one rejection", stats)
	}
}

func TestRollbackDropsStagedBatches(t *testing.T) {
	x := newTestIndex()
	openMarker(t, x, "marker-a", "quest-a", 3)
	attachBatch(t, x, "marker-a", 10, 1)
	commitMarker(t, x, "marker-a")
	attachBatch(t, x, "marker-a", 11, 2)
	view, err := x.Rollback("marker-a")
	if err != nil {
		t.Fatalf("Rollback failed: %v", err)
	}
	if view.Generation != 2 || view.Remaining != 2 || view.Completions != 1 || view.Staged != 0 {
		t.Fatalf("marker after rollback = %+v, want one committed completion and two remaining", view)
	}
	if staged := x.StagedBatches("marker-a"); len(staged) != 0 {
		t.Fatalf("StagedBatches() = %+v, want none after the rollback", staged)
	}
	if _, err := x.Rollback("marker-a"); !errors.Is(err, impl.ErrNoBatches) {
		t.Fatalf("empty rollback error = %v, want ErrNoBatches", err)
	}
	if stats := x.Stats(); stats.RolledBack != 1 || stats.Committed != 1 {
		t.Fatalf("stats = %+v, want one commit and one rollback", stats)
	}
}

func TestRepeatedCommitsAdvanceGenerationAndRemaining(t *testing.T) {
	x := newTestIndex()
	openMarker(t, x, "marker-a", "quest-a", 5)
	attachBatch(t, x, "marker-a", 10, 2)
	first := commitMarker(t, x, "marker-a")
	if first.Generation != 2 || first.Remaining != 3 || first.Completions != 2 {
		t.Fatalf("marker after the first commit = %+v, want three remaining in generation 2", first)
	}
	attachBatch(t, x, "marker-a", 11, 2)
	second := commitMarker(t, x, "marker-a")
	if second.Generation != 3 || second.Remaining != 1 || second.Completions != 4 {
		t.Fatalf("marker after the second commit = %+v, want one remaining in generation 3", second)
	}
	attachBatch(t, x, "marker-a", 12, 1)
	third := commitMarker(t, x, "marker-a")
	if third.Generation != 4 || third.Remaining != 0 || third.Completions != 5 || !third.Completed {
		t.Fatalf("marker after the third commit = %+v, want a completed generation 4", third)
	}
	record, ok := x.Tombstone("marker-a")
	if !ok || record.Generation != 4 || record.Completions != 5 || record.Batches != 3 {
		t.Fatalf("Tombstone() = %+v/%v, want five completions from three batches", record, ok)
	}
}

func TestCommitRejectsCompletedMarker(t *testing.T) {
	x := newTestIndex()
	openMarker(t, x, "marker-a", "quest-a", 1)
	attachBatch(t, x, "marker-a", 10, 1)
	commitMarker(t, x, "marker-a")
	if _, err := x.Attach("marker-a", 11, 1); !errors.Is(err, impl.ErrMarkerCompleted) {
		t.Fatalf("attach after completion error = %v, want ErrMarkerCompleted", err)
	}
	if _, err := x.Commit("marker-a"); !errors.Is(err, impl.ErrMarkerCompleted) {
		t.Fatalf("commit after completion error = %v, want ErrMarkerCompleted", err)
	}
	if _, err := x.Rollback("marker-a"); !errors.Is(err, impl.ErrMarkerCompleted) {
		t.Fatalf("rollback after completion error = %v, want ErrMarkerCompleted", err)
	}
	if got := x.Completions("marker-a"); got != 1 {
		t.Fatalf("Completions() = %d, want 1", got)
	}
	if got := x.Remaining("marker-a"); got != 0 {
		t.Fatalf("Remaining() = %d, want 0", got)
	}
}
