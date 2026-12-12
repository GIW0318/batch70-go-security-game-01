package task

import (
	"errors"
	"fmt"
	"sync"
	"testing"

	impl "gsb/batch70-go-game-spline-track-stream"
)

func testLimits() impl.Limits {
	return impl.Limits{
		MaxTracks:           8,
		MaxPointsPerTrack:   64,
		MaxSegmentsPerTrack: 16,
		MaxSegmentsTotal:    64,
		MaxCachedBytes:      1 << 20,
	}
}

func newTestBook() *impl.SplineTrackBook {
	return impl.NewSplineTrackBook(testLimits())
}

func openTrack(t *testing.T, book *impl.SplineTrackBook, id string, generation uint64, points int) impl.TrackView {
	t.Helper()
	view, err := book.Open(id, generation, points)
	if err != nil {
		t.Fatalf("Open(%q, %d, %d) failed: %v", id, generation, points, err)
	}
	return view
}

func attachRange(t *testing.T, book *impl.SplineTrackBook, id string, points int) {
	t.Helper()
	for i := 0; i < points; i++ {
		if _, err := book.Attach(id, i, impl.Vec3{X: float64(i), Y: float64(i) * 2, Z: float64(i) * 3}); err != nil {
			t.Fatalf("Attach(%q, %d) failed: %v", id, i, err)
		}
	}
}

// Construction and limits.

func TestNewBookStartsEmptyAndAcceptsTrack(t *testing.T) {
	book := newTestBook()
	if got := book.Tracks(); got != 0 {
		t.Fatalf("Tracks() = %d, want 0", got)
	}
	if got := book.Segments(); got != 0 {
		t.Fatalf("Segments() = %d, want 0", got)
	}
	view := openTrack(t, book, "track-a", 1, 8)
	if view.ID != "track-a" || view.Generation != 1 || view.Points != 8 || view.Cached != 0 || view.Retired {
		t.Fatalf("track view = %+v, want generation 1 with 8 points", view)
	}
	if got := book.Tracks(); got != 1 {
		t.Fatalf("Tracks() = %d, want 1", got)
	}
}

