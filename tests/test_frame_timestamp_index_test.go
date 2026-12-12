package task

import (
	"errors"
	"sync"
	"testing"

	impl "gsb/batch70-go-game-frame-timestamp-index"
)

func testFrameLimits() impl.FrameLimits {
	return impl.FrameLimits{
		MaxLanes:          8,
		MaxFramesPerLane:  128,
		MaxPendingPerLane: 32,
		MaxBatchFrames:    16,
		MaxOutstanding:    8,
		MaxTombstones:     8,
	}
}

func newTestIndex() *impl.FrameTimestampIndex {
	return impl.NewFrameTimestampIndex(testFrameLimits())
}

func openLane(t *testing.T, index *impl.FrameTimestampIndex, id string, generation uint64, capacity int) impl.LaneView {
	t.Helper()
	view, err := index.Open(id, generation, capacity)
	if err != nil {
		t.Fatalf("Open(%q, %d, %d) failed: %v", id, generation, capacity, err)
	}
	return view
}

func attachFrame(t *testing.T, index *impl.FrameTimestampIndex, id, frame string, timestamp int64) impl.FrameView {
	t.Helper()
	view, err := index.Attach(id, frame, timestamp)
	if err != nil {
		t.Fatalf("Attach(%q, %q, %d) failed: %v", id, frame, timestamp, err)
	}
	return view
}

func commitMerge(t *testing.T, index *impl.FrameTimestampIndex, id string, seq uint64, count int) impl.MergeView {
	t.Helper()
	view, err := index.Commit(id, seq, count)
	if err != nil {
		t.Fatalf("Commit(%q, %d, %d) failed: %v", id, seq, count, err)
	}
	return view
}

// Construction and limits.

func TestNewIndexStartsEmptyAndOpensLane(t *testing.T) {
	index := newTestIndex()
	if got := len(index.LaneIDs()); got != 0 {
		t.Fatalf("len(LaneIDs()) = %d, want 0", got)
	}
	if _, ok := index.Frame("lane-a", "f-0001"); ok {
		t.Fatalf("Frame() reports a frame of an empty index")
	}
	view := openLane(t, index, "lane-a", 1, 40)
	if view.ID != "lane-a" || view.Generation != 1 || view.Capacity != 40 || view.Frames != 0 || view.Merged != 0 || view.Retired {
		t.Fatalf("lane view = %+v, want generation 1 with a capacity of 40", view)
	}
	if got := index.Generation("lane-a"); got != 1 {
		t.Fatalf("Generation() = %d, want 1", got)
	}
	if stats := index.Stats(); stats.Lanes != 1 || stats.Frames != 0 || stats.Merged != 0 {
		t.Fatalf("stats = %+v, want one lane without frames", stats)
	}
}

func TestApplyLimitsReplacesAndRejectsInvalid(t *testing.T) {
	index := newTestIndex()
	limits := impl.FrameLimits{
		MaxLanes:          3,
		MaxFramesPerLane:  30,
		MaxPendingPerLane: 10,
		MaxBatchFrames:    4,
		MaxOutstanding:    2,
		MaxTombstones:     2,
	}
	applied, err := index.ApplyLimits(limits)
	if err != nil {
		t.Fatalf("ApplyLimits failed: %v", err)
	}
	if applied != limits {
		t.Fatalf("applied limits = %+v, want %+v", applied, limits)
	}
	if got := index.Limits(); got != limits {
		t.Fatalf("Limits() = %+v, want %+v", got, limits)
	}
	cases := []impl.FrameLimits{
		{MaxLanes: 0, MaxFramesPerLane: 30, MaxPendingPerLane: 10, MaxBatchFrames: 4, MaxOutstanding: 2, MaxTombstones: 2},
		{MaxLanes: 3, MaxFramesPerLane: 0, MaxPendingPerLane: 10, MaxBatchFrames: 4, MaxOutstanding: 2, MaxTombstones: 2},
		{MaxLanes: 3, MaxFramesPerLane: 30, MaxPendingPerLane: 0, MaxBatchFrames: 4, MaxOutstanding: 2, MaxTombstones: 2},
		{MaxLanes: 3, MaxFramesPerLane: 30, MaxPendingPerLane: 10, MaxBatchFrames: 0, MaxOutstanding: 2, MaxTombstones: 2},
		{MaxLanes: 3, MaxFramesPerLane: 30, MaxPendingPerLane: 10, MaxBatchFrames: 4, MaxOutstanding: 0, MaxTombstones: 2},
		{MaxLanes: 3, MaxFramesPerLane: 30, MaxPendingPerLane: 10, MaxBatchFrames: 4, MaxOutstanding: 2, MaxTombstones: 0},
	}
	for i, invalid := range cases {
		if _, err := index.ApplyLimits(invalid); !errors.Is(err, impl.ErrInvalidArgument) {
			t.Fatalf("case %d: ApplyLimits error = %v, want ErrInvalidArgument", i, err)
		}
	}
	if got := index.Limits(); got != limits {
		t.Fatalf("Limits() = %+v, want the accepted bounds", got)
	}
}

