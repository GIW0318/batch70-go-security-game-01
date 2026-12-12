package task

import (
	"errors"
	"sync"
	"testing"

	impl "gsb/batch70-go-infra-checksum-index"
)

func testIndexLimits() impl.IndexLimits {
	return impl.IndexLimits{
		MaxBlocks:           8,
		MaxSegmentsPerBlock: 4,
		MaxBlockBytes:       1 << 20,
		MaxDigestEntries:    32,
		MaxRefsPerDigest:    8,
		MaxScanWidth:        8,
		MaxTombstones:       8,
	}
}

func newTestIndex() *impl.ChecksumIndex {
	return impl.NewChecksumIndex(testIndexLimits())
}

func openBlock(t *testing.T, index *impl.ChecksumIndex, id string, generation uint64, size int64) impl.BlockView {
	t.Helper()
	view, err := index.Open(id, generation, size)
	if err != nil {
		t.Fatalf("Open(%q, %d, %d) failed: %v", id, generation, size, err)
	}
	return view
}

func attachSegment(t *testing.T, index *impl.ChecksumIndex, id, segment string, bytes int64) impl.SegmentView {
	t.Helper()
	view, err := index.Attach(id, segment, bytes)
	if err != nil {
		t.Fatalf("Attach(%q, %q, %d) failed: %v", id, segment, bytes, err)
	}
	return view
}

func commitDigest(t *testing.T, index *impl.ChecksumIndex, id, digest string, samples int) impl.ChecksumView {
	t.Helper()
	view, err := index.Commit(id, digest, samples)
	if err != nil {
		t.Fatalf("Commit(%q, %q, %d) failed: %v", id, digest, samples, err)
	}
	return view
}

// Construction.

func TestNewIndexStartsEmptyAndOpensBlock(t *testing.T) {
	index := newTestIndex()
	if got := len(index.BlockIDs()); got != 0 {
		t.Fatalf("len(BlockIDs()) = %d, want 0", got)
	}
	if got := index.Generation("block-a"); got != 0 {
		t.Fatalf("Generation() = %d, want 0 before Open", got)
	}
	view := openBlock(t, index, "block-a", 1, 4096)
	if view.ID != "block-a" || view.Generation != 1 || view.Size != 4096 || view.Segments != 0 || view.Digests != 0 || view.Retired {
		t.Fatalf("block view = %+v, want a fresh generation 1 block of 4096 bytes", view)
	}
	if stored, ok := index.Block("block-a"); !ok || stored.Size != 4096 || stored.Generation != 1 {
		t.Fatalf("Block() = %+v/%v, want the registered block", stored, ok)
	}
	if got := index.Generation("block-a"); got != 1 {
		t.Fatalf("Generation() = %d, want 1", got)
	}
	if stats := index.Stats(); stats.Blocks != 1 || stats.Segments != 0 || stats.Digests != 0 || stats.Merged != 0 {
		t.Fatalf("stats = %+v, want one block with no index material", stats)
	}
}

