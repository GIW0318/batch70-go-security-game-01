package task

import (
	"errors"
	"sync"
	"testing"

	impl "gsb/batch70-go-game-thumbnail-index"
)

func testThumbnailLimits() impl.ThumbnailLimits {
	return impl.ThumbnailLimits{
		MaxAssets:             8,
		MaxThumbnailsPerAsset: 4,
		MaxBytesPerAsset:      1000,
		MaxThumbnailBytes:     256,
		MaxTombstones:         8,
	}
}

func newTestIndex() *impl.ThumbnailIndex {
	return impl.NewThumbnailIndex(testThumbnailLimits())
}

func openAsset(t *testing.T, index *impl.ThumbnailIndex, id string, generation uint64, capacity int) impl.AssetView {
	t.Helper()
	view, err := index.Open(id, generation, capacity)
	if err != nil {
		t.Fatalf("Open(%q, %d, %d) failed: %v", id, generation, capacity, err)
	}
	return view
}

func attachThumbnail(t *testing.T, index *impl.ThumbnailIndex, id, thumbnail string, frame uint64, bytes int) impl.ThumbnailView {
	t.Helper()
	view, err := index.Attach(id, thumbnail, frame, bytes)
	if err != nil {
		t.Fatalf("Attach(%q, %q, %d, %d) failed: %v", id, thumbnail, frame, bytes, err)
	}
	return view
}

func commitThumbnail(t *testing.T, index *impl.ThumbnailIndex, id, thumbnail string) impl.ThumbnailView {
	t.Helper()
	view, err := index.Commit(id, thumbnail)
	if err != nil {
		t.Fatalf("Commit(%q, %q) failed: %v", id, thumbnail, err)
	}
	return view
}

func hasThumbnail(ids []string, want string) bool {
	for _, id := range ids {
		if id == want {
			return true
		}
	}
	return false
}

// Construction and limits.

func TestNewIndexStartsEmptyAndOpensAsset(t *testing.T) {
	index := newTestIndex()
	if got := len(index.AssetIDs()); got != 0 {
		t.Fatalf("len(AssetIDs()) = %d, want 0", got)
	}
	if got := index.Limits(); got != testThumbnailLimits() {
		t.Fatalf("Limits() = %+v, want %+v", got, testThumbnailLimits())
	}
	view := openAsset(t, index, "asset-a", 1, 200)
	if view.ID != "asset-a" || view.Generation != 1 || view.Capacity != 200 || view.Used != 0 || view.Thumbnails != 0 || view.Sealed != 0 || view.Retired {
		t.Fatalf("asset view = %+v, want generation 1 with a capacity of 200", view)
	}
	if got := index.Generation("asset-a"); got != 1 {
		t.Fatalf("Generation() = %d, want 1", got)
	}
	if stats := index.Stats(); stats.Assets != 1 || stats.Thumbnails != 0 || stats.Bytes != 0 {
		t.Fatalf("stats = %+v, want one asset without thumbnails", stats)
	}
}

