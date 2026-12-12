package task

import (
	"errors"
	"sync"
	"testing"

	impl "gsb/batch70-go-game-quest-marker-tombstone"
)

// Rejections.

func TestAttachRejectsDuplicateBatchAndBadCount(t *testing.T) {
	x := newTestIndex()
	openMarker(t, x, "marker-a", "quest-a", 5)
	attachBatch(t, x, "marker-a", 10, 1)
	if _, err := x.Attach("marker-a", 10, 1); !errors.Is(err, impl.ErrBatchExists) {
		t.Fatalf("duplicate staged batch error = %v, want ErrBatchExists", err)
	}
	commitMarker(t, x, "marker-a")
	if _, err := x.Attach("marker-a", 10, 1); !errors.Is(err, impl.ErrBatchExists) {
		t.Fatalf("duplicate committed batch error = %v, want ErrBatchExists", err)
	}
	if _, err := x.Attach("marker-a", 0, 1); !errors.Is(err, impl.ErrInvalidArgument) {
		t.Fatalf("zero batch number error = %v, want ErrInvalidArgument", err)
	}
	for _, count := range []int{0, -1, 10} {
		if _, err := x.Attach("marker-a", 11, count); !errors.Is(err, impl.ErrInvalidArgument) {
			t.Fatalf("count %d error = %v, want ErrInvalidArgument", count, err)
		}
	}
	if _, err := x.Attach("marker-missing", 12, 1); !errors.Is(err, impl.ErrMarkerNotFound) {
		t.Fatalf("unknown marker error = %v, want ErrMarkerNotFound", err)
	}
	if staged := x.StagedBatches("marker-a"); len(staged) != 0 {
		t.Fatalf("StagedBatches() = %+v, want none after the rejected batches", staged)
	}
	if stats := x.Stats(); stats.Rejected < 7 {
		t.Fatalf("stats = %+v, want at least seven rejections", stats)
	}
}

// Quotas.

func TestMarkerAndStagedCaps(t *testing.T) {
	limits := testQuestLimits()
	limits.MaxMarkers = 2
	limits.MaxStagedPerMarker = 2
	x := impl.NewQuestMarkerTombstoneIndex(limits)
	openMarker(t, x, "marker-a", "quest-a", 5)
	openMarker(t, x, "marker-b", "quest-a", 5)
	if _, err := x.Open("marker-c", "quest-a", 5); !errors.Is(err, impl.ErrMarkerCap) {
		t.Fatalf("marker over capacity error = %v, want ErrMarkerCap", err)
	}
	attachBatch(t, x, "marker-a", 10, 1)
	attachBatch(t, x, "marker-a", 11, 1)
	if _, err := x.Attach("marker-a", 12, 1); !errors.Is(err, impl.ErrStagedCap) {
		t.Fatalf("staged over capacity error = %v, want ErrStagedCap", err)
	}
	if staged := x.StagedBatches("marker-a"); len(staged) != 2 {
		t.Fatalf("StagedBatches() = %+v, want two staged batches", staged)
	}
	if stats := x.Stats(); stats.Markers != 2 || stats.Rejected < 2 {
		t.Fatalf("stats = %+v, want two markers and two rejections", stats)
	}
}

// Tombstones and compaction.

func TestPruneTombstonesAndCap(t *testing.T) {
	limits := testQuestLimits()
	limits.MaxTombstones = 2
	x := impl.NewQuestMarkerTombstoneIndex(limits)
	openMarker(t, x, "marker-a", "quest-a", 1)
	attachBatch(t, x, "marker-a", 1, 1)
	commitMarker(t, x, "marker-a")
	openMarker(t, x, "marker-b", "quest-b", 1)
	attachBatch(t, x, "marker-b", 2, 1)
	commitMarker(t, x, "marker-b")
	openMarker(t, x, "marker-c", "quest-c", 1)
	attachBatch(t, x, "marker-c", 3, 1)
	if _, err := x.Commit("marker-c"); !errors.Is(err, impl.ErrTombstoneCap) {
		t.Fatalf("tombstone over capacity error = %v, want ErrTombstoneCap", err)
	}
	if got := x.Remaining("marker-c"); got != 1 {
		t.Fatalf("Remaining(marker-c) = %d, want 1 after the rejected completion", got)
	}
	if got := x.PruneTombstones(1); got != 1 {
		t.Fatalf("PruneTombstones(1) = %d, want 1", got)
	}
	if tombstones := x.Tombstones(); len(tombstones) != 1 || tombstones[0] != "marker-b" {
		t.Fatalf("Tombstones() = %v, want [marker-b]", tombstones)
	}
	if _, ok := x.Tombstone("marker-a"); ok {
		t.Fatalf("Tombstone() still reports the pruned marker")
	}
	if got := x.PruneTombstones(0); got != 1 {
		t.Fatalf("PruneTombstones(0) = %d, want 1", got)
	}
	if got := len(x.Tombstones()); got != 0 {
		t.Fatalf("len(Tombstones()) = %d, want 0", got)
	}
	commitMarker(t, x, "marker-c")
	if tombstones := x.Tombstones(); len(tombstones) != 1 || tombstones[0] != "marker-c" {
		t.Fatalf("Tombstones() = %v, want [marker-c]", tombstones)
	}
	if stats := x.Stats(); stats.Completed != 3 || stats.Tombstones != 1 {
		t.Fatalf("stats = %+v, want three completed markers with one live tombstone", stats)
	}
}