// Main lifecycle.

func TestOpenRegistersLaneGeneration(t *testing.T) {
	index := newTestIndex()
	view := openLane(t, index, "lane-a", 1, 64)
	if view.ID != "lane-a" || view.Generation != 1 || view.Capacity != 64 || view.Frames != 0 || view.Merged != 0 || view.Retired {
		t.Fatalf("lane view = %+v, want generation 1 with a capacity of 64", view)
	}
	if stored, ok := index.Lane("lane-a"); !ok || stored.Capacity != 64 || stored.Generation != 1 {
		t.Fatalf("Lane() = %+v/%v, want the registered lane", stored, ok)
	}
	if ids := index.LaneIDs(); len(ids) != 1 || ids[0] != "lane-a" {
		t.Fatalf("LaneIDs() = %+v, want [lane-a]", ids)
	}
	if got := index.Remaining("lane-a"); got != 64 {
		t.Fatalf("Remaining() = %d, want 64", got)
	}
	if stats := index.Stats(); stats.Lanes != 1 || stats.Frames != 0 || stats.Sealed != 0 {
		t.Fatalf("stats = %+v, want one lane without frames", stats)
	}
}

func TestAttachRegistersFrameTimestamp(t *testing.T) {
	index := newTestIndex()
	openLane(t, index, "lane-a", 1, 64)
	view := attachFrame(t, index, "lane-a", "f-0001", 1000)
	if view.Lane != "lane-a" || view.Frame != "f-0001" || view.Timestamp != 1000 || view.Generation != 1 || view.Merged {
		t.Fatalf("frame = %+v, want f-0001 at 1000 on generation 1", view)
	}
	if stored, ok := index.Frame("lane-a", "f-0001"); !ok || stored.Timestamp != 1000 {
		t.Fatalf("Frame() = %+v/%v, want the registered frame", stored, ok)
	}
	if frames := index.Frames("lane-a"); len(frames) != 1 || frames[0].Frame != "f-0001" {
		t.Fatalf("Frames() = %+v, want one frame", frames)
	}
	if got := index.Remaining("lane-a"); got != 63 {
		t.Fatalf("Remaining() = %d, want 63", got)
	}
	if stats := index.Stats(); stats.Frames != 1 || stats.Merged != 0 {
		t.Fatalf("stats = %+v, want one pending frame", stats)
	}
}

