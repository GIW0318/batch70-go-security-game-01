package task

import (
	"errors"
	"strconv"
	"sync"
	"testing"

	impl "gsb/batch70-go-infra-wal-segment-index"
)

func testSegmentLimits() impl.SegmentLimits {
	return impl.SegmentLimits{
		MaxSegments:          8,
		MaxRecordsPerSegment: 8,
		MaxRecordBytes:       4096,
		MaxSegmentBytes:      65536,
		MaxTombstones:        8,
	}
}

func newTestSegmentIndex() *impl.WALSegmentIndex {
	return impl.NewWALSegmentIndex(testSegmentLimits())
}

func openSegment(t *testing.T, index *impl.WALSegmentIndex, id string, generation uint64, capacity int64) impl.SegmentView {
	t.Helper()
	view, err := index.Open(id, generation, capacity)
	if err != nil {
		t.Fatalf("Open(%q, %d, %d) failed: %v", id, generation, capacity, err)
	}
	return view
}

func appendRecord(t *testing.T, index *impl.WALSegmentIndex, id, key string, bytes int64) impl.RecordView {
	t.Helper()
	view, err := index.Attach(id, key, bytes)
	if err != nil {
		t.Fatalf("Attach(%q, %q, %d) failed: %v", id, key, bytes, err)
	}
	return view
}

func commitOffset(t *testing.T, index *impl.WALSegmentIndex, id string, offset int64) impl.SegmentView {
	t.Helper()
	view, err := index.Commit(id, offset)
	if err != nil {
		t.Fatalf("Commit(%q, %d) failed: %v", id, offset, err)
	}
	return view
}

// Construction and configuration.

func TestNewIndexStartsEmptyAndRegistersSegment(t *testing.T) {
	index := newTestSegmentIndex()
	if got := len(index.SegmentIDs()); got != 0 {
		t.Fatalf("len(SegmentIDs()) = %d, want 0", got)
	}
	if got := index.Tail("segment-a"); got != 0 {
		t.Fatalf("Tail() = %d, want 0", got)
	}
	view := openSegment(t, index, "segment-a", 1, 65536)
	if view.ID != "segment-a" || view.Generation != 1 || view.Base != 0 || view.Capacity != 65536 || view.Tail != 0 || view.Durable != 0 || view.Records != 0 || view.Retired {
		t.Fatalf("segment view = %+v, want a fresh segment of 65536 bytes at base 0", view)
	}
	if got := index.Generation("segment-a"); got != 1 {
		t.Fatalf("Generation() = %d, want 1", got)
	}
	if got := index.Durable("segment-a"); got != 0 {
		t.Fatalf("Durable() = %d, want 0", got)
	}
	if stats := index.Stats(); stats.Segments != 1 || stats.Records != 0 || stats.Bytes != 0 {
		t.Fatalf("stats = %+v, want one empty segment", stats)
	}
}

