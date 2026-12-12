package task

import (
	"errors"
	"sync"
	"testing"

	impl "gsb/batch70-go-security-audit-trail-index"
)

func testAuditLimits() impl.AuditLimits {
	return impl.AuditLimits{
		MaxTrails:           8,
		MaxSegmentsPerTrail: 4,
		MaxRecordsPerTrail:  1000,
		MaxBatchSize:        64,
		MaxOutstandingBatch: 16,
		MaxTombstones:       8,
	}
}

func newTestIndex() *impl.AuditTrailIndex {
	return impl.NewAuditTrailIndex(testAuditLimits())
}

func openTrail(t *testing.T, index *impl.AuditTrailIndex, id string, generation uint64, capacity int) impl.TrailView {
	t.Helper()
	view, err := index.Open(id, generation, capacity)
	if err != nil {
		t.Fatalf("Open(%q, %d, %d) failed: %v", id, generation, capacity, err)
	}
	return view
}

func attachSegment(t *testing.T, index *impl.AuditTrailIndex, id, segment string, priority int) impl.SegmentView {
	t.Helper()
	view, err := index.Attach(id, segment, priority)
	if err != nil {
		t.Fatalf("Attach(%q, %q, %d) failed: %v", id, segment, priority, err)
	}
	return view
}

func commitBatch(t *testing.T, index *impl.AuditTrailIndex, id, segment string, batch uint64, count int) impl.BatchView {
	t.Helper()
	sealed, err := index.Commit(id, segment, batch, count)
	if err != nil {
		t.Fatalf("Commit(%q, %q, %d, %d) failed: %v", id, segment, batch, count, err)
	}
	return sealed
}

// Construction and limits.

func TestNewIndexStartsEmptyAndOpensTrail(t *testing.T) {
	index := newTestIndex()
	if got := len(index.TrailIDs()); got != 0 {
		t.Fatalf("len(TrailIDs()) = %d, want 0", got)
	}
	if got := index.Outstanding("trail-a"); got != 0 {
		t.Fatalf("Outstanding() = %d, want 0", got)
	}
	view := openTrail(t, index, "trail-a", 1, 40)
	if view.ID != "trail-a" || view.Generation != 1 || view.Capacity != 40 || view.Committed != 0 || view.Segments != 0 || view.Retired {
		t.Fatalf("trail view = %+v, want generation 1 with a capacity of 40", view)
	}
	if got := index.Generation("trail-a"); got != 1 {
		t.Fatalf("Generation() = %d, want 1", got)
	}
	stored, ok := index.Trail("trail-a")
	if !ok || stored.Capacity != 40 {
		t.Fatalf("Trail() = %+v/%v, want the registered trail", stored, ok)
	}
	if stats := index.Stats(); stats.Trails != 1 || stats.Records != 0 || stats.Sealed != 0 {
		t.Fatalf("stats = %+v, want one trail without batches", stats)
	}
}

