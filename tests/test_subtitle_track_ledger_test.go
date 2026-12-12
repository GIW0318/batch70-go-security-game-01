package task

import (
	"errors"
	"sync"
	"testing"

	impl "gsb/batch70-go-game-subtitle-track-ledger"
)

func testTrackLimits() impl.TrackLimits {
	return impl.TrackLimits{
		MaxTracks:           8,
		MaxCuesPerTrack:     4,
		MaxTimelineFrames:   2400,
		MaxShiftMagnitude:   500,
		MaxOutstandingShift: 16,
		MaxTombstones:       8,
	}
}

func newTestLedger() *impl.SubtitleTrackLedger {
	return impl.NewSubtitleTrackLedger(testTrackLimits())
}

func openTrack(t *testing.T, ledger *impl.SubtitleTrackLedger, id string, generation uint64, capacity int) impl.TrackView {
	t.Helper()
	view, err := ledger.Open(id, generation, capacity)
	if err != nil {
		t.Fatalf("Open(%q, %d, %d) failed: %v", id, generation, capacity, err)
	}
	return view
}

func attachCue(t *testing.T, ledger *impl.SubtitleTrackLedger, id, cue string, start, length int) impl.CueView {
	t.Helper()
	view, err := ledger.Attach(id, cue, start, length)
	if err != nil {
		t.Fatalf("Attach(%q, %q, %d, %d) failed: %v", id, cue, start, length, err)
	}
	return view
}

func commitShift(t *testing.T, ledger *impl.SubtitleTrackLedger, id string, batch uint64, delta int) impl.ShiftView {
	t.Helper()
	sealed, err := ledger.Commit(id, batch, delta)
	if err != nil {
		t.Fatalf("Commit(%q, %d, %d) failed: %v", id, batch, delta, err)
	}
	return sealed
}

// Construction and limits.

func TestNewLedgerStartsEmptyAndOpensTrack(t *testing.T) {
	ledger := newTestLedger()
	if got := len(ledger.TrackIDs()); got != 0 {
		t.Fatalf("len(TrackIDs()) = %d, want 0", got)
	}
	if got := ledger.Used("track-a"); got != 0 {
		t.Fatalf("Used() = %d, want 0", got)
	}
	view := openTrack(t, ledger, "track-a", 1, 1200)
	if view.ID != "track-a" || view.Generation != 1 || view.Capacity != 1200 || view.Cues != 0 || view.Used != 0 || view.Offset != 0 || view.Retired {
		t.Fatalf("track view = %+v, want generation 1 with a capacity of 1200", view)
	}
	if got := ledger.Offset("track-a"); got != 0 {
		t.Fatalf("Offset() = %d, want 0", got)
	}
	if stats := ledger.Stats(); stats.Tracks != 1 || stats.Cues != 0 || stats.Shifted != 0 {
		t.Fatalf("stats = %+v, want one track without cues", stats)
	}
}

