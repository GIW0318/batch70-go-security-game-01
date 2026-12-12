package task

import (
	"errors"
	"sync"
	"testing"

	impl "gsb/batch70-go-game-texture-atlas-index"
)

func testAtlasLimits() impl.AtlasLimits {
	return impl.AtlasLimits{
		MaxAtlases:          8,
		MaxRegionsPerAtlas:  4,
		MaxAreaPerAtlas:     4096,
		MaxPaddingPerBatch:  32,
		MaxOutstandingBatch: 16,
		MaxTombstones:       8,
	}
}

func newTestIndex() *impl.TextureAtlasIndex {
	return impl.NewTextureAtlasIndex(testAtlasLimits())
}

func openAtlas(t *testing.T, index *impl.TextureAtlasIndex, id string, generation uint64, capacity int) impl.AtlasView {
	t.Helper()
	view, err := index.Open(id, generation, capacity)
	if err != nil {
		t.Fatalf("Open(%q, %d, %d) failed: %v", id, generation, capacity, err)
	}
	return view
}

func attachRegion(t *testing.T, index *impl.TextureAtlasIndex, atlasID, regionID string, width, height int) impl.RegionView {
	t.Helper()
	view, err := index.Attach(atlasID, regionID, width, height)
	if err != nil {
		t.Fatalf("Attach(%q, %q, %d, %d) failed: %v", atlasID, regionID, width, height, err)
	}
	return view
}

func commitPacking(t *testing.T, index *impl.TextureAtlasIndex, atlasID string, batch uint64, padding int) impl.BatchView {
	t.Helper()
	sealed, err := index.Commit(atlasID, batch, padding)
	if err != nil {
		t.Fatalf("Commit(%q, %d, %d) failed: %v", atlasID, batch, padding, err)
	}
	return sealed
}

// Construction and limits.

func TestNewIndexStartsEmptyAndOpensAtlas(t *testing.T) {
	index := newTestIndex()
	if got := len(index.AtlasIDs()); got != 0 {
		t.Fatalf("len(AtlasIDs()) = %d, want 0", got)
	}
	if got := index.Used("atlas-a"); got != 0 {
		t.Fatalf("Used() = %d, want 0", got)
	}
	view := openAtlas(t, index, "atlas-a", 1, 4096)
	if view.ID != "atlas-a" || view.Generation != 1 || view.Capacity != 4096 || view.Regions != 0 || view.Used != 0 || view.Retired {
		t.Fatalf("atlas view = %+v, want generation 1 with an area of 4096", view)
	}
	if got := index.Generation("atlas-a"); got != 1 {
		t.Fatalf("Generation() = %d, want 1", got)
	}
	if got := index.Remaining("atlas-a"); got != 4096 {
		t.Fatalf("Remaining() = %d, want 4096", got)
	}
	if stats := index.Stats(); stats.Atlases != 1 || stats.Regions != 0 || stats.Packed != 0 {
		t.Fatalf("stats = %+v, want one atlas without regions", stats)
	}
}

