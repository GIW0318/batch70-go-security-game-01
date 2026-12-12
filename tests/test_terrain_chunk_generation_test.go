package task

import (
	"errors"
	"sync"
	"testing"

	impl "gsb/batch70-go-game-terrain-chunk-generation"
)

func testChunkLimits() impl.ChunkLimits {
	return impl.ChunkLimits{
		MaxChunks:         8,
		MaxLayersPerChunk: 4,
		MaxCostPerChunk:   1000,
		MaxLayerCost:      16,
		MaxTombstones:     8,
	}
}

func newTestLedger() *impl.TerrainChunkLedger {
	return impl.NewTerrainChunkLedger(testChunkLimits())
}

func openChunk(t *testing.T, ledger *impl.TerrainChunkLedger, id string, generation uint64) impl.ChunkView {
	t.Helper()
	view, err := ledger.Open(id, generation)
	if err != nil {
		t.Fatalf("Open(%q, %d) failed: %v", id, generation, err)
	}
	return view
}

func attachLayer(t *testing.T, ledger *impl.TerrainChunkLedger, id, layer string, weight int) impl.LayerView {
	t.Helper()
	view, err := ledger.Attach(id, layer, weight)
	if err != nil {
		t.Fatalf("Attach(%q, %q, %d) failed: %v", id, layer, weight, err)
	}
	return view
}

func commitChunk(t *testing.T, ledger *impl.TerrainChunkLedger, id string) impl.ChunkView {
	t.Helper()
	view, err := ledger.Commit(id)
	if err != nil {
		t.Fatalf("Commit(%q) failed: %v", id, err)
	}
	return view
}

// Construction and limits.

func TestNewLedgerStartsEmptyAndOpensChunk(t *testing.T) {
	ledger := newTestLedger()
	if got := len(ledger.ChunkIDs()); got != 0 {
		t.Fatalf("len(ChunkIDs()) = %d, want 0", got)
	}
	if got := ledger.Cost("chunk-a"); got != 0 {
		t.Fatalf("Cost() = %d, want 0", got)
	}
	view := openChunk(t, ledger, "chunk-a", 1)
	if view.ID != "chunk-a" || view.Generation != 1 || view.Layers != 0 || view.Cost != 0 || view.Retired {
		t.Fatalf("chunk view = %+v, want generation 1 without layers", view)
	}
	if got := ledger.Generation("chunk-a"); got != 1 {
		t.Fatalf("Generation() = %d, want 1", got)
	}
	if stats := ledger.Stats(); stats.Chunks != 1 || stats.Layers != 0 || stats.Committed != 0 {
		t.Fatalf("stats = %+v, want one chunk without layers", stats)
	}
}

func TestApplyLimitsReplacesAndRejectsInvalid(t *testing.T) {
	ledger := newTestLedger()
	limits := impl.ChunkLimits{MaxChunks: 12, MaxLayersPerChunk: 6, MaxCostPerChunk: 800, MaxLayerCost: 20, MaxTombstones: 10}
	if err := ledger.ApplyLimits(limits); err != nil {
		t.Fatalf("ApplyLimits failed: %v", err)
	}
	if got := ledger.Limits(); got != limits {
		t.Fatalf("Limits() = %+v, want %+v", got, limits)
	}
	base := limits
	cases := []impl.ChunkLimits{
		{MaxChunks: 0, MaxLayersPerChunk: base.MaxLayersPerChunk, MaxCostPerChunk: base.MaxCostPerChunk, MaxLayerCost: base.MaxLayerCost, MaxTombstones: base.MaxTombstones},
		{MaxChunks: 2, MaxLayersPerChunk: 0, MaxCostPerChunk: base.MaxCostPerChunk, MaxLayerCost: base.MaxLayerCost, MaxTombstones: base.MaxTombstones},
		{MaxChunks: 2, MaxLayersPerChunk: 2, MaxCostPerChunk: 0, MaxLayerCost: base.MaxLayerCost, MaxTombstones: base.MaxTombstones},
		{MaxChunks: 2, MaxLayersPerChunk: 2, MaxCostPerChunk: 10, MaxLayerCost: 0, MaxTombstones: base.MaxTombstones},
		{MaxChunks: 2, MaxLayersPerChunk: 2, MaxCostPerChunk: 10, MaxLayerCost: 4, MaxTombstones: 0},
	}
	for i, invalid := range cases {
		if err := ledger.ApplyLimits(invalid); !errors.Is(err, impl.ErrInvalidArgument) {
			t.Fatalf("case %d: ApplyLimits error = %v, want ErrInvalidArgument", i, err)
		}
	}
	if got := ledger.Limits(); got != base {
		t.Fatalf("Limits() = %+v, want the applied bounds to survive rejected replacements", got)
	}
}

