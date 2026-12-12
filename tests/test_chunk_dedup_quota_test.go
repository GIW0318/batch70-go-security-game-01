package task

import (
	"errors"
	"fmt"
	"math"
	"sync"
	"testing"

	impl "gsb/batch70-go-infra-chunk-dedup-quota"
)

func testLimits() impl.Limits {
	return impl.Limits{
		MaxChunks:       8,
		MaxBatchChunks:  4,
		MaxOwners:       3,
		PhysicalBytes:   4096,
		TargetChunkSize: 256,
	}
}

func mustOpen(t *testing.T, l *impl.ChunkDedupLedger, id, fingerprint string, logicalBytes int64) impl.Chunk {
	t.Helper()
	chunk, err := l.Open(id, fingerprint, logicalBytes)
	if err != nil {
		t.Fatalf("Open(%q, %q) failed: %v", id, fingerprint, err)
	}
	return chunk
}

func mustAttach(t *testing.T, l *impl.ChunkDedupLedger, id, owner string) impl.Chunk {
	t.Helper()
	chunk, err := l.Attach(id, owner)
	if err != nil {
		t.Fatalf("Attach(%q, %q) failed: %v", id, owner, err)
	}
	return chunk
}

func mustCommit(t *testing.T, l *impl.ChunkDedupLedger, batchID string, chunkIDs []string) impl.Batch {
	t.Helper()
	batch, err := l.Commit(batchID, chunkIDs)
	if err != nil {
		t.Fatalf("Commit(%q) failed: %v", batchID, err)
	}
	return batch
}

// ---- 构造与配置 ----

func TestOpenRegistersChunkWithFirstGeneration(t *testing.T) {
	l := impl.NewChunkDedupLedger(testLimits())
	chunk := mustOpen(t, l, "chunk-1", "fp-a", 128)
	if chunk.ID != "chunk-1" || chunk.Fingerprint != "fp-a" || chunk.LogicalBytes != 128 {
		t.Fatalf("chunk = %+v, want the registered 128-byte block", chunk)
	}
	if chunk.State != impl.ChunkOpen || chunk.RefCount != 0 || chunk.Generation != 1 {
		t.Fatalf("chunk = %+v, want an open block on generation one", chunk)
	}
	stored, err := l.Chunk("chunk-1")
	if err != nil || stored.ID != "chunk-1" || stored.LogicalBytes != 128 {
		t.Fatalf("Chunk = %+v/%v, want the registered block", stored, err)
	}
	generation, err := l.GenerationOf("chunk-1")
	if err != nil || generation != 1 {
		t.Fatalf("GenerationOf = %d/%v, want 1", generation, err)
	}
	logical, err := l.LogicalBytes()
	if err != nil || logical != 128 {
		t.Fatalf("LogicalBytes = %d/%v, want 128", logical, err)
	}
	physical, err := l.PhysicalBytes()
	if err != nil || physical != 128 {
		t.Fatalf("PhysicalBytes = %d/%v, want 128", physical, err)
	}
	stats, err := l.Stats()
	if err != nil || stats.Chunks != 1 || stats.Open != 1 || stats.PhysicalBytes != 128 {
		t.Fatalf("Stats = %+v/%v, want one open block of 128 physical bytes", stats, err)
	}
}

func TestApplyLimitsReplacesBounds(t *testing.T) {
	l := impl.NewChunkDedupLedger(testLimits())
	limits := impl.Limits{
		MaxChunks:       4,
		MaxBatchChunks:  2,
		MaxOwners:       2,
		PhysicalBytes:   1024,
		TargetChunkSize: 64,
	}
	if err := l.ApplyLimits(limits); err != nil {
		t.Fatalf("ApplyLimits failed: %v", err)
	}
	got, err := l.Limits()
	if err != nil || got != limits {
		t.Fatalf("Limits = %+v/%v, want %+v", got, err, limits)
	}
	for i := 0; i < 4; i++ {
		mustOpen(t, l, fmt.Sprintf("chunk-cfg-%d", i), fmt.Sprintf("fp-cfg-%d", i), 64)
	}
	if _, err := l.Open("chunk-cfg-over", "fp-cfg-over", 64); !errors.Is(err, impl.ErrChunkCap) {
		t.Fatalf("over-cap error = %v, want ErrChunkCap", err)
	}
	tooSmall := limits
	tooSmall.MaxChunks = 1
	if err := l.ApplyLimits(tooSmall); !errors.Is(err, impl.ErrLimitTooSmall) {
		t.Fatalf("shrunken limits error = %v, want ErrLimitTooSmall", err)
	}
	invalid := limits
	invalid.MaxChunks = 0
	if err := l.ApplyLimits(invalid); !errors.Is(err, impl.ErrInvalidArgument) {
		t.Fatalf("invalid limits error = %v, want ErrInvalidArgument", err)
	}
	kept, err := l.Limits()
	if err != nil || kept != limits {
		t.Fatalf("Limits after rejected changes = %+v/%v, want %+v", kept, err, limits)
	}
	stats, err := l.Stats()
	if err != nil || stats.Chunks != 4 {
		t.Fatalf("Stats = %+v/%v, want four blocks", stats, err)
	}
}