func TestCommitMergesPendingFrames(t *testing.T) {
	index := newTestIndex()
	openLane(t, index, "lane-a", 1, 100)
	attachFrame(t, index, "lane-a", "f-0003", 300)
	attachFrame(t, index, "lane-a", "f-0001", 100)
	attachFrame(t, index, "lane-a", "f-0002", 200)
	merge := commitMerge(t, index, "lane-a", 9, 3)
	if merge.Lane != "lane-a" || merge.Seq != 9 || merge.Frames != 3 || merge.First != 100 || merge.Last != 300 || merge.Generation != 1 {
		t.Fatalf("merge = %+v, want three frames from 100 to 300", merge)
	}
	if view, ok := index.Lane("lane-a"); !ok || view.Merged != 3 || view.Frames != 3 {
		t.Fatalf("Lane() = %+v/%v, want three merged frames", view, ok)
	}
	if stored, ok := index.Merge("lane-a", 9); !ok || stored.First != 100 || stored.Last != 300 {
		t.Fatalf("Merge() = %+v/%v, want the sealed batch", stored, ok)
	}
	if merges := index.Merges("lane-a"); len(merges) != 1 || merges[0].Seq != 9 {
		t.Fatalf("Merges() = %+v, want merge 9", merges)
	}
	if stats := index.Stats(); stats.Sealed != 1 || stats.Merged != 3 || stats.Compares <= 0 {
		t.Fatalf("stats = %+v, want one merge of three frames with comparisons", stats)
	}
}

func TestRollbackUnmergesFrames(t *testing.T) {
	index := newTestIndex()
	openLane(t, index, "lane-a", 1, 100)
	attachFrame(t, index, "lane-a", "f-0001", 100)
	attachFrame(t, index, "lane-a", "f-0002", 200)
	commitMerge(t, index, "lane-a", 1, 2)
	if err := index.Rollback("lane-a", 1); err != nil {
		t.Fatalf("Rollback failed: %v", err)
	}
	if _, ok := index.Merge("lane-a", 1); ok {
		t.Fatalf("Merge() still reports the rolled back batch")
	}
	if view, ok := index.Lane("lane-a"); !ok || view.Merged != 0 {
		t.Fatalf("Lane() = %+v/%v, want no merged frames", view, ok)
	}
	if frames := index.Between("lane-a", 0, 1000); len(frames) != 0 {
		t.Fatalf("Between() = %+v, want the rolled back frames out of the index", frames)
	}
	if stats := index.Stats(); stats.RolledBack != 1 || stats.Merged != 0 {
		t.Fatalf("stats = %+v, want one rollback and no merged frames", stats)
	}
	commitMerge(t, index, "lane-a", 2, 2)
	if frames := index.Between("lane-a", 0, 1000); len(frames) != 2 {
		t.Fatalf("Between() = %+v, want both frames after the second merge", frames)
	}
}

func TestOpenNextGenerationRebuildsIndex(t *testing.T) {
	index := newTestIndex()
	openLane(t, index, "lane-a", 1, 50)
	attachFrame(t, index, "lane-a", "f-0001", 100)
	attachFrame(t, index, "lane-a", "f-0002", 200)
	commitMerge(t, index, "lane-a", 1, 2)
	if got := index.Remaining("lane-a"); got != 48 {
		t.Fatalf("Remaining() = %d, want 48", got)
	}
	next := openLane(t, index, "lane-a", 2, 80)
	if next.Generation != 2 || next.Capacity != 80 || next.Frames != 0 || next.Merged != 0 {
		t.Fatalf("lane view = %+v, want generation 2 with a capacity of 80 and no frames", next)
	}
	if _, ok := index.Frame("lane-a", "f-0001"); ok {
		t.Fatalf("Frame() still reports a frame of the old generation")
	}
	if frames := index.Between("lane-a", 0, 1000); len(frames) != 0 {
		t.Fatalf("Between() = %+v, want an empty index after the rebuild", frames)
	}
	attachFrame(t, index, "lane-a", "f-0003", 300)
	merge := commitMerge(t, index, "lane-a", 1, 1)
	if merge.First != 300 || merge.Last != 300 {
		t.Fatalf("merge = %+v, want the single frame at 300", merge)
	}
}