// Main lifecycle.

func TestOpenRegistersChunkGeneration(t *testing.T) {
	ledger := newTestLedger()
	first := openChunk(t, ledger, "chunk-a", 3)
	if first.ID != "chunk-a" || first.Generation != 3 || first.Layers != 0 || first.Cost != 0 {
		t.Fatalf("chunk view = %+v, want generation 3 without layers", first)
	}
	openChunk(t, ledger, "chunk-b", 1)
	ids := ledger.ChunkIDs()
	if len(ids) != 2 || ids[0] != "chunk-a" || ids[1] != "chunk-b" {
		t.Fatalf("ChunkIDs() = %v, want chunk-a then chunk-b", ids)
	}
	if stats := ledger.Stats(); stats.Chunks != 2 || stats.Retired != 0 {
		t.Fatalf("stats = %+v, want two active chunks", stats)
	}
}

func TestAttachStagesLayerWeight(t *testing.T) {
	ledger := newTestLedger()
	openChunk(t, ledger, "chunk-a", 1)
	layer := attachLayer(t, ledger, "chunk-a", "bedrock", 3)
	if layer.Chunk != "chunk-a" || layer.Layer != "bedrock" || layer.Weight != 3 || layer.Generation != 1 {
		t.Fatalf("layer = %+v, want bedrock of weight 3 in generation 1", layer)
	}
	if _, err := ledger.Attach("chunk-a", "bedrock", 1); !errors.Is(err, impl.ErrLayerExists) {
		t.Fatalf("duplicate staged layer error = %v, want ErrLayerExists", err)
	}
	view := commitChunk(t, ledger, "chunk-a")
	if view.Layers != 1 || view.Cost != 3 || view.Generation != 2 {
		t.Fatalf("chunk after commit = %+v, want one layer of weight 3 in generation 2", view)
	}
	layers := ledger.Layers("chunk-a")
	if len(layers) != 1 || layers[0].Layer != "bedrock" || layers[0].Generation != 2 {
		t.Fatalf("Layers() = %+v, want the sealed bedrock layer", layers)
	}
}

func TestCommitAdvancesGeneration(t *testing.T) {
	ledger := newTestLedger()
	openChunk(t, ledger, "chunk-a", 1)
	attachLayer(t, ledger, "chunk-a", "bedrock", 2)
	attachLayer(t, ledger, "chunk-a", "soil", 3)
	view := commitChunk(t, ledger, "chunk-a")
	if view.Generation != 2 || view.Layers != 2 || view.Cost != 5 {
		t.Fatalf("chunk after commit = %+v, want two layers of cost 5 in generation 2", view)
	}
	if got := ledger.Cost("chunk-a"); got != 5 {
		t.Fatalf("Cost() = %d, want 5", got)
	}
	layers := ledger.Layers("chunk-a")
	if len(layers) != 2 || layers[0].Layer != "bedrock" || layers[1].Layer != "soil" ||
		layers[0].Weight != 2 || layers[1].Weight != 3 || layers[0].Generation != 2 || layers[1].Generation != 2 {
		t.Fatalf("Layers() = %+v, want bedrock then soil sealed in generation 2", layers)
	}
	if stats := ledger.Stats(); stats.Committed != 1 || stats.Layers != 2 || stats.Cost != 5 {
		t.Fatalf("stats = %+v, want one commit with two layers of cost 5", stats)
	}
}

