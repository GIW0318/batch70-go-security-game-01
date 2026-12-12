package task

import (
	"errors"
	"sync"
	"testing"

	impl "gsb/batch70-go-infra-log-segment-tombstone"
)

func testSegmentLimits() impl.LogSegmentLimits {
	return impl.LogSegmentLimits{
		MaxStreams:           6,
		MaxSegmentsPerStream: 5,
		MaxBytesPerStream:    1000,
		MaxOutstandingBatch:  4,
		MaxTombstones:        6,
	}
}

func newTestIndex() *impl.LogSegmentIndex {
	return impl.NewLogSegmentIndex(testSegmentLimits())
}

func openStream(t *testing.T, index *impl.LogSegmentIndex, stream string, generation uint64, capacity int) impl.StreamView {
	t.Helper()
	view, err := index.Open(stream, generation, capacity)
	if err != nil {
		t.Fatalf("Open(%q, %d, %d) failed: %v", stream, generation, capacity, err)
	}
	return view
}

func attachSegment(t *testing.T, index *impl.LogSegmentIndex, stream, segment string, size int) impl.SegmentView {
	t.Helper()
	view, err := index.Attach(stream, segment, size)
	if err != nil {
		t.Fatalf("Attach(%q, %q, %d) failed: %v", stream, segment, size, err)
	}
	return view
}

func commitSegment(t *testing.T, index *impl.LogSegmentIndex, stream string, generation uint64, segment string) impl.SegmentView {
	t.Helper()
	view, err := index.Commit(stream, generation, segment)
	if err != nil {
		t.Fatalf("Commit(%q, %d, %q) failed: %v", stream, generation, segment, err)
	}
	return view
}

// Construction and limits.

func TestNewIndexStartsEmptyAndOpensStream(t *testing.T) {
	index := newTestIndex()
	if got := index.Limits(); got != testSegmentLimits() {
		t.Fatalf("Limits() = %+v, want %+v", got, testSegmentLimits())
	}
	if got := len(index.StreamIDs()); got != 0 {
		t.Fatalf("len(StreamIDs()) = %d, want 0", got)
	}
	view := openStream(t, index, "log-edge", 1, 400)
	if view.ID != "log-edge" || view.Generation != 1 || view.Capacity != 400 || view.Used != 0 || view.Segments != 0 || view.Batches != 0 || view.Retired {
		t.Fatalf("stream view = %+v, want generation 1 with 400 bytes", view)
	}
	if stored, ok := index.Stream("log-edge"); !ok || stored.Capacity != 400 || stored.Generation != 1 {
		t.Fatalf("Stream() = %+v/%v, want the registered stream", stored, ok)
	}
	if got := index.Generation("log-edge"); got != 1 {
		t.Fatalf("Generation() = %d, want 1", got)
	}
	if got := index.Remaining("log-edge"); got != 400 {
		t.Fatalf("Remaining() = %d, want 400", got)
	}
	if stats := index.Stats(); stats.Streams != 1 || stats.Segments != 0 || stats.Bytes != 0 {
		t.Fatalf("stats = %+v, want one stream without segments", stats)
	}
}

