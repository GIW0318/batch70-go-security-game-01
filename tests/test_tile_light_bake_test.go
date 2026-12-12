package task

import (
	"errors"
	"fmt"
	"sync"
	"testing"

	impl "gsb/batch70-go-game-tile-light-bake"
)

func testBakeLimits() impl.BakeLimits {
	return impl.BakeLimits{
		MaxActiveTiles:   8,
		MaxLightsPerTile: 8,
		MaxLayers:        4,
		MaxIrradiance:    1000,
	}
}

func mustOpenTile(t *testing.T, l *impl.TileLightLedger, id string, layer int) impl.BakeTile {
	t.Helper()
	tile, err := l.Open(id, layer)
	if err != nil {
		t.Fatalf("Open(%q, %d) failed: %v", id, layer, err)
	}
	return tile
}

func mustAttachLight(t *testing.T, l *impl.TileLightLedger, id, light string, irradiance int64) impl.LightSample {
	t.Helper()
	sample, err := l.Attach(id, light, irradiance)
	if err != nil {
		t.Fatalf("Attach(%q, %q, %d) failed: %v", id, light, irradiance, err)
	}
	return sample
}

// Construction.

func TestOpenTileStartsEmpty(t *testing.T) {
	l := impl.NewTileLightLedger(testBakeLimits())
	tile := mustOpenTile(t, l, "tile-1", 2)
	if tile.ID != "tile-1" || tile.Layer != 2 || tile.Irradiance != 0 || tile.Lights != 0 ||
		tile.Batches != 0 || tile.Generation != 0 || tile.State != impl.TileActive || tile.RetiredAt != 0 {
		t.Fatalf("tile = %+v, want a fresh active tile", tile)
	}
	stored, ok := l.Tile("tile-1")
	if !ok || stored.Layer != 2 || stored.State != impl.TileActive || stored.Irradiance != 0 {
		t.Fatalf("stored tile = %+v/%v, want the active tile on layer 2", stored, ok)
	}
	if tiles := l.LayerTiles(2); len(tiles) != 1 || tiles[0] != "tile-1" {
		t.Fatalf("layer tiles = %v, want tile-1", tiles)
	}
	if count := l.LayerCount(2); count != 1 {
		t.Fatalf("layer count = %d, want 1", count)
	}
	if remaining := l.QuotaRemaining(); remaining != 7 {
		t.Fatalf("quota remaining = %d, want 7", remaining)
	}
	if stats := l.Stats(); stats.Tiles != 1 || stats.Active != 1 || stats.Lights != 0 || stats.Irradiance != 0 {
		t.Fatalf("stats = %+v, want one active tile without samples", stats)
	}
	if gen := l.LedgerGeneration(); gen != 1 {
		t.Fatalf("ledger generation = %d, want 1 after the first registration", gen)
	}
}

func TestApplyLimitsReplacesBounds(t *testing.T) {
	l := impl.NewTileLightLedger(testBakeLimits())
	limits := impl.BakeLimits{MaxActiveTiles: 12, MaxLightsPerTile: 6, MaxLayers: 6, MaxIrradiance: 5000}
	if err := l.ApplyLimits(limits); err != nil {
		t.Fatalf("ApplyLimits failed: %v", err)
	}
	if got := l.Limits(); got != limits {
		t.Fatalf("Limits() = %+v, want %+v", got, limits)
	}
	for i := 0; i < 10; i++ {
		mustOpenTile(t, l, fmt.Sprintf("tile-%02d", i), i%6)
	}
	if stats := l.Stats(); stats.Tiles != 10 || stats.Active != 10 {
		t.Fatalf("stats = %+v, want ten active tiles under the new bounds", stats)
	}
	if remaining := l.QuotaRemaining(); remaining != 2 {
		t.Fatalf("quota remaining = %d, want 2", remaining)
	}
}