func TestRollbackDropsStagedLayers(t *testing.T) {
	ledger := newTestLedger()
	openChunk(t, ledger, "chunk-a", 1)
	attachLayer(t, ledger, "chunk-a", "bedrock", 2)
	commitChunk(t, ledger, "chunk-a")
	attachLayer(t, ledger, "chunk-a", "soil", 3)
	view, err := ledger.Rollback("chunk-a")
	if err != nil {
		t.Fatalf("Rollback failed: %v", err)
	}
	if view.Generation != 2 || view.Layers != 1 || view.Cost != 2 {
		t.Fatalf("chunk after rollback = %+v, want one layer of cost 2 in generation 2", view)
	}
	if layers := ledger.Layers("chunk-a"); len(layers) != 1 || layers[0].Layer != "bedrock" {
		t.Fatalf("Layers() = %+v, want only the sealed bedrock layer", layers)
	}
	again := commitChunk(t, ledger, "chunk-a")
	if again.Generation != 2 {
		t.Fatalf("generation after an empty commit = %d, want 2", again.Generation)
	}
	if stats := ledger.Stats(); stats.RolledBack != 1 || stats.Committed != 1 {
		t.Fatalf("stats = %+v, want one commit and one rollback", stats)
	}
}

// Rejections.

func TestOpenRejectsDuplicateAndStale(t *testing.T) {
	ledger := newTestLedger()
	if _, err := ledger.Open("", 1); !errors.Is(err, impl.ErrInvalidArgument) {
		t.Fatalf("empty identifier error = %v, want ErrInvalidArgument", err)
	}
	if _, err := ledger.Open("chunk-a", 0); !errors.Is(err, impl.ErrInvalidArgument) {
		t.Fatalf("zero generation error = %v, want ErrInvalidArgument", err)
	}
	openChunk(t, ledger, "chunk-a", 1)
	if _, err := ledger.Open("chunk-a", 1); !errors.Is(err, impl.ErrChunkExists) {
		t.Fatalf("duplicate generation error = %v, want ErrChunkExists", err)
	}
	next := openChunk(t, ledger, "chunk-a", 2)
	if next.Generation != 2 {
		t.Fatalf("next generation = %d, want 2", next.Generation)
	}
	if _, err := ledger.Open("chunk-a", 1); !errors.Is(err, impl.ErrStaleGeneration) {
		t.Fatalf("stale generation error = %v, want ErrStaleGeneration", err)
	}
	if _, err := ledger.Retire("chunk-a"); err != nil {
		t.Fatalf("Retire failed: %v", err)
	}
	if _, err := ledger.Open("chunk-a", 3); !errors.Is(err, impl.ErrChunkExists) {
		t.Fatalf("reopen tombstoned identifier error = %v, want ErrChunkExists", err)
	}
}

func TestAttachRejectsDuplicateLayerAndZeroWeight(t *testing.T) {
	ledger := newTestLedger()
	openChunk(t, ledger, "chunk-a", 1)
	attachLayer(t, ledger, "chunk-a", "bedrock", 2)
	if _, err := ledger.Attach("chunk-a", "bedrock", 3); !errors.Is(err, impl.ErrLayerExists) {
		t.Fatalf("duplicate staged layer error = %v, want ErrLayerExists", err)
	}
	for _, weight := range []int{0, -1, 17} {
		if _, err := ledger.Attach("chunk-a", "soil", weight); !errors.Is(err, impl.ErrInvalidArgument) {
			t.Fatalf("weight %d error = %v, want ErrInvalidArgument", weight, err)
		}
	}
	if _, err := ledger.Attach("chunk-missing", "soil", 1); !errors.Is(err, impl.ErrChunkNotFound) {
		t.Fatalf("unknown chunk error = %v, want ErrChunkNotFound", err)
	}
	commitChunk(t, ledger, "chunk-a")
	attachLayer(t, ledger, "chunk-a", "bedrock", 4)
	if got := ledger.Cost("chunk-a"); got != 2 {
		t.Fatalf("Cost() before the next commit = %d, want the sealed cost 2", got)
	}
}