func TestApplyLimitsReplacesAndRejectsInvalid(t *testing.T) {
	index := newTestIndex()
	limits := impl.AuditLimits{
		MaxTrails:           3,
		MaxSegmentsPerTrail: 2,
		MaxRecordsPerTrail:  50,
		MaxBatchSize:        8,
		MaxOutstandingBatch: 4,
		MaxTombstones:       2,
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
	cases := []impl.AuditLimits{
		{MaxTrails: 0, MaxSegmentsPerTrail: 2, MaxRecordsPerTrail: 50, MaxBatchSize: 8, MaxOutstandingBatch: 4, MaxTombstones: 2},
		{MaxTrails: 3, MaxSegmentsPerTrail: 0, MaxRecordsPerTrail: 50, MaxBatchSize: 8, MaxOutstandingBatch: 4, MaxTombstones: 2},
		{MaxTrails: 3, MaxSegmentsPerTrail: 2, MaxRecordsPerTrail: 0, MaxBatchSize: 8, MaxOutstandingBatch: 4, MaxTombstones: 2},
		{MaxTrails: 3, MaxSegmentsPerTrail: 2, MaxRecordsPerTrail: 50, MaxBatchSize: 0, MaxOutstandingBatch: 4, MaxTombstones: 2},
		{MaxTrails: 3, MaxSegmentsPerTrail: 2, MaxRecordsPerTrail: 50, MaxBatchSize: 8, MaxOutstandingBatch: 0, MaxTombstones: 2},
		{MaxTrails: 3, MaxSegmentsPerTrail: 2, MaxRecordsPerTrail: 50, MaxBatchSize: 8, MaxOutstandingBatch: 4, MaxTombstones: 0},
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

func TestOpenRegistersTrailCapacity(t *testing.T) {
	index := newTestIndex()
	view := openTrail(t, index, "trail-a", 1, 60)
	if view.ID != "trail-a" || view.Generation != 1 || view.Capacity != 60 || view.Committed != 0 || view.Segments != 0 || view.Retired {
		t.Fatalf("trail view = %+v, want generation 1 with a capacity of 60", view)
	}
	if got := index.Generation("trail-a"); got != 1 {
		t.Fatalf("Generation() = %d, want 1", got)
	}
	if got := len(index.TrailIDs()); got != 1 {
		t.Fatalf("len(TrailIDs()) = %d, want 1", got)
	}
	if stats := index.Stats(); stats.Trails != 1 || stats.Segments != 0 || stats.Records != 0 {
		t.Fatalf("stats = %+v, want one trail without segments", stats)
	}
}

func TestAttachRegistersSegmentPriority(t *testing.T) {
	index := newTestIndex()
	openTrail(t, index, "trail-a", 1, 60)
	view := attachSegment(t, index, "trail-a", "edge", 3)
	if view.Trail != "trail-a" || view.Segment != "edge" || view.Priority != 3 || view.Generation != 1 {
		t.Fatalf("segment = %+v, want edge with priority 3", view)
	}
	if stored, ok := index.Segment("trail-a", "edge"); !ok || stored.Priority != 3 {
		t.Fatalf("Segment() = %+v/%v, want the attached segment", stored, ok)
	}
	if stored, ok := index.Trail("trail-a"); !ok || stored.Segments != 1 {
		t.Fatalf("Trail() = %+v/%v, want one segment", stored, ok)
	}
	if stats := index.Stats(); stats.Segments != 1 {
		t.Fatalf("stats = %+v, want one segment", stats)
	}
}

func TestCommitSealsBatchAndConsumesRecords(t *testing.T) {
	index := newTestIndex()
	openTrail(t, index, "trail-a", 1, 100)
	attachSegment(t, index, "trail-a", "edge", 3)
	sealed := commitBatch(t, index, "trail-a", "edge", 7, 5)
	if sealed.Trail != "trail-a" || sealed.Segment != "edge" || sealed.Batch != 7 || sealed.Count != 5 || sealed.Position != 0 || sealed.Generation != 1 {
		t.Fatalf("batch = %+v, want five records at chain position 0", sealed)
	}
	if stored, ok := index.Trail("trail-a"); !ok || stored.Committed != 5 {
		t.Fatalf("Trail() = %+v/%v, want five committed records", stored, ok)
	}
	if got := index.Outstanding("trail-a"); got != 1 {
		t.Fatalf("Outstanding() = %d, want 1", got)
	}
	if stored, ok := index.Batch("trail-a", 7); !ok || stored.Count != 5 {
		t.Fatalf("Batch() = %+v/%v, want the sealed batch", stored, ok)
	}
	if chain := index.Chain("trail-a"); len(chain) != 1 || chain[0].Batch != 7 {
		t.Fatalf("Chain() = %+v, want batch 7", chain)
	}
	if stats := index.Stats(); stats.Sealed != 1 || stats.Records != 5 {
		t.Fatalf("stats = %+v, want one batch holding five records", stats)
	}
}

func TestRollbackReturnsRecords(t *testing.T) {
	index := newTestIndex()
	openTrail(t, index, "trail-a", 1, 100)
	attachSegment(t, index, "trail-a", "edge", 2)
	commitBatch(t, index, "trail-a", "edge", 4, 6)
	if err := index.Rollback("trail-a", 4); err != nil {
		t.Fatalf("Rollback failed: %v", err)
	}
	if _, ok := index.Batch("trail-a", 4); ok {
		t.Fatalf("Batch() still reports the rolled back batch")
	}
	if stored, ok := index.Trail("trail-a"); !ok || stored.Committed != 0 {
		t.Fatalf("Trail() = %+v/%v, want no committed records", stored, ok)
	}
	if got := index.Outstanding("trail-a"); got != 0 {
		t.Fatalf("Outstanding() = %d, want 0", got)
	}
	if chain := index.Chain("trail-a"); len(chain) != 0 {
		t.Fatalf("Chain() = %+v, want no batches", chain)
	}
	if stats := index.Stats(); stats.RolledBack != 1 || stats.Sealed != 1 {
		t.Fatalf("stats = %+v, want one rollback after one seal", stats)
	}
}

func TestChainMergesBatchesInSequenceOrder(t *testing.T) {
	index := newTestIndex()
	openTrail(t, index, "trail-a", 1, 100)
	attachSegment(t, index, "trail-a", "edge", 1)
	commitBatch(t, index, "trail-a", "edge", 9, 1)
	commitBatch(t, index, "trail-a", "edge", 2, 1)
	commitBatch(t, index, "trail-a", "edge", 5, 1)
	chain := index.Chain("trail-a")
	if len(chain) != 3 {
		t.Fatalf("len(Chain()) = %d, want 3", len(chain))
	}
	for i, want := range []uint64{2, 5, 9} {
		if chain[i].Batch != want {
			t.Fatalf("chain[%d] = %d, want %d", i, chain[i].Batch, want)
		}
		if chain[i].Position != i {
			t.Fatalf("chain[%d].Position = %d, want %d", i, chain[i].Position, i)
		}
	}
	if stats := index.Stats(); stats.Compares <= 0 {
		t.Fatalf("stats = %+v, want merge comparisons recorded", stats)
	}
}

// Rejections.

func TestOpenRejectsDuplicateAndStaleGeneration(t *testing.T) {
	index := newTestIndex()
	openTrail(t, index, "trail-a", 1, 50)
	attachSegment(t, index, "trail-a", "edge", 1)
	commitBatch(t, index, "trail-a", "edge", 1, 2)
	if _, err := index.Open("trail-a", 1, 50); !errors.Is(err, impl.ErrTrailExists) {
		t.Fatalf("duplicate generation error = %v, want ErrTrailExists", err)
	}
	if _, err := index.Open("trail-a", 0, 50); !errors.Is(err, impl.ErrInvalidArgument) {
		t.Fatalf("zero generation error = %v, want ErrInvalidArgument", err)
	}
	next := openTrail(t, index, "trail-a", 2, 60)
	if next.Generation != 2 || next.Committed != 0 || next.Segments != 1 {
		t.Fatalf("next generation = %+v, want generation 2 with one segment and no records", next)
	}
	if got := index.Outstanding("trail-a"); got != 0 {
		t.Fatalf("Outstanding() after the switch = %d, want 0", got)
	}
	if _, ok := index.Batch("trail-a", 1); ok {
		t.Fatalf("Batch() still reports a batch of the old generation")
	}
	if _, err := index.Open("trail-a", 1, 50); !errors.Is(err, impl.ErrStaleGeneration) {
		t.Fatalf("stale generation error = %v, want ErrStaleGeneration", err)
	}
}

func TestAttachRejectsDuplicateAndZeroPriority(t *testing.T) {
	index := newTestIndex()
	openTrail(t, index, "trail-a", 1, 60)
	attachSegment(t, index, "trail-a", "edge", 2)
	if _, err := index.Attach("trail-a", "edge", 2); !errors.Is(err, impl.ErrSegmentExists) {
		t.Fatalf("duplicate segment error = %v, want ErrSegmentExists", err)
	}
	if _, err := index.Attach("trail-a", "cold", 0); !errors.Is(err, impl.ErrInvalidArgument) {
		t.Fatalf("zero priority error = %v, want ErrInvalidArgument", err)
	}
	if _, err := index.Attach("trail-a", "archive", -1); !errors.Is(err, impl.ErrInvalidArgument) {
		t.Fatalf("negative priority error = %v, want ErrInvalidArgument", err)
	}
	if _, err := index.Attach("trail-missing", "edge", 1); !errors.Is(err, impl.ErrTrailNotFound) {
		t.Fatalf("unknown trail error = %v, want ErrTrailNotFound", err)
	}
	if stored, ok := index.Trail("trail-a"); !ok || stored.Segments != 1 {
		t.Fatalf("Trail() = %+v/%v, want one segment", stored, ok)
	}
}

func TestCommitRejectsDuplicateAndOverCapacity(t *testing.T) {
	index := newTestIndex()
	openTrail(t, index, "trail-a", 1, 10)
	attachSegment(t, index, "trail-a", "edge", 2)
	commitBatch(t, index, "trail-a", "edge", 1, 5)
	if _, err := index.Commit("trail-a", "edge", 1, 5); !errors.Is(err, impl.ErrBatchExists) {
		t.Fatalf("duplicate batch error = %v, want ErrBatchExists", err)
	}
	if _, err := index.Commit("trail-a", "edge", 2, 6); !errors.Is(err, impl.ErrChainCap) {
		t.Fatalf("exhausted chain error = %v, want ErrChainCap", err)
	}
	if _, err := index.Commit("trail-a", "edge", 3, 0); !errors.Is(err, impl.ErrInvalidArgument) {
		t.Fatalf("zero count error = %v, want ErrInvalidArgument", err)
	}
	if _, err := index.Commit("trail-a", "edge", 4, 65); !errors.Is(err, impl.ErrBatchTooLarge) {
		t.Fatalf("oversized batch error = %v, want ErrBatchTooLarge", err)
	}
	if stored, ok := index.Trail("trail-a"); !ok || stored.Committed != 5 {
		t.Fatalf("Trail() = %+v/%v, want five committed records", stored, ok)
	}
	if got := index.Outstanding("trail-a"); got != 1 {
		t.Fatalf("Outstanding() after rejections = %d, want 1", got)
	}
	if stats := index.Stats(); stats.Sealed != 1 || stats.Rejected == 0 {
		t.Fatalf("stats = %+v, want one seal and recorded rejections", stats)
	}
}

func TestRetireRejectsBusyTrailAndUnknown(t *testing.T) {
	index := newTestIndex()
	if err := index.Retire("trail-missing"); !errors.Is(err, impl.ErrTrailNotFound) {
		t.Fatalf("unknown retire error = %v, want ErrTrailNotFound", err)
	}
	openTrail(t, index, "trail-a", 1, 20)
	attachSegment(t, index, "trail-a", "edge", 1)
	commitBatch(t, index, "trail-a", "edge", 1, 2)
	if err := index.Retire("trail-a"); !errors.Is(err, impl.ErrTrailBusy) {
		t.Fatalf("retire with sealed batches error = %v, want ErrTrailBusy", err)
	}
	if err := index.Rollback("trail-a", 1); err != nil {
		t.Fatalf("Rollback failed: %v", err)
	}
	if err := index.Retire("trail-a"); err != nil {
		t.Fatalf("Retire failed: %v", err)
	}
	if !index.Retired("trail-a") {
		t.Fatalf("Retired() = false, want true")
	}
	if stored, ok := index.Trail("trail-a"); !ok || !stored.Retired {
		t.Fatalf("Trail() = %+v/%v, want a retired trail", stored, ok)
	}
	tombstone, ok := index.Tombstone("trail-a")
	if !ok || tombstone.ID != "trail-a" || tombstone.Generation != 1 || tombstone.Records != 0 {
		t.Fatalf("Tombstone() = %+v/%v, want a clean tombstone of generation 1", tombstone, ok)
	}
	if got := len(index.Tombstones()); got != 1 {
		t.Fatalf("len(Tombstones()) = %d, want 1", got)
	}
	if _, err := index.Commit("trail-a", "edge", 2, 1); !errors.Is(err, impl.ErrTrailRetired) {
		t.Fatalf("commit after retire error = %v, want ErrTrailRetired", err)
	}
	if err := index.Retire("trail-a"); !errors.Is(err, impl.ErrTrailRetired) {
		t.Fatalf("repeated retire error = %v, want ErrTrailRetired", err)
	}
}

// Quotas.

func TestTrailQuotaRejectsExtraTrail(t *testing.T) {
	limits := testAuditLimits()
	limits.MaxTrails = 2
	index := impl.NewAuditTrailIndex(limits)
	openTrail(t, index, "trail-a", 1, 20)
	openTrail(t, index, "trail-b", 1, 20)
	if _, err := index.Open("trail-c", 1, 20); !errors.Is(err, impl.ErrTrailCap) {
		t.Fatalf("trail over capacity error = %v, want ErrTrailCap", err)
	}
	if got := len(index.TrailIDs()); got != 2 {
		t.Fatalf("len(TrailIDs()) = %d, want 2", got)
	}
}

func TestSegmentAndBatchQuotaRejectsExtra(t *testing.T) {
	limits := testAuditLimits()
	limits.MaxSegmentsPerTrail = 2
	limits.MaxOutstandingBatch = 2
	index := impl.NewAuditTrailIndex(limits)
	openTrail(t, index, "trail-a", 1, 100)
	attachSegment(t, index, "trail-a", "edge", 1)
	attachSegment(t, index, "trail-a", "cold", 1)
	if _, err := index.Attach("trail-a", "archive", 1); !errors.Is(err, impl.ErrSegmentCap) {
		t.Fatalf("segment over capacity error = %v, want ErrSegmentCap", err)
	}
	commitBatch(t, index, "trail-a", "edge", 1, 1)
	commitBatch(t, index, "trail-a", "cold", 2, 1)
	if _, err := index.Commit("trail-a", "edge", 3, 1); !errors.Is(err, impl.ErrBatchCap) {
		t.Fatalf("batch over capacity error = %v, want ErrBatchCap", err)
	}
	if got := index.Outstanding("trail-a"); got != 2 {
		t.Fatalf("Outstanding() = %d, want 2", got)
	}
}

func TestTombstoneQuotaRejectsExtraRetire(t *testing.T) {
	limits := testAuditLimits()
	limits.MaxTrails = 3
	limits.MaxTombstones = 1
	index := impl.NewAuditTrailIndex(limits)
	openTrail(t, index, "trail-a", 1, 20)
	openTrail(t, index, "trail-b", 1, 20)
	if err := index.Retire("trail-a"); err != nil {
		t.Fatalf("Retire(trail-a) failed: %v", err)
	}
	if err := index.Retire("trail-b"); !errors.Is(err, impl.ErrTombstoneCap) {
		t.Fatalf("tombstone over capacity error = %v, want ErrTombstoneCap", err)
	}
	if index.Retired("trail-b") {
		t.Fatalf("Retired() = true after a rejected retire")
	}
	if got := len(index.Tombstones()); got != 1 {
		t.Fatalf("len(Tombstones()) = %d, want 1", got)
	}
}

// Export and load.

func TestExportLoadRoundTripRestoresIndex(t *testing.T) {
	index := newTestIndex()
	openTrail(t, index, "trail-a", 1, 60)
	attachSegment(t, index, "trail-a", "edge", 2)
	commitBatch(t, index, "trail-a", "edge", 5, 4)
	openTrail(t, index, "trail-b", 1, 30)
	attachSegment(t, index, "trail-b", "cold", 1)
	commitBatch(t, index, "trail-b", "cold", 6, 3)
	if err := index.Rollback("trail-b", 6); err != nil {
		t.Fatalf("Rollback failed: %v", err)
	}
	if err := index.Retire("trail-b"); err != nil {
		t.Fatalf("Retire failed: %v", err)
	}
	snapshot, err := index.ExportLedger()
	if err != nil {
		t.Fatalf("ExportLedger failed: %v", err)
	}
	if got := index.CachedBytes(); got <= 0 {
		t.Fatalf("CachedBytes() = %d, want a positive byte count", got)
	}
	restored := impl.NewAuditTrailIndex(testAuditLimits())
	if err := restored.LoadLedger(snapshot); err != nil {
		t.Fatalf("LoadLedger failed: %v", err)
	}
	if got := restored.Limits(); got != testAuditLimits() {
		t.Fatalf("restored Limits() = %+v, want %+v", got, testAuditLimits())
	}
	if got := restored.Generation("trail-a"); got != 1 {
		t.Fatalf("restored Generation() = %d, want 1", got)
	}
	if stored, ok := restored.Trail("trail-a"); !ok || stored.Committed != 4 || stored.Capacity != 60 {
		t.Fatalf("restored Trail() = %+v/%v, want four committed records in a 60-record trail", stored, ok)
	}
	if stored, ok := restored.Batch("trail-a", 5); !ok || stored.Count != 4 {
		t.Fatalf("restored Batch() = %+v/%v, want the four-record batch", stored, ok)
	}
	if tombstones := restored.Tombstones(); len(tombstones) != 1 || tombstones[0] != "trail-b" {
		t.Fatalf("restored Tombstones() = %+v, want [trail-b]", tombstones)
	}
	if stats := restored.Stats(); stats.Records != 4 || stats.Tombstones != 1 {
		t.Fatalf("restored stats = %+v, want four records and one tombstone", stats)
	}
	commitBatch(t, restored, "trail-a", "edge", 7, 2)
	if stored, ok := restored.Trail("trail-a"); !ok || stored.Committed != 6 {
		t.Fatalf("Trail() after restore and commit = %+v/%v, want six committed records", stored, ok)
	}
}

func TestLoadLedgerRejectsMalformedAndKeepsState(t *testing.T) {
	index := newTestIndex()
	openTrail(t, index, "trail-a", 1, 40)
	attachSegment(t, index, "trail-a", "edge", 1)
	commitBatch(t, index, "trail-a", "edge", 1, 2)
	if err := index.LoadLedger(impl.AuditSnapshot{}); !errors.Is(err, impl.ErrBadSnapshot) {
		t.Fatalf("empty snapshot error = %v, want ErrBadSnapshot", err)
	}
	if stored, ok := index.Trail("trail-a"); !ok || stored.Committed != 2 {
		t.Fatalf("Trail() after rejected load = %+v/%v, want two committed records", stored, ok)
	}
	if _, ok := index.Batch("trail-a", 1); !ok {
		t.Fatalf("Batch() missing after rejected load")
	}
	if got := len(index.TrailIDs()); got != 1 {
		t.Fatalf("len(TrailIDs()) after rejected load = %d, want 1", got)
	}
}

// Concurrency.

func TestConcurrentCommitDifferentBatches(t *testing.T) {
	index := newTestIndex()
	openTrail(t, index, "trail-a", 1, 1000)
	attachSegment(t, index, "trail-a", "edge", 1)
	const workers = 8
	var wg sync.WaitGroup
	errs := make([]error, workers)
	wg.Add(workers)
	for i := 0; i < workers; i++ {
		go func(i int) {
			defer wg.Done()
			_, errs[i] = index.Commit("trail-a", "edge", uint64(i+1), 1)
		}(i)
	}
	wg.Wait()
	for i, err := range errs {
		if err != nil {
			t.Fatalf("batch %d failed: %v", i, err)
		}
	}
	if stored, ok := index.Trail("trail-a"); !ok || stored.Committed != workers {
		t.Fatalf("Trail() = %+v/%v, want %d committed records", stored, ok, workers)
	}
	if got := index.Outstanding("trail-a"); got != workers {
		t.Fatalf("Outstanding() = %d, want %d", got, workers)
	}
	if stats := index.Stats(); stats.Sealed != workers {
		t.Fatalf("stats = %+v, want %d seals", stats, workers)
	}
	for i := 0; i < workers; i++ {
		if _, ok := index.Batch("trail-a", uint64(i+1)); !ok {
			t.Fatalf("batch %d missing from the index", i+1)
		}
	}
}

func TestConcurrentRollbackDifferentBatches(t *testing.T) {
	index := newTestIndex()
	openTrail(t, index, "trail-a", 1, 1000)
	attachSegment(t, index, "trail-a", "edge", 1)
	const workers = 8
	for i := 0; i < workers; i++ {
		commitBatch(t, index, "trail-a", "edge", uint64(i+1), 1)
	}
	var wg sync.WaitGroup
	errs := make([]error, workers)
	wg.Add(workers)
	for i := 0; i < workers; i++ {
		go func(i int) {
			defer wg.Done()
			errs[i] = index.Rollback("trail-a", uint64(i+1))
		}(i)
	}
	wg.Wait()
	for i, err := range errs {
		if err != nil {
			t.Fatalf("rollback of batch %d failed: %v", i+1, err)
		}
	}
	if stored, ok := index.Trail("trail-a"); !ok || stored.Committed != 0 {
		t.Fatalf("Trail() = %+v/%v, want no committed records", stored, ok)
	}
	if got := index.Outstanding("trail-a"); got != 0 {
		t.Fatalf("Outstanding() = %d, want 0", got)
	}
	if stats := index.Stats(); stats.RolledBack != workers || stats.Sealed != workers {
		t.Fatalf("stats = %+v, want %d seals and %d rollbacks", stats, workers, workers)
	}
}