func TestApplyLimitsReplacesAndRejectsInvalid(t *testing.T) {
	ledger := newTestLedger()
	limits := impl.TrackLimits{
		MaxTracks:           3,
		MaxCuesPerTrack:     2,
		MaxTimelineFrames:   600,
		MaxShiftMagnitude:   120,
		MaxOutstandingShift: 4,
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
	cases := []impl.TrackLimits{
		{MaxTracks: 0, MaxCuesPerTrack: 2, MaxTimelineFrames: 600, MaxShiftMagnitude: 120, MaxOutstandingShift: 4, MaxTombstones: 2},
		{MaxTracks: 3, MaxCuesPerTrack: 0, MaxTimelineFrames: 600, MaxShiftMagnitude: 120, MaxOutstandingShift: 4, MaxTombstones: 2},
		{MaxTracks: 3, MaxCuesPerTrack: 2, MaxTimelineFrames: 0, MaxShiftMagnitude: 120, MaxOutstandingShift: 4, MaxTombstones: 2},
		{MaxTracks: 3, MaxCuesPerTrack: 2, MaxTimelineFrames: 600, MaxShiftMagnitude: 0, MaxOutstandingShift: 4, MaxTombstones: 2},
		{MaxTracks: 3, MaxCuesPerTrack: 2, MaxTimelineFrames: 600, MaxShiftMagnitude: 120, MaxOutstandingShift: 0, MaxTombstones: 2},
		{MaxTracks: 3, MaxCuesPerTrack: 2, MaxTimelineFrames: 600, MaxShiftMagnitude: 120, MaxOutstandingShift: 4, MaxTombstones: 0},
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

func TestOpenRegistersTrackGeneration(t *testing.T) {
	ledger := newTestLedger()
	view := openTrack(t, ledger, "track-a", 1, 1800)
	if view.ID != "track-a" || view.Generation != 1 || view.Capacity != 1800 || view.Cues != 0 || view.Used != 0 || view.Offset != 0 || view.Retired {
		t.Fatalf("track view = %+v, want generation 1 with a capacity of 1800", view)
	}
	if stored, ok := ledger.Track("track-a"); !ok || stored.Capacity != 1800 || stored.Generation != 1 {
		t.Fatalf("Track() = %+v/%v, want the registered track", stored, ok)
	}
	if stats := ledger.Stats(); stats.Tracks != 1 || stats.Cues != 0 || stats.Used != 0 {
		t.Fatalf("stats = %+v, want one track without cues", stats)
	}
}

func TestAttachMergesCuesIntoTimeline(t *testing.T) {
	ledger := newTestLedger()
	openTrack(t, ledger, "track-a", 1, 1200)
	first := attachCue(t, ledger, "track-a", "cue-1", 100, 250)
	if first.Track != "track-a" || first.Cue != "cue-1" || first.Start != 100 || first.Length != 250 || first.Generation != 1 {
		t.Fatalf("cue = %+v, want cue-1 at 100 with a length of 250", first)
	}
	attachCue(t, ledger, "track-a", "cue-2", 400, 100)
	if got := ledger.Used("track-a"); got != 350 {
		t.Fatalf("Used() = %d, want 350", got)
	}
	if stored, ok := ledger.Cue("track-a", "cue-1"); !ok || stored.Start != 100 || stored.Length != 250 {
		t.Fatalf("Cue() = %+v/%v, want the first cue", stored, ok)
	}
	if cues := ledger.Cues("track-a"); len(cues) != 2 || cues[1].Cue != "cue-2" {
		t.Fatalf("Cues() = %+v, want two merged cues", cues)
	}
	if track, ok := ledger.Track("track-a"); !ok || track.Cues != 2 || track.Used != 350 {
		t.Fatalf("Track() = %+v/%v, want two cues holding 350 frames", track, ok)
	}
	if stats := ledger.Stats(); stats.Cues != 2 || stats.Used != 350 {
		t.Fatalf("stats = %+v, want two cues holding 350 frames", stats)
	}
}

func TestCommitSealsShiftAndMovesCues(t *testing.T) {
	ledger := newTestLedger()
	openTrack(t, ledger, "track-a", 1, 1200)
	attachCue(t, ledger, "track-a", "cue-1", 100, 200)
	first := commitShift(t, ledger, "track-a", 7, 120)
	if first.Track != "track-a" || first.Batch != 7 || first.Delta != 120 || first.Applied != 1 || first.Generation != 1 {
		t.Fatalf("shift = %+v, want batch 7 moving one cue by 120", first)
	}
	if cue, ok := ledger.Cue("track-a", "cue-1"); !ok || cue.Start != 220 {
		t.Fatalf("Cue() after the shift = %+v/%v, want a start of 220", cue, ok)
	}
	if got := ledger.Offset("track-a"); got != 120 {
		t.Fatalf("Offset() = %d, want 120", got)
	}
	if got := ledger.Outstanding("track-a"); got != 1 {
		t.Fatalf("Outstanding() = %d, want 1", got)
	}
	commitShift(t, ledger, "track-a", 8, -40)
	if cue, ok := ledger.Cue("track-a", "cue-1"); !ok || cue.Start != 180 {
		t.Fatalf("Cue() after the second shift = %+v/%v, want a start of 180", cue, ok)
	}
	if got := ledger.Offset("track-a"); got != 80 {
		t.Fatalf("Offset() = %d, want 80", got)
	}
	if stats := ledger.Stats(); stats.Shifted != 2 || stats.Used != 200 {
		t.Fatalf("stats = %+v, want two shifts holding 200 frames", stats)
	}
}

func TestRollbackRestoresOriginalTiming(t *testing.T) {
	ledger := newTestLedger()
	openTrack(t, ledger, "track-a", 1, 900)
	attachCue(t, ledger, "track-a", "cue-1", 80, 120)
	commitShift(t, ledger, "track-a", 4, 150)
	if err := ledger.Rollback("track-a", 4); err != nil {
		t.Fatalf("Rollback failed: %v", err)
	}
	if cue, ok := ledger.Cue("track-a", "cue-1"); !ok || cue.Start != 80 {
		t.Fatalf("Cue() after the rollback = %+v/%v, want the original start of 80", cue, ok)
	}
	if got := ledger.Offset("track-a"); got != 0 {
		t.Fatalf("Offset() = %d, want 0", got)
	}
	if got := ledger.Outstanding("track-a"); got != 0 {
		t.Fatalf("Outstanding() = %d, want 0", got)
	}
	if stats := ledger.Stats(); stats.RolledBack != 1 || stats.Shifted != 1 {
		t.Fatalf("stats = %+v, want one rollback after one shift", stats)
	}
}

func TestOpenNextGenerationClearsTimelineAndBatches(t *testing.T) {
	ledger := newTestLedger()
	openTrack(t, ledger, "track-a", 1, 1200)
	attachCue(t, ledger, "track-a", "cue-1", 100, 200)
	attachCue(t, ledger, "track-a", "cue-2", 500, 100)
	commitShift(t, ledger, "track-a", 1, 60)
	next := openTrack(t, ledger, "track-a", 2, 1500)
	if next.Generation != 2 || next.Capacity != 1500 || next.Cues != 0 || next.Used != 0 || next.Offset != 0 {
		t.Fatalf("track view = %+v, want a clean generation 2 with a capacity of 1500", next)
	}
	if _, ok := ledger.Cue("track-a", "cue-1"); ok {
		t.Fatalf("Cue() still reports a cue of the old generation")
	}
	if got := ledger.Outstanding("track-a"); got != 0 {
		t.Fatalf("Outstanding() after the switch = %d, want 0", got)
	}
	if got := ledger.Offset("track-a"); got != 0 {
		t.Fatalf("Offset() after the switch = %d, want 0", got)
	}
	attachCue(t, ledger, "track-a", "cue-3", 40, 160)
	if got := ledger.Used("track-a"); got != 160 {
		t.Fatalf("Used() = %d, want 160 after the switch", got)
	}
}

func TestRetireWritesTombstoneAndPrune(t *testing.T) {
	ledger := newTestLedger()
	openTrack(t, ledger, "track-a", 1, 600)
	attachCue(t, ledger, "track-a", "cue-1", 20, 100)
	commitShift(t, ledger, "track-a", 1, 30)
	if err := ledger.Retire("track-a"); !errors.Is(err, impl.ErrTrackBusy) {
		t.Fatalf("retire with sealed batches error = %v, want ErrTrackBusy", err)
	}
	if err := ledger.Rollback("track-a", 1); err != nil {
		t.Fatalf("Rollback failed: %v", err)
	}
	if err := ledger.Retire("track-a"); err != nil {
		t.Fatalf("Retire failed: %v", err)
	}
	if !ledger.Retired("track-a") {
		t.Fatalf("Retired() = false, want true")
	}
	if view, ok := ledger.Track("track-a"); !ok || !view.Retired {
		t.Fatalf("Track() = %+v/%v, want a retired track", view, ok)
	}
	tombstone, ok := ledger.Tombstone("track-a")
	if !ok || tombstone.ID != "track-a" || tombstone.Generation != 1 || tombstone.Cues != 1 || tombstone.Used != 100 {
		t.Fatalf("Tombstone() = %+v/%v, want the retired cue to be recorded", tombstone, ok)
	}
	if _, err := ledger.Attach("track-a", "cue-9", 0, 10); !errors.Is(err, impl.ErrTrackRetired) {
		t.Fatalf("attach after retire error = %v, want ErrTrackRetired", err)
	}
	if _, err := ledger.Commit("track-a", 2, 10); !errors.Is(err, impl.ErrTrackRetired) {
		t.Fatalf("commit after retire error = %v, want ErrTrackRetired", err)
	}
	for _, id := range []string{"track-b", "track-c"} {
		openTrack(t, ledger, id, 1, 300)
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
	if _, ok := ledger.Tombstone("track-a"); ok {
		t.Fatalf("Tombstone() still reports the pruned track")
	}
	if got := ledger.PruneTombstones(0); got != 2 {
		t.Fatalf("PruneTombstones(0) = %d, want 2", got)
	}
}

// Rejections.

func TestOpenRejectsStaleAndDuplicateGeneration(t *testing.T) {
	ledger := newTestLedger()
	openTrack(t, ledger, "track-a", 1, 900)
	if _, err := ledger.Open("track-a", 1, 900); !errors.Is(err, impl.ErrTrackExists) {
		t.Fatalf("duplicate generation error = %v, want ErrTrackExists", err)
	}
	if _, err := ledger.Open("track-a", 0, 900); !errors.Is(err, impl.ErrInvalidArgument) {
		t.Fatalf("zero generation error = %v, want ErrInvalidArgument", err)
	}
	next := openTrack(t, ledger, "track-a", 2, 1000)
	if next.Generation != 2 {
		t.Fatalf("next generation = %d, want 2", next.Generation)
	}
	if _, err := ledger.Open("track-a", 1, 900); !errors.Is(err, impl.ErrStaleGeneration) {
		t.Fatalf("stale generation error = %v, want ErrStaleGeneration", err)
	}
}

func TestAttachRejectsDuplicateCueAndBadRange(t *testing.T) {
	ledger := newTestLedger()
	openTrack(t, ledger, "track-a", 1, 1200)
	attachCue(t, ledger, "track-a", "cue-1", 10, 100)
	if _, err := ledger.Attach("track-a", "cue-1", 100, 50); !errors.Is(err, impl.ErrCueExists) {
		t.Fatalf("duplicate cue error = %v, want ErrCueExists", err)
	}
	if _, err := ledger.Attach("track-a", "cue-2", 20, 0); !errors.Is(err, impl.ErrInvalidArgument) {
		t.Fatalf("zero length error = %v, want ErrInvalidArgument", err)
	}
	if _, err := ledger.Attach("track-a", "cue-2", -1, 40); !errors.Is(err, impl.ErrInvalidArgument) {
		t.Fatalf("negative start error = %v, want ErrInvalidArgument", err)
	}
	if _, err := ledger.Attach("track-a", "cue-2", 1150, 100); !errors.Is(err, impl.ErrCueOutOfTimeline) {
		t.Fatalf("cue beyond the timeline error = %v, want ErrCueOutOfTimeline", err)
	}
	if _, err := ledger.Attach("track-missing", "cue-1", 0, 10); !errors.Is(err, impl.ErrTrackNotFound) {
		t.Fatalf("unknown track error = %v, want ErrTrackNotFound", err)
	}
	if cues := ledger.Cues("track-a"); len(cues) != 1 {
		t.Fatalf("Cues() = %+v, want one cue", cues)
	}
}

func TestCommitRejectsDuplicateBatchAndExcessShift(t *testing.T) {
	ledger := newTestLedger()
	openTrack(t, ledger, "track-a", 1, 300)
	attachCue(t, ledger, "track-a", "cue-1", 20, 50)
	commitShift(t, ledger, "track-a", 1, 100)
	if _, err := ledger.Commit("track-a", 1, 10); !errors.Is(err, impl.ErrBatchExists) {
		t.Fatalf("duplicate batch error = %v, want ErrBatchExists", err)
	}
	if _, err := ledger.Commit("track-a", 2, 200); !errors.Is(err, impl.ErrTimelineOverflow) {
		t.Fatalf("overflowing shift error = %v, want ErrTimelineOverflow", err)
	}
	if _, err := ledger.Commit("track-a", 3, 501); !errors.Is(err, impl.ErrBatchTooLarge) {
		t.Fatalf("oversized shift error = %v, want ErrBatchTooLarge", err)
	}
	if _, err := ledger.Commit("track-missing", 4, 10); !errors.Is(err, impl.ErrTrackNotFound) {
		t.Fatalf("unknown track error = %v, want ErrTrackNotFound", err)
	}
	if got := ledger.Offset("track-a"); got != 100 {
		t.Fatalf("Offset() after rejections = %d, want 100", got)
	}
	if cue, ok := ledger.Cue("track-a", "cue-1"); !ok || cue.Start != 120 {
		t.Fatalf("Cue() after rejections = %+v/%v, want a start of 120", cue, ok)
	}
	if stats := ledger.Stats(); stats.Rejected == 0 || stats.Shifted != 1 {
		t.Fatalf("stats = %+v, want one shift and recorded rejections", stats)
	}
}

// Quotas.

func TestTrackQuotaRejectsExtraTrack(t *testing.T) {
	limits := testTrackLimits()
	limits.MaxTracks = 2
	ledger := impl.NewSubtitleTrackLedger(limits)
	openTrack(t, ledger, "track-a", 1, 200)
	openTrack(t, ledger, "track-b", 1, 200)
	if _, err := ledger.Open("track-c", 1, 200); !errors.Is(err, impl.ErrTrackCap) {
		t.Fatalf("track over capacity error = %v, want ErrTrackCap", err)
	}
	if got := len(ledger.TrackIDs()); got != 2 {
		t.Fatalf("len(TrackIDs()) = %d, want 2", got)
	}
}

func TestCueAndBatchQuotaRejectsExtra(t *testing.T) {
	limits := testTrackLimits()
	limits.MaxCuesPerTrack = 2
	limits.MaxOutstandingShift = 2
	ledger := impl.NewSubtitleTrackLedger(limits)
	openTrack(t, ledger, "track-a", 1, 1200)
	attachCue(t, ledger, "track-a", "cue-1", 0, 10)
	attachCue(t, ledger, "track-a", "cue-2", 20, 10)
	if _, err := ledger.Attach("track-a", "cue-3", 40, 10); !errors.Is(err, impl.ErrCueCap) {
		t.Fatalf("cue over capacity error = %v, want ErrCueCap", err)
	}
	commitShift(t, ledger, "track-a", 1, 5)
	commitShift(t, ledger, "track-a", 2, 5)
	if _, err := ledger.Commit("track-a", 3, 5); !errors.Is(err, impl.ErrBatchCap) {
		t.Fatalf("batch over capacity error = %v, want ErrBatchCap", err)
	}
	if got := ledger.Outstanding("track-a"); got != 2 {
		t.Fatalf("Outstanding() = %d, want 2", got)
	}
}

// Export and load.

func TestExportLoadRoundTripRestoresLedger(t *testing.T) {
	ledger := newTestLedger()
	openTrack(t, ledger, "track-a", 1, 800)
	attachCue(t, ledger, "track-a", "cue-1", 100, 200)
	commitShift(t, ledger, "track-a", 5, 50)
	openTrack(t, ledger, "track-b", 1, 400)
	attachCue(t, ledger, "track-b", "cue-2", 0, 40)
	commitShift(t, ledger, "track-b", 6, 10)
	if err := ledger.Rollback("track-b", 6); err != nil {
		t.Fatalf("Rollback failed: %v", err)
	}
	if err := ledger.Retire("track-b"); err != nil {
		t.Fatalf("Retire failed: %v", err)
	}
	snapshot, err := ledger.ExportLedger()
	if err != nil {
		t.Fatalf("ExportLedger failed: %v", err)
	}
	restored := impl.NewSubtitleTrackLedger(testTrackLimits())
	if err := restored.LoadLedger(snapshot); err != nil {
		t.Fatalf("LoadLedger failed: %v", err)
	}
	if got := restored.Limits(); got != testTrackLimits() {
		t.Fatalf("restored Limits() = %+v, want %+v", got, testTrackLimits())
	}
	if track, ok := restored.Track("track-a"); !ok || track.Generation != 1 || track.Cues != 1 || track.Used != 200 || track.Offset != 50 {
		t.Fatalf("restored Track() = %+v/%v, want one cue with an offset of 50", track, ok)
	}
	if cue, ok := restored.Cue("track-a", "cue-1"); !ok || cue.Start != 150 {
		t.Fatalf("restored Cue() = %+v/%v, want a start of 150", cue, ok)
	}
	if got := restored.Outstanding("track-a"); got != 1 {
		t.Fatalf("restored Outstanding() = %d, want 1", got)
	}
	if tombstones := restored.Tombstones(); len(tombstones) != 1 || tombstones[0] != "track-b" {
		t.Fatalf("restored Tombstones() = %+v, want [track-b]", tombstones)
	}
	commitShift(t, restored, "track-a", 7, 20)
	if got := restored.Offset("track-a"); got != 70 {
		t.Fatalf("Offset() after restore and commit = %d, want 70", got)
	}
}

func TestLoadLedgerRejectsMalformedAndKeepsState(t *testing.T) {
	ledger := newTestLedger()
	openTrack(t, ledger, "track-a", 1, 500)
	attachCue(t, ledger, "track-a", "cue-1", 10, 60)
	commitShift(t, ledger, "track-a", 1, 25)
	if err := ledger.LoadLedger(impl.TrackSnapshot{}); !errors.Is(err, impl.ErrBadSnapshot) {
		t.Fatalf("empty snapshot error = %v, want ErrBadSnapshot", err)
	}
	if got := ledger.Offset("track-a"); got != 25 {
		t.Fatalf("Offset() after rejected load = %d, want 25", got)
	}
	if cue, ok := ledger.Cue("track-a", "cue-1"); !ok || cue.Start != 35 {
		t.Fatalf("Cue() after rejected load = %+v/%v, want a start of 35", cue, ok)
	}
	if got := len(ledger.TrackIDs()); got != 1 {
		t.Fatalf("len(TrackIDs()) after rejected load = %d, want 1", got)
	}
}

// Concurrency.

func TestConcurrentAttachDifferentCues(t *testing.T) {
	limits := testTrackLimits()
	limits.MaxCuesPerTrack = 8
	ledger := impl.NewSubtitleTrackLedger(limits)
	openTrack(t, ledger, "track-a", 1, 2400)
	const workers = 8
	var wg sync.WaitGroup
	errs := make([]error, workers)
	wg.Add(workers)
	for i := 0; i < workers; i++ {
		go func(i int) {
			defer wg.Done()
			_, errs[i] = ledger.Attach("track-a", "cue-"+string(rune('a'+i)), i*10, 5)
		}(i)
	}
	wg.Wait()
	for i, err := range errs {
		if err != nil {
			t.Fatalf("cue %d failed: %v", i, err)
		}
	}
	if got := ledger.Used("track-a"); got != workers*5 {
		t.Fatalf("Used() = %d, want %d", got, workers*5)
	}
	if cues := ledger.Cues("track-a"); len(cues) != workers {
		t.Fatalf("Cues() = %+v, want %d cues", cues, workers)
	}
	if stats := ledger.Stats(); stats.Cues != workers {
		t.Fatalf("stats = %+v, want %d cues", stats, workers)
	}
}

func TestConcurrentCommitDifferentBatches(t *testing.T) {
	ledger := newTestLedger()
	openTrack(t, ledger, "track-a", 1, 1200)
	attachCue(t, ledger, "track-a", "cue-1", 100, 100)
	const workers = 8
	var wg sync.WaitGroup
	errs := make([]error, workers)
	wg.Add(workers)
	for i := 0; i < workers; i++ {
		go func(i int) {
			defer wg.Done()
			_, errs[i] = ledger.Commit("track-a", uint64(i+1), i+1)
		}(i)
	}
	wg.Wait()
	for i, err := range errs {
		if err != nil {
			t.Fatalf("batch %d failed: %v", i, err)
		}
	}
	if got := ledger.Offset("track-a"); got != 36 {
		t.Fatalf("Offset() = %d, want 36", got)
	}
	if got := ledger.Outstanding("track-a"); got != workers {
		t.Fatalf("Outstanding() = %d, want %d", got, workers)
	}
	if cue, ok := ledger.Cue("track-a", "cue-1"); !ok || cue.Start != 136 {
		t.Fatalf("Cue() = %+v/%v, want a start of 136", cue, ok)
	}
}