func TestOpenRejectsLayerOutOfRange(t *testing.T) {
	l := impl.NewTileLightLedger(testBakeLimits())
	if _, err := l.Open("", 0); !errors.Is(err, impl.ErrInvalidArgument) {
		t.Fatalf("empty identifier error = %v, want ErrInvalidArgument", err)
	}
	if _, err := l.Open("tile-bad", -1); !errors.Is(err, impl.ErrInvalidArgument) {
		t.Fatalf("negative layer error = %v, want ErrInvalidArgument", err)
	}
	if _, err := l.Open("tile-bad", 4); !errors.Is(err, impl.ErrInvalidArgument) {
		t.Fatalf("layer at the bound error = %v, want ErrInvalidArgument", err)
	}
	if stats := l.Stats(); stats.Tiles != 0 || stats.Rejections != 3 {
		t.Fatalf("stats after rejected opens = %+v, want no tiles and three rejections", stats)
	}
	mustOpenTile(t, l, "tile-1", 0)
	if _, err := l.Open("tile-2", 9); !errors.Is(err, impl.ErrInvalidArgument) {
		t.Fatalf("layer far out of range error = %v, want ErrInvalidArgument", err)
	}
	if stats := l.Stats(); stats.Tiles != 1 || stats.Rejections != 4 {
		t.Fatalf("stats = %+v, want one tile and four rejections", stats)
	}
}

// Main path.

func TestAttachCommitAccumulatesIrradiance(t *testing.T) {
	l := impl.NewTileLightLedger(testBakeLimits())
	mustOpenTile(t, l, "tile-1", 0)
	first := mustAttachLight(t, l, "tile-1", "lamp-a", 40)
	if first.TileID != "tile-1" || first.Light != "lamp-a" || first.Irradiance != 40 ||
		first.Order != 0 || first.Generation != 0 {
		t.Fatalf("first sample = %+v, want lamp-a staged at order 0", first)
	}
	second := mustAttachLight(t, l, "tile-1", "lamp-b", 60)
	if second.Order != 1 {
		t.Fatalf("second sample = %+v, want order 1", second)
	}
	if got := l.Irradiance("tile-1"); got != 0 {
		t.Fatalf("irradiance before commit = %d, want the staged batch not to count", got)
	}
	if count := l.SampleCount("tile-1"); count != 2 {
		t.Fatalf("sample count = %d, want 2", count)
	}
	tile, err := l.Commit("tile-1")
	if err != nil {
		t.Fatalf("Commit failed: %v", err)
	}
	if tile.Irradiance != 100 || tile.Lights != 2 || tile.Batches != 1 || tile.Generation != 1 {
		t.Fatalf("tile after commit = %+v, want 100 irradiance over two lights in batch 1", tile)
	}
	samples := l.Samples("tile-1")
	if len(samples) != 2 || samples[0].Light != "lamp-a" || samples[1].Light != "lamp-b" ||
		samples[0].Generation != 1 || samples[1].Generation != 1 {
		t.Fatalf("samples = %+v, want lamp-a then lamp-b stamped with generation 1", samples)
	}
	if gen := l.TileGeneration("tile-1"); gen != 1 {
		t.Fatalf("tile generation = %d, want 1", gen)
	}
	if stats := l.Stats(); stats.Commits != 1 || stats.Irradiance != 100 || stats.Lights != 2 {
		t.Fatalf("stats = %+v, want one commit and 100 sealed irradiance", stats)
	}
}