func TestCommitRejectsRetiredChunk(t *testing.T) {
	ledger := newTestLedger()
	openChunk(t, ledger, "chunk-a", 1)
	if _, err := ledger.Retire("chunk-a"); err != nil {
		t.Fatalf("Retire failed: %v", err)
	}
	if _, err := ledger.Commit("chunk-a"); !errors.Is(err, impl.ErrChunkRetired) {
		t.Fatalf("commit after retire error = %v, want ErrChunkRetired", err)
	}
	if _, err := ledger.Attach("chunk-a", "soil", 1); !errors.Is(err, impl.ErrChunkRetired) {
		t.Fatalf("attach after retire error = %v, want ErrChunkRetired", err)
	}
	if _, err := ledger.Rollback("chunk-a"); !errors.Is(err, impl.ErrChunkRetired) {
		t.Fatalf("rollback after retire error = %v, want ErrChunkRetired", err)
	}
	if view, ok := ledger.Chunk("chunk-a"); !ok || !view.Retired {
		t.Fatalf("Chunk() = %+v/%v, want a retired chunk", view, ok)
	}
	if tombstones := ledger.Tombstones(); len(tombstones) != 1 || tombstones[0].Chunk != "chunk-a" {
		t.Fatalf("Tombstones() = %+v, want one chunk-a record", tombstones)
	}
}

// Quotas.

func TestChunkAndLayerQuotaRejectsExtra(t *testing.T) {
	limits := testChunkLimits()
	limits.MaxChunks = 2
	limits.MaxLayersPerChunk = 2
	ledger := impl.NewTerrainChunkLedger(limits)
	openChunk(t, ledger, "chunk-a", 1)
	openChunk(t, ledger, "chunk-b", 1)
	if _, err := ledger.Open("chunk-c", 1); !errors.Is(err, impl.ErrChunkCap) {
		t.Fatalf("chunk over capacity error = %v, want ErrChunkCap", err)
	}
	attachLayer(t, ledger, "chunk-a", "bedrock", 1)
	attachLayer(t, ledger, "chunk-a", "soil", 1)
	if _, err := ledger.Attach("chunk-a", "rock", 1); !errors.Is(err, impl.ErrLayerCap) {
		t.Fatalf("layer over capacity error = %v, want ErrLayerCap", err)
	}
	costLimits := testChunkLimits()
	costLimits.MaxCostPerChunk = 10
	costLedger := impl.NewTerrainChunkLedger(costLimits)
	openChunk(t, costLedger, "chunk-a", 1)
	attachLayer(t, costLedger, "chunk-a", "bedrock", 6)
	if _, err := costLedger.Attach("chunk-a", "soil", 6); !errors.Is(err, impl.ErrCostCap) {
		t.Fatalf("cost over capacity error = %v, want ErrCostCap", err)
	}
	if got := len(costLedger.ChunkIDs()); got != 1 {
		t.Fatalf("len(ChunkIDs()) = %d, want 1", got)
	}
}

// Generation and tombstones.

func TestSupersededGenerationLeavesTombstone(t *testing.T) {
	ledger := newTestLedger()
	openChunk(t, ledger, "chunk-a", 1)
	attachLayer(t, ledger, "chunk-a", "bedrock", 2)
	attachLayer(t, ledger, "chunk-a", "soil", 3)
	commitChunk(t, ledger, "chunk-a")
	if _, ok := ledger.Tombstone("chunk-a", 1); ok {
		t.Fatalf("Tombstone() reports the empty initial generation")
	}
	attachLayer(t, ledger, "chunk-a", "rock", 4)
	commitChunk(t, ledger, "chunk-a")
	tombstone, ok := ledger.Tombstone("chunk-a", 2)
	if !ok || tombstone.Layers != 2 || tombstone.Cost != 5 {
		t.Fatalf("Tombstone() = %+v/%v, want generation 2 with two layers of cost 5", tombstone, ok)
	}
	if got := len(ledger.Tombstones()); got != 1 {
		t.Fatalf("len(Tombstones()) = %d, want 1", got)
	}
	if got := ledger.Generation("chunk-a"); got != 3 {
		t.Fatalf("Generation() = %d, want 3", got)
	}
	if _, err := ledger.Retire("chunk-a"); err != nil {
		t.Fatalf("Retire failed: %v", err)
	}
	final, ok := ledger.Tombstone("chunk-a", 3)
	if !ok || final.Layers != 1 || final.Cost != 4 {
		t.Fatalf("Tombstone() = %+v/%v, want generation 3 with one layer of cost 4", final, ok)
	}
	if got := len(ledger.Tombstones()); got != 2 {
		t.Fatalf("len(Tombstones()) = %d, want 2", got)
	}
}