func TestEmptyLedgerReportsZeroState(t *testing.T) {
	l := impl.NewChunkDedupLedger(testLimits())
	limits, err := l.Limits()
	if err != nil || limits != testLimits() {
		t.Fatalf("Limits = %+v/%v, want the configured bounds", limits, err)
	}
	stats, err := l.Stats()
	if err != nil || stats != (impl.Stats{}) {
		t.Fatalf("Stats = %+v/%v, want zero counters", stats, err)
	}
	generation, err := l.Generation()
	if err != nil || generation != 0 {
		t.Fatalf("Generation = %d/%v, want 0", generation, err)
	}
	chunks, err := l.Chunks()
	if err != nil || len(chunks) != 0 {
		t.Fatalf("Chunks = %v/%v, want none", chunks, err)
	}
	logical, err := l.LogicalBytes()
	if err != nil || logical != 0 {
		t.Fatalf("LogicalBytes = %d/%v, want 0", logical, err)
	}
	physical, err := l.PhysicalBytes()
	if err != nil || physical != 0 {
		t.Fatalf("PhysicalBytes = %d/%v, want 0", physical, err)
	}
	ratio, err := l.DedupRatio()
	if err != nil || ratio != 0 {
		t.Fatalf("DedupRatio = %v/%v, want 0", ratio, err)
	}
	queue, err := l.ReclaimQueue()
	if err != nil || len(queue) != 0 {
		t.Fatalf("ReclaimQueue = %v/%v, want none", queue, err)
	}
}

// ---- 主路径 ----

func TestOpenMergesDuplicateFingerprints(t *testing.T) {
	l := impl.NewChunkDedupLedger(testLimits())
	first := mustOpen(t, l, "chunk-1", "fp-shared", 128)
	second := mustOpen(t, l, "chunk-2", "fp-shared", 128)
	if first.Generation != 1 || second.Generation != 1 {
		t.Fatalf("generations = %d/%d, want both handles on generation one", first.Generation, second.Generation)
	}
	physical, err := l.PhysicalBytes()
	if err != nil || physical != 128 {
		t.Fatalf("PhysicalBytes = %d/%v, want one shared extent of 128 bytes", physical, err)
	}
	logical, err := l.LogicalBytes()
	if err != nil || logical != 256 {
		t.Fatalf("LogicalBytes = %d/%v, want 256 logical bytes", logical, err)
	}
	ratio, err := l.DedupRatio()
	if err != nil || math.Abs(ratio-2.0) > 1e-9 {
		t.Fatalf("DedupRatio = %v/%v, want 2.0", ratio, err)
	}
	stats, err := l.Stats()
	if err != nil || stats.Duplicates != 1 || stats.PhysicalBytes != 128 {
		t.Fatalf("Stats = %+v/%v, want one duplicate and 128 physical bytes", stats, err)
	}
	retired, err := l.Retire("chunk-1")
	if err != nil || retired.State != impl.ChunkReclaimed {
		t.Fatalf("Retire = %+v/%v, want the first handle reclaimed", retired, err)
	}
	physical, err = l.PhysicalBytes()
	if err != nil || physical != 128 {
		t.Fatalf("PhysicalBytes after first retire = %d/%v, want the extent kept for the second handle", physical, err)
	}
	if _, err := l.Retire("chunk-2"); err != nil {
		t.Fatalf("Retire(chunk-2) failed: %v", err)
	}
	physical, err = l.PhysicalBytes()
	if err != nil || physical != 0 {
		t.Fatalf("PhysicalBytes after both retires = %d/%v, want 0", physical, err)
	}
}