func TestBetweenReturnsOrderedRange(t *testing.T) {
	index := newTestIndex()
	openLane(t, index, "lane-a", 1, 100)
	attachFrame(t, index, "lane-a", "f-0005", 500)
	attachFrame(t, index, "lane-a", "f-0001", 100)
	attachFrame(t, index, "lane-a", "f-0003", 300)
	attachFrame(t, index, "lane-a", "f-0002", 200)
	attachFrame(t, index, "lane-a", "f-0004", 400)
	merge := commitMerge(t, index, "lane-a", 4, 4)
	if merge.First != 100 || merge.Last != 400 || merge.Frames != 4 {
		t.Fatalf("merge = %+v, want the four oldest frames from 100 to 400", merge)
	}
	frames := index.Between("lane-a", 0, 1000)
	if len(frames) != 4 {
		t.Fatalf("Between() = %+v, want four merged frames", frames)
	}
	for i, frame := range frames {
		want := int64((i + 1) * 100)
		if frame.Timestamp != want {
			t.Fatalf("frame %d timestamp = %d, want %d", i, frame.Timestamp, want)
		}
	}
	middle := index.Between("lane-a", 150, 350)
	if len(middle) != 2 || middle[0].Timestamp != 200 || middle[1].Timestamp != 300 {
		t.Fatalf("Between(150, 350) = %+v, want 200 and 300", middle)
	}
	if got := index.Between("lane-a", 500, 500); len(got) != 0 {
		t.Fatalf("Between(500, 500) = %+v, want the pending frame to stay out of the index", got)
	}
}

// Rejections.

func TestOpenRejectsDuplicateAndStaleGeneration(t *testing.T) {
	index := newTestIndex()
	openLane(t, index, "lane-a", 1, 50)
	if _, err := index.Open("lane-a", 1, 50); !errors.Is(err, impl.ErrLaneExists) {
		t.Fatalf("duplicate generation error = %v, want ErrLaneExists", err)
	}
	if _, err := index.Open("lane-a", 0, 50); !errors.Is(err, impl.ErrInvalidArgument) {
		t.Fatalf("zero generation error = %v, want ErrInvalidArgument", err)
	}
	next := openLane(t, index, "lane-a", 2, 70)
	if next.Generation != 2 {
		t.Fatalf("next generation = %d, want 2", next.Generation)
	}
	if _, err := index.Open("lane-a", 1, 50); !errors.Is(err, impl.ErrStaleGeneration) {
		t.Fatalf("stale generation error = %v, want ErrStaleGeneration", err)
	}
}

func TestAttachRejectsDuplicateZeroAndUnknown(t *testing.T) {
	index := newTestIndex()
	openLane(t, index, "lane-a", 1, 60)
	attachFrame(t, index, "lane-a", "f-0001", 100)
	if _, err := index.Attach("lane-a", "f-0001", 100); !errors.Is(err, impl.ErrFrameExists) {
		t.Fatalf("duplicate frame error = %v, want ErrFrameExists", err)
	}
	if _, err := index.Attach("lane-a", "f-0002", 0); !errors.Is(err, impl.ErrInvalidArgument) {
		t.Fatalf("zero timestamp error = %v, want ErrInvalidArgument", err)
	}
	if _, err := index.Attach("lane-a", "f-0003", -5); !errors.Is(err, impl.ErrInvalidArgument) {
		t.Fatalf("negative timestamp error = %v, want ErrInvalidArgument", err)
	}
	if _, err := index.Attach("lane-missing", "f-0004", 10); !errors.Is(err, impl.ErrLaneNotFound) {
		t.Fatalf("unknown lane error = %v, want ErrLaneNotFound", err)
	}
	if frames := index.Frames("lane-a"); len(frames) != 1 {
		t.Fatalf("Frames() = %+v, want one frame", frames)
	}
}