func TestApplyLimitsReplacesAndRejectsInvalid(t *testing.T) {
	index := newTestIndex()
	limits := impl.ThumbnailLimits{
		MaxAssets:             3,
		MaxThumbnailsPerAsset: 2,
		MaxBytesPerAsset:      80,
		MaxThumbnailBytes:     32,
		MaxTombstones:         2,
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
	cases := []impl.ThumbnailLimits{
		{MaxAssets: 0, MaxThumbnailsPerAsset: 2, MaxBytesPerAsset: 80, MaxThumbnailBytes: 32, MaxTombstones: 2},
		{MaxAssets: 3, MaxThumbnailsPerAsset: 0, MaxBytesPerAsset: 80, MaxThumbnailBytes: 32, MaxTombstones: 2},
		{MaxAssets: 3, MaxThumbnailsPerAsset: 2, MaxBytesPerAsset: 0, MaxThumbnailBytes: 32, MaxTombstones: 2},
		{MaxAssets: 3, MaxThumbnailsPerAsset: 2, MaxBytesPerAsset: 80, MaxThumbnailBytes: 0, MaxTombstones: 2},
		{MaxAssets: 3, MaxThumbnailsPerAsset: 2, MaxBytesPerAsset: 80, MaxThumbnailBytes: 32, MaxTombstones: 0},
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

func TestOpenRejectsDuplicateAndStaleGeneration(t *testing.T) {
	index := newTestIndex()
	openAsset(t, index, "asset-a", 1, 100)
	if _, err := index.Open("asset-a", 1, 100); !errors.Is(err, impl.ErrAssetExists) {
		t.Fatalf("duplicate generation error = %v, want ErrAssetExists", err)
	}
	if _, err := index.Open("asset-a", 0, 100); !errors.Is(err, impl.ErrInvalidArgument) {
		t.Fatalf("zero generation error = %v, want ErrInvalidArgument", err)
	}
	next := openAsset(t, index, "asset-a", 2, 90)
	if next.Generation != 2 || next.Capacity != 90 {
		t.Fatalf("next generation = %+v, want generation 2 with a capacity of 90", next)
	}
	if _, err := index.Open("asset-a", 1, 100); !errors.Is(err, impl.ErrStaleGeneration) {
		t.Fatalf("stale generation error = %v, want ErrStaleGeneration", err)
	}
}

func TestAttachRegistersThumbnail(t *testing.T) {
	index := newTestIndex()
	openAsset(t, index, "asset-a", 1, 100)
	view := attachThumbnail(t, index, "asset-a", "thumb-a", 12, 40)
	if view.Asset != "asset-a" || view.Thumbnail != "thumb-a" || view.Frame != 12 || view.Bytes != 40 || view.Generation != 1 || view.Sealed {
		t.Fatalf("thumbnail = %+v, want thumb-a of frame 12 with forty bytes", view)
	}
	if stored, ok := index.Thumbnail("asset-a", "thumb-a"); !ok || stored.Bytes != 40 || stored.Sealed {
		t.Fatalf("Thumbnail() = %+v/%v, want the registered thumbnail", stored, ok)
	}
	if thumbnails := index.Thumbnails("asset-a"); len(thumbnails) != 1 || thumbnails[0].Thumbnail != "thumb-a" {
		t.Fatalf("Thumbnails() = %+v, want thumb-a", thumbnails)
	}
	if got := index.Frame("asset-a", 12); len(got) != 0 {
		t.Fatalf("Frame() = %+v, want no sealed thumbnail before the commit", got)
	}
	if stats := index.Stats(); stats.Thumbnails != 1 || stats.Sealed != 0 {
		t.Fatalf("stats = %+v, want one unsealed thumbnail", stats)
	}
}

func TestCommitSealsThumbnailAndConsumesBytes(t *testing.T) {
	index := newTestIndex()
	openAsset(t, index, "asset-a", 1, 100)
	attachThumbnail(t, index, "asset-a", "thumb-a", 12, 40)
	sealed := commitThumbnail(t, index, "asset-a", "thumb-a")
	if sealed.Thumbnail != "thumb-a" || sealed.Frame != 12 || sealed.Bytes != 40 || !sealed.Sealed {
		t.Fatalf("sealed thumbnail = %+v, want thumb-a of frame 12 sealed for forty bytes", sealed)
	}
	if view, ok := index.Asset("asset-a"); !ok || view.Used != 40 || view.Thumbnails != 1 || view.Sealed != 1 {
		t.Fatalf("Asset() = %+v/%v, want forty used bytes over one sealed thumbnail", view, ok)
	}
	if got := index.Frame("asset-a", 12); len(got) != 1 || got[0] != "thumb-a" {
		t.Fatalf("Frame() = %+v, want [thumb-a]", got)
	}
	if stats := index.Stats(); stats.Sealed != 1 || stats.Bytes != 40 {
		t.Fatalf("stats = %+v, want one seal holding forty bytes", stats)
	}
}

func TestRollbackUnsealsAndRefunds(t *testing.T) {
	index := newTestIndex()
	openAsset(t, index, "asset-a", 1, 100)
	attachThumbnail(t, index, "asset-a", "thumb-a", 12, 25)
	commitThumbnail(t, index, "asset-a", "thumb-a")
	if err := index.Rollback("asset-a", "thumb-a"); err != nil {
		t.Fatalf("Rollback failed: %v", err)
	}
	if stored, ok := index.Thumbnail("asset-a", "thumb-a"); !ok || stored.Sealed {
		t.Fatalf("Thumbnail() = %+v/%v, want an unsealed thumbnail", stored, ok)
	}
	if view, ok := index.Asset("asset-a"); !ok || view.Used != 0 || view.Sealed != 0 {
		t.Fatalf("Asset() = %+v/%v, want no used bytes after the rollback", view, ok)
	}
	if got := index.Frame("asset-a", 12); len(got) != 0 {
		t.Fatalf("Frame() = %+v, want the rolled back thumbnail to leave the index", got)
	}
	if stats := index.Stats(); stats.RolledBack != 1 || stats.Sealed != 0 {
		t.Fatalf("stats = %+v, want one rollback and no seal", stats)
	}
	if err := index.Rollback("asset-a", "thumb-a"); !errors.Is(err, impl.ErrThumbnailNotSealed) {
		t.Fatalf("repeated rollback error = %v, want ErrThumbnailNotSealed", err)
	}
}

// Rejections.

func TestAttachRejectsDuplicateZeroAndUnknownAsset(t *testing.T) {
	index := newTestIndex()
	openAsset(t, index, "asset-a", 1, 100)
	attachThumbnail(t, index, "asset-a", "thumb-a", 1, 10)
	if _, err := index.Attach("asset-a", "thumb-a", 1, 10); !errors.Is(err, impl.ErrThumbnailExists) {
		t.Fatalf("duplicate thumbnail error = %v, want ErrThumbnailExists", err)
	}
	if _, err := index.Attach("asset-a", "thumb-b", 2, 0); !errors.Is(err, impl.ErrInvalidArgument) {
		t.Fatalf("zero size error = %v, want ErrInvalidArgument", err)
	}
	if _, err := index.Attach("asset-a", "thumb-c", 3, 300); !errors.Is(err, impl.ErrThumbnailTooLarge) {
		t.Fatalf("oversize thumbnail error = %v, want ErrThumbnailTooLarge", err)
	}
	if _, err := index.Attach("asset-missing", "thumb-d", 4, 10); !errors.Is(err, impl.ErrAssetNotFound) {
		t.Fatalf("unknown asset error = %v, want ErrAssetNotFound", err)
	}
	if thumbnails := index.Thumbnails("asset-a"); len(thumbnails) != 1 {
		t.Fatalf("Thumbnails() = %+v, want one thumbnail", thumbnails)
	}
}

func TestCommitRejectsUnknownDuplicateAndOverCapacity(t *testing.T) {
	index := newTestIndex()
	openAsset(t, index, "asset-a", 1, 100)
	if _, err := index.Commit("asset-a", "thumb-missing"); !errors.Is(err, impl.ErrThumbnailNotFound) {
		t.Fatalf("unknown thumbnail error = %v, want ErrThumbnailNotFound", err)
	}
	attachThumbnail(t, index, "asset-a", "thumb-a", 1, 10)
	attachThumbnail(t, index, "asset-a", "thumb-b", 2, 95)
	commitThumbnail(t, index, "asset-a", "thumb-a")
	if _, err := index.Commit("asset-a", "thumb-a"); !errors.Is(err, impl.ErrThumbnailSealed) {
		t.Fatalf("duplicate seal error = %v, want ErrThumbnailSealed", err)
	}
	if _, err := index.Commit("asset-a", "thumb-b"); !errors.Is(err, impl.ErrInsufficientBytes) {
		t.Fatalf("over capacity error = %v, want ErrInsufficientBytes", err)
	}
	if view, ok := index.Asset("asset-a"); !ok || view.Used != 10 || view.Sealed != 1 {
		t.Fatalf("Asset() after rejections = %+v/%v, want ten used bytes and one seal", view, ok)
	}
	if stats := index.Stats(); stats.Rejected == 0 {
		t.Fatalf("stats = %+v, want recorded rejections", stats)
	}
}

// Source frame merging.

func TestFrameMergeListsSealedThumbnails(t *testing.T) {
	index := newTestIndex()
	openAsset(t, index, "asset-a", 1, 100)
	attachThumbnail(t, index, "asset-a", "thumb-a", 7, 10)
	attachThumbnail(t, index, "asset-a", "thumb-b", 7, 10)
	commitThumbnail(t, index, "asset-a", "thumb-a")
	commitThumbnail(t, index, "asset-a", "thumb-b")
	merged := index.Frame("asset-a", 7)
	if len(merged) != 2 || !hasThumbnail(merged, "thumb-a") || !hasThumbnail(merged, "thumb-b") {
		t.Fatalf("Frame() = %+v, want both thumbnails of frame 7", merged)
	}
	attachThumbnail(t, index, "asset-a", "thumb-c", 8, 5)
	commitThumbnail(t, index, "asset-a", "thumb-c")
	if got := index.Frame("asset-a", 8); len(got) != 1 || got[0] != "thumb-c" {
		t.Fatalf("Frame() = %+v, want [thumb-c]", got)
	}
	if err := index.Rollback("asset-a", "thumb-b"); err != nil {
		t.Fatalf("Rollback failed: %v", err)
	}
	merged = index.Frame("asset-a", 7)
	if len(merged) != 1 || merged[0] != "thumb-a" {
		t.Fatalf("Frame() after the rollback = %+v, want [thumb-a]", merged)
	}
}

// Generation and tombstones.

func TestOpenNextGenerationInvalidatesThumbnails(t *testing.T) {
	index := newTestIndex()
	openAsset(t, index, "asset-a", 1, 100)
	attachThumbnail(t, index, "asset-a", "thumb-a", 12, 20)
	commitThumbnail(t, index, "asset-a", "thumb-a")
	next := openAsset(t, index, "asset-a", 2, 70)
	if next.Generation != 2 || next.Capacity != 70 || next.Used != 0 || next.Thumbnails != 0 || next.Sealed != 0 {
		t.Fatalf("asset view = %+v, want generation 2 with a capacity of 70 and no thumbnails", next)
	}
	if _, ok := index.Thumbnail("asset-a", "thumb-a"); ok {
		t.Fatalf("Thumbnail() still reports a thumbnail of the old generation")
	}
	if got := index.Frame("asset-a", 12); len(got) != 0 {
		t.Fatalf("Frame() after the switch = %+v, want the old source frame to be gone", got)
	}
	attachThumbnail(t, index, "asset-a", "thumb-a", 12, 20)
	commitThumbnail(t, index, "asset-a", "thumb-a")
	if view, ok := index.Asset("asset-a"); !ok || view.Used != 20 {
		t.Fatalf("Asset() after a new seal = %+v/%v, want twenty used bytes", view, ok)
	}
}

func TestRetireWritesTombstoneAndReleasesAsset(t *testing.T) {
	index := newTestIndex()
	openAsset(t, index, "asset-a", 1, 100)
	attachThumbnail(t, index, "asset-a", "thumb-a", 5, 10)
	if err := index.Retire("asset-a"); err != nil {
		t.Fatalf("Retire failed: %v", err)
	}
	if !index.Retired("asset-a") {
		t.Fatalf("Retired() = false, want true")
	}
	if got := len(index.AssetIDs()); got != 0 {
		t.Fatalf("len(AssetIDs()) = %d, want 0", got)
	}
	tombstone, ok := index.Tombstone("asset-a")
	if !ok || tombstone.Asset != "asset-a" || tombstone.Generation != 1 || tombstone.Thumbnails != 1 || tombstone.Bytes != 0 {
		t.Fatalf("Tombstone() = %+v/%v, want one pending thumbnail and no used bytes", tombstone, ok)
	}
	if got := len(index.Tombstones()); got != 1 {
		t.Fatalf("len(Tombstones()) = %d, want 1", got)
	}
	if _, err := index.Attach("asset-a", "thumb-b", 6, 10); !errors.Is(err, impl.ErrAssetRetired) {
		t.Fatalf("attach after retire error = %v, want ErrAssetRetired", err)
	}
	if stats := index.Stats(); stats.Retired != 1 || stats.Tombstones != 1 {
		t.Fatalf("stats = %+v, want one retirement and one tombstone", stats)
	}
}

func TestRetireRejectsBusyUnknownRepeatedAndTombstoneCap(t *testing.T) {
	limits := testThumbnailLimits()
	limits.MaxTombstones = 1
	index := impl.NewThumbnailIndex(limits)
	if err := index.Retire("asset-missing"); !errors.Is(err, impl.ErrAssetNotFound) {
		t.Fatalf("unknown retire error = %v, want ErrAssetNotFound", err)
	}
	openAsset(t, index, "asset-a", 1, 50)
	attachThumbnail(t, index, "asset-a", "thumb-a", 1, 5)
	commitThumbnail(t, index, "asset-a", "thumb-a")
	if err := index.Retire("asset-a"); !errors.Is(err, impl.ErrAssetBusy) {
		t.Fatalf("retire with a sealed thumbnail error = %v, want ErrAssetBusy", err)
	}
	if err := index.Rollback("asset-a", "thumb-a"); err != nil {
		t.Fatalf("Rollback failed: %v", err)
	}
	if err := index.Retire("asset-a"); err != nil {
		t.Fatalf("Retire failed: %v", err)
	}
	if err := index.Retire("asset-a"); !errors.Is(err, impl.ErrAssetRetired) {
		t.Fatalf("repeated retire error = %v, want ErrAssetRetired", err)
	}
	openAsset(t, index, "asset-b", 1, 50)
	if err := index.Retire("asset-b"); !errors.Is(err, impl.ErrTombstoneCap) {
		t.Fatalf("tombstone over capacity error = %v, want ErrTombstoneCap", err)
	}
	if index.Retired("asset-b") {
		t.Fatalf("Retired() = true after a rejected retire")
	}
	if got := index.PruneTombstones(0); got != 1 {
		t.Fatalf("PruneTombstones(0) = %d, want 1", got)
	}
	if err := index.Retire("asset-b"); err != nil {
		t.Fatalf("Retire after pruning failed: %v", err)
	}
}

// Quotas.

func TestAssetAndThumbnailQuotas(t *testing.T) {
	limits := testThumbnailLimits()
	limits.MaxAssets = 2
	limits.MaxThumbnailsPerAsset = 2
	index := impl.NewThumbnailIndex(limits)
	openAsset(t, index, "asset-a", 1, 50)
	openAsset(t, index, "asset-b", 1, 50)
	if _, err := index.Open("asset-c", 1, 50); !errors.Is(err, impl.ErrAssetCap) {
		t.Fatalf("asset over capacity error = %v, want ErrAssetCap", err)
	}
	attachThumbnail(t, index, "asset-a", "thumb-a", 1, 5)
	attachThumbnail(t, index, "asset-a", "thumb-b", 2, 5)
	if _, err := index.Attach("asset-a", "thumb-c", 3, 5); !errors.Is(err, impl.ErrThumbnailCap) {
		t.Fatalf("thumbnail over capacity error = %v, want ErrThumbnailCap", err)
	}
	if got := len(index.AssetIDs()); got != 2 {
		t.Fatalf("len(AssetIDs()) = %d, want 2", got)
	}
}

// Export and load.

func TestExportLoadRoundTripRestoresIndex(t *testing.T) {
	index := newTestIndex()
	openAsset(t, index, "asset-a", 1, 100)
	attachThumbnail(t, index, "asset-a", "thumb-a", 12, 40)
	commitThumbnail(t, index, "asset-a", "thumb-a")
	attachThumbnail(t, index, "asset-a", "thumb-b", 12, 10)
	openAsset(t, index, "asset-b", 1, 40)
	attachThumbnail(t, index, "asset-b", "thumb-c", 3, 5)
	commitThumbnail(t, index, "asset-b", "thumb-c")
	if err := index.Rollback("asset-b", "thumb-c"); err != nil {
		t.Fatalf("Rollback failed: %v", err)
	}
	if err := index.Retire("asset-b"); err != nil {
		t.Fatalf("Retire failed: %v", err)
	}
	snapshot, err := index.ExportLedger()
	if err != nil {
		t.Fatalf("ExportLedger failed: %v", err)
	}
	restored := impl.NewThumbnailIndex(testThumbnailLimits())
	if err := restored.LoadLedger(snapshot); err != nil {
		t.Fatalf("LoadLedger failed: %v", err)
	}
	if got := restored.Limits(); got != testThumbnailLimits() {
		t.Fatalf("restored Limits() = %+v, want %+v", got, testThumbnailLimits())
	}
	if got := restored.Generation("asset-a"); got != 1 {
		t.Fatalf("restored Generation() = %d, want 1", got)
	}
	if view, ok := restored.Asset("asset-a"); !ok || view.Used != 40 || view.Thumbnails != 2 || view.Sealed != 1 {
		t.Fatalf("restored Asset() = %+v/%v, want forty used bytes over two thumbnails", view, ok)
	}
	if stored, ok := restored.Thumbnail("asset-a", "thumb-a"); !ok || !stored.Sealed || stored.Frame != 12 {
		t.Fatalf("restored Thumbnail() = %+v/%v, want the sealed thumb-a of frame 12", stored, ok)
	}
	if got := restored.Frame("asset-a", 12); len(got) != 1 || got[0] != "thumb-a" {
		t.Fatalf("restored Frame() = %+v, want [thumb-a]", got)
	}
	tombstone, ok := restored.Tombstone("asset-b")
	if !ok || tombstone.Generation != 1 || tombstone.Thumbnails != 1 || tombstone.Bytes != 0 {
		t.Fatalf("restored Tombstone() = %+v/%v, want the asset-b tombstone of generation 1", tombstone, ok)
	}
	if stats := restored.Stats(); stats.Assets != 1 || stats.Thumbnails != 2 || stats.Bytes != 40 || stats.Tombstones != 1 {
		t.Fatalf("restored stats = %+v, want one asset, two thumbnails, forty bytes and one tombstone", stats)
	}
	commitThumbnail(t, restored, "asset-a", "thumb-b")
	if view, ok := restored.Asset("asset-a"); !ok || view.Used != 50 {
		t.Fatalf("Asset() after restore and seal = %+v/%v, want fifty used bytes", view, ok)
	}
	if got := restored.Frame("asset-a", 12); len(got) != 2 {
		t.Fatalf("Frame() after restore and seal = %+v, want two thumbnails", got)
	}
}

func TestLoadLedgerRejectsMalformedAndKeepsState(t *testing.T) {
	index := newTestIndex()
	openAsset(t, index, "asset-a", 1, 60)
	attachThumbnail(t, index, "asset-a", "thumb-a", 1, 12)
	commitThumbnail(t, index, "asset-a", "thumb-a")
	if err := index.LoadLedger(impl.ThumbnailSnapshot{}); !errors.Is(err, impl.ErrBadSnapshot) {
		t.Fatalf("empty snapshot error = %v, want ErrBadSnapshot", err)
	}
	if view, ok := index.Asset("asset-a"); !ok || view.Used != 12 {
		t.Fatalf("Asset() after rejected load = %+v/%v, want twelve used bytes", view, ok)
	}
	if _, ok := index.Thumbnail("asset-a", "thumb-a"); !ok {
		t.Fatalf("Thumbnail() missing after rejected load")
	}
	if got := len(index.AssetIDs()); got != 1 {
		t.Fatalf("len(AssetIDs()) after rejected load = %d, want 1", got)
	}
}

// Concurrency.

func TestConcurrentCommitDifferentThumbnails(t *testing.T) {
	index := newTestIndex()
	openAsset(t, index, "asset-a", 1, 1000)
	const workers = 8
	for i := 0; i < workers; i++ {
		attachThumbnail(t, index, "asset-a", thumbnailID(i), uint64(i+1), 1)
	}
	var wg sync.WaitGroup
	errs := make([]error, workers)
	wg.Add(workers)
	for i := 0; i < workers; i++ {
		go func(i int) {
			defer wg.Done()
			_, errs[i] = index.Commit("asset-a", thumbnailID(i))
		}(i)
	}
	wg.Wait()
	for i, err := range errs {
		if err != nil {
			t.Fatalf("thumbnail %d commit failed: %v", i, err)
		}
	}
	if view, ok := index.Asset("asset-a"); !ok || view.Used != workers || view.Sealed != workers {
		t.Fatalf("Asset() = %+v/%v, want %d used bytes over %d seals", view, ok, workers, workers)
	}
	if stats := index.Stats(); stats.Sealed != workers {
		t.Fatalf("stats = %+v, want %d seals", stats, workers)
	}
	for i := 0; i < workers; i++ {
		if got := index.Frame("asset-a", uint64(i+1)); len(got) != 1 || got[0] != thumbnailID(i) {
			t.Fatalf("Frame(%d) = %+v, want [%s]", i+1, got, thumbnailID(i))
		}
	}
}

func thumbnailID(i int) string {
	return "thumb-" + string(rune('a'+i))
}