func TestCompactTombstonesPreservesTotals(t *testing.T) {
	limits := testQuestLimits()
	limits.MaxTombstones = 8
	x := impl.NewQuestMarkerTombstoneIndex(limits)
	openMarker(t, x, "marker-a", "quest-shared", 2)
	attachBatch(t, x, "marker-a", 1, 2)
	commitMarker(t, x, "marker-a")
	openMarker(t, x, "marker-b", "quest-shared", 3)
	attachBatch(t, x, "marker-b", 2, 3)
	commitMarker(t, x, "marker-b")
	openMarker(t, x, "marker-c", "quest-shared", 1)
	attachBatch(t, x, "marker-c", 3, 1)
	commitMarker(t, x, "marker-c")
	openMarker(t, x, "marker-d", "quest-other", 2)
	attachBatch(t, x, "marker-d", 4, 2)
	commitMarker(t, x, "marker-d")
	if got := x.Stats().Completions; got != 8 {
		t.Fatalf("Stats().Completions = %d, want 8 before compaction", got)
	}
	if got := x.CompactTombstones(); got != 2 {
		t.Fatalf("CompactTombstones() = %d, want 2 folded records", got)
	}
	if tombstones := x.Tombstones(); len(tombstones) != 2 || tombstones[0] != "marker-c" || tombstones[1] != "marker-d" {
		t.Fatalf("Tombstones() = %v, want the newest record of each quest", tombstones)
	}
	if _, ok := x.Tombstone("marker-a"); ok {
		t.Fatalf("Tombstone(marker-a) still reports a folded record")
	}
	if _, ok := x.Tombstone("marker-b"); ok {
		t.Fatalf("Tombstone(marker-b) still reports a folded record")
	}
	record, ok := x.Tombstone("marker-c")
	if !ok || record.Completions != 1 || record.Folded != 2 || record.FoldedCompletions != 5 {
		t.Fatalf("Tombstone(marker-c) = %+v/%v, want two folded records holding five completions", record, ok)
	}
	other, ok := x.Tombstone("marker-d")
	if !ok || other.Folded != 0 || other.FoldedCompletions != 0 {
		t.Fatalf("Tombstone(marker-d) = %+v/%v, want an unfolded record", other, ok)
	}
	stats := x.Stats()
	if stats.Completions != 8 || stats.Folded != 2 || stats.FoldedCompletions != 5 || stats.Tombstones != 2 {
		t.Fatalf("stats = %+v, want folded totals preserved", stats)
	}
	if retained := record.Completions + record.FoldedCompletions + other.Completions; retained != stats.Completions {
		t.Fatalf("retained completions = %d, want %d", retained, stats.Completions)
	}
	if got := x.CompactTombstones(); got != 0 {
		t.Fatalf("second CompactTombstones() = %d, want 0", got)
	}
}

// Export and load.