func TestCommitRejectsDuplicateShortAndOversize(t *testing.T) {
	index := newTestIndex()
	openLane(t, index, "lane-a", 1, 100)
	attachFrame(t, index, "lane-a", "f-0001", 100)
	attachFrame(t, index, "lane-a", "f-0002", 200)
	attachFrame(t, index, "lane-a", "f-0003", 300)
	commitMerge(t, index, "lane-a", 1, 3)
	if _, err := index.Commit("lane-a", 1, 1); !errors.Is(err, impl.ErrBatchExists) {
		t.Fatalf("duplicate merge error = %v, want ErrBatchExists", err)
	}
	if _, err := index.Commit("lane-a", 2, 0); !errors.Is(err, impl.ErrBatchEmpty) {
		t.Fatalf("empty merge error = %v, want ErrBatchEmpty", err)
	}
	if _, err := index.Commit("lane-a", 3, 17); !errors.Is(err, impl.ErrBatchTooLarge) {
		t.Fatalf("oversize merge error = %v, want ErrBatchTooLarge", err)
	}
	if _, err := index.Commit("lane-a", 4, 1); !errors.Is(err, impl.ErrPendingShort) {
		t.Fatalf("short merge error = %v, want ErrPendingShort", err)
	}
	if _, err := index.Commit("lane-missing", 5, 1); !errors.Is(err, impl.ErrLaneNotFound) {
		t.Fatalf("unknown lane error = %v, want ErrLaneNotFound", err)
	}
	if view, _ := index.Lane("lane-a"); view.Retired {
		t.Fatalf("Lane() reports a retired lane after rejected merges")
	}
}

// Quotas.

func TestLanePendingAndBatchQuotaRejectExtra(t *testing.T) {
	laneLimits := testFrameLimits()
	laneLimits.MaxLanes = 2
	laneBook := impl.NewFrameTimestampIndex(laneLimits)
	openLane(t, laneBook, "lane-a", 1, 20)
	openLane(t, laneBook, "lane-b", 1, 20)
	if _, err := laneBook.Open("lane-c", 1, 20); !errors.Is(err, impl.ErrLaneCap) {
		t.Fatalf("lane over capacity error = %v, want ErrLaneCap", err)
	}

	pendingLimits := testFrameLimits()
	pendingLimits.MaxPendingPerLane = 2
	pendingIndex := impl.NewFrameTimestampIndex(pendingLimits)
	openLane(t, pendingIndex, "lane-a", 1, 100)
	attachFrame(t, pendingIndex, "lane-a", "f-0001", 100)
	attachFrame(t, pendingIndex, "lane-a", "f-0002", 200)
	if _, err := pendingIndex.Attach("lane-a", "f-0003", 300); !errors.Is(err, impl.ErrPendingCap) {
		t.Fatalf("pending over capacity error = %v, want ErrPendingCap", err)
	}

	frameLimits := testFrameLimits()
	frameLimits.MaxFramesPerLane = 2
	frameIndex := impl.NewFrameTimestampIndex(frameLimits)
	openLane(t, frameIndex, "lane-a", 1, 2)
	attachFrame(t, frameIndex, "lane-a", "f-0001", 100)
	attachFrame(t, frameIndex, "lane-a", "f-0002", 200)
	if _, err := frameIndex.Attach("lane-a", "f-0003", 300); !errors.Is(err, impl.ErrFrameCap) {
		t.Fatalf("frame over capacity error = %v, want ErrFrameCap", err)
	}

	batchLimits := testFrameLimits()
	batchLimits.MaxOutstanding = 2
	batchIndex := impl.NewFrameTimestampIndex(batchLimits)
	openLane(t, batchIndex, "lane-a", 1, 10)
	attachFrame(t, batchIndex, "lane-a", "f-0001", 100)
	attachFrame(t, batchIndex, "lane-a", "f-0002", 200)
	attachFrame(t, batchIndex, "lane-a", "f-0003", 300)
	commitMerge(t, batchIndex, "lane-a", 1, 1)
	commitMerge(t, batchIndex, "lane-a", 2, 1)
	if _, err := batchIndex.Commit("lane-a", 3, 1); !errors.Is(err, impl.ErrBatchCap) {
		t.Fatalf("merge over capacity error = %v, want ErrBatchCap", err)
	}
	if merges := batchIndex.Merges("lane-a"); len(merges) != 2 {
		t.Fatalf("Merges() = %+v, want two sealed merges", merges)
	}
}

// Tombstones.