func TestAttachCountsOwnersPerChunk(t *testing.T) {
	l := impl.NewChunkDedupLedger(testLimits())
	mustOpen(t, l, "chunk-1", "fp-a", 128)
	mustAttach(t, l, "chunk-1", "owner-b")
	chunk := mustAttach(t, l, "chunk-1", "owner-a")
	if chunk.RefCount != 2 || chunk.State != impl.ChunkOpen {
		t.Fatalf("chunk = %+v, want two references on an open block", chunk)
	}
	refs, err := l.Refs("chunk-1")
	if err != nil || len(refs) != 2 || refs[0] != "owner-a" || refs[1] != "owner-b" {
		t.Fatalf("Refs = %v/%v, want the sorted owner list", refs, err)
	}
	count, err := l.RefCount("chunk-1")
	if err != nil || count != 2 {
		t.Fatalf("RefCount = %d/%v, want 2", count, err)
	}
	stats, err := l.Stats()
	if err != nil || stats.Refs != 2 {
		t.Fatalf("Stats = %+v/%v, want two live references", stats, err)
	}
}

func TestCommitTracksBatchReferences(t *testing.T) {
	l := impl.NewChunkDedupLedger(testLimits())
	mustOpen(t, l, "chunk-1", "fp-a", 128)
	mustOpen(t, l, "chunk-2", "fp-b", 128)
	batch := mustCommit(t, l, "batch-1", []string{"chunk-1", "chunk-2"})
	if batch.ID != "batch-1" || batch.Chunks != 2 || batch.State != impl.BatchCommitted {
		t.Fatalf("batch = %+v, want a committed batch of two blocks", batch)
	}
	stored, err := l.Batch("batch-1")
	if err != nil || stored.Chunks != 2 || stored.State != impl.BatchCommitted {
		t.Fatalf("Batch = %+v/%v, want the committed batch", stored, err)
	}
	for _, id := range []string{"chunk-1", "chunk-2"} {
		chunk, err := l.Chunk(id)
		if err != nil || chunk.RefCount != 1 || chunk.State != impl.ChunkCommitted {
			t.Fatalf("Chunk(%q) = %+v/%v, want one batch reference on a committed block", id, chunk, err)
		}
	}
	stats, err := l.Stats()
	if err != nil || stats.Batches != 1 || stats.Committed != 2 || stats.Refs != 2 {
		t.Fatalf("Stats = %+v/%v, want one batch and two committed blocks", stats, err)
	}
}

func TestRollbackRestoresOpenChunks(t *testing.T) {
	l := impl.NewChunkDedupLedger(testLimits())
	mustOpen(t, l, "chunk-1", "fp-a", 128)
	mustOpen(t, l, "chunk-2", "fp-b", 128)
	mustCommit(t, l, "batch-1", []string{"chunk-1", "chunk-2"})
	rolled, err := l.Rollback("batch-1")
	if err != nil || rolled.State != impl.BatchRolledBack {
		t.Fatalf("Rollback = %+v/%v, want a rolled back batch", rolled, err)
	}
	for _, id := range []string{"chunk-1", "chunk-2"} {
		chunk, err := l.Chunk(id)
		if err != nil || chunk.RefCount != 0 || chunk.State != impl.ChunkOpen {
			t.Fatalf("Chunk(%q) = %+v/%v, want an open block without references", id, chunk, err)
		}
	}
	if _, err := l.Rollback("batch-1"); !errors.Is(err, impl.ErrBatchState) {
		t.Fatalf("second rollback error = %v, want ErrBatchState", err)
	}
	stats, err := l.Stats()
	if err != nil || stats.RolledBack != 1 || stats.Committed != 0 || stats.Refs != 0 {
		t.Fatalf("Stats = %+v/%v, want one rollback and no live references", stats, err)
	}
}