func TestApplyLimitsReplacesAndRejectsInvalid(t *testing.T) {
	index := newTestSegmentIndex()
	limits := impl.SegmentLimits{
		MaxSegments:          3,
		MaxRecordsPerSegment: 4,
		MaxRecordBytes:       1024,
		MaxSegmentBytes:      8192,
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
	cases := []impl.SegmentLimits{
		{MaxSegments: 0, MaxRecordsPerSegment: 4, MaxRecordBytes: 1024, MaxSegmentBytes: 8192, MaxTombstones: 2},
		{MaxSegments: 3, MaxRecordsPerSegment: 0, MaxRecordBytes: 1024, MaxSegmentBytes: 8192, MaxTombstones: 2},
		{MaxSegments: 3, MaxRecordsPerSegment: 4, MaxRecordBytes: 0, MaxSegmentBytes: 8192, MaxTombstones: 2},
		{MaxSegments: 3, MaxRecordsPerSegment: 4, MaxRecordBytes: 1024, MaxSegmentBytes: 0, MaxTombstones: 2},
		{MaxSegments: 3, MaxRecordsPerSegment: 4, MaxRecordBytes: 1024, MaxSegmentBytes: 8192, MaxTombstones: 0},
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

func TestOpenAssignsBaseAndCapacity(t *testing.T) {
	index := newTestSegmentIndex()
	first := openSegment(t, index, "segment-a", 1, 4096)
	second := openSegment(t, index, "segment-b", 1, 2048)
	if first.Base != 0 || first.Capacity != 4096 {
		t.Fatalf("first segment = %+v, want base 0 and capacity 4096", first)
	}
	if second.Base != 4096 || second.Capacity != 2048 {
		t.Fatalf("second segment = %+v, want base 4096 and capacity 2048", second)
	}
	if stored, ok := index.Segment("segment-b"); !ok || stored.Base != 4096 {
		t.Fatalf("Segment() = %+v/%v, want the registered segment", stored, ok)
	}
	if got := len(index.SegmentIDs()); got != 2 {
		t.Fatalf("len(SegmentIDs()) = %d, want 2", got)
	}
	if stats := index.Stats(); stats.Segments != 2 {
		t.Fatalf("stats = %+v, want two segments", stats)
	}
}

func TestOpenAdvancesGenerationClearsRecords(t *testing.T) {
	index := newTestSegmentIndex()
	first := openSegment(t, index, "segment-a", 1, 8192)
	appendRecord(t, index, "segment-a", "record-1", 512)
	appendRecord(t, index, "segment-a", "record-2", 512)
	commitOffset(t, index, "segment-a", first.Base+1024)
	next := openSegment(t, index, "segment-a", 2, 4096)
	if next.Generation != 2 || next.Base != 8192 || next.Capacity != 4096 || next.Tail != 0 || next.Durable != 0 || next.Records != 0 {
		t.Fatalf("segment view = %+v, want generation 2 at base 8192 with a clean tail", next)
	}
	if got := index.Generation("segment-a"); got != 2 {
		t.Fatalf("Generation() = %d, want 2", got)
	}
	if records := index.Records("segment-a"); len(records) != 0 {
		t.Fatalf("Records() = %+v, want the old records to be cleared", records)
	}
	if _, ok := index.Lookup(0); ok {
		t.Fatalf("Lookup(0) still reports the abandoned span")
	}
	if view, ok := index.Lookup(8192); !ok || view.ID != "segment-a" {
		t.Fatalf("Lookup(8192) = %+v/%v, want the new span", view, ok)
	}
}

func TestAttachAppendsRecordAtTail(t *testing.T) {
	index := newTestSegmentIndex()
	openSegment(t, index, "segment-a", 1, 65536)
	first := appendRecord(t, index, "segment-a", "record-1", 512)
	if first.Segment != "segment-a" || first.Key != "record-1" || first.Offset != 0 || first.Bytes != 512 || first.Generation != 1 {
		t.Fatalf("record = %+v, want record-1 at offset 0 holding 512 bytes", first)
	}
	second := appendRecord(t, index, "segment-a", "record-2", 300)
	if second.Offset != 512 {
		t.Fatalf("second offset = %d, want 512", second.Offset)
	}
	if got := index.Tail("segment-a"); got != 812 {
		t.Fatalf("Tail() = %d, want 812", got)
	}
	if records := index.Records("segment-a"); len(records) != 2 || records[1].Key != "record-2" {
		t.Fatalf("Records() = %+v, want record-1 and record-2", records)
	}
	if stats := index.Stats(); stats.Records != 2 || stats.Bytes != 812 || stats.Appended != 2 {
		t.Fatalf("stats = %+v, want two records holding 812 bytes", stats)
	}
}

// Offsets and lookup.

func TestCommitMergesDurableOffset(t *testing.T) {
	index := newTestSegmentIndex()
	view := openSegment(t, index, "segment-a", 1, 4096)
	appendRecord(t, index, "segment-a", "record-1", 512)
	appendRecord(t, index, "segment-a", "record-2", 512)
	merged := commitOffset(t, index, "segment-a", view.Base+1024)
	if merged.Durable != 1024 || merged.Tail != 1024 {
		t.Fatalf("segment view = %+v, want the durable offset to reach 1024", merged)
	}
	if _, err := index.Commit("segment-a", view.Base+512); !errors.Is(err, impl.ErrInvalidOffset) {
		t.Fatalf("backwards commit error = %v, want ErrInvalidOffset", err)
	}
	if _, err := index.Commit("segment-a", view.Base+2048); !errors.Is(err, impl.ErrInvalidOffset) {
		t.Fatalf("beyond tail commit error = %v, want ErrInvalidOffset", err)
	}
	commitOffset(t, index, "segment-a", view.Base+1024)
	if got := index.Durable("segment-a"); got != 1024 {
		t.Fatalf("Durable() = %d, want 1024", got)
	}
	if stats := index.Stats(); stats.Committed != 2 || stats.Rejected == 0 {
		t.Fatalf("stats = %+v, want two merges and recorded rejections", stats)
	}
}

func TestRollbackDropsRecordsBeyondOffset(t *testing.T) {
	index := newTestSegmentIndex()
	view := openSegment(t, index, "segment-a", 1, 4096)
	appendRecord(t, index, "segment-a", "record-1", 256)
	appendRecord(t, index, "segment-a", "record-2", 256)
	appendRecord(t, index, "segment-a", "record-3", 256)
	commitOffset(t, index, "segment-a", view.Base+768)
	if err := index.Rollback("segment-a", view.Base+512); err != nil {
		t.Fatalf("Rollback failed: %v", err)
	}
	if got := index.Tail("segment-a"); got != 512 {
		t.Fatalf("Tail() = %d, want 512", got)
	}
	if got := index.Durable("segment-a"); got != 512 {
		t.Fatalf("Durable() = %d, want 512", got)
	}
	records := index.Records("segment-a")
	if len(records) != 2 || records[0].Key != "record-1" || records[1].Key != "record-2" {
		t.Fatalf("Records() = %+v, want the first two records", records)
	}
	if err := index.Rollback("segment-a", view.Base); err != nil {
		t.Fatalf("Rollback to base failed: %v", err)
	}
	if got := index.Tail("segment-a"); got != 0 {
		t.Fatalf("Tail() after the full rollback = %d, want 0", got)
	}
	if got := len(index.Records("segment-a")); got != 0 {
		t.Fatalf("len(Records()) = %d, want 0", got)
	}
	if stats := index.Stats(); stats.RolledBack != 2 || stats.Records != 0 {
		t.Fatalf("stats = %+v, want two rollbacks", stats)
	}
	if err := index.Rollback("segment-a", view.Base-1); !errors.Is(err, impl.ErrInvalidOffset) {
		t.Fatalf("below base rollback error = %v, want ErrInvalidOffset", err)
	}
	if err := index.Rollback("segment-a", view.Base+1024); !errors.Is(err, impl.ErrInvalidOffset) {
		t.Fatalf("beyond tail rollback error = %v, want ErrInvalidOffset", err)
	}
	if err := index.Rollback("segment-missing", 0); !errors.Is(err, impl.ErrSegmentNotFound) {
		t.Fatalf("unknown segment rollback error = %v, want ErrSegmentNotFound", err)
	}
	if got := index.Tail("segment-a"); got != 0 {
		t.Fatalf("Tail() after rejected rollbacks = %d, want 0", got)
	}
}

func TestLookupFindsSegmentByOffset(t *testing.T) {
	index := newTestSegmentIndex()
	openSegment(t, index, "segment-a", 1, 4096)
	openSegment(t, index, "segment-b", 1, 2048)
	openSegment(t, index, "segment-c", 1, 1024)
	cases := []struct {
		offset int64
		want   string
		ok     bool
	}{
		{0, "segment-a", true},
		{4095, "segment-a", true},
		{4096, "segment-b", true},
		{6143, "segment-b", true},
		{6144, "segment-c", true},
		{7167, "segment-c", true},
		{7168, "", false},
		{-1, "", false},
	}
	for _, c := range cases {
		view, ok := index.Lookup(c.offset)
		if ok != c.ok {
			t.Fatalf("Lookup(%d) ok = %v, want %v", c.offset, ok, c.ok)
		}
		if ok && view.ID != c.want {
			t.Fatalf("Lookup(%d) = %q, want %q", c.offset, view.ID, c.want)
		}
	}
	if err := index.Retire("segment-b"); err != nil {
		t.Fatalf("Retire failed: %v", err)
	}
	if _, ok := index.Lookup(4096); ok {
		t.Fatalf("Lookup(4096) still reports the retired span")
	}
	if view, ok := index.Lookup(6144); !ok || view.ID != "segment-c" {
		t.Fatalf("Lookup(6144) = %+v/%v, want segment-c after the retirement", view, ok)
	}
	if stats := index.Stats(); stats.Lookups == 0 {
		t.Fatalf("stats = %+v, want recorded lookups", stats)
	}
}

// Rejections and quotas.

func TestOpenRejectsDuplicateAndStaleGeneration(t *testing.T) {
	index := newTestSegmentIndex()
	view := openSegment(t, index, "segment-a", 1, 4096)
	if _, err := index.Open("segment-a", 1, 4096); !errors.Is(err, impl.ErrSegmentExists) {
		t.Fatalf("duplicate generation error = %v, want ErrSegmentExists", err)
	}
	if _, err := index.Open("segment-a", 0, 4096); !errors.Is(err, impl.ErrInvalidArgument) {
		t.Fatalf("zero generation error = %v, want ErrInvalidArgument", err)
	}
	if _, err := index.Open("segment-a", 2, 0); !errors.Is(err, impl.ErrInvalidArgument) {
		t.Fatalf("zero capacity error = %v, want ErrInvalidArgument", err)
	}
	openSegment(t, index, "segment-a", 2, 8192)
	if _, err := index.Open("segment-a", 1, 4096); !errors.Is(err, impl.ErrStaleGeneration) {
		t.Fatalf("stale generation error = %v, want ErrStaleGeneration", err)
	}
	if got := index.Generation("segment-a"); got != 2 {
		t.Fatalf("Generation() = %d, want 2", got)
	}
	if view.Base != 0 {
		t.Fatalf("first base = %d, want 0", view.Base)
	}
}

func TestOpenRejectsAdvanceWithUncommittedRecords(t *testing.T) {
	index := newTestSegmentIndex()
	view := openSegment(t, index, "segment-a", 1, 8192)
	appendRecord(t, index, "segment-a", "record-1", 512)
	if _, err := index.Open("segment-a", 2, 8192); !errors.Is(err, impl.ErrSegmentBusy) {
		t.Fatalf("busy generation switch error = %v, want ErrSegmentBusy", err)
	}
	commitOffset(t, index, "segment-a", view.Base+512)
	openSegment(t, index, "segment-a", 2, 8192)
	if got := index.Generation("segment-a"); got != 2 {
		t.Fatalf("Generation() = %d, want 2", got)
	}
}

func TestAttachRejectsDuplicateKeyAndOversize(t *testing.T) {
	index := newTestSegmentIndex()
	openSegment(t, index, "segment-a", 1, 4096)
	appendRecord(t, index, "segment-a", "record-1", 512)
	if _, err := index.Attach("segment-a", "record-1", 512); !errors.Is(err, impl.ErrRecordExists) {
		t.Fatalf("duplicate record error = %v, want ErrRecordExists", err)
	}
	if _, err := index.Attach("segment-a", "record-2", 0); !errors.Is(err, impl.ErrInvalidArgument) {
		t.Fatalf("zero byte error = %v, want ErrInvalidArgument", err)
	}
	if _, err := index.Attach("segment-a", "record-2", 5000); !errors.Is(err, impl.ErrRecordTooLarge) {
		t.Fatalf("oversized record error = %v, want ErrRecordTooLarge", err)
	}
	appendRecord(t, index, "segment-a", "record-2", 3584)
	if _, err := index.Attach("segment-a", "record-3", 100); !errors.Is(err, impl.ErrSegmentFull) {
		t.Fatalf("full segment error = %v, want ErrSegmentFull", err)
	}
	if got := index.Tail("segment-a"); got != 4096 {
		t.Fatalf("Tail() after rejections = %d, want 4096", got)
	}
	if stats := index.Stats(); stats.Rejected == 0 || stats.Records != 2 {
		t.Fatalf("stats = %+v, want recorded rejections", stats)
	}
}

func TestSegmentAndRecordQuotaRejectsExtra(t *testing.T) {
	limits := testSegmentLimits()
	limits.MaxSegments = 2
	limits.MaxRecordsPerSegment = 2
	index := impl.NewWALSegmentIndex(limits)
	openSegment(t, index, "segment-a", 1, 8192)
	openSegment(t, index, "segment-b", 1, 8192)
	if _, err := index.Open("segment-c", 1, 8192); !errors.Is(err, impl.ErrSegmentCap) {
		t.Fatalf("segment over capacity error = %v, want ErrSegmentCap", err)
	}
	appendRecord(t, index, "segment-a", "record-1", 256)
	appendRecord(t, index, "segment-a", "record-2", 256)
	if _, err := index.Attach("segment-a", "record-3", 256); !errors.Is(err, impl.ErrRecordCap) {
		t.Fatalf("record over capacity error = %v, want ErrRecordCap", err)
	}
	if got := len(index.SegmentIDs()); got != 2 {
		t.Fatalf("len(SegmentIDs()) = %d, want 2", got)
	}
}

// Generation tombstone, export and concurrency.

func TestRetireWritesTombstoneAndPrune(t *testing.T) {
	limits := testSegmentLimits()
	limits.MaxTombstones = 1
	index := impl.NewWALSegmentIndex(limits)
	view := openSegment(t, index, "segment-a", 1, 4096)
	appendRecord(t, index, "segment-a", "record-1", 512)
	commitOffset(t, index, "segment-a", view.Base+512)
	if err := index.Retire("segment-a"); err != nil {
		t.Fatalf("Retire failed: %v", err)
	}
	if stored, ok := index.Segment("segment-a"); !ok || !stored.Retired {
		t.Fatalf("Segment() = %+v/%v, want a retired segment", stored, ok)
	}
	tombstone, ok := index.Tombstone("segment-a")
	if !ok || tombstone.ID != "segment-a" || tombstone.Generation != 1 || tombstone.Base != 0 || tombstone.Records != 1 || tombstone.Tail != 512 || tombstone.Durable != 512 {
		t.Fatalf("Tombstone() = %+v/%v, want the 512-byte record of generation 1", tombstone, ok)
	}
	if _, err := index.Attach("segment-a", "record-2", 256); !errors.Is(err, impl.ErrSegmentRetired) {
		t.Fatalf("attach after retire error = %v, want ErrSegmentRetired", err)
	}
	if _, err := index.Commit("segment-a", 0); !errors.Is(err, impl.ErrSegmentRetired) {
		t.Fatalf("commit after retire error = %v, want ErrSegmentRetired", err)
	}
	if err := index.Retire("segment-a"); !errors.Is(err, impl.ErrSegmentRetired) {
		t.Fatalf("repeated retire error = %v, want ErrSegmentRetired", err)
	}
	if _, ok := index.Lookup(0); ok {
		t.Fatalf("Lookup(0) still reports the retired span")
	}
	openSegment(t, index, "segment-b", 1, 2048)
	if err := index.Retire("segment-b"); !errors.Is(err, impl.ErrTombstoneCap) {
		t.Fatalf("tombstone over capacity error = %v, want ErrTombstoneCap", err)
	}
	if got := index.PruneTombstones(0); got != 1 {
		t.Fatalf("PruneTombstones(0) = %d, want 1", got)
	}
	if err := index.Retire("segment-b"); err != nil {
		t.Fatalf("Retire after pruning failed: %v", err)
	}
	if got := index.Stats().Retired; got != 2 {
		t.Fatalf("stats.Retired = %d, want 2", got)
	}
}

func TestExportLoadRoundTripRestoresIndex(t *testing.T) {
	index := newTestSegmentIndex()
	first := openSegment(t, index, "segment-a", 1, 8192)
	appendRecord(t, index, "segment-a", "record-1", 512)
	appendRecord(t, index, "segment-a", "record-2", 512)
	commitOffset(t, index, "segment-a", first.Base+1024)
	second := openSegment(t, index, "segment-b", 1, 4096)
	appendRecord(t, index, "segment-b", "record-1", 256)
	commitOffset(t, index, "segment-b", second.Base+256)
	if err := index.Retire("segment-b"); err != nil {
		t.Fatalf("Retire failed: %v", err)
	}
	snapshot, err := index.ExportIndex()
	if err != nil {
		t.Fatalf("ExportIndex failed: %v", err)
	}
	if got := index.EncodedSize(); got <= 0 {
		t.Fatalf("EncodedSize() = %d, want a positive byte count", got)
	}
	restored := impl.NewWALSegmentIndex(testSegmentLimits())
	if err := restored.LoadIndex(snapshot); err != nil {
		t.Fatalf("LoadIndex failed: %v", err)
	}
	if got := restored.Limits(); got != testSegmentLimits() {
		t.Fatalf("restored Limits() = %+v, want %+v", got, testSegmentLimits())
	}
	if got := restored.Generation("segment-a"); got != 1 {
		t.Fatalf("restored Generation() = %d, want 1", got)
	}
	if got := restored.Tail("segment-a"); got != 1024 {
		t.Fatalf("restored Tail() = %d, want 1024", got)
	}
	if got := restored.Durable("segment-a"); got != 1024 {
		t.Fatalf("restored Durable() = %d, want 1024", got)
	}
	records := restored.Records("segment-a")
	if len(records) != 2 || records[1].Key != "record-2" || records[1].Offset != 512 {
		t.Fatalf("restored Records() = %+v, want the two 512-byte records", records)
	}
	tombstones := restored.Tombstones()
	if len(tombstones) != 1 || tombstones[0].ID != "segment-b" || tombstones[0].Records != 1 || tombstones[0].Tail != 256 {
		t.Fatalf("restored Tombstones() = %+v, want the segment-b record", tombstones)
	}
	if stats := restored.Stats(); stats.Records != 2 || stats.Tombstones != 1 || stats.Retired != 1 {
		t.Fatalf("restored stats = %+v, want two records and one tombstone", stats)
	}
	if view, ok := restored.Lookup(0); !ok || view.ID != "segment-a" {
		t.Fatalf("restored Lookup(0) = %+v/%v, want segment-a", view, ok)
	}
	if _, ok := restored.Lookup(8192); ok {
		t.Fatalf("restored Lookup(8192) still reports the retired span")
	}
	appendRecord(t, restored, "segment-a", "record-3", 512)
	if got := restored.Tail("segment-a"); got != 1536 {
		t.Fatalf("Tail() after restore and append = %d, want 1536", got)
	}
}

func TestLoadIndexRejectsMalformedAndKeepsState(t *testing.T) {
	index := newTestSegmentIndex()
	view := openSegment(t, index, "segment-a", 1, 4096)
	appendRecord(t, index, "segment-a", "record-1", 512)
	commitOffset(t, index, "segment-a", view.Base+512)
	if err := index.LoadIndex(impl.SegmentSnapshot{}); !errors.Is(err, impl.ErrBadSnapshot) {
		t.Fatalf("empty snapshot error = %v, want ErrBadSnapshot", err)
	}
	if got := index.Tail("segment-a"); got != 512 {
		t.Fatalf("Tail() after rejected load = %d, want 512", got)
	}
	if got := len(index.Records("segment-a")); got != 1 {
		t.Fatalf("len(Records()) after rejected load = %d, want 1", got)
	}
	if got := len(index.SegmentIDs()); got != 1 {
		t.Fatalf("len(SegmentIDs()) after rejected load = %d, want 1", got)
	}
}

func TestConcurrentAttachDifferentRecords(t *testing.T) {
	index := newTestSegmentIndex()
	openSegment(t, index, "segment-a", 1, 65536)
	const workers = 8
	var wg sync.WaitGroup
	errs := make([]error, workers)
	wg.Add(workers)
	for i := 0; i < workers; i++ {
		go func(i int) {
			defer wg.Done()
			_, errs[i] = index.Attach("segment-a", recordKey(i), 256)
		}(i)
	}
	wg.Wait()
	for i, err := range errs {
		if err != nil {
			t.Fatalf("record %d failed: %v", i, err)
		}
	}
	if got := index.Tail("segment-a"); got != workers*256 {
		t.Fatalf("Tail() = %d, want %d", got, workers*256)
	}
	if got := len(index.Records("segment-a")); got != workers {
		t.Fatalf("len(Records()) = %d, want %d", got, workers)
	}
	if stats := index.Stats(); stats.Appended != workers {
		t.Fatalf("stats = %+v, want %d appends", stats, workers)
	}
	for i := 0; i < workers; i++ {
		found := false
		for _, record := range index.Records("segment-a") {
			if record.Key == recordKey(i) {
				found = true
			}
		}
		if !found {
			t.Fatalf("record %d missing from the index", i)
		}
	}
}

func recordKey(i int) string {
	return "record-" + strconv.Itoa(i)
}