func TestRetireRejectsBusyAndWritesTombstone(t *testing.T) {
	limits := testFrameLimits()
	limits.MaxTombstones = 1
	index := impl.NewFrameTimestampIndex(limits)
	if err := index.Retire("lane-missing"); !errors.Is(err, impl.ErrLaneNotFound) {
		t.Fatalf("unknown retire error = %v, want ErrLaneNotFound", err)
	}
	openLane(t, index, "lane-a", 1, 20)
	attachFrame(t, index, "lane-a", "f-0001", 100)
	commitMerge(t, index, "lane-a", 1, 1)
	if err := index.Retire("lane-a"); !errors.Is(err, impl.ErrLaneBusy) {
		t.Fatalf("retire with a sealed merge error = %v, want ErrLaneBusy", err)
	}
	if err := index.Rollback("lane-a", 1); err != nil {
		t.Fatalf("Rollback failed: %v", err)
	}
	if err := index.Retire("lane-a"); err != nil {
		t.Fatalf("Retire failed: %v", err)
	}
	if !index.Retired("lane-a") {
		t.Fatalf("Retired() = false, want true")
	}
	tombstone, ok := index.Tombstone("lane-a")
	if !ok || tombstone.ID != "lane-a" || tombstone.Generation != 1 || tombstone.Frames != 1 || tombstone.Merged != 0 {
		t.Fatalf("Tombstone() = %+v/%v, want a clean tombstone of generation 1", tombstone, ok)
	}
	if _, err := index.Attach("lane-a", "f-0002", 200); !errors.Is(err, impl.ErrLaneRetired) {
		t.Fatalf("attach after retire error = %v, want ErrLaneRetired", err)
	}
	if _, err := index.Commit("lane-a", 2, 1); !errors.Is(err, impl.ErrLaneRetired) {
		t.Fatalf("commit after retire error = %v, want ErrLaneRetired", err)
	}
	if err := index.Retire("lane-a"); !errors.Is(err, impl.ErrLaneRetired) {
		t.Fatalf("repeated retire error = %v, want ErrLaneRetired", err)
	}
	openLane(t, index, "lane-b", 1, 20)
	if err := index.Retire("lane-b"); !errors.Is(err, impl.ErrTombstoneCap) {
		t.Fatalf("tombstone over capacity error = %v, want ErrTombstoneCap", err)
	}
	if index.Retired("lane-b") {
		t.Fatalf("Retired() = true after a rejected retire")
	}
	if got := index.PruneTombstones(0); got != 1 {
		t.Fatalf("PruneTombstones(0) = %d, want 1", got)
	}
	if err := index.Retire("lane-b"); err != nil {
		t.Fatalf("Retire after pruning failed: %v", err)
	}
}

// Export and load.