func TestApplyLimitsReplacesAndReportsLimits(t *testing.T) {
	book := newTestBook()
	limits := impl.Limits{
		MaxTracks:           3,
		MaxPointsPerTrack:   12,
		MaxSegmentsPerTrack: 4,
		MaxSegmentsTotal:    9,
		MaxCachedBytes:      4096,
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
	for i := 0; i < 3; i++ {
		openTrack(t, book, fmt.Sprintf("track-%d", i), 1, 4)
	}
	if got := book.Tracks(); got != 3 {
		t.Fatalf("Tracks() = %d, want 3", got)
	}
}

func TestApplyLimitsRejectsInvalidAndKeepsOld(t *testing.T) {
	book := newTestBook()
	cases := []impl.Limits{
		{MaxTracks: 0, MaxPointsPerTrack: 8, MaxSegmentsPerTrack: 4, MaxSegmentsTotal: 8, MaxCachedBytes: 1024},
		{MaxTracks: 4, MaxPointsPerTrack: 0, MaxSegmentsPerTrack: 4, MaxSegmentsTotal: 8, MaxCachedBytes: 1024},
		{MaxTracks: 4, MaxPointsPerTrack: 8, MaxSegmentsPerTrack: 0, MaxSegmentsTotal: 8, MaxCachedBytes: 1024},
		{MaxTracks: 4, MaxPointsPerTrack: 8, MaxSegmentsPerTrack: 4, MaxSegmentsTotal: 0, MaxCachedBytes: 1024},
		{MaxTracks: 4, MaxPointsPerTrack: 8, MaxSegmentsPerTrack: 4, MaxSegmentsTotal: 8, MaxCachedBytes: 0},
	}
	for i, limits := range cases {
		if _, err := book.ApplyLimits(limits); !errors.Is(err, impl.ErrInvalidArgument) {
			t.Fatalf("case %d: ApplyLimits error = %v, want ErrInvalidArgument", i, err)
		}
	}
	if got := book.Limits(); got != testLimits() {
		t.Fatalf("Limits() = %+v, want the original bounds", got)
	}
}

// Main lifecycle.

func TestOpenRegistersTrackWithGeneration(t *testing.T) {
	book := newTestBook()
	view := openTrack(t, book, "track-a", 1, 6)
	if view.ID != "track-a" || view.Generation != 1 || view.Points != 6 || view.Cached != 0 || view.Retired {
		t.Fatalf("track view = %+v, want generation 1 with 6 points", view)
	}
	if got := book.Generation("track-a"); got != 1 {
		t.Fatalf("Generation() = %d, want 1", got)
	}
	if got := book.Tracks(); got != 1 {
		t.Fatalf("Tracks() = %d, want 1", got)
	}
	if stats := book.Stats(); stats.Tracks != 1 || stats.Segments != 0 || stats.Points != 0 {
		t.Fatalf("stats = %+v, want one empty track", stats)
	}
}

func TestAttachStoresControlPoints(t *testing.T) {
	book := newTestBook()
	openTrack(t, book, "track-a", 1, 4)
	attachRange(t, book, "track-a", 4)
	point, ok := book.Point("track-a", 2)
	if !ok || point.Index != 2 || point.Generation != 1 || point.Position != (impl.Vec3{X: 2, Y: 4, Z: 6}) {
		t.Fatalf("point = %+v/%v, want the third control point of generation 1", point, ok)
	}
	if got := book.Points("track-a"); got != 4 {
		t.Fatalf("Points() = %d, want 4", got)
	}
	if stats := book.Stats(); stats.Points != 4 {
		t.Fatalf("stats = %+v, want four control points", stats)
	}
}

func TestCommitCachesSegmentAndStats(t *testing.T) {
	book := newTestBook()
	openTrack(t, book, "track-a", 1, 6)
	attachRange(t, book, "track-a", 6)
	segment, err := book.Commit("track-a", 1, 3)
	if err != nil {
		t.Fatalf("Commit failed: %v", err)
	}
	if segment.Track != "track-a" || segment.Index != 1 || segment.Span != 3 || segment.Points != 6 || segment.Generation != 1 || segment.CachedBytes <= 0 {
		t.Fatalf("segment = %+v, want a three-point segment of generation 1", segment)
	}
	if cached, ok := book.Segment("track-a", 1); !ok || cached.Span != 3 {
		t.Fatalf("Segment() = %+v/%v, want the cached segment", cached, ok)
	}
	if got := book.Segments(); got != 1 {
		t.Fatalf("Segments() = %d, want 1", got)
	}
	if got := book.CachedBytes(); got <= 0 {
		t.Fatalf("CachedBytes() = %d, want a positive byte count", got)
	}
	if stats := book.Stats(); stats.Committed != 1 || stats.Segments != 1 {
		t.Fatalf("stats = %+v, want one committed segment", stats)
	}
}

func TestRollbackRemovesCachedSegment(t *testing.T) {
	book := newTestBook()
	openTrack(t, book, "track-a", 1, 6)
	attachRange(t, book, "track-a", 6)
	if _, err := book.Commit("track-a", 2, 2); err != nil {
		t.Fatalf("Commit failed: %v", err)
	}
	if err := book.Rollback("track-a", 2); err != nil {
		t.Fatalf("Rollback failed: %v", err)
	}
	if _, ok := book.Segment("track-a", 2); ok {
		t.Fatalf("Segment() still reports the rolled back segment")
	}
	if got := book.Segments(); got != 0 {
		t.Fatalf("Segments() = %d, want 0", got)
	}
	if stats := book.Stats(); stats.RolledBack != 1 || stats.Committed != 1 {
		t.Fatalf("stats = %+v, want one rollback after one commit", stats)
	}
}

func TestOpenNextGenerationInvalidatesSegments(t *testing.T) {
	book := newTestBook()
	openTrack(t, book, "track-a", 1, 6)
	attachRange(t, book, "track-a", 6)
	if _, err := book.Commit("track-a", 0, 3); err != nil {
		t.Fatalf("Commit failed: %v", err)
	}
	next := openTrack(t, book, "track-a", 2, 5)
	if next.Generation != 2 || next.Points != 5 || next.Cached != 0 {
		t.Fatalf("track view = %+v, want generation 2 with 5 points", next)
	}
	if _, ok := book.Segment("track-a", 0); ok {
		t.Fatalf("Segment() still reports the old generation segment")
	}
	if got := book.Segments(); got != 0 {
		t.Fatalf("Segments() = %d, want 0 after the generation switch", got)
	}
	if _, err := book.Open("track-a", 1, 5); !errors.Is(err, impl.ErrStaleGeneration) {
		t.Fatalf("stale generation error = %v, want ErrStaleGeneration", err)
	}
}

// Rejections.

func TestAttachRejectsDuplicateAndOutOfRange(t *testing.T) {
	book := newTestBook()
	openTrack(t, book, "track-a", 1, 4)
	if _, err := book.Attach("track-a", 1, impl.Vec3{X: 1, Y: 1, Z: 1}); err != nil {
		t.Fatalf("Attach failed: %v", err)
	}
	if _, err := book.Attach("track-a", 1, impl.Vec3{X: 9, Y: 9, Z: 9}); !errors.Is(err, impl.ErrPointExists) {
		t.Fatalf("duplicate point error = %v, want ErrPointExists", err)
	}
	if _, err := book.Attach("track-a", 4, impl.Vec3{}); !errors.Is(err, impl.ErrPointOutOfRange) {
		t.Fatalf("out of range point error = %v, want ErrPointOutOfRange", err)
	}
	if got := book.Points("track-a"); got != 1 {
		t.Fatalf("Points() = %d, want 1", got)
	}
}

func TestCommitRejectsDuplicateSegmentIndex(t *testing.T) {
	book := newTestBook()
	openTrack(t, book, "track-a", 1, 6)
	attachRange(t, book, "track-a", 6)
	if _, err := book.Commit("track-a", 0, 3); err != nil {
		t.Fatalf("Commit failed: %v", err)
	}
	if _, err := book.Commit("track-a", 0, 2); !errors.Is(err, impl.ErrSegmentExists) {
		t.Fatalf("duplicate segment error = %v, want ErrSegmentExists", err)
	}
	if _, err := book.Commit("track-missing", 0, 2); !errors.Is(err, impl.ErrTrackNotFound) {
		t.Fatalf("unknown track error = %v, want ErrTrackNotFound", err)
	}
	if got := book.Segments(); got != 1 {
		t.Fatalf("Segments() = %d, want 1", got)
	}
	if stats := book.Stats(); stats.Committed != 1 {
		t.Fatalf("stats = %+v, want one committed segment", stats)
	}
}

func TestRetireRejectsTrackWithCachedSegments(t *testing.T) {
	book := newTestBook()
	openTrack(t, book, "track-a", 1, 6)
	attachRange(t, book, "track-a", 6)
	if _, err := book.Commit("track-a", 0, 3); err != nil {
		t.Fatalf("Commit failed: %v", err)
	}
	if err := book.Retire("track-a"); !errors.Is(err, impl.ErrSegmentBusy) {
		t.Fatalf("retire with cached segments error = %v, want ErrSegmentBusy", err)
	}
	if err := book.Rollback("track-a", 0); err != nil {
		t.Fatalf("Rollback failed: %v", err)
	}
	if err := book.Retire("track-a"); err != nil {
		t.Fatalf("Retire failed: %v", err)
	}
	if !book.Retired("track-a") {
		t.Fatalf("Retired() = false, want true")
	}
	if view, ok := book.Track("track-a"); !ok || !view.Retired {
		t.Fatalf("Track() = %+v/%v, want a retired track", view, ok)
	}
	if _, err := book.Commit("track-a", 1, 2); !errors.Is(err, impl.ErrTrackRetired) {
		t.Fatalf("commit after retire error = %v, want ErrTrackRetired", err)
	}
	if stats := book.Stats(); stats.Retired != 1 {
		t.Fatalf("stats = %+v, want one retired track", stats)
	}
}

// Quotas.

func TestTrackQuotaRejectsExtraTrack(t *testing.T) {
	limits := testLimits()
	limits.MaxTracks = 2
	book := impl.NewSplineTrackBook(limits)
	openTrack(t, book, "track-a", 1, 2)
	openTrack(t, book, "track-b", 1, 2)
	if _, err := book.Open("track-c", 1, 2); !errors.Is(err, impl.ErrTrackCap) {
		t.Fatalf("track over capacity error = %v, want ErrTrackCap", err)
	}
	if got := book.Tracks(); got != 2 {
		t.Fatalf("Tracks() = %d, want 2", got)
	}
}

func TestSegmentQuotaRejectsExtraSegment(t *testing.T) {
	limits := testLimits()
	limits.MaxSegmentsTotal = 2
	book := impl.NewSplineTrackBook(limits)
	openTrack(t, book, "track-a", 1, 8)
	attachRange(t, book, "track-a", 8)
	for _, index := range []int{0, 2} {
		if _, err := book.Commit("track-a", index, 2); err != nil {
			t.Fatalf("Commit(%d) failed: %v", index, err)
		}
	}
	if _, err := book.Commit("track-a", 4, 2); !errors.Is(err, impl.ErrSegmentCap) {
		t.Fatalf("segment over capacity error = %v, want ErrSegmentCap", err)
	}
	if got := book.Segments(); got != 2 {
		t.Fatalf("Segments() = %d, want 2", got)
	}
	if stats := book.Stats(); stats.Committed != 2 {
		t.Fatalf("stats = %+v, want two committed segments", stats)
	}
}

// Export and load.

func TestExportLoadRoundTripRestoresLedger(t *testing.T) {
	book := newTestBook()
	openTrack(t, book, "track-a", 1, 6)
	attachRange(t, book, "track-a", 6)
	if _, err := book.Commit("track-a", 0, 3); err != nil {
		t.Fatalf("Commit failed: %v", err)
	}
	openTrack(t, book, "track-b", 1, 4)
	attachRange(t, book, "track-b", 4)
	if _, err := book.Commit("track-b", 1, 2); err != nil {
		t.Fatalf("Commit failed: %v", err)
	}
	snapshot, err := book.ExportLedger()
	if err != nil {
		t.Fatalf("ExportLedger failed: %v", err)
	}
	restored := impl.NewSplineTrackBook(testLimits())
	if err := restored.LoadLedger(snapshot); err != nil {
		t.Fatalf("LoadLedger failed: %v", err)
	}
	if got := restored.Tracks(); got != 2 {
		t.Fatalf("restored Tracks() = %d, want 2", got)
	}
	if got := restored.Generation("track-a"); got != 1 {
		t.Fatalf("restored Generation() = %d, want 1", got)
	}
	if segment, ok := restored.Segment("track-a", 0); !ok || segment.Span != 3 {
		t.Fatalf("restored segment = %+v/%v, want the three-point segment", segment, ok)
	}
	if got := restored.Segments(); got != 2 {
		t.Fatalf("restored Segments() = %d, want 2", got)
	}
	if got, want := restored.CachedBytes(), book.CachedBytes(); got != want {
		t.Fatalf("restored CachedBytes() = %d, want %d", got, want)
	}
	if err := restored.LoadLedger(impl.LedgerSnapshot{}); !errors.Is(err, impl.ErrBadSnapshot) {
		t.Fatalf("empty snapshot error = %v, want ErrBadSnapshot", err)
	}
	if got := restored.Segments(); got != 2 {
		t.Fatalf("Segments() after rejected load = %d, want 2", got)
	}
}

// Concurrency.

func TestConcurrentCommitDifferentSegments(t *testing.T) {
	book := newTestBook()
	openTrack(t, book, "track-a", 1, 16)
	attachRange(t, book, "track-a", 16)
	const workers = 8
	var wg sync.WaitGroup
	errs := make([]error, workers)
	wg.Add(workers)
	for i := 0; i < workers; i++ {
		go func(i int) {
			defer wg.Done()
			_, errs[i] = book.Commit("track-a", i*2, 2)
		}(i)
	}
	wg.Wait()
	for i, err := range errs {
		if err != nil {
			t.Fatalf("commit %d failed: %v", i, err)
		}
	}
	if got := book.Segments(); got != workers {
		t.Fatalf("Segments() = %d, want %d", got, workers)
	}
	if stats := book.Stats(); stats.Committed != workers {
		t.Fatalf("stats = %+v, want %d committed segments", stats, workers)
	}
}