func TestApplyLimitsReplacesAndRejectsInvalid(t *testing.T) {
	index := newTestIndex()
	limits := impl.AtlasLimits{
		MaxAtlases:          3,
		MaxRegionsPerAtlas:  2,
		MaxAreaPerAtlas:     1024,
		MaxPaddingPerBatch:  8,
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
	cases := []impl.AtlasLimits{
		{MaxAtlases: 0, MaxRegionsPerAtlas: 2, MaxAreaPerAtlas: 1024, MaxPaddingPerBatch: 8, MaxOutstandingBatch: 4, MaxTombstones: 2},
		{MaxAtlases: 3, MaxRegionsPerAtlas: 0, MaxAreaPerAtlas: 1024, MaxPaddingPerBatch: 8, MaxOutstandingBatch: 4, MaxTombstones: 2},
		{MaxAtlases: 3, MaxRegionsPerAtlas: 2, MaxAreaPerAtlas: 0, MaxPaddingPerBatch: 8, MaxOutstandingBatch: 4, MaxTombstones: 2},
		{MaxAtlases: 3, MaxRegionsPerAtlas: 2, MaxAreaPerAtlas: 1024, MaxPaddingPerBatch: 0, MaxOutstandingBatch: 4, MaxTombstones: 2},
		{MaxAtlases: 3, MaxRegionsPerAtlas: 2, MaxAreaPerAtlas: 1024, MaxPaddingPerBatch: 8, MaxOutstandingBatch: 0, MaxTombstones: 2},
		{MaxAtlases: 3, MaxRegionsPerAtlas: 2, MaxAreaPerAtlas: 1024, MaxPaddingPerBatch: 8, MaxOutstandingBatch: 4, MaxTombstones: 0},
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

func TestOpenRegistersAtlasGeneration(t *testing.T) {
	index := newTestIndex()
	view := openAtlas(t, index, "atlas-a", 1, 8192)
	if view.ID != "atlas-a" || view.Generation != 1 || view.Capacity != 8192 || view.Regions != 0 || view.Used != 0 || view.Retired {
		t.Fatalf("atlas view = %+v, want generation 1 with an area of 8192", view)
	}
	if stored, ok := index.Atlas("atlas-a"); !ok || stored.Capacity != 8192 || stored.Generation != 1 {
		t.Fatalf("Atlas() = %+v/%v, want the registered atlas", stored, ok)
	}
	if ids := index.AtlasIDs(); len(ids) != 1 || ids[0] != "atlas-a" {
		t.Fatalf("AtlasIDs() = %+v, want [atlas-a]", ids)
	}
	if stats := index.Stats(); stats.Atlases != 1 || stats.Regions != 0 || stats.Used != 0 {
		t.Fatalf("stats = %+v, want one atlas without regions", stats)
	}
}

func TestAttachRegistersRegionAndConsumesArea(t *testing.T) {
	index := newTestIndex()
	openAtlas(t, index, "atlas-a", 1, 4096)
	first := attachRegion(t, index, "atlas-a", "region-1", 32, 32)
	if first.Atlas != "atlas-a" || first.Region != "region-1" || first.Width != 32 || first.Height != 32 || first.Area != 1024 || first.Generation != 1 {
		t.Fatalf("region = %+v, want region-1 with an area of 1024", first)
	}
	if got := index.Used("atlas-a"); got != 1024 {
		t.Fatalf("Used() = %d, want 1024", got)
	}
	if got := index.Remaining("atlas-a"); got != 3072 {
		t.Fatalf("Remaining() = %d, want 3072", got)
	}
	if stored, ok := index.Region("atlas-a", "region-1"); !ok || stored.Area != 1024 {
		t.Fatalf("Region() = %+v/%v, want the registered region", stored, ok)
	}
	if regions := index.Regions("atlas-a"); len(regions) != 1 || regions[0].Region != "region-1" {
		t.Fatalf("Regions() = %+v, want one region", regions)
	}
	if got := index.Lookup(32, 32); len(got) != 1 || got[0] != "atlas-a" {
		t.Fatalf("Lookup(32, 32) = %+v, want [atlas-a]", got)
	}
	if got := index.Repack("atlas-a"); got != 1 {
		t.Fatalf("Repack() = %d, want 1 distinct region size", got)
	}
	attachRegion(t, index, "atlas-a", "region-2", 16, 16)
	if got := index.Repack("atlas-a"); got != 2 {
		t.Fatalf("Repack() = %d, want 2 distinct region sizes", got)
	}
	if stats := index.Stats(); stats.Regions != 2 || stats.Used != 1280 {
		t.Fatalf("stats = %+v, want two regions holding 1280", stats)
	}
}

func TestCommitSealsBatchAndChargesPadding(t *testing.T) {
	index := newTestIndex()
	openAtlas(t, index, "atlas-a", 1, 4096)
	attachRegion(t, index, "atlas-a", "region-1", 32, 32)
	first := commitPacking(t, index, "atlas-a", 7, 5)
	if first.Atlas != "atlas-a" || first.Batch != 7 || first.Padding != 5 || first.Charged != 5 || first.Regions != 1 || first.Generation != 1 {
		t.Fatalf("packing batch = %+v, want batch 7 charging 5", first)
	}
	if got := index.Used("atlas-a"); got != 1029 {
		t.Fatalf("Used() = %d, want 1029", got)
	}
	if got := index.Outstanding("atlas-a"); got != 1 {
		t.Fatalf("Outstanding() = %d, want 1", got)
	}
	attachRegion(t, index, "atlas-a", "region-2", 16, 16)
	commitPacking(t, index, "atlas-a", 8, 2)
	if got := index.Used("atlas-a"); got != 1289 {
		t.Fatalf("Used() = %d, want 1289", got)
	}
	if stats := index.Stats(); stats.Packed != 2 || stats.Regions != 2 {
		t.Fatalf("stats = %+v, want two packing batches over two regions", stats)
	}
}

func TestRollbackReturnsPadding(t *testing.T) {
	index := newTestIndex()
	openAtlas(t, index, "atlas-a", 1, 8192)
	attachRegion(t, index, "atlas-a", "region-1", 64, 64)
	commitPacking(t, index, "atlas-a", 4, 10)
	if got := index.Used("atlas-a"); got != 4106 {
		t.Fatalf("Used() = %d, want 4106", got)
	}
	if err := index.Rollback("atlas-a", 4); err != nil {
		t.Fatalf("Rollback failed: %v", err)
	}
	if got := index.Used("atlas-a"); got != 4096 {
		t.Fatalf("Used() = %d, want 4096", got)
	}
	if got := index.Remaining("atlas-a"); got != 4096 {
		t.Fatalf("Remaining() = %d, want 4096", got)
	}
	if got := index.Outstanding("atlas-a"); got != 0 {
		t.Fatalf("Outstanding() = %d, want 0", got)
	}
	if stats := index.Stats(); stats.RolledBack != 1 || stats.Packed != 1 {
		t.Fatalf("stats = %+v, want one rollback after one packing batch", stats)
	}
}

func TestOpenNextGenerationClearsRegionsAndBatches(t *testing.T) {
	index := newTestIndex()
	openAtlas(t, index, "atlas-a", 1, 4096)
	attachRegion(t, index, "atlas-a", "region-1", 32, 32)
	attachRegion(t, index, "atlas-a", "region-2", 16, 16)
	commitPacking(t, index, "atlas-a", 1, 3)
	next := openAtlas(t, index, "atlas-a", 2, 8192)
	if next.Generation != 2 || next.Capacity != 8192 || next.Regions != 0 || next.Used != 0 {
		t.Fatalf("atlas view = %+v, want a clean generation 2 with an area of 8192", next)
	}
	if _, ok := index.Region("atlas-a", "region-1"); ok {
		t.Fatalf("Region() still reports a region of the old generation")
	}
	if got := index.Outstanding("atlas-a"); got != 0 {
		t.Fatalf("Outstanding() after the switch = %d, want 0", got)
	}
	if got := index.Lookup(32, 32); len(got) != 0 {
		t.Fatalf("Lookup() after the switch = %+v, want no atlas", got)
	}
	attachRegion(t, index, "atlas-a", "region-3", 8, 8)
	if got := index.Used("atlas-a"); got != 64 {
		t.Fatalf("Used() = %d, want 64 after the switch", got)
	}
}

func TestRetireWritesTombstoneAndPrune(t *testing.T) {
	index := newTestIndex()
	openAtlas(t, index, "atlas-a", 1, 8192)
	attachRegion(t, index, "atlas-a", "region-1", 64, 64)
	commitPacking(t, index, "atlas-a", 1, 2)
	if err := index.Retire("atlas-a"); !errors.Is(err, impl.ErrAtlasBusy) {
		t.Fatalf("retire with sealed batches error = %v, want ErrAtlasBusy", err)
	}
	if err := index.Rollback("atlas-a", 1); err != nil {
		t.Fatalf("Rollback failed: %v", err)
	}
	if err := index.Retire("atlas-a"); err != nil {
		t.Fatalf("Retire failed: %v", err)
	}
	if !index.Retired("atlas-a") {
		t.Fatalf("Retired() = false, want true")
	}
	if view, ok := index.Atlas("atlas-a"); !ok || !view.Retired {
		t.Fatalf("Atlas() = %+v/%v, want a retired atlas", view, ok)
	}
	tombstone, ok := index.Tombstone("atlas-a")
	if !ok || tombstone.ID != "atlas-a" || tombstone.Generation != 1 || tombstone.Regions != 1 || tombstone.Used != 4096 {
		t.Fatalf("Tombstone() = %+v/%v, want one region and 4096 used pixels", tombstone, ok)
	}
	if _, err := index.Attach("atlas-a", "region-9", 8, 8); !errors.Is(err, impl.ErrAtlasRetired) {
		t.Fatalf("attach after retire error = %v, want ErrAtlasRetired", err)
	}
	if _, err := index.Commit("atlas-a", 2, 1); !errors.Is(err, impl.ErrAtlasRetired) {
		t.Fatalf("commit after retire error = %v, want ErrAtlasRetired", err)
	}
	for _, id := range []string{"atlas-b", "atlas-c"} {
		openAtlas(t, index, id, 1, 1024)
		if err := index.Retire(id); err != nil {
			t.Fatalf("Retire(%q) failed: %v", id, err)
		}
	}
	if got := len(index.Tombstones()); got != 3 {
		t.Fatalf("len(Tombstones()) = %d, want 3", got)
	}
	if got := index.PruneTombstones(2); got != 1 {
		t.Fatalf("PruneTombstones(2) = %d, want 1", got)
	}
	if _, ok := index.Tombstone("atlas-a"); ok {
		t.Fatalf("Tombstone() still reports the pruned atlas")
	}
	if got := index.PruneTombstones(0); got != 2 {
		t.Fatalf("PruneTombstones(0) = %d, want 2", got)
	}
}

// Rejections.

func TestOpenRejectsStaleAndDuplicateGeneration(t *testing.T) {
	index := newTestIndex()
	openAtlas(t, index, "atlas-a", 1, 1024)
	if _, err := index.Open("atlas-a", 1, 1024); !errors.Is(err, impl.ErrAtlasExists) {
		t.Fatalf("duplicate generation error = %v, want ErrAtlasExists", err)
	}
	if _, err := index.Open("atlas-a", 0, 1024); !errors.Is(err, impl.ErrInvalidArgument) {
		t.Fatalf("zero generation error = %v, want ErrInvalidArgument", err)
	}
	next := openAtlas(t, index, "atlas-a", 2, 2048)
	if next.Generation != 2 {
		t.Fatalf("next generation = %d, want 2", next.Generation)
	}
	if _, err := index.Open("atlas-a", 1, 1024); !errors.Is(err, impl.ErrStaleGeneration) {
		t.Fatalf("stale generation error = %v, want ErrStaleGeneration", err)
	}
}

func TestAttachRejectsDuplicateRegionAndBadSize(t *testing.T) {
	index := newTestIndex()
	openAtlas(t, index, "atlas-a", 1, 4096)
	attachRegion(t, index, "atlas-a", "region-1", 16, 16)
	if _, err := index.Attach("atlas-a", "region-1", 8, 8); !errors.Is(err, impl.ErrRegionExists) {
		t.Fatalf("duplicate region error = %v, want ErrRegionExists", err)
	}
	if _, err := index.Attach("atlas-a", "region-2", 0, 8); !errors.Is(err, impl.ErrInvalidArgument) {
		t.Fatalf("zero width error = %v, want ErrInvalidArgument", err)
	}
	if _, err := index.Attach("atlas-a", "region-2", 8, -1); !errors.Is(err, impl.ErrInvalidArgument) {
		t.Fatalf("negative height error = %v, want ErrInvalidArgument", err)
	}
	if _, err := index.Attach("atlas-a", "region-2", 100, 100); !errors.Is(err, impl.ErrRegionTooLarge) {
		t.Fatalf("oversized region error = %v, want ErrRegionTooLarge", err)
	}
	if _, err := index.Attach("atlas-a", "region-2", 64, 64); !errors.Is(err, impl.ErrAtlasOverflow) {
		t.Fatalf("region over the remaining area error = %v, want ErrAtlasOverflow", err)
	}
	if _, err := index.Attach("atlas-missing", "region-1", 8, 8); !errors.Is(err, impl.ErrAtlasNotFound) {
		t.Fatalf("unknown atlas error = %v, want ErrAtlasNotFound", err)
	}
	if regions := index.Regions("atlas-a"); len(regions) != 1 {
		t.Fatalf("Regions() = %+v, want one region", regions)
	}
}

func TestCommitRejectsDuplicateBatchAndExcessPadding(t *testing.T) {
	index := newTestIndex()
	openAtlas(t, index, "atlas-a", 1, 4096)
	attachRegion(t, index, "atlas-a", "region-1", 64, 64)
	commitPacking(t, index, "atlas-a", 1, 0)
	if _, err := index.Commit("atlas-a", 1, 0); !errors.Is(err, impl.ErrBatchExists) {
		t.Fatalf("duplicate batch error = %v, want ErrBatchExists", err)
	}
	if _, err := index.Commit("atlas-a", 2, -1); !errors.Is(err, impl.ErrInvalidArgument) {
		t.Fatalf("negative padding error = %v, want ErrInvalidArgument", err)
	}
	if _, err := index.Commit("atlas-a", 2, 33); !errors.Is(err, impl.ErrPaddingTooLarge) {
		t.Fatalf("oversized padding error = %v, want ErrPaddingTooLarge", err)
	}
	if _, err := index.Commit("atlas-a", 2, 1); !errors.Is(err, impl.ErrAtlasOverflow) {
		t.Fatalf("padding over the remaining area error = %v, want ErrAtlasOverflow", err)
	}
	if _, err := index.Commit("atlas-missing", 3, 0); !errors.Is(err, impl.ErrAtlasNotFound) {
		t.Fatalf("unknown atlas error = %v, want ErrAtlasNotFound", err)
	}
	if got := index.Used("atlas-a"); got != 4096 {
		t.Fatalf("Used() after rejections = %d, want 4096", got)
	}
	if stats := index.Stats(); stats.Rejected == 0 || stats.Packed != 1 {
		t.Fatalf("stats = %+v, want one packing batch and recorded rejections", stats)
	}
}

// Quotas.

func TestRegionAndBatchQuotaRejectsExtra(t *testing.T) {
	limits := testAtlasLimits()
	limits.MaxRegionsPerAtlas = 2
	limits.MaxOutstandingBatch = 2
	index := impl.NewTextureAtlasIndex(limits)
	openAtlas(t, index, "atlas-a", 1, 4096)
	attachRegion(t, index, "atlas-a", "region-1", 8, 8)
	attachRegion(t, index, "atlas-a", "region-2", 8, 8)
	if _, err := index.Attach("atlas-a", "region-3", 8, 8); !errors.Is(err, impl.ErrRegionCap) {
		t.Fatalf("region over capacity error = %v, want ErrRegionCap", err)
	}
	commitPacking(t, index, "atlas-a", 1, 1)
	commitPacking(t, index, "atlas-a", 2, 1)
	if _, err := index.Commit("atlas-a", 3, 1); !errors.Is(err, impl.ErrBatchCap) {
		t.Fatalf("batch over capacity error = %v, want ErrBatchCap", err)
	}
	if got := index.Outstanding("atlas-a"); got != 2 {
		t.Fatalf("Outstanding() = %d, want 2", got)
	}
}

// Export and load.

func TestExportLoadRoundTripRestoresIndex(t *testing.T) {
	index := newTestIndex()
	openAtlas(t, index, "atlas-a", 1, 4096)
	attachRegion(t, index, "atlas-a", "region-1", 16, 16)
	commitPacking(t, index, "atlas-a", 5, 3)
	openAtlas(t, index, "atlas-b", 1, 4096)
	attachRegion(t, index, "atlas-b", "region-2", 8, 8)
	commitPacking(t, index, "atlas-b", 6, 1)
	if err := index.Rollback("atlas-b", 6); err != nil {
		t.Fatalf("Rollback failed: %v", err)
	}
	if err := index.Retire("atlas-b"); err != nil {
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
	restored := impl.NewTextureAtlasIndex(testAtlasLimits())
	if err := restored.LoadLedger(snapshot); err != nil {
		t.Fatalf("LoadLedger failed: %v", err)
	}
	if got := restored.Limits(); got != testAtlasLimits() {
		t.Fatalf("restored Limits() = %+v, want %+v", got, testAtlasLimits())
	}
	if atlas, ok := restored.Atlas("atlas-a"); !ok || atlas.Generation != 1 || atlas.Regions != 1 || atlas.Used != 259 {
		t.Fatalf("restored Atlas() = %+v/%v, want one region with 259 used pixels", atlas, ok)
	}
	if region, ok := restored.Region("atlas-a", "region-1"); !ok || region.Area != 256 {
		t.Fatalf("restored Region() = %+v/%v, want an area of 256", region, ok)
	}
	if got := restored.Outstanding("atlas-a"); got != 1 {
		t.Fatalf("restored Outstanding() = %d, want 1", got)
	}
	if tombstones := restored.Tombstones(); len(tombstones) != 1 || tombstones[0] != "atlas-b" {
		t.Fatalf("restored Tombstones() = %+v, want [atlas-b]", tombstones)
	}
	attachRegion(t, restored, "atlas-a", "region-3", 8, 8)
	if got := restored.Used("atlas-a"); got != 323 {
		t.Fatalf("Used() after restore and attach = %d, want 323", got)
	}
}

func TestLoadLedgerRejectsMalformedAndKeepsState(t *testing.T) {
	index := newTestIndex()
	openAtlas(t, index, "atlas-a", 1, 4096)
	attachRegion(t, index, "atlas-a", "region-1", 16, 16)
	commitPacking(t, index, "atlas-a", 1, 4)
	if err := index.LoadLedger(impl.AtlasSnapshot{}); !errors.Is(err, impl.ErrBadSnapshot) {
		t.Fatalf("empty snapshot error = %v, want ErrBadSnapshot", err)
	}
	if got := index.Used("atlas-a"); got != 260 {
		t.Fatalf("Used() after rejected load = %d, want 260", got)
	}
	if region, ok := index.Region("atlas-a", "region-1"); !ok || region.Area != 256 {
		t.Fatalf("Region() after rejected load = %+v/%v, want the registered region", region, ok)
	}
	if got := len(index.AtlasIDs()); got != 1 {
		t.Fatalf("len(AtlasIDs()) after rejected load = %d, want 1", got)
	}
}

// Concurrency.

func TestConcurrentAttachDifferentRegions(t *testing.T) {
	limits := testAtlasLimits()
	limits.MaxRegionsPerAtlas = 8
	index := impl.NewTextureAtlasIndex(limits)
	openAtlas(t, index, "atlas-a", 1, 4096)
	const workers = 8
	var wg sync.WaitGroup
	errs := make([]error, workers)
	wg.Add(workers)
	for i := 0; i < workers; i++ {
		go func(i int) {
			defer wg.Done()
			_, errs[i] = index.Attach("atlas-a", "region-"+string(rune('a'+i)), 4, 4)
		}(i)
	}
	wg.Wait()
	for i, err := range errs {
		if err != nil {
			t.Fatalf("region %d failed: %v", i, err)
		}
	}
	if got := index.Used("atlas-a"); got != workers*16 {
		t.Fatalf("Used() = %d, want %d", got, workers*16)
	}
	if regions := index.Regions("atlas-a"); len(regions) != workers {
		t.Fatalf("Regions() = %+v, want %d regions", regions, workers)
	}
	if stats := index.Stats(); stats.Regions != workers {
		t.Fatalf("stats = %+v, want %d regions", stats, workers)
	}
}