func TestRetireAndRollbackReclaimChunk(t *testing.T) {
	l := impl.NewChunkDedupLedger(testLimits())
	mustOpen(t, l, "chunk-1", "fp-a", 128)
	mustCommit(t, l, "batch-1", []string{"chunk-1"})
	retired, err := l.Retire("chunk-1")
	if err != nil || retired.State != impl.ChunkRetired || retired.RefCount != 1 {
		t.Fatalf("Retire = %+v/%v, want a retired block holding one batch reference", retired, err)
	}
	physical, err := l.PhysicalBytes()
	if err != nil || physical != 128 {
		t.Fatalf("PhysicalBytes = %d/%v, want the retired extent still charged", physical, err)
	}
	queue, err := l.ReclaimQueue()
	if err != nil || len(queue) != 1 || queue[0] != "chunk-1" {
		t.Fatalf("ReclaimQueue = %v/%v, want the retired block", queue, err)
	}
	if _, err := l.Rollback("batch-1"); err != nil {
		t.Fatalf("Rollback failed: %v", err)
	}
	reclaimed, err := l.Chunk("chunk-1")
	if err != nil || reclaimed.State != impl.ChunkReclaimed {
		t.Fatalf("Chunk after rollback = %+v/%v, want the block reclaimed", reclaimed, err)
	}
	physical, err = l.PhysicalBytes()
	if err != nil || physical != 0 {
		t.Fatalf("PhysicalBytes after rollback = %d/%v, want 0", physical, err)
	}
	queue, err = l.ReclaimQueue()
	if err != nil || len(queue) != 0 {
		t.Fatalf("ReclaimQueue after rollback = %v/%v, want empty", queue, err)
	}
	generation, err := l.Generation()
	if err != nil || generation != 1 {
		t.Fatalf("Generation = %d/%v, want the counter to stay at 1", generation, err)
	}
	stats, err := l.Stats()
	if err != nil || stats.Retired != 1 || stats.Reclaimed != 1 || stats.Chunks != 0 {
		t.Fatalf("Stats = %+v/%v, want one retired and one reclaimed block", stats, err)
	}
}

// ---- 拒绝 ----

func TestOpenRejectsDuplicateChunkID(t *testing.T) {
	l := impl.NewChunkDedupLedger(testLimits())
	mustOpen(t, l, "chunk-1", "fp-a", 128)
	if _, err := l.Open("chunk-1", "fp-b", 256); !errors.Is(err, impl.ErrDuplicateChunk) {
		t.Fatalf("duplicate chunk error = %v, want ErrDuplicateChunk", err)
	}
	stored, err := l.Chunk("chunk-1")
	if err != nil || stored.Fingerprint != "fp-a" || stored.LogicalBytes != 128 {
		t.Fatalf("Chunk = %+v/%v, want the original block", stored, err)
	}
	logical, err := l.LogicalBytes()
	if err != nil || logical != 128 {
		t.Fatalf("LogicalBytes = %d/%v, want the original 128 bytes", logical, err)
	}
	stats, err := l.Stats()
	if err != nil || stats.Chunks != 1 || stats.Rejections != 1 {
		t.Fatalf("Stats = %+v/%v, want one block and one rejection", stats, err)
	}
}

func TestAttachRejectsUnknownAndRetiredChunk(t *testing.T) {
	l := impl.NewChunkDedupLedger(testLimits())
	if _, err := l.Attach("chunk-missing", "owner-a"); !errors.Is(err, impl.ErrChunkNotFound) {
		t.Fatalf("unknown attach error = %v, want ErrChunkNotFound", err)
	}
	mustOpen(t, l, "chunk-1", "fp-a", 128)
	mustCommit(t, l, "batch-1", []string{"chunk-1"})
	if _, err := l.Retire("chunk-1"); err != nil {
		t.Fatalf("Retire failed: %v", err)
	}
	if _, err := l.Attach("chunk-1", "owner-a"); !errors.Is(err, impl.ErrChunkRetired) {
		t.Fatalf("retired attach error = %v, want ErrChunkRetired", err)
	}
	refs, err := l.Refs("chunk-1")
	if err != nil || len(refs) != 0 {
		t.Fatalf("Refs = %v/%v, want no owner references", refs, err)
	}
	count, err := l.RefCount("chunk-1")
	if err != nil || count != 1 {
		t.Fatalf("RefCount = %d/%v, want the single batch reference", count, err)
	}
	queue, err := l.ReclaimQueue()
	if err != nil || len(queue) != 1 || queue[0] != "chunk-1" {
		t.Fatalf("ReclaimQueue = %v/%v, want the retired block", queue, err)
	}
}