func TestRetireTombstonesChunkAndPrunes(t *testing.T) {
	ledger := newTestLedger()
	openChunk(t, ledger, "chunk-a", 1)
	attachLayer(t, ledger, "chunk-a", "bedrock", 2)
	if _, err := ledger.Retire("chunk-a"); !errors.Is(err, impl.ErrLayerBusy) {
		t.Fatalf("retire with a staged layer error = %v, want ErrLayerBusy", err)
	}
	if _, err := ledger.Rollback("chunk-a"); err != nil {
		t.Fatalf("Rollback failed: %v", err)
	}
	if _, err := ledger.Retire("chunk-a"); err != nil {
		t.Fatalf("Retire failed: %v", err)
	}
	if !ledger.Retired("chunk-a") {
		t.Fatalf("Retired() = false, want true")
	}
	tombstone, ok := ledger.Tombstone("chunk-a", 1)
	if !ok || tombstone.Layers != 0 || tombstone.Cost != 0 {
		t.Fatalf("Tombstone() = %+v/%v, want an empty generation 1 record", tombstone, ok)
	}
	if _, err := ledger.Commit("chunk-a"); !errors.Is(err, impl.ErrChunkRetired) {
		t.Fatalf("commit after retire error = %v, want ErrChunkRetired", err)
	}
	for _, id := range []string{"chunk-b", "chunk-c"} {
		openChunk(t, ledger, id, 1)
		if _, err := ledger.Retire(id); err != nil {
			t.Fatalf("Retire(%q) failed: %v", id, err)
		}
	}
	if got := len(ledger.Tombstones()); got != 3 {
		t.Fatalf("len(Tombstones()) = %d, want 3", got)
	}
	if got := ledger.PruneTombstones(2); got != 1 {
		t.Fatalf("PruneTombstones(2) = %d, want 1", got)
	}
	if got := len(ledger.Tombstones()); got != 2 {
		t.Fatalf("len(Tombstones()) = %d, want 2", got)
	}
	if _, ok := ledger.Tombstone("chunk-a", 1); ok {
		t.Fatalf("Tombstone() still reports the pruned chunk")
	}
	if got := ledger.PruneTombstones(0); got != 2 {
		t.Fatalf("PruneTombstones(0) = %d, want 2", got)
	}
	if got := len(ledger.Tombstones()); got != 0 {
		t.Fatalf("len(Tombstones()) = %d, want 0", got)
	}
}

// Export and load.