func TestDetachRenumbersStagedLights(t *testing.T) {
	l := impl.NewTileLightLedger(testBakeLimits())
	mustOpenTile(t, l, "tile-1", 1)
	mustAttachLight(t, l, "tile-1", "lamp-a", 10)
	mustAttachLight(t, l, "tile-1", "lamp-b", 20)
	mustAttachLight(t, l, "tile-1", "lamp-c", 30)
	removed, err := l.Detach("tile-1", "lamp-b")
	if err != nil {
		t.Fatalf("Detach failed: %v", err)
	}
	if removed.Light != "lamp-b" || removed.Order != 1 || removed.Irradiance != 20 {
		t.Fatalf("removed sample = %+v, want lamp-b removed from order 1", removed)
	}
	if count := l.SampleCount("tile-1"); count != 2 {
		t.Fatalf("sample count after detach = %d, want 2", count)
	}
	tile, err := l.Commit("tile-1")
	if err != nil {
		t.Fatalf("Commit failed: %v", err)
	}
	if tile.Irradiance != 40 || tile.Lights != 2 {
		t.Fatalf("tile after commit = %+v, want 40 irradiance over two lights", tile)
	}
	samples := l.Samples("tile-1")
	if len(samples) != 2 || samples[0].Light != "lamp-a" || samples[1].Light != "lamp-c" ||
		samples[0].Order != 0 || samples[1].Order != 1 {
		t.Fatalf("samples = %+v, want lamp-a then lamp-c renumbered from zero", samples)
	}
}

func TestRollbackKeepsCommittedIrradiance(t *testing.T) {
	l := impl.NewTileLightLedger(testBakeLimits())
	mustOpenTile(t, l, "tile-1", 0)
	mustAttachLight(t, l, "tile-1", "lamp-a", 10)
	if _, err := l.Commit("tile-1"); err != nil {
		t.Fatalf("first Commit failed: %v", err)
	}
	mustAttachLight(t, l, "tile-1", "lamp-b", 20)
	tile, err := l.Rollback("tile-1")
	if err != nil {
		t.Fatalf("Rollback failed: %v", err)
	}
	if tile.Irradiance != 10 || tile.Lights != 1 || tile.Batches != 1 || tile.Generation != 1 {
		t.Fatalf("tile after rollback = %+v, want the sealed batch untouched", tile)
	}
	if refs := l.Samples("tile-1"); len(refs) != 1 || refs[0].Light != "lamp-a" {
		t.Fatalf("samples = %+v, want only the sealed lamp-a", refs)
	}
	if count := l.SampleCount("tile-1"); count != 1 {
		t.Fatalf("sample count after rollback = %d, want 1", count)
	}
	if stats := l.Stats(); stats.Commits != 1 || stats.Rollbacks != 1 || stats.Irradiance != 10 {
		t.Fatalf("stats = %+v, want one commit, one rollback and 10 sealed irradiance", stats)
	}
}

func TestMultipleBatchesAccumulate(t *testing.T) {
	l := impl.NewTileLightLedger(testBakeLimits())
	mustOpenTile(t, l, "tile-1", 3)
	mustAttachLight(t, l, "tile-1", "lamp-a", 10)
	if _, err := l.Commit("tile-1"); err != nil {
		t.Fatalf("first Commit failed: %v", err)
	}
	mustAttachLight(t, l, "tile-1", "lamp-b", 20)
	tile, err := l.Commit("tile-1")
	if err != nil {
		t.Fatalf("second Commit failed: %v", err)
	}
	if tile.Irradiance != 30 || tile.Lights != 2 || tile.Batches != 2 || tile.Generation != 2 {
		t.Fatalf("tile after two batches = %+v, want 30 irradiance in generation 2", tile)
	}
	samples := l.Samples("tile-1")
	if len(samples) != 2 || samples[0].Generation != 1 || samples[1].Generation != 2 {
		t.Fatalf("samples = %+v, want generation 1 then generation 2", samples)
	}
	if committed := l.CommittedTiles(); len(committed) != 1 || committed[0] != "tile-1" {
		t.Fatalf("committed tiles = %v, want tile-1", committed)
	}
	if pending := l.PendingTiles(); len(pending) != 0 {
		t.Fatalf("pending tiles = %v, want none after sealing", pending)
	}
	if stats := l.Stats(); stats.Commits != 2 || stats.Irradiance != 30 || stats.Lights != 2 {
		t.Fatalf("stats = %+v, want two commits and 30 sealed irradiance", stats)
	}
}

// Rejection.