func TestCommitRejectsUnknownChunkAndDuplicateBatch(t *testing.T) {
	l := impl.NewChunkDedupLedger(testLimits())
	if _, err := l.Commit("batch-x", []string{"chunk-missing"}); !errors.Is(err, impl.ErrChunkNotFound) {
		t.Fatalf("unknown chunk error = %v, want ErrChunkNotFound", err)
	}
	mustOpen(t, l, "chunk-1", "fp-a", 128)
	if _, err := l.Commit("batch-1", []string{"chunk-1"}); err != nil {
		t.Fatalf("Commit failed: %v", err)
	}
	if _, err := l.Commit("batch-1", []string{"chunk-1"}); !errors.Is(err, impl.ErrBatchExists) {
		t.Fatalf("duplicate batch error = %v, want ErrBatchExists", err)
	}
	if _, err := l.Commit("batch-2", nil); !errors.Is(err, impl.ErrInvalidArgument) {
		t.Fatalf("empty batch error = %v, want ErrInvalidArgument", err)
	}
	stats, err := l.Stats()
	if err != nil || stats.Batches != 1 {
		t.Fatalf("Stats = %+v/%v, want the single committed batch", stats, err)
	}
	count, err := l.RefCount("chunk-1")
	if err != nil || count != 1 {
		t.Fatalf("RefCount = %d/%v, want one batch reference", count, err)
	}
}

// ---- 配额 ----

func TestOpenEnforcesChunkCapAndReusesSlots(t *testing.T) {
	limits := testLimits()
	limits.MaxChunks = 2
	l := impl.NewChunkDedupLedger(limits)
	mustOpen(t, l, "chunk-1", "fp-1", 64)
	mustOpen(t, l, "chunk-2", "fp-2", 64)
	if _, err := l.Open("chunk-3", "fp-3", 64); !errors.Is(err, impl.ErrChunkCap) {
		t.Fatalf("chunk cap error = %v, want ErrChunkCap", err)
	}
	if _, err := l.Retire("chunk-1"); err != nil {
		t.Fatalf("Retire failed: %v", err)
	}
	third := mustOpen(t, l, "chunk-3", "fp-3", 64)
	if third.Generation != 3 {
		t.Fatalf("Generation = %d, want a fresh third extent", third.Generation)
	}
	stats, err := l.Stats()
	if err != nil || stats.Chunks != 2 || stats.Reclaimed != 1 {
		t.Fatalf("Stats = %+v/%v, want two live blocks after the slot was reused", stats, err)
	}
	physical, err := l.PhysicalBytes()
	if err != nil || physical != 128 {
		t.Fatalf("PhysicalBytes = %d/%v, want 128", physical, err)
	}
}

func TestPhysicalBudgetChargesOnlyNewExtents(t *testing.T) {
	limits := testLimits()
	limits.PhysicalBytes = 192
	l := impl.NewChunkDedupLedger(limits)
	mustOpen(t, l, "chunk-a", "fp-1", 64)
	mustOpen(t, l, "chunk-b", "fp-1", 64)
	mustOpen(t, l, "chunk-c", "fp-2", 64)
	mustOpen(t, l, "chunk-d", "fp-3", 64)
	if _, err := l.Open("chunk-e", "fp-4", 64); !errors.Is(err, impl.ErrPhysicalBudget) {
		t.Fatalf("budget error = %v, want ErrPhysicalBudget", err)
	}
	if _, err := l.Open("chunk-f", "fp-1", 64); err != nil {
		t.Fatalf("dedup under a full budget failed: %v", err)
	}
	logical, err := l.LogicalBytes()
	if err != nil || logical != 320 {
		t.Fatalf("LogicalBytes = %d/%v, want five logical blocks of 64 bytes", logical, err)
	}
	physical, err := l.PhysicalBytes()
	if err != nil || physical != 192 {
		t.Fatalf("PhysicalBytes = %d/%v, want three extents of 64 bytes", physical, err)
	}
	for _, id := range []string{"chunk-a", "chunk-b", "chunk-f"} {
		if _, err := l.Retire(id); err != nil {
			t.Fatalf("Retire(%q) failed: %v", id, err)
		}
	}
	physical, err = l.PhysicalBytes()
	if err != nil || physical != 128 {
		t.Fatalf("PhysicalBytes after reclaim = %d/%v, want the freed shared extent", physical, err)
	}
	mustOpen(t, l, "chunk-g", "fp-4", 64)
	physical, err = l.PhysicalBytes()
	if err != nil || physical != 192 {
		t.Fatalf("PhysicalBytes after reopen = %d/%v, want the budget filled again", physical, err)
	}
	stats, err := l.Stats()
	if err != nil || stats.Duplicates != 2 || stats.Reclaimed != 3 || stats.Chunks != 3 {
		t.Fatalf("Stats = %+v/%v, want two duplicates and three reclaimed blocks", stats, err)
	}
}