func TestExportLoadRoundTripRestoresGenerations(t *testing.T) {
	ledger := newTestLedger()
	openChunk(t, ledger, "chunk-a", 1)
	attachLayer(t, ledger, "chunk-a", "bedrock", 2)
	attachLayer(t, ledger, "chunk-a", "soil", 3)
	commitChunk(t, ledger, "chunk-a")
	attachLayer(t, ledger, "chunk-a", "rock", 1)
	commitChunk(t, ledger, "chunk-a")
	openChunk(t, ledger, "chunk-b", 1)
	attachLayer(t, ledger, "chunk-b", "sand", 1)
	commitChunk(t, ledger, "chunk-b")
	if _, err := ledger.Retire("chunk-b"); err != nil {
		t.Fatalf("Retire failed: %v", err)
	}
	snapshot, err := ledger.ExportLedger()
	if err != nil {
		t.Fatalf("ExportLedger failed: %v", err)
	}
	restored := impl.NewTerrainChunkLedger(testChunkLimits())
	if err := restored.LoadLedger(snapshot); err != nil {
		t.Fatalf("LoadLedger failed: %v", err)
	}
	if got := restored.Limits(); got != testChunkLimits() {
		t.Fatalf("restored Limits() = %+v, want %+v", got, testChunkLimits())
	}
	if got := restored.Generation("chunk-a"); got != 3 {
		t.Fatalf("restored Generation() = %d, want 3", got)
	}
	layers := restored.Layers("chunk-a")
	if len(layers) != 1 || layers[0].Layer != "rock" || layers[0].Weight != 1 {
		t.Fatalf("restored Layers() = %+v, want the rock layer of weight 1", layers)
	}
	if got := restored.Cost("chunk-a"); got != 1 {
		t.Fatalf("restored Cost() = %d, want 1", got)
	}
	if got := len(restored.Tombstones()); got != 2 {
		t.Fatalf("restored Tombstones() = %d, want 2", got)
	}
	if got := restored.CachedBytes(); got <= 0 {
		t.Fatalf("restored CachedBytes() = %d, want a positive byte count", got)
	}
	attachLayer(t, restored, "chunk-a", "snow", 2)
	view := commitChunk(t, restored, "chunk-a")
	if view.Generation != 4 || view.Layers != 1 || view.Cost != 2 {
		t.Fatalf("chunk after restore commit = %+v, want the snow layer of cost 2 in generation 4", view)
	}
	if _, ok := restored.Tombstone("chunk-a", 3); !ok {
		t.Fatalf("Tombstone() missing the superseded generation 3 record")
	}
}

func TestLoadRejectsMalformedAndKeepsState(t *testing.T) {
	ledger := newTestLedger()
	openChunk(t, ledger, "chunk-a", 1)
	attachLayer(t, ledger, "chunk-a", "bedrock", 2)
	commitChunk(t, ledger, "chunk-a")
	if err := ledger.LoadLedger(impl.ChunkSnapshot{}); !errors.Is(err, impl.ErrBadSnapshot) {
		t.Fatalf("empty snapshot error = %v, want ErrBadSnapshot", err)
	}
	if got := ledger.Generation("chunk-a"); got != 2 {
		t.Fatalf("Generation() after rejected load = %d, want 2", got)
	}
	if layers := ledger.Layers("chunk-a"); len(layers) != 1 || layers[0].Layer != "bedrock" {
		t.Fatalf("Layers() after rejected load = %+v, want the bedrock layer", layers)
	}
	if ids := ledger.ChunkIDs(); len(ids) != 1 {
		t.Fatalf("len(ChunkIDs()) after rejected load = %d, want 1", len(ids))
	}
}

// Concurrency.

func TestConcurrentDistinctChunksCommitIndependently(t *testing.T) {
	ledger := newTestLedger()
	const workers = 8
	var wg sync.WaitGroup
	errs := make([]error, workers)
	wg.Add(workers)
	for i := 0; i < workers; i++ {
		go func(i int) {
			defer wg.Done()
			id := "chunk-" + string(rune('a'+i))
			if _, err := ledger.Open(id, 1); err != nil {
				errs[i] = err
				return
			}
			if _, err := ledger.Attach(id, "soil", 1); err != nil {
				errs[i] = err
				return
			}
			_, errs[i] = ledger.Commit(id)
		}(i)
	}
	wg.Wait()
	for i, err := range errs {
		if err != nil {
			t.Fatalf("chunk %d failed: %v", i, err)
		}
	}
	if stats := ledger.Stats(); stats.Committed != workers || stats.Layers != workers || stats.Cost != workers {
		t.Fatalf("stats = %+v, want %d commits with %d layers", stats, workers, workers)
	}
	if got := len(ledger.Tombstones()); got != 0 {
		t.Fatalf("len(Tombstones()) = %d, want 0 before any supersede", got)
	}
	for i := 0; i < workers; i++ {
		id := "chunk-" + string(rune('a'+i))
		view, ok := ledger.Chunk(id)
		if !ok || view.Generation != 2 || view.Layers != 1 || view.Cost != 1 {
			t.Fatalf("chunk %s = %+v/%v, want one layer of cost 1 in generation 2", id, view, ok)
		}
	}
}