func TestOpenRejectsDuplicateTile(t *testing.T) {
	l := impl.NewTileLightLedger(testBakeLimits())
	mustOpenTile(t, l, "tile-1", 0)
	if _, err := l.Open("tile-1", 1); !errors.Is(err, impl.ErrTileExists) {
		t.Fatalf("duplicate tile error = %v, want ErrTileExists", err)
	}
	stored, ok := l.Tile("tile-1")
	if !ok || stored.Layer != 0 || stored.State != impl.TileActive {
		t.Fatalf("stored tile = %+v/%v, want the original layer untouched", stored, ok)
	}
	if tiles := l.LayerTiles(1); len(tiles) != 0 {
		t.Fatalf("layer 1 tiles = %v, want none", tiles)
	}
	if stats := l.Stats(); stats.Tiles != 1 || stats.Rejections != 1 {
		t.Fatalf("stats = %+v, want one tile and one rejection", stats)
	}
}

func TestAttachRejectsDuplicateLight(t *testing.T) {
	l := impl.NewTileLightLedger(testBakeLimits())
	mustOpenTile(t, l, "tile-1", 0)
	mustAttachLight(t, l, "tile-1", "lamp-a", 10)
	if _, err := l.Attach("tile-1", "lamp-a", 20); !errors.Is(err, impl.ErrDuplicateLight) {
		t.Fatalf("duplicate staged light error = %v, want ErrDuplicateLight", err)
	}
	if _, err := l.Commit("tile-1"); err != nil {
		t.Fatalf("Commit failed: %v", err)
	}
	if _, err := l.Attach("tile-1", "lamp-a", 5); !errors.Is(err, impl.ErrDuplicateLight) {
		t.Fatalf("duplicate sealed light error = %v, want ErrDuplicateLight", err)
	}
	if count := l.SampleCount("tile-1"); count != 1 {
		t.Fatalf("sample count = %d, want 1 after rejected duplicates", count)
	}
	if tile, ok := l.Tile("tile-1"); !ok || tile.Irradiance != 10 || tile.Lights != 1 {
		t.Fatalf("tile = %+v/%v, want 10 irradiance over one light", tile, ok)
	}
	if stats := l.Stats(); stats.Lights != 1 || stats.Rejections != 2 {
		t.Fatalf("stats = %+v, want one light and two rejections", stats)
	}
}

func TestAttachRejectsInvalidIrradiance(t *testing.T) {
	l := impl.NewTileLightLedger(testBakeLimits())
	mustOpenTile(t, l, "tile-1", 0)
	if _, err := l.Attach("tile-1", "lamp-a", 0); !errors.Is(err, impl.ErrInvalidArgument) {
		t.Fatalf("zero irradiance error = %v, want ErrInvalidArgument", err)
	}
	if _, err := l.Attach("tile-1", "lamp-a", -5); !errors.Is(err, impl.ErrInvalidArgument) {
		t.Fatalf("negative irradiance error = %v, want ErrInvalidArgument", err)
	}
	if _, err := l.Attach("tile-1", "lamp-a", 1001); !errors.Is(err, impl.ErrInvalidArgument) {
		t.Fatalf("irradiance over the bound error = %v, want ErrInvalidArgument", err)
	}
	if count := l.SampleCount("tile-1"); count != 0 {
		t.Fatalf("sample count after rejected values = %d, want 0", count)
	}
	sample := mustAttachLight(t, l, "tile-1", "lamp-a", 1000)
	if sample.Irradiance != 1000 || sample.Order != 0 {
		t.Fatalf("sample at the bound = %+v, want the maximum accepted at order 0", sample)
	}
	if stats := l.Stats(); stats.Lights != 1 || stats.Rejections != 3 {
		t.Fatalf("stats = %+v, want one light and three rejections", stats)
	}
}