func TestApplyLimitsReplacesAndRejectsInvalid(t *testing.T) {
	index := newTestIndex()
	limits := impl.IndexLimits{
		MaxBlocks:           3,
		MaxSegmentsPerBlock: 2,
		MaxBlockBytes:       512,
		MaxDigestEntries:    4,
		MaxRefsPerDigest:    2,
		MaxScanWidth:        4,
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
	cases := []impl.IndexLimits{
		{MaxBlocks: 0, MaxSegmentsPerBlock: 2, MaxBlockBytes: 512, MaxDigestEntries: 4, MaxRefsPerDigest: 2, MaxScanWidth: 4, MaxTombstones: 2},
		{MaxBlocks: 3, MaxSegmentsPerBlock: 0, MaxBlockBytes: 512, MaxDigestEntries: 4, MaxRefsPerDigest: 2, MaxScanWidth: 4, MaxTombstones: 2},
		{MaxBlocks: 3, MaxSegmentsPerBlock: 2, MaxBlockBytes: 0, MaxDigestEntries: 4, MaxRefsPerDigest: 2, MaxScanWidth: 4, MaxTombstones: 2},
		{MaxBlocks: 3, MaxSegmentsPerBlock: 2, MaxBlockBytes: 512, MaxDigestEntries: 0, MaxRefsPerDigest: 2, MaxScanWidth: 4, MaxTombstones: 2},
		{MaxBlocks: 3, MaxSegmentsPerBlock: 2, MaxBlockBytes: 512, MaxDigestEntries: 4, MaxRefsPerDigest: 0, MaxScanWidth: 4, MaxTombstones: 2},
		{MaxBlocks: 3, MaxSegmentsPerBlock: 2, MaxBlockBytes: 512, MaxDigestEntries: 4, MaxRefsPerDigest: 2, MaxScanWidth: 0, MaxTombstones: 2},
		{MaxBlocks: 3, MaxSegmentsPerBlock: 2, MaxBlockBytes: 512, MaxDigestEntries: 4, MaxRefsPerDigest: 2, MaxScanWidth: 4, MaxTombstones: 0},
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

func TestAttachRegistersSegmentBytes(t *testing.T) {
	index := newTestIndex()
	openBlock(t, index, "block-a", 1, 4096)
	first := attachSegment(t, index, "block-a", "head", 512)
	if first.Block != "block-a" || first.Segment != "head" || first.Bytes != 512 || first.Generation != 1 {
		t.Fatalf("segment = %+v, want a 512 byte head segment of generation 1", first)
	}
	attachSegment(t, index, "block-a", "tail", 256)
	if view, ok := index.Block("block-a"); !ok || view.Segments != 2 {
		t.Fatalf("Block() = %+v/%v, want two segments", view, ok)
	}
	segments := index.Segments("block-a")
	if len(segments) != 2 || segments[0].Segment != "head" || segments[1].Segment != "tail" {
		t.Fatalf("Segments() = %+v, want head then tail", segments)
	}
	if stats := index.Stats(); stats.Segments != 2 || stats.Bytes != 768 {
		t.Fatalf("stats = %+v, want two segments totalling 768 bytes", stats)
	}
}

func TestCommitMergesDigestAcrossBlocks(t *testing.T) {
	index := newTestIndex()
	openBlock(t, index, "block-a", 1, 2048)
	openBlock(t, index, "block-b", 1, 2048)
	first := commitDigest(t, index, "block-a", "sha-shared", 3)
	if first.Digest != "sha-shared" || first.Blocks != 1 || first.Samples != 3 {
		t.Fatalf("digest = %+v, want one block with three samples", first)
	}
	second := commitDigest(t, index, "block-b", "sha-shared", 5)
	if second.Blocks != 2 || second.Samples != 8 {
		t.Fatalf("merged digest = %+v, want two blocks and eight samples", second)
	}
	if stored, ok := index.Checksum("sha-shared"); !ok || stored.Blocks != 2 || stored.Samples != 8 {
		t.Fatalf("Checksum() = %+v/%v, want the merged entry", stored, ok)
	}
	if stats := index.Stats(); stats.Digests != 2 || stats.Merged != 1 || stats.Compares != 8 {
		t.Fatalf("stats = %+v, want two associations, one merged entry and eight compares", stats)
	}
}

func TestRollbackReleasesDigestReference(t *testing.T) {
	index := newTestIndex()
	openBlock(t, index, "block-a", 1, 1024)
	openBlock(t, index, "block-b", 1, 1024)
	commitDigest(t, index, "block-a", "sha-shared", 2)
	commitDigest(t, index, "block-b", "sha-shared", 2)
	if err := index.Rollback("block-a", "sha-shared"); err != nil {
		t.Fatalf("Rollback failed: %v", err)
	}
	if stored, ok := index.Checksum("sha-shared"); !ok || stored.Blocks != 1 || stored.Samples != 2 {
		t.Fatalf("Checksum() = %+v/%v, want one remaining reference", stored, ok)
	}
	if got := index.Outstanding("block-a"); got != 0 {
		t.Fatalf("Outstanding() = %d, want 0 after rollback", got)
	}
	if err := index.Rollback("block-b", "sha-shared"); err != nil {
		t.Fatalf("Rollback failed: %v", err)
	}
	if _, ok := index.Checksum("sha-shared"); ok {
		t.Fatalf("Checksum() still reports the fully rolled back digest")
	}
	if stats := index.Stats(); stats.Merged != 0 || stats.Digests != 0 {
		t.Fatalf("stats = %+v, want no digest material left", stats)
	}
}

func TestRebuildDropsOldGenerationIndex(t *testing.T) {
	index := newTestIndex()
	openBlock(t, index, "block-a", 1, 1024)
	openBlock(t, index, "block-b", 1, 1024)
	attachSegment(t, index, "block-a", "head", 128)
	commitDigest(t, index, "block-a", "sha-shared", 4)
	commitDigest(t, index, "block-b", "sha-shared", 4)
	rebuilt, err := index.Rebuild("block-a", 2, 2048)
	if err != nil {
		t.Fatalf("Rebuild failed: %v", err)
	}
	if rebuilt.Generation != 2 || rebuilt.Size != 2048 || rebuilt.Segments != 0 || rebuilt.Digests != 0 {
		t.Fatalf("rebuilt block = %+v, want a clean generation 2 block of 2048 bytes", rebuilt)
	}
	if segments := index.Segments("block-a"); len(segments) != 0 {
		t.Fatalf("Segments() = %+v, want the old generation segments gone", segments)
	}
	if stored, ok := index.Checksum("sha-shared"); !ok || stored.Blocks != 1 || stored.Samples != 4 {
		t.Fatalf("Checksum() = %+v/%v, want only the second block left", stored, ok)
	}
	if got := index.Outstanding("block-a"); got != 0 {
		t.Fatalf("Outstanding() = %d, want 0 after the rebuild", got)
	}
	if stats := index.Stats(); stats.Rebuilt != 1 {
		t.Fatalf("stats = %+v, want one rebuild", stats)
	}
	attachSegment(t, index, "block-a", "head-2", 64)
	if view, ok := index.Block("block-a"); !ok || view.Segments != 1 || view.Generation != 2 {
		t.Fatalf("Block() = %+v/%v, want one segment under generation 2", view, ok)
	}
}

func TestRetireWritesTombstoneAndPrune(t *testing.T) {
	index := newTestIndex()
	openBlock(t, index, "block-a", 1, 512)
	attachSegment(t, index, "block-a", "head", 64)
	commitDigest(t, index, "block-a", "sha-a", 1)
	if err := index.Retire("block-a"); !errors.Is(err, impl.ErrIndexBusy) {
		t.Fatalf("retire with index material error = %v, want ErrIndexBusy", err)
	}
	if err := index.Rollback("block-a", "sha-a"); err != nil {
		t.Fatalf("Rollback failed: %v", err)
	}
	if err := index.Retire("block-a"); !errors.Is(err, impl.ErrIndexBusy) {
		t.Fatalf("retire with segments error = %v, want ErrIndexBusy", err)
	}
	clean := newTestIndex()
	openBlock(t, clean, "block-a", 1, 512)
	if err := clean.Retire("block-a"); err != nil {
		t.Fatalf("Retire failed: %v", err)
	}
	if !clean.Retired("block-a") {
		t.Fatalf("Retired() = false, want true")
	}
	tombstone, ok := clean.Tombstone("block-a")
	if !ok || tombstone.ID != "block-a" || tombstone.Generation != 1 || tombstone.Segments != 0 || tombstone.Digests != 0 {
		t.Fatalf("Tombstone() = %+v/%v, want a clean generation 1 tombstone", tombstone, ok)
	}
	for _, id := range []string{"block-b", "block-c"} {
		openBlock(t, clean, id, 1, 256)
		if err := clean.Retire(id); err != nil {
			t.Fatalf("Retire(%q) failed: %v", id, err)
		}
	}
	if got := len(clean.Tombstones()); got != 3 {
		t.Fatalf("len(Tombstones()) = %d, want 3", got)
	}
	if got := clean.PruneTombstones(2); got != 1 {
		t.Fatalf("PruneTombstones(2) = %d, want 1", got)
	}
	if got := len(clean.Tombstones()); got != 2 {
		t.Fatalf("len(Tombstones()) = %d, want 2", got)
	}
	if _, ok := clean.Tombstone("block-a"); ok {
		t.Fatalf("Tombstone() still reports the pruned block")
	}
}

// Rejections.

func TestOpenAndRebuildRejectInvalidGenerations(t *testing.T) {
	index := newTestIndex()
	openBlock(t, index, "block-a", 2, 512)
	if _, err := index.Open("block-a", 2, 512); !errors.Is(err, impl.ErrBlockExists) {
		t.Fatalf("duplicate block error = %v, want ErrBlockExists", err)
	}
	if _, err := index.Open("block-b", 0, 512); !errors.Is(err, impl.ErrInvalidArgument) {
		t.Fatalf("zero generation error = %v, want ErrInvalidArgument", err)
	}
	if _, err := index.Open("block-b", 1, 0); !errors.Is(err, impl.ErrInvalidArgument) {
		t.Fatalf("zero size error = %v, want ErrInvalidArgument", err)
	}
	if _, err := index.Open("", 1, 512); !errors.Is(err, impl.ErrInvalidArgument) {
		t.Fatalf("empty identifier error = %v, want ErrInvalidArgument", err)
	}
	if _, ok := index.Block("block-b"); ok {
		t.Fatalf("Block() reports a block whose registration was rejected")
	}
	if _, err := index.Rebuild("block-missing", 3, 512); !errors.Is(err, impl.ErrBlockNotFound) {
		t.Fatalf("unknown rebuild error = %v, want ErrBlockNotFound", err)
	}
	if _, err := index.Rebuild("block-a", 2, 512); !errors.Is(err, impl.ErrStaleGeneration) {
		t.Fatalf("same generation rebuild error = %v, want ErrStaleGeneration", err)
	}
	if _, err := index.Rebuild("block-a", 1, 512); !errors.Is(err, impl.ErrStaleGeneration) {
		t.Fatalf("older generation rebuild error = %v, want ErrStaleGeneration", err)
	}
	if _, err := index.Rebuild("block-a", 3, 0); !errors.Is(err, impl.ErrInvalidArgument) {
		t.Fatalf("zero size rebuild error = %v, want ErrInvalidArgument", err)
	}
	if got := index.Generation("block-a"); got != 2 {
		t.Fatalf("Generation() = %d, want the rejected rebuilds to leave 2", got)
	}
}

func TestAttachRejectsDuplicateZeroBytesAndRetired(t *testing.T) {
	index := newTestIndex()
	openBlock(t, index, "block-a", 1, 512)
	attachSegment(t, index, "block-a", "head", 64)
	if _, err := index.Attach("block-a", "head", 64); !errors.Is(err, impl.ErrSegmentExists) {
		t.Fatalf("duplicate segment error = %v, want ErrSegmentExists", err)
	}
	if _, err := index.Attach("block-a", "tail", 0); !errors.Is(err, impl.ErrInvalidArgument) {
		t.Fatalf("zero byte error = %v, want ErrInvalidArgument", err)
	}
	if _, err := index.Attach("block-missing", "head", 64); !errors.Is(err, impl.ErrBlockNotFound) {
		t.Fatalf("unknown block error = %v, want ErrBlockNotFound", err)
	}
	openBlock(t, index, "block-b", 1, 128)
	if err := index.Retire("block-b"); err != nil {
		t.Fatalf("Retire failed: %v", err)
	}
	if _, err := index.Attach("block-b", "head", 64); !errors.Is(err, impl.ErrBlockRetired) {
		t.Fatalf("retired block error = %v, want ErrBlockRetired", err)
	}
	if got := len(index.Segments("block-a")); got != 1 {
		t.Fatalf("len(Segments()) = %d, want the rejected attaches to leave one segment", got)
	}
}

func TestCommitRejectsDuplicateAndInvalidSamples(t *testing.T) {
	index := newTestIndex()
	openBlock(t, index, "block-a", 1, 512)
	commitDigest(t, index, "block-a", "sha-a", 2)
	if _, err := index.Commit("block-a", "sha-a", 2); !errors.Is(err, impl.ErrDigestExists) {
		t.Fatalf("duplicate digest error = %v, want ErrDigestExists", err)
	}
	if _, err := index.Commit("block-a", "", 1); !errors.Is(err, impl.ErrInvalidArgument) {
		t.Fatalf("empty digest error = %v, want ErrInvalidArgument", err)
	}
	if _, err := index.Commit("block-a", "sha-b", 0); !errors.Is(err, impl.ErrInvalidArgument) {
		t.Fatalf("zero samples error = %v, want ErrInvalidArgument", err)
	}
	if _, err := index.Commit("block-a", "sha-b", 9); !errors.Is(err, impl.ErrInvalidArgument) {
		t.Fatalf("samples beyond the scan width error = %v, want ErrInvalidArgument", err)
	}
	if _, err := index.Commit("block-missing", "sha-b", 1); !errors.Is(err, impl.ErrBlockNotFound) {
		t.Fatalf("unknown block error = %v, want ErrBlockNotFound", err)
	}
	if got := index.Outstanding("block-a"); got != 1 {
		t.Fatalf("Outstanding() = %d, want the rejected commits to leave one digest", got)
	}
}

// Quotas.

func TestBlockQuotaRejectsExtraBlock(t *testing.T) {
	limits := testIndexLimits()
	limits.MaxBlocks = 2
	index := impl.NewChecksumIndex(limits)
	openBlock(t, index, "block-a", 1, 128)
	openBlock(t, index, "block-b", 1, 128)
	if _, err := index.Open("block-c", 1, 128); !errors.Is(err, impl.ErrBlockCap) {
		t.Fatalf("block over capacity error = %v, want ErrBlockCap", err)
	}
	if got := len(index.BlockIDs()); got != 2 {
		t.Fatalf("len(BlockIDs()) = %d, want 2", got)
	}
}

func TestSegmentQuotaRejectsExtraSegmentAndBytes(t *testing.T) {
	limits := testIndexLimits()
	limits.MaxSegmentsPerBlock = 1
	index := impl.NewChecksumIndex(limits)
	openBlock(t, index, "block-a", 1, 100)
	attachSegment(t, index, "block-a", "head", 10)
	if _, err := index.Attach("block-a", "tail", 10); !errors.Is(err, impl.ErrSegmentCap) {
		t.Fatalf("segment over capacity error = %v, want ErrSegmentCap", err)
	}
	byteLimits := testIndexLimits()
	byteLimits.MaxBlockBytes = 100
	byteIndex := impl.NewChecksumIndex(byteLimits)
	openBlock(t, byteIndex, "block-a", 1, 100)
	attachSegment(t, byteIndex, "block-a", "head", 60)
	if _, err := byteIndex.Attach("block-a", "tail", 60); !errors.Is(err, impl.ErrSegmentTooLarge) {
		t.Fatalf("block byte overrun error = %v, want ErrSegmentTooLarge", err)
	}
	if got := len(byteIndex.Segments("block-a")); got != 1 {
		t.Fatalf("len(Segments()) = %d, want the rejected segment absent", got)
	}
}

func TestDigestQuotaRejectsExtraEntryAndReference(t *testing.T) {
	limits := testIndexLimits()
	limits.MaxDigestEntries = 1
	index := impl.NewChecksumIndex(limits)
	openBlock(t, index, "block-a", 1, 128)
	openBlock(t, index, "block-b", 1, 128)
	commitDigest(t, index, "block-a", "sha-a", 1)
	if _, err := index.Commit("block-b", "sha-b", 1); !errors.Is(err, impl.ErrDigestCap) {
		t.Fatalf("digest entry over capacity error = %v, want ErrDigestCap", err)
	}
	refLimits := testIndexLimits()
	refLimits.MaxRefsPerDigest = 2
	refIndex := impl.NewChecksumIndex(refLimits)
	for _, id := range []string{"block-a", "block-b", "block-c"} {
		openBlock(t, refIndex, id, 1, 128)
	}
	commitDigest(t, refIndex, "block-a", "sha-shared", 1)
	commitDigest(t, refIndex, "block-b", "sha-shared", 1)
	if _, err := refIndex.Commit("block-c", "sha-shared", 1); !errors.Is(err, impl.ErrDigestRefCap) {
		t.Fatalf("digest reference over capacity error = %v, want ErrDigestRefCap", err)
	}
	if stored, ok := refIndex.Checksum("sha-shared"); !ok || stored.Blocks != 2 {
		t.Fatalf("Checksum() = %+v/%v, want two references", stored, ok)
	}
}

// Export and load.

func TestExportLoadRoundTripRestoresIndex(t *testing.T) {
	index := newTestIndex()
	openBlock(t, index, "block-a", 1, 1000)
	attachSegment(t, index, "block-a", "head", 100)
	commitDigest(t, index, "block-a", "sha-shared", 2)
	openBlock(t, index, "block-b", 1, 500)
	attachSegment(t, index, "block-b", "body", 50)
	commitDigest(t, index, "block-b", "sha-shared", 1)
	openBlock(t, index, "block-c", 1, 200)
	if err := index.Retire("block-c"); err != nil {
		t.Fatalf("Retire failed: %v", err)
	}
	snapshot, err := index.ExportLedger()
	if err != nil {
		t.Fatalf("ExportLedger failed: %v", err)
	}
	if got := index.EncodedSize(); got <= 0 {
		t.Fatalf("EncodedSize() = %d, want a positive byte count", got)
	}
	if got := index.CachedBytes(); got <= 0 {
		t.Fatalf("CachedBytes() = %d, want a positive byte count", got)
	}
	restored := impl.NewChecksumIndex(testIndexLimits())
	if err := restored.LoadLedger(snapshot); err != nil {
		t.Fatalf("LoadLedger failed: %v", err)
	}
	if got := restored.Limits(); got != testIndexLimits() {
		t.Fatalf("restored Limits() = %+v, want %+v", got, testIndexLimits())
	}
	if got := restored.Generation("block-a"); got != 1 {
		t.Fatalf("restored Generation() = %d, want 1", got)
	}
	if view, ok := restored.Block("block-a"); !ok || view.Segments != 1 {
		t.Fatalf("restored Block() = %+v/%v, want one segment", view, ok)
	}
	if segments := restored.Segments("block-a"); len(segments) != 1 || segments[0].Bytes != 100 {
		t.Fatalf("restored Segments() = %+v, want the hundred byte head segment", segments)
	}
	if stored, ok := restored.Checksum("sha-shared"); !ok || stored.Blocks != 2 || stored.Samples != 3 {
		t.Fatalf("restored Checksum() = %+v/%v, want two blocks and three samples", stored, ok)
	}
	if got := restored.Outstanding("block-a"); got != 1 {
		t.Fatalf("restored Outstanding() = %d, want 1", got)
	}
	if tombstones := restored.Tombstones(); len(tombstones) != 1 || tombstones[0] != "block-c" {
		t.Fatalf("restored Tombstones() = %+v, want [block-c]", tombstones)
	}
	if stats := restored.Stats(); stats.Blocks != 2 || stats.Merged != 1 || stats.Tombstones != 1 {
		t.Fatalf("restored stats = %+v, want two blocks, one merged entry and one tombstone", stats)
	}
	attachSegment(t, restored, "block-a", "tail", 40)
	if view, ok := restored.Block("block-a"); !ok || view.Segments != 2 {
		t.Fatalf("Block() after restore and attach = %+v/%v, want two segments", view, ok)
	}
}

func TestLoadLedgerRejectsMalformedAndKeepsState(t *testing.T) {
	index := newTestIndex()
	openBlock(t, index, "block-a", 1, 400)
	attachSegment(t, index, "block-a", "head", 40)
	commitDigest(t, index, "block-a", "sha-a", 1)
	if err := index.LoadLedger(impl.IndexSnapshot{}); !errors.Is(err, impl.ErrBadSnapshot) {
		t.Fatalf("empty snapshot error = %v, want ErrBadSnapshot", err)
	}
	if view, ok := index.Block("block-a"); !ok || view.Segments != 1 {
		t.Fatalf("Block() after rejected load = %+v/%v, want the original block", view, ok)
	}
	if _, ok := index.Checksum("sha-a"); !ok {
		t.Fatalf("Checksum() missing after rejected load")
	}
	if got := len(index.BlockIDs()); got != 1 {
		t.Fatalf("len(BlockIDs()) after rejected load = %d, want 1", got)
	}
}

// Concurrency.

func TestConcurrentAttachDifferentSegments(t *testing.T) {
	index := newTestIndex()
	openBlock(t, index, "block-a", 1, 100000)
	const workers = 8
	var wg sync.WaitGroup
	errs := make([]error, workers)
	wg.Add(workers)
	for i := 0; i < workers; i++ {
		go func(i int) {
			defer wg.Done()
			_, errs[i] = index.Attach("block-a", segmentName(i), 100)
		}(i)
	}
	wg.Wait()
	for i, err := range errs {
		if err != nil {
			t.Fatalf("segment %d failed: %v", i, err)
		}
	}
	if view, ok := index.Block("block-a"); !ok || view.Segments != workers {
		t.Fatalf("Block() = %+v/%v, want %d segments", view, ok, workers)
	}
	if stats := index.Stats(); stats.Segments != workers || stats.Bytes != workers*100 {
		t.Fatalf("stats = %+v, want %d segments of 100 bytes", stats, workers)
	}
}

func TestConcurrentCommitDifferentDigests(t *testing.T) {
	index := newTestIndex()
	openBlock(t, index, "block-a", 1, 4096)
	const workers = 8
	var wg sync.WaitGroup
	errs := make([]error, workers)
	wg.Add(workers)
	for i := 0; i < workers; i++ {
		go func(i int) {
			defer wg.Done()
			_, errs[i] = index.Commit("block-a", digestName(i), 1)
		}(i)
	}
	wg.Wait()
	for i, err := range errs {
		if err != nil {
			t.Fatalf("digest %d failed: %v", i, err)
		}
	}
	if got := index.Outstanding("block-a"); got != workers {
		t.Fatalf("Outstanding() = %d, want %d", got, workers)
	}
	if stats := index.Stats(); stats.Digests != workers || stats.Merged != workers || stats.Compares != workers {
		t.Fatalf("stats = %+v, want %d associations, %d merged entries and %d compares", stats, workers, workers, workers)
	}
}

func segmentName(i int) string {
	return "segment-" + string(rune('a'+i))
}

func digestName(i int) string {
	return "sha-" + string(rune('a'+i))
}