func TestExportLoadRestoresBatchesAndTombstones(t *testing.T) {
	x := newTestIndex()
	openMarker(t, x, "marker-a", "quest-a", 3)
	attachBatch(t, x, "marker-a", 10, 2)
	commitMarker(t, x, "marker-a")
	attachBatch(t, x, "marker-a", 11, 1)
	openMarker(t, x, "marker-b", "quest-b", 1)
	attachBatch(t, x, "marker-b", 20, 1)
	commitMarker(t, x, "marker-b")
	snapshot, err := x.ExportLedger()
	if err != nil {
		t.Fatalf("ExportLedger failed: %v", err)
	}
	restored := impl.NewQuestMarkerTombstoneIndex(testQuestLimits())
	if err := restored.LoadLedger(snapshot); err != nil {
		t.Fatalf("LoadLedger failed: %v", err)
	}
	if got := restored.Limits(); got != testQuestLimits() {
		t.Fatalf("restored Limits() = %+v, want %+v", got, testQuestLimits())
	}
	if got := restored.Remaining("marker-a"); got != 1 {
		t.Fatalf("restored Remaining(marker-a) = %d, want 1", got)
	}
	if got := restored.Completions("marker-a"); got != 2 {
		t.Fatalf("restored Completions(marker-a) = %d, want 2", got)
	}
	staged := restored.StagedBatches("marker-a")
	if len(staged) != 1 || staged[0].Batch != 11 || staged[0].Count != 1 {
		t.Fatalf("restored StagedBatches() = %+v, want the pending batch 11", staged)
	}
	if !restored.Completed("marker-b") {
		t.Fatalf("restored Completed(marker-b) = false, want true")
	}
	if tombstones := restored.Tombstones(); len(tombstones) != 1 || tombstones[0] != "marker-b" {
		t.Fatalf("restored Tombstones() = %v, want [marker-b]", tombstones)
	}
	if record, ok := restored.Tombstone("marker-b"); !ok || record.Completions != 1 || record.Batches != 1 {
		t.Fatalf("restored Tombstone() = %+v/%v, want the completion record", record, ok)
	}
	if restored.Stats() != x.Stats() {
		t.Fatalf("restored stats = %+v, want %+v", restored.Stats(), x.Stats())
	}
	commitMarker(t, restored, "marker-a")
	if !restored.Completed("marker-a") {
		t.Fatalf("Completed(marker-a) after the restored commit = false, want true")
	}
	if tombstones := restored.Tombstones(); len(tombstones) != 2 {
		t.Fatalf("restored Tombstones() = %v, want two records", tombstones)
	}
	if err := restored.LoadLedger(impl.QuestSnapshot{}); !errors.Is(err, impl.ErrBadSnapshot) {
		t.Fatalf("empty snapshot error = %v, want ErrBadSnapshot", err)
	}
	if !restored.Completed("marker-a") {
		t.Fatalf("Completed(marker-a) after the rejected load = false, want true")
	}
	if got := len(restored.Tombstones()); got != 2 {
		t.Fatalf("len(Tombstones()) after the rejected load = %d, want 2", got)
	}
}

// Concurrency.

func TestConcurrentDistinctBatchesAllCommitted(t *testing.T) {
	limits := testQuestLimits()
	limits.MaxMarkers = 32
	limits.MaxStagedPerMarker = 4
	limits.MaxCompletions = 2
	limits.MaxTombstones = 32
	limits.MaxProbeCompares = 40
	x := impl.NewQuestMarkerTombstoneIndex(limits)
	const workers = 8
	for i := 0; i < workers; i++ {
		openMarker(t, x, "marker-"+string(rune('a'+i)), "quest-shared", 1)
	}
	var wg sync.WaitGroup
	errs := make([]error, workers)
	wg.Add(workers)
	for i := 0; i < workers; i++ {
		go func(i int) {
			defer wg.Done()
			markerID := "marker-" + string(rune('a'+i))
			if _, err := x.Attach(markerID, uint64(i+1), 1); err != nil {
				errs[i] = err
				return
			}
			_, errs[i] = x.Commit(markerID)
		}(i)
	}
	wg.Wait()
	for i, err := range errs {
		if err != nil {
			t.Fatalf("marker %d failed: %v", i, err)
		}
	}
	if ids := x.MarkerIDs(); len(ids) != 0 {
		t.Fatalf("MarkerIDs() = %v, want no active marker", ids)
	}
	if stats := x.Stats(); stats.Committed != workers || stats.Completed != workers || stats.Completions != workers || stats.Batches != workers || stats.Tombstones != workers {
		t.Fatalf("stats = %+v, want %d completed markers", stats, workers)
	}
	if got := len(x.Tombstones()); got != workers {
		t.Fatalf("len(Tombstones()) = %d, want %d", got, workers)
	}
}