func TestCommitRejectsRetiredTile(t *testing.T) {
	l := impl.NewTileLightLedger(testBakeLimits())
	if err := l.SetClock(80); err != nil {
		t.Fatalf("SetClock failed: %v", err)
	}
	mustOpenTile(t, l, "tile-1", 0)
	mustAttachLight(t, l, "tile-1", "lamp-a", 10)
	if _, err := l.Commit("tile-1"); err != nil {
		t.Fatalf("first Commit failed: %v", err)
	}
	if _, err := l.Retire("tile-1"); err != nil {
		t.Fatalf("Retire failed: %v", err)
	}
	if _, err := l.Commit("tile-1"); !errors.Is(err, impl.ErrTileRetired) {
		t.Fatalf("commit after retire error = %v, want ErrTileRetired", err)
	}
	if _, err := l.Attach("tile-1", "lamp-b", 20); !errors.Is(err, impl.ErrTileRetired) {
		t.Fatalf("attach after retire error = %v, want ErrTileRetired", err)
	}
	if _, err := l.Rollback("tile-1"); !errors.Is(err, impl.ErrTileRetired) {
		t.Fatalf("rollback after retire error = %v, want ErrTileRetired", err)
	}
	tile, ok := l.Tile("tile-1")
	if !ok || tile.State != impl.TileRetired || tile.RetiredAt != 80 || tile.Generation != 1 || tile.Irradiance != 10 {
		t.Fatalf("retired tile = %+v/%v, want the sealed batch stamped at 80", tile, ok)
	}
	if retired := l.RetiredTiles(); len(retired) != 1 || retired[0] != "tile-1" {
		t.Fatalf("retired tiles = %v, want only tile-1", retired)
	}
	if stats := l.Stats(); stats.Active != 0 || stats.Retired != 1 || stats.Commits != 1 {
		t.Fatalf("stats = %+v, want one retired tile and one commit", stats)
	}
}

func TestRetireRejectsPendingBatch(t *testing.T) {
	l := impl.NewTileLightLedger(testBakeLimits())
	mustOpenTile(t, l, "tile-1", 0)
	mustAttachLight(t, l, "tile-1", "lamp-a", 10)
	if pending := l.PendingTiles(); len(pending) != 1 || pending[0] != "tile-1" {
		t.Fatalf("pending tiles = %v, want tile-1", pending)
	}
	if _, err := l.Retire("tile-1"); !errors.Is(err, impl.ErrPendingBatch) {
		t.Fatalf("retire with pending batch error = %v, want ErrPendingBatch", err)
	}
	if _, err := l.Rollback("tile-1"); err != nil {
		t.Fatalf("Rollback failed: %v", err)
	}
	if pending := l.PendingTiles(); len(pending) != 0 {
		t.Fatalf("pending tiles after rollback = %v, want none", pending)
	}
	if _, err := l.Retire("tile-1"); err != nil {
		t.Fatalf("Retire after rollback failed: %v", err)
	}
	if stats := l.Stats(); stats.Active != 0 || stats.Retired != 1 || stats.Rollbacks != 1 {
		t.Fatalf("stats = %+v, want one retired tile and one rollback", stats)
	}
}

// Quota.

func TestOpenEnforcesActiveTileQuota(t *testing.T) {
	limits := testBakeLimits()
	limits.MaxActiveTiles = 2
	l := impl.NewTileLightLedger(limits)
	mustOpenTile(t, l, "tile-a", 0)
	mustOpenTile(t, l, "tile-b", 1)
	if _, err := l.Open("tile-c", 0); !errors.Is(err, impl.ErrTileQuota) {
		t.Fatalf("open over quota error = %v, want ErrTileQuota", err)
	}
	if remaining := l.QuotaRemaining(); remaining != 0 {
		t.Fatalf("quota remaining = %d, want 0", remaining)
	}
	if _, err := l.Retire("tile-a"); err != nil {
		t.Fatalf("Retire failed: %v", err)
	}
	if remaining := l.QuotaRemaining(); remaining != 1 {
		t.Fatalf("quota remaining after retire = %d, want 1", remaining)
	}
	mustOpenTile(t, l, "tile-c", 0)
	if tiles := l.LayerTiles(0); len(tiles) != 1 || tiles[0] != "tile-c" {
		t.Fatalf("layer 0 tiles = %v, want only the new tile-c", tiles)
	}
	if count := l.LayerCount(0); count != 1 {
		t.Fatalf("layer 0 count = %d, want 1", count)
	}
	if stats := l.Stats(); stats.Tiles != 3 || stats.Active != 2 || stats.Retired != 1 {
		t.Fatalf("stats = %+v, want three tiles, two active and one retired", stats)
	}
}