func TestExportLoadRoundTripRestoresIndex(t *testing.T) {
	index := newTestIndex()
	openLane(t, index, "lane-a", 1, 90)
	for i := 1; i <= 5; i++ {
		attachFrame(t, index, "lane-a", frameKey(i), int64(i*10))
	}
	commitMerge(t, index, "lane-a", 5, 3)
	openLane(t, index, "lane-b", 1, 40)
	attachFrame(t, index, "lane-b", "f-0099", 99)
	if err := index.Retire("lane-b"); err != nil {
		t.Fatalf("Retire failed: %v", err)
	}
	snapshot, err := index.ExportLedger()
	if err != nil {
		t.Fatalf("ExportLedger failed: %v", err)
	}
	restored := impl.NewFrameTimestampIndex(testFrameLimits())
	if err := restored.LoadLedger(snapshot); err != nil {
		t.Fatalf("LoadLedger failed: %v", err)
	}
	if got := restored.Limits(); got != testFrameLimits() {
		t.Fatalf("restored Limits() = %+v, want %+v", got, testFrameLimits())
	}
	if got := restored.Generation("lane-a"); got != 1 {
		t.Fatalf("restored Generation() = %d, want 1", got)
	}
	if view, ok := restored.Lane("lane-a"); !ok || view.Frames != 5 || view.Merged != 3 {
		t.Fatalf("restored Lane() = %+v/%v, want five frames and three merged", view, ok)
	}
	if frame, ok := restored.Frame("lane-a", frameKey(4)); !ok || frame.Merged || frame.Timestamp != 40 {
		t.Fatalf("restored Frame() = %+v/%v, want the pending frame at 40", frame, ok)
	}
	if frames := restored.Between("lane-a", 0, 100); len(frames) != 3 {
		t.Fatalf("restored Between() = %+v, want three merged frames", frames)
	}
	if merge, ok := restored.Merge("lane-a", 5); !ok || merge.First != 10 || merge.Last != 30 {
		t.Fatalf("restored Merge() = %+v/%v, want the batch from 10 to 30", merge, ok)
	}
	if tombstones := restored.Tombstones(); len(tombstones) != 1 || tombstones[0] != "lane-b" {
		t.Fatalf("restored Tombstones() = %+v, want [lane-b]", tombstones)
	}
	if stats := restored.Stats(); stats.Frames != 5 || stats.Merged != 3 || stats.Tombstones != 1 {
		t.Fatalf("restored stats = %+v, want five frames, three merged and one tombstone", stats)
	}
	attachFrame(t, restored, "lane-a", frameKey(6), 60)
	commitMerge(t, restored, "lane-a", 6, 3)
	if frames := restored.Between("lane-a", 0, 100); len(frames) != 5 {
		t.Fatalf("Between() after restore and merge = %+v, want five merged frames", frames)
	}
}

func TestLoadLedgerRejectsMalformedAndKeepsState(t *testing.T) {
	index := newTestIndex()
	openLane(t, index, "lane-a", 1, 60)
	attachFrame(t, index, "lane-a", "f-0001", 10)
	commitMerge(t, index, "lane-a", 1, 1)
	if err := index.LoadLedger(impl.FrameSnapshot{}); !errors.Is(err, impl.ErrBadSnapshot) {
		t.Fatalf("empty snapshot error = %v, want ErrBadSnapshot", err)
	}
	if frames := index.Between("lane-a", 0, 100); len(frames) != 1 {
		t.Fatalf("Between() after rejected load = %+v, want one merged frame", frames)
	}
	if _, ok := index.Frame("lane-a", "f-0001"); !ok {
		t.Fatalf("Frame() missing after rejected load")
	}
	if view, ok := index.Lane("lane-a"); !ok || view.Merged != 1 {
		t.Fatalf("Lane() = %+v/%v, want one merged frame", view, ok)
	}
	if got := len(index.LaneIDs()); got != 1 {
		t.Fatalf("len(LaneIDs()) after rejected load = %d, want 1", got)
	}
}

// Concurrency.

func TestConcurrentAttachDifferentFrames(t *testing.T) {
	index := newTestIndex()
	openLane(t, index, "lane-a", 1, 100)
	const workers = 8
	var wg sync.WaitGroup
	errs := make([]error, workers)
	wg.Add(workers)
	for i := 0; i < workers; i++ {
		go func(i int) {
			defer wg.Done()
			_, errs[i] = index.Attach("lane-a", frameKey(i+1), int64((i+1)*10))
		}(i)
	}
	wg.Wait()
	for i, err := range errs {
		if err != nil {
			t.Fatalf("frame %d failed: %v", i+1, err)
		}
	}
	if view, ok := index.Lane("lane-a"); !ok || view.Frames != workers {
		t.Fatalf("Lane() = %+v/%v, want %d frames", view, ok, workers)
	}
	if stats := index.Stats(); stats.Frames != workers {
		t.Fatalf("stats = %+v, want %d frames", stats, workers)
	}
	for i := 1; i <= workers; i++ {
		if _, ok := index.Frame("lane-a", frameKey(i)); !ok {
			t.Fatalf("frame %d missing from the index", i)
		}
	}
}

func frameKey(i int) string {
	return "f-000" + string(rune('0'+i))
}