// ---- 导出与载入 ----

func TestExportLedgerRoundTripsReferences(t *testing.T) {
	l := impl.NewChunkDedupLedger(testLimits())
	mustOpen(t, l, "chunk-1", "fp-a", 128)
	mustOpen(t, l, "chunk-2", "fp-a", 128)
	mustAttach(t, l, "chunk-1", "owner-a")
	mustCommit(t, l, "batch-1", []string{"chunk-1", "chunk-2"})
	data, err := l.ExportLedger()
	if err != nil || len(data) == 0 {
		t.Fatalf("ExportLedger = %d bytes/%v, want a ledger image", len(data), err)
	}
	restored := impl.NewChunkDedupLedger(testLimits())
	if err := restored.LoadLedger(data); err != nil {
		t.Fatalf("LoadLedger failed: %v", err)
	}
	chunks, err := restored.Chunks()
	if err != nil || len(chunks) != 2 {
		t.Fatalf("Chunks = %v/%v, want the two exported blocks", chunks, err)
	}
	first, err := restored.RefCount("chunk-1")
	if err != nil || first != 2 {
		t.Fatalf("RefCount(chunk-1) = %d/%v, want the owner and the batch reference", first, err)
	}
	second, err := restored.RefCount("chunk-2")
	if err != nil || second != 1 {
		t.Fatalf("RefCount(chunk-2) = %d/%v, want the batch reference", second, err)
	}
	stats, err := restored.Stats()
	if err != nil || stats.Batches != 1 || stats.Committed != 2 || stats.PhysicalBytes != 128 {
		t.Fatalf("Stats = %+v/%v, want the exported counters", stats, err)
	}
	generation, err := restored.Generation()
	if err != nil || generation != 1 {
		t.Fatalf("Generation = %d/%v, want the exported generation", generation, err)
	}
	if err := restored.LoadLedger(nil); !errors.Is(err, impl.ErrBadLedger) {
		t.Fatalf("nil ledger error = %v, want ErrBadLedger", err)
	}
	if err := restored.LoadLedger(data[:len(data)/2]); !errors.Is(err, impl.ErrBadLedger) {
		t.Fatalf("truncated ledger error = %v, want ErrBadLedger", err)
	}
	if err := restored.LoadLedger([]byte("{broken")); !errors.Is(err, impl.ErrBadLedger) {
		t.Fatalf("broken ledger error = %v, want ErrBadLedger", err)
	}
	kept, err := restored.RefCount("chunk-1")
	if err != nil || kept != 2 {
		t.Fatalf("RefCount after rejected loads = %d/%v, want the loaded state intact", kept, err)
	}
	mustOpen(t, restored, "chunk-3", "fp-b", 64)
	physical, err := restored.PhysicalBytes()
	if err != nil || physical != 192 {
		t.Fatalf("PhysicalBytes after reopen = %d/%v, want 192", physical, err)
	}
}

// ---- 并发 ----

func TestConcurrentAttachOnDistinctChunks(t *testing.T) {
	limits := testLimits()
	limits.MaxChunks = 16
	limits.MaxOwners = 2
	l := impl.NewChunkDedupLedger(limits)
	const workers = 6
	for i := 0; i < workers; i++ {
		mustOpen(t, l, fmt.Sprintf("chunk-c%02d", i), fmt.Sprintf("fp-c%02d", i), 64)
	}
	var wg sync.WaitGroup
	errs := make([]error, workers)
	wg.Add(workers)
	for i := 0; i < workers; i++ {
		go func(i int) {
			defer wg.Done()
			_, errs[i] = l.Attach(fmt.Sprintf("chunk-c%02d", i), fmt.Sprintf("owner-c%02d", i))
		}(i)
	}
	wg.Wait()
	for i, err := range errs {
		if err != nil {
			t.Fatalf("concurrent attach %d failed: %v", i, err)
		}
	}
	for i := 0; i < workers; i++ {
		count, err := l.RefCount(fmt.Sprintf("chunk-c%02d", i))
		if err != nil || count != 1 {
			t.Fatalf("RefCount(%d) = %d/%v, want 1", i, count, err)
		}
	}
	stats, err := l.Stats()
	if err != nil || stats.Refs != workers || stats.Chunks != workers {
		t.Fatalf("Stats = %+v/%v, want %d referenced blocks", stats, err, workers)
	}
}