func TestAttachEnforcesLightLimit(t *testing.T) {
	limits := testBakeLimits()
	limits.MaxLightsPerTile = 2
	l := impl.NewTileLightLedger(limits)
	mustOpenTile(t, l, "tile-1", 0)
	mustAttachLight(t, l, "tile-1", "lamp-a", 10)
	mustAttachLight(t, l, "tile-1", "lamp-b", 10)
	if _, err := l.Attach("tile-1", "lamp-c", 10); !errors.Is(err, impl.ErrLightLimit) {
		t.Fatalf("attach over limit error = %v, want ErrLightLimit", err)
	}
	if _, err := l.Commit("tile-1"); err != nil {
		t.Fatalf("Commit failed: %v", err)
	}
	if _, err := l.Attach("tile-1", "lamp-c", 10); !errors.Is(err, impl.ErrLightLimit) {
		t.Fatalf("attach over sealed limit error = %v, want ErrLightLimit", err)
	}
	if count := l.SampleCount("tile-1"); count != 2 {
		t.Fatalf("sample count = %d, want 2", count)
	}
	if stats := l.Stats(); stats.Lights != 2 || stats.Rejections != 2 {
		t.Fatalf("stats = %+v, want two lights and two rejections", stats)
	}
}

// Export.

func TestExportLedgerRestoresBatches(t *testing.T) {
	l := impl.NewTileLightLedger(testBakeLimits())
	mustOpenTile(t, l, "tile-1", 1)
	mustOpenTile(t, l, "tile-2", 0)
	mustAttachLight(t, l, "tile-1", "lamp-a", 30)
	if _, err := l.Commit("tile-1"); err != nil {
		t.Fatalf("first Commit failed: %v", err)
	}
	mustAttachLight(t, l, "tile-1", "lamp-b", 20)
	if _, err := l.Commit("tile-1"); err != nil {
		t.Fatalf("second Commit failed: %v", err)
	}
	mustAttachLight(t, l, "tile-2", "lamp-c", 15)
	data, err := l.ExportLedger()
	if err != nil {
		t.Fatalf("ExportLedger failed: %v", err)
	}
	restored := impl.NewTileLightLedger(testBakeLimits())
	if err := restored.LoadLedger(data); err != nil {
		t.Fatalf("LoadLedger failed: %v", err)
	}
	tile, ok := restored.Tile("tile-1")
	if !ok || tile.Irradiance != 50 || tile.Lights != 2 || tile.Batches != 2 || tile.Generation != 2 {
		t.Fatalf("restored tile = %+v/%v, want 50 irradiance over two batches", tile, ok)
	}
	staged, ok := restored.Tile("tile-2")
	if !ok || staged.Irradiance != 0 || staged.Lights != 1 || staged.Generation != 0 {
		t.Fatalf("restored pending tile = %+v/%v, want one staged light only", staged, ok)
	}
	samples := restored.Samples("tile-1")
	if len(samples) != 2 || samples[1].Generation != 2 {
		t.Fatalf("restored samples = %+v, want the second sample in generation 2", samples)
	}
	if pending := restored.PendingTiles(); len(pending) != 1 || pending[0] != "tile-2" {
		t.Fatalf("restored pending tiles = %v, want tile-2", pending)
	}
	if committed := restored.CommittedTiles(); len(committed) != 1 || committed[0] != "tile-1" {
		t.Fatalf("restored committed tiles = %v, want tile-1", committed)
	}
	if tiles := restored.LayerTiles(1); len(tiles) != 1 || tiles[0] != "tile-1" {
		t.Fatalf("restored layer tiles = %v, want tile-1 on layer 1", tiles)
	}
	if restored.Stats() != l.Stats() {
		t.Fatalf("restored stats = %+v, want %+v", restored.Stats(), l.Stats())
	}
	if restored.LedgerGeneration() != l.LedgerGeneration() {
		t.Fatalf("restored ledger generation = %d, want %d", restored.LedgerGeneration(), l.LedgerGeneration())
	}
	node, err := restored.Commit("tile-2")
	if err != nil {
		t.Fatalf("Commit after restore failed: %v", err)
	}
	if node.Irradiance != 15 || node.Generation != 1 || node.Batches != 1 {
		t.Fatalf("tile after restore commit = %+v, want 15 irradiance in batch 1", node)
	}
}