func TestApplyLimitsReplacesAndRejectsInvalid(t *testing.T) {
	index := newTestIndex()
	limits := impl.LogSegmentLimits{
		MaxStreams:           2,
		MaxSegmentsPerStream: 2,
		MaxBytesPerStream:    60,
		MaxOutstandingBatch:  2,
		MaxTombstones:        2,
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
	cases := []impl.LogSegmentLimits{
		{MaxStreams: 0, MaxSegmentsPerStream: 2, MaxBytesPerStream: 60, MaxOutstandingBatch: 2, MaxTombstones: 2},
		{MaxStreams: 2, MaxSegmentsPerStream: 0, MaxBytesPerStream: 60, MaxOutstandingBatch: 2, MaxTombstones: 2},
		{MaxStreams: 2, MaxSegmentsPerStream: 2, MaxBytesPerStream: 0, MaxOutstandingBatch: 2, MaxTombstones: 2},
		{MaxStreams: 2, MaxSegmentsPerStream: 2, MaxBytesPerStream: 60, MaxOutstandingBatch: 0, MaxTombstones: 2},
		{MaxStreams: 2, MaxSegmentsPerStream: 2, MaxBytesPerStream: 60, MaxOutstandingBatch: 2, MaxTombstones: 0},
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

func TestOpenRegistersStreamCapacity(t *testing.T) {
	index := newTestIndex()
	view := openStream(t, index, "log-audit", 2, 520)
	if view.ID != "log-audit" || view.Generation != 2 || view.Capacity != 520 || view.Used != 0 || view.Segments != 0 || view.Batches != 0 || view.Retired {
		t.Fatalf("stream view = %+v, want generation 2 with 520 bytes", view)
	}
	if ids := index.StreamIDs(); len(ids) != 1 || ids[0] != "log-audit" {
		t.Fatalf("StreamIDs() = %+v, want [log-audit]", ids)
	}
	if got := index.Remaining("log-audit"); got != 520 {
		t.Fatalf("Remaining() = %d, want 520", got)
	}
	if stats := index.Stats(); stats.Streams != 1 || stats.Segments != 0 {
		t.Fatalf("stats = %+v, want one stream without segments", stats)
	}
}

func TestAttachRegistersSegmentAndReservesBytes(t *testing.T) {
	index := newTestIndex()
	openStream(t, index, "log-edge", 1, 400)
	segment := attachSegment(t, index, "log-edge", "seg-0001", 40)
	if segment.Stream != "log-edge" || segment.Segment != "seg-0001" || segment.Size != 40 || segment.Generation != 1 || segment.Compacted {
		t.Fatalf("segment = %+v, want seg-0001 holding 40 bytes", segment)
	}
	if stored, ok := index.Segment("log-edge", "seg-0001"); !ok || stored.Size != 40 {
		t.Fatalf("Segment() = %+v/%v, want the registered segment", stored, ok)
	}
	if segments := index.Segments("log-edge"); len(segments) != 1 || segments[0].Segment != "seg-0001" {
		t.Fatalf("Segments() = %+v, want one log segment", segments)
	}
	if got := index.Remaining("log-edge"); got != 360 {
		t.Fatalf("Remaining() = %d, want 360", got)
	}
	if stats := index.Stats(); stats.Segments != 1 || stats.Bytes != 40 {
		t.Fatalf("stats = %+v, want one segment holding forty bytes", stats)
	}
}

func TestCommitSealsCompactionAndRollback(t *testing.T) {
	index := newTestIndex()
	openStream(t, index, "log-edge", 1, 300)
	attachSegment(t, index, "log-edge", "seg-0001", 40)
	sealed := commitSegment(t, index, "log-edge", 1, "seg-0001")
	if sealed.Stream != "log-edge" || sealed.Segment != "seg-0001" || sealed.Size != 40 || sealed.Generation != 1 || !sealed.Compacted {
		t.Fatalf("sealed segment = %+v, want a compacted seg-0001", sealed)
	}
	if got := index.Outstanding("log-edge"); got != 1 {
		t.Fatalf("Outstanding() = %d, want 1", got)
	}
	if stored, ok := index.Segment("log-edge", "seg-0001"); !ok || !stored.Compacted {
		t.Fatalf("Segment() = %+v/%v, want a compacted segment", stored, ok)
	}
	if err := index.Rollback("log-edge", "seg-0001"); err != nil {
		t.Fatalf("Rollback failed: %v", err)
	}
	if stored, ok := index.Segment("log-edge", "seg-0001"); !ok || stored.Compacted {
		t.Fatalf("Segment() after rollback = %+v/%v, want an open segment", stored, ok)
	}
	if got := index.Outstanding("log-edge"); got != 0 {
		t.Fatalf("Outstanding() after rollback = %d, want 0", got)
	}
	if err := index.Rollback("log-edge", "seg-0001"); !errors.Is(err, impl.ErrBatchNotFound) {
		t.Fatalf("second rollback error = %v, want ErrBatchNotFound", err)
	}
	if stats := index.Stats(); stats.Sealed != 1 || stats.RolledBack != 1 || stats.Bytes != 40 {
		t.Fatalf("stats = %+v, want one seal and one rollback over forty bytes", stats)
	}
}

// Rejections.

func TestOpenRejectsDuplicateAndStaleGeneration(t *testing.T) {
	index := newTestIndex()
	openStream(t, index, "log-edge", 1, 100)
	if _, err := index.Open("log-edge", 1, 100); !errors.Is(err, impl.ErrStreamExists) {
		t.Fatalf("duplicate generation error = %v, want ErrStreamExists", err)
	}
	if _, err := index.Open("log-edge", 0, 100); !errors.Is(err, impl.ErrInvalidArgument) {
		t.Fatalf("zero generation error = %v, want ErrInvalidArgument", err)
	}
	next := openStream(t, index, "log-edge", 2, 120)
	if next.Generation != 2 || next.Capacity != 120 {
		t.Fatalf("next generation = %+v, want generation 2 with 120 bytes", next)
	}
	if _, err := index.Open("log-edge", 1, 100); !errors.Is(err, impl.ErrStaleGeneration) {
		t.Fatalf("stale generation error = %v, want ErrStaleGeneration", err)
	}
}

func TestAttachRejectsDuplicateAndInvalidSegment(t *testing.T) {
	index := newTestIndex()
	openStream(t, index, "log-edge", 1, 400)
	attachSegment(t, index, "log-edge", "seg-0001", 40)
	if _, err := index.Attach("log-edge", "seg-0001", 20); !errors.Is(err, impl.ErrSegmentExists) {
		t.Fatalf("duplicate segment error = %v, want ErrSegmentExists", err)
	}
	if _, err := index.Attach("log-edge", "seg-0002", 0); !errors.Is(err, impl.ErrInvalidArgument) {
		t.Fatalf("zero size error = %v, want ErrInvalidArgument", err)
	}
	if _, err := index.Attach("log-edge", "", 10); !errors.Is(err, impl.ErrInvalidArgument) {
		t.Fatalf("empty segment error = %v, want ErrInvalidArgument", err)
	}
	if _, err := index.Attach("log-missing", "seg-0002", 10); !errors.Is(err, impl.ErrStreamNotFound) {
		t.Fatalf("unknown stream error = %v, want ErrStreamNotFound", err)
	}
	if got := len(index.Segments("log-edge")); got != 1 {
		t.Fatalf("len(Segments()) after rejections = %d, want 1", got)
	}
	if got := index.Remaining("log-edge"); got != 360 {
		t.Fatalf("Remaining() after rejections = %d, want 360", got)
	}
}

func TestCommitRejectsUnknownSegmentAndStaleGeneration(t *testing.T) {
	index := newTestIndex()
	openStream(t, index, "log-edge", 1, 300)
	attachSegment(t, index, "log-edge", "seg-0001", 40)
	if _, err := index.Commit("log-edge", 1, "seg-9999"); !errors.Is(err, impl.ErrSegmentNotFound) {
		t.Fatalf("unknown segment error = %v, want ErrSegmentNotFound", err)
	}
	if _, err := index.Commit("log-edge", 2, "seg-0001"); !errors.Is(err, impl.ErrStaleGeneration) {
		t.Fatalf("stale generation error = %v, want ErrStaleGeneration", err)
	}
	commitSegment(t, index, "log-edge", 1, "seg-0001")
	if _, err := index.Commit("log-edge", 1, "seg-0001"); !errors.Is(err, impl.ErrBatchExists) {
		t.Fatalf("duplicate compaction error = %v, want ErrBatchExists", err)
	}
	if got := index.Outstanding("log-edge"); got != 1 {
		t.Fatalf("Outstanding() after rejections = %d, want 1", got)
	}
	if stats := index.Stats(); stats.Sealed != 1 || stats.Rejected == 0 {
		t.Fatalf("stats = %+v, want one seal and recorded rejections", stats)
	}
}

// Quotas.

func TestStreamQuotaRejectsExtraStream(t *testing.T) {
	limits := testSegmentLimits()
	limits.MaxStreams = 2
	index := impl.NewLogSegmentIndex(limits)
	openStream(t, index, "log-a", 1, 50)
	openStream(t, index, "log-b", 1, 50)
	if _, err := index.Open("log-c", 1, 50); !errors.Is(err, impl.ErrStreamCap) {
		t.Fatalf("stream over capacity error = %v, want ErrStreamCap", err)
	}
	if err := index.Retire("log-a"); err != nil {
		t.Fatalf("Retire failed: %v", err)
	}
	openStream(t, index, "log-c", 1, 50)
	if got := len(index.StreamIDs()); got != 2 {
		t.Fatalf("len(StreamIDs()) = %d, want 2 active streams", got)
	}
}

func TestSegmentAndBatchQuotaRejectsExtra(t *testing.T) {
	limits := testSegmentLimits()
	limits.MaxSegmentsPerStream = 2
	limits.MaxBytesPerStream = 1000
	limits.MaxOutstandingBatch = 1
	index := impl.NewLogSegmentIndex(limits)
	openStream(t, index, "log-edge", 1, 400)
	attachSegment(t, index, "log-edge", "seg-0001", 10)
	attachSegment(t, index, "log-edge", "seg-0002", 10)
	if _, err := index.Attach("log-edge", "seg-0003", 10); !errors.Is(err, impl.ErrSegmentCap) {
		t.Fatalf("segment over capacity error = %v, want ErrSegmentCap", err)
	}
	commitSegment(t, index, "log-edge", 1, "seg-0001")
	if _, err := index.Commit("log-edge", 1, "seg-0002"); !errors.Is(err, impl.ErrBatchCap) {
		t.Fatalf("batch over capacity error = %v, want ErrBatchCap", err)
	}
	if got := index.Outstanding("log-edge"); got != 1 {
		t.Fatalf("Outstanding() = %d, want 1", got)
	}
}

// Concurrency.

func TestConcurrentCommitDifferentSegments(t *testing.T) {
	limits := testSegmentLimits()
	limits.MaxSegmentsPerStream = 8
	limits.MaxOutstandingBatch = 8
	limits.MaxBytesPerStream = 1000
	index := impl.NewLogSegmentIndex(limits)
	openStream(t, index, "log-edge", 1, 1000)
	const workers = 8
	for i := 0; i < workers; i++ {
		attachSegment(t, index, "log-edge", segmentID(i), 10)
	}
	var wg sync.WaitGroup
	errs := make([]error, workers)
	wg.Add(workers)
	for i := 0; i < workers; i++ {
		go func(i int) {
			defer wg.Done()
			_, errs[i] = index.Commit("log-edge", 1, segmentID(i))
		}(i)
	}
	wg.Wait()
	for i, err := range errs {
		if err != nil {
			t.Fatalf("segment %d commit failed: %v", i, err)
		}
	}
	if got := index.Outstanding("log-edge"); got != workers {
		t.Fatalf("Outstanding() = %d, want %d", got, workers)
	}
	if got := index.Remaining("log-edge"); got != 1000-workers*10 {
		t.Fatalf("Remaining() = %d, want %d", got, 1000-workers*10)
	}
	for i := 0; i < workers; i++ {
		if segment, ok := index.Segment("log-edge", segmentID(i)); !ok || !segment.Compacted || segment.Size != 10 {
			t.Fatalf("segment %d = %+v/%v, want a compacted ten-byte segment", i, segment, ok)
		}
	}
	if stats := index.Stats(); stats.Sealed != workers || stats.Rejected != 0 {
		t.Fatalf("stats = %+v, want %d seals", stats, workers)
	}
}

func segmentID(i int) string {
	return "seg-000" + string(rune('1'+i))
}