func TestLoadLedgerRejectsBrokenSnapshot(t *testing.T) {
	l := impl.NewTileLightLedger(testBakeLimits())
	mustOpenTile(t, l, "tile-1", 0)
	mustAttachLight(t, l, "tile-1", "lamp-a", 40)
	if _, err := l.Commit("tile-1"); err != nil {
		t.Fatalf("Commit failed: %v", err)
	}
	data, err := l.ExportLedger()
	if err != nil {
		t.Fatalf("ExportLedger failed: %v", err)
	}
	if err := l.LoadLedger(nil); !errors.Is(err, impl.ErrBadSnapshot) {
		t.Fatalf("nil snapshot error = %v, want ErrBadSnapshot", err)
	}
	if err := l.LoadLedger([]byte("{not-a-snapshot")); !errors.Is(err, impl.ErrBadSnapshot) {
		t.Fatalf("broken snapshot error = %v, want ErrBadSnapshot", err)
	}
	if err := l.LoadLedger(data[:len(data)/2]); !errors.Is(err, impl.ErrBadSnapshot) {
		t.Fatalf("truncated snapshot error = %v, want ErrBadSnapshot", err)
	}
	tile, ok := l.Tile("tile-1")
	if !ok || tile.Irradiance != 40 || tile.Generation != 1 || tile.State != impl.TileActive {
		t.Fatalf("tile after rejected loads = %+v/%v, want the sealed tile untouched", tile, ok)
	}
	if stats := l.Stats(); stats.Tiles != 1 || stats.Irradiance != 40 || stats.Commits != 1 {
		t.Fatalf("stats after rejected loads = %+v, want the original counters", stats)
	}
}

// Concurrency.

func TestConcurrentDistinctTilesAreIsolated(t *testing.T) {
	limits := testBakeLimits()
	limits.MaxActiveTiles = 32
	l := impl.NewTileLightLedger(limits)
	const workers = 8
	var wg sync.WaitGroup
	errs := make([]error, workers)
	wg.Add(workers)
	for i := 0; i < workers; i++ {
		go func(i int) {
			defer wg.Done()
			id := fmt.Sprintf("tile-%02d", i)
			if _, err := l.Open(id, i%4); err != nil {
				errs[i] = err
				return
			}
			if _, err := l.Attach(id, fmt.Sprintf("lamp-%02d", i), 10); err != nil {
				errs[i] = err
				return
			}
			_, errs[i] = l.Commit(id)
		}(i)
	}
	wg.Wait()
	for i, err := range errs {
		if err != nil {
			t.Fatalf("tile %d failed: %v", i, err)
		}
	}
	if stats := l.Stats(); stats.Tiles != workers || stats.Commits != workers ||
		stats.Lights != workers || stats.Irradiance != workers*10 {
		t.Fatalf("stats = %+v, want %d tiles with one sealed light each", stats, workers)
	}
	for i := 0; i < workers; i++ {
		id := fmt.Sprintf("tile-%02d", i)
		tile, ok := l.Tile(id)
		if !ok || tile.Irradiance != 10 || tile.Generation != 1 || tile.Batches != 1 {
			t.Fatalf("tile %s = %+v/%v, want one sealed batch in generation 1", id, tile, ok)
		}
	}
	for layer := 0; layer < 4; layer++ {
		if count := l.LayerCount(layer); count != 2 {
			t.Fatalf("layer %d count = %d, want 2", layer, count)
		}
	}
}
