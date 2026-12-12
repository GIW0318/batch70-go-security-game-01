package task

import (
	"errors"
	"sync"
	"testing"

	impl "gsb/batch70-go-game-nav-grid-index"
)

func testNavLimits() impl.NavLimits {
	return impl.NavLimits{
		MaxCells:        16,
		MaxEdgesPerCell: 4,
		MaxEdgesTotal:   32,
		MaxWidth:        8,
		MaxTombstones:   8,
	}
}

func newTestIndex() *impl.NavGridIndex {
	return impl.NewNavGridIndex(testNavLimits())
}

func openCell(t *testing.T, x *impl.NavGridIndex, id string, generation uint64) impl.CellView {
	t.Helper()
	view, err := x.Open(id, generation)
	if err != nil {
		t.Fatalf("Open(%q, %d) failed: %v", id, generation, err)
	}
	return view
}

func attachEdge(t *testing.T, x *impl.NavGridIndex, cellID, neighbor string, width int) impl.EdgeView {
	t.Helper()
	edge, err := x.Attach(cellID, neighbor, width)
	if err != nil {
		t.Fatalf("Attach(%q, %q, %d) failed: %v", cellID, neighbor, width, err)
	}
	return edge
}

func commitCell(t *testing.T, x *impl.NavGridIndex, cellID string) impl.CellView {
	t.Helper()
	view, err := x.Commit(cellID)
	if err != nil {
		t.Fatalf("Commit(%q) failed: %v", cellID, err)
	}
	return view
}

// Construction and limits.

func TestNewIndexStartsEmptyAndOpensCell(t *testing.T) {
	x := newTestIndex()
	if got := len(x.CellIDs()); got != 0 {
		t.Fatalf("len(CellIDs()) = %d, want 0", got)
	}
	if got := x.EdgeTotal(); got != 0 {
		t.Fatalf("EdgeTotal() = %d, want 0", got)
	}
	if got := x.CachedBytes(); got != 0 {
		t.Fatalf("CachedBytes() = %d, want 0", got)
	}
	view := openCell(t, x, "cell-a", 1)
	if view.ID != "cell-a" || view.Generation != 1 || view.Edges != 0 || view.Width != 0 || view.Retired {
		t.Fatalf("cell view = %+v, want generation 1 without edges", view)
	}
	if stored, ok := x.Cell("cell-a"); !ok || stored.Generation != 1 || stored.Edges != 0 {
		t.Fatalf("Cell() = %+v/%v, want the registered cell", stored, ok)
	}
	if got := x.Generation("cell-a"); got != 1 {
		t.Fatalf("Generation() = %d, want 1", got)
	}
	if stats := x.Stats(); stats.Cells != 1 || stats.Edges != 0 || stats.Committed != 0 {
		t.Fatalf("stats = %+v, want one cell without edges", stats)
	}
}

func TestApplyLimitsReplacesAndRejectsInvalid(t *testing.T) {
	x := newTestIndex()
	limits := impl.NavLimits{MaxCells: 20, MaxEdgesPerCell: 6, MaxEdgesTotal: 40, MaxWidth: 12, MaxTombstones: 10}
	if err := x.ApplyLimits(limits); err != nil {
		t.Fatalf("ApplyLimits failed: %v", err)
	}
	if got := x.Limits(); got != limits {
		t.Fatalf("Limits() = %+v, want %+v", got, limits)
	}
	base := limits
	cases := []impl.NavLimits{
		{MaxCells: 0, MaxEdgesPerCell: base.MaxEdgesPerCell, MaxEdgesTotal: base.MaxEdgesTotal, MaxWidth: base.MaxWidth, MaxTombstones: base.MaxTombstones},
		{MaxCells: 2, MaxEdgesPerCell: 0, MaxEdgesTotal: base.MaxEdgesTotal, MaxWidth: base.MaxWidth, MaxTombstones: base.MaxTombstones},
		{MaxCells: 2, MaxEdgesPerCell: 2, MaxEdgesTotal: 0, MaxWidth: base.MaxWidth, MaxTombstones: base.MaxTombstones},
		{MaxCells: 2, MaxEdgesPerCell: 2, MaxEdgesTotal: 4, MaxWidth: 0, MaxTombstones: base.MaxTombstones},
		{MaxCells: 2, MaxEdgesPerCell: 2, MaxEdgesTotal: 4, MaxWidth: 4, MaxTombstones: 0},
	}
	for i, invalid := range cases {
		if err := x.ApplyLimits(invalid); !errors.Is(err, impl.ErrInvalidArgument) {
			t.Fatalf("case %d: ApplyLimits error = %v, want ErrInvalidArgument", i, err)
		}
	}
	if got := x.Limits(); got != base {
		t.Fatalf("Limits() = %+v, want the applied bounds to survive rejected replacements", got)
	}
}

// Main lifecycle.

func TestOpenRegistersCellGeneration(t *testing.T) {
	x := newTestIndex()
	first := openCell(t, x, "cell-a", 3)
	if first.ID != "cell-a" || first.Generation != 3 || first.Edges != 0 || first.Retired {
		t.Fatalf("cell view = %+v, want generation 3 without edges", first)
	}
	openCell(t, x, "cell-b", 1)
	ids := x.CellIDs()
	if len(ids) != 2 || ids[0] != "cell-a" || ids[1] != "cell-b" {
		t.Fatalf("CellIDs() = %v, want cell-a then cell-b", ids)
	}
	if stats := x.Stats(); stats.Cells != 2 || stats.Retired != 0 {
		t.Fatalf("stats = %+v, want two active cells", stats)
	}
}

func TestAttachStagesNeighborEdge(t *testing.T) {
	x := newTestIndex()
	openCell(t, x, "cell-a", 1)
	openCell(t, x, "cell-b", 1)
	edge := attachEdge(t, x, "cell-a", "cell-b", 4)
	if edge.Cell != "cell-a" || edge.Neighbor != "cell-b" || edge.Width != 4 || edge.Generation != 1 {
		t.Fatalf("edge = %+v, want cell-a to cell-b with width 4", edge)
	}
	staged := x.StagedEdges("cell-a")
	if len(staged) != 1 || staged[0].Neighbor != "cell-b" || staged[0].Width != 4 {
		t.Fatalf("StagedEdges() = %+v, want one staged edge", staged)
	}
	if got := x.EdgeCount("cell-a"); got != 0 {
		t.Fatalf("EdgeCount() = %d, want 0 before the commit", got)
	}
	if got := x.CachedBytes(); got <= 0 {
		t.Fatalf("CachedBytes() = %d, want a positive byte count", got)
	}
}

func TestCommitMergesAdjacency(t *testing.T) {
	x := newTestIndex()
	openCell(t, x, "cell-a", 1)
	openCell(t, x, "cell-b", 1)
	openCell(t, x, "cell-c", 1)
	attachEdge(t, x, "cell-a", "cell-c", 2)
	attachEdge(t, x, "cell-a", "cell-b", 5)
	view := commitCell(t, x, "cell-a")
	if view.Generation != 2 || view.Edges != 2 || view.Width != 7 {
		t.Fatalf("cell after commit = %+v, want two edges of width 7 in generation 2", view)
	}
	neighbors := x.Neighbors("cell-a")
	if len(neighbors) != 2 || neighbors[0] != "cell-b" || neighbors[1] != "cell-c" {
		t.Fatalf("Neighbors() = %v, want cell-b then cell-c", neighbors)
	}
	if edge, ok := x.Neighbor("cell-a", "cell-b"); !ok || edge.Width != 5 || edge.Generation != 2 {
		t.Fatalf("Neighbor() = %+v/%v, want the committed cell-b edge in generation 2", edge, ok)
	}
	if got := x.EdgeCount("cell-a"); got != 2 {
		t.Fatalf("EdgeCount() = %d, want 2", got)
	}
	if got := x.EdgeTotal(); got != 2 {
		t.Fatalf("EdgeTotal() = %d, want 2", got)
	}
	if staged := x.StagedEdges("cell-a"); len(staged) != 0 {
		t.Fatalf("StagedEdges() = %+v, want none after the commit", staged)
	}
	if stats := x.Stats(); stats.Committed != 1 || stats.Edges != 2 {
		t.Fatalf("stats = %+v, want one commit with two edges", stats)
	}
}

func TestRollbackDropsStagedEdges(t *testing.T) {
	x := newTestIndex()
	openCell(t, x, "cell-a", 1)
	openCell(t, x, "cell-b", 1)
	openCell(t, x, "cell-c", 1)
	attachEdge(t, x, "cell-a", "cell-b", 1)
	commitCell(t, x, "cell-a")
	attachEdge(t, x, "cell-a", "cell-c", 2)
	view, err := x.Rollback("cell-a")
	if err != nil {
		t.Fatalf("Rollback failed: %v", err)
	}
	if view.Edges != 1 || view.Width != 1 || view.Generation != 2 {
		t.Fatalf("cell after rollback = %+v, want one committed edge of width 1 in generation 2", view)
	}
	if staged := x.StagedEdges("cell-a"); len(staged) != 0 {
		t.Fatalf("StagedEdges() = %+v, want none after the rollback", staged)
	}
	again := commitCell(t, x, "cell-a")
	if again.Generation != 2 {
		t.Fatalf("generation after an empty commit = %d, want 2", again.Generation)
	}
	if stats := x.Stats(); stats.RolledBack != 1 || stats.Committed != 1 {
		t.Fatalf("stats = %+v, want one commit and one rollback", stats)
	}
}

// Rejections.

func TestOpenRejectsDuplicateUnknownAndStale(t *testing.T) {
	x := newTestIndex()
	if _, err := x.Open("", 1); !errors.Is(err, impl.ErrInvalidArgument) {
		t.Fatalf("empty identifier error = %v, want ErrInvalidArgument", err)
	}
	if _, err := x.Open("cell-a", 0); !errors.Is(err, impl.ErrInvalidArgument) {
		t.Fatalf("zero generation error = %v, want ErrInvalidArgument", err)
	}
	openCell(t, x, "cell-a", 1)
	if _, err := x.Open("cell-a", 1); !errors.Is(err, impl.ErrCellExists) {
		t.Fatalf("duplicate generation error = %v, want ErrCellExists", err)
	}
	next := openCell(t, x, "cell-a", 2)
	if next.Generation != 2 {
		t.Fatalf("next generation = %d, want 2", next.Generation)
	}
	if _, err := x.Open("cell-a", 1); !errors.Is(err, impl.ErrStaleGeneration) {
		t.Fatalf("stale generation error = %v, want ErrStaleGeneration", err)
	}
	if _, err := x.Retire("cell-a"); err != nil {
		t.Fatalf("Retire failed: %v", err)
	}
	if _, err := x.Open("cell-a", 3); !errors.Is(err, impl.ErrCellExists) {
		t.Fatalf("reopen tombstoned identifier error = %v, want ErrCellExists", err)
	}
	if stats := x.Stats(); stats.Rejected < 4 {
		t.Fatalf("stats = %+v, want at least four rejections", stats)
	}
}

func TestAttachRejectsDuplicateEdgeAndBadWidth(t *testing.T) {
	x := newTestIndex()
	openCell(t, x, "cell-a", 1)
	openCell(t, x, "cell-b", 1)
	openCell(t, x, "cell-c", 1)
	attachEdge(t, x, "cell-a", "cell-b", 2)
	if _, err := x.Attach("cell-a", "cell-b", 3); !errors.Is(err, impl.ErrEdgeExists) {
		t.Fatalf("duplicate staged edge error = %v, want ErrEdgeExists", err)
	}
	commitCell(t, x, "cell-a")
	if _, err := x.Attach("cell-a", "cell-b", 3); !errors.Is(err, impl.ErrEdgeExists) {
		t.Fatalf("duplicate committed edge error = %v, want ErrEdgeExists", err)
	}
	for _, width := range []int{0, -1, 9} {
		if _, err := x.Attach("cell-a", "cell-c", width); !errors.Is(err, impl.ErrInvalidArgument) {
			t.Fatalf("width %d error = %v, want ErrInvalidArgument", width, err)
		}
	}
	if got := x.EdgeCount("cell-a"); got != 1 {
		t.Fatalf("EdgeCount() = %d, want 1", got)
	}
	if staged := x.StagedEdges("cell-a"); len(staged) != 0 {
		t.Fatalf("StagedEdges() = %+v, want none", staged)
	}
}

func TestAttachRejectsUnknownNeighbor(t *testing.T) {
	x := newTestIndex()
	openCell(t, x, "cell-a", 1)
	if _, err := x.Attach("cell-a", "cell-missing", 1); !errors.Is(err, impl.ErrCellNotFound) {
		t.Fatalf("unknown neighbor error = %v, want ErrCellNotFound", err)
	}
	if _, err := x.Attach("cell-missing", "cell-a", 1); !errors.Is(err, impl.ErrCellNotFound) {
		t.Fatalf("unknown cell error = %v, want ErrCellNotFound", err)
	}
	openCell(t, x, "cell-b", 1)
	if _, err := x.Retire("cell-b"); err != nil {
		t.Fatalf("Retire failed: %v", err)
	}
	if _, err := x.Attach("cell-a", "cell-b", 1); !errors.Is(err, impl.ErrCellRetired) {
		t.Fatalf("retired neighbor error = %v, want ErrCellRetired", err)
	}
	if stats := x.Stats(); stats.Edges != 0 || stats.Rejected < 3 {
		t.Fatalf("stats = %+v, want no edges and three rejections", stats)
	}
}

func TestCommitRejectsRetiredCell(t *testing.T) {
	x := newTestIndex()
	openCell(t, x, "cell-a", 1)
	openCell(t, x, "cell-b", 1)
	if _, err := x.Retire("cell-a"); err != nil {
		t.Fatalf("Retire failed: %v", err)
	}
	if _, err := x.Commit("cell-a"); !errors.Is(err, impl.ErrCellRetired) {
		t.Fatalf("commit after retire error = %v, want ErrCellRetired", err)
	}
	if _, err := x.Attach("cell-a", "cell-b", 1); !errors.Is(err, impl.ErrCellRetired) {
		t.Fatalf("attach after retire error = %v, want ErrCellRetired", err)
	}
	if _, err := x.Rollback("cell-a"); !errors.Is(err, impl.ErrCellRetired) {
		t.Fatalf("rollback after retire error = %v, want ErrCellRetired", err)
	}
	if _, err := x.Rebuild("cell-a"); !errors.Is(err, impl.ErrCellRetired) {
		t.Fatalf("rebuild after retire error = %v, want ErrCellRetired", err)
	}
	if view, ok := x.Cell("cell-a"); !ok || !view.Retired {
		t.Fatalf("Cell() = %+v/%v, want a retired cell", view, ok)
	}
	if tombstones := x.Tombstones(); len(tombstones) != 1 || tombstones[0] != "cell-a" {
		t.Fatalf("Tombstones() = %v, want [cell-a]", tombstones)
	}
}

// Quotas.

func TestCellQuotaRejectsExtraCell(t *testing.T) {
	limits := testNavLimits()
	limits.MaxCells = 2
	x := impl.NewNavGridIndex(limits)
	openCell(t, x, "cell-a", 1)
	openCell(t, x, "cell-b", 1)
	if _, err := x.Open("cell-c", 1); !errors.Is(err, impl.ErrCellCap) {
		t.Fatalf("cell over capacity error = %v, want ErrCellCap", err)
	}
	if _, err := x.Retire("cell-a"); err != nil {
		t.Fatalf("Retire failed: %v", err)
	}
	openCell(t, x, "cell-c", 1)
	if _, err := x.Open("cell-a", 1); !errors.Is(err, impl.ErrCellExists) {
		t.Fatalf("reopen tombstoned identifier error = %v, want ErrCellExists", err)
	}
	if ids := x.CellIDs(); len(ids) != 2 || ids[0] != "cell-b" || ids[1] != "cell-c" {
		t.Fatalf("CellIDs() = %v, want cell-b then cell-c", ids)
	}
	if stats := x.Stats(); stats.Cells != 3 || stats.Retired != 1 {
		t.Fatalf("stats = %+v, want three cells with one retired", stats)
	}
}

func TestEdgeQuotaRejectsExtraEdge(t *testing.T) {
	limits := testNavLimits()
	limits.MaxCells = 4
	limits.MaxEdgesPerCell = 2
	limits.MaxEdgesTotal = 3
	x := impl.NewNavGridIndex(limits)
	openCell(t, x, "cell-a", 1)
	openCell(t, x, "cell-b", 1)
	openCell(t, x, "cell-c", 1)
	openCell(t, x, "cell-d", 1)
	attachEdge(t, x, "cell-a", "cell-b", 1)
	attachEdge(t, x, "cell-a", "cell-c", 1)
	if _, err := x.Attach("cell-a", "cell-d", 1); !errors.Is(err, impl.ErrEdgeCap) {
		t.Fatalf("cell over capacity error = %v, want ErrEdgeCap", err)
	}
	attachEdge(t, x, "cell-b", "cell-a", 1)
	if _, err := x.Attach("cell-c", "cell-a", 1); !errors.Is(err, impl.ErrEdgeTotalCap) {
		t.Fatalf("grid over capacity error = %v, want ErrEdgeTotalCap", err)
	}
	if staged := x.StagedEdges("cell-a"); len(staged) != 2 {
		t.Fatalf("StagedEdges() = %+v, want two staged edges", staged)
	}
	if got := x.EdgeTotal(); got != 0 {
		t.Fatalf("EdgeTotal() = %d, want 0 before any commit", got)
	}
}

// Generation and tombstones.

func TestRebuildKeepsGenerationAndOrder(t *testing.T) {
	x := newTestIndex()
	openCell(t, x, "cell-a", 1)
	openCell(t, x, "cell-b", 1)
	openCell(t, x, "cell-c", 1)
	attachEdge(t, x, "cell-a", "cell-c", 2)
	attachEdge(t, x, "cell-a", "cell-b", 3)
	commitCell(t, x, "cell-a")
	view, err := x.Rebuild("cell-a")
	if err != nil {
		t.Fatalf("Rebuild failed: %v", err)
	}
	if view.Generation != 2 || view.Edges != 2 || view.Width != 5 {
		t.Fatalf("cell after rebuild = %+v, want two edges of width 5 in generation 2", view)
	}
	neighbors := x.Neighbors("cell-a")
	if len(neighbors) != 2 || neighbors[0] != "cell-b" || neighbors[1] != "cell-c" {
		t.Fatalf("Neighbors() = %v, want cell-b then cell-c", neighbors)
	}
	if _, err := x.Rebuild("cell-missing"); !errors.Is(err, impl.ErrCellNotFound) {
		t.Fatalf("unknown cell rebuild error = %v, want ErrCellNotFound", err)
	}
}

func TestRetireWritesTombstoneAndPrunes(t *testing.T) {
	x := newTestIndex()
	openCell(t, x, "cell-a", 1)
	openCell(t, x, "cell-b", 1)
	attachEdge(t, x, "cell-a", "cell-b", 1)
	if _, err := x.Retire("cell-a"); !errors.Is(err, impl.ErrEdgeBusy) {
		t.Fatalf("retire with a staged edge error = %v, want ErrEdgeBusy", err)
	}
	if _, err := x.Rollback("cell-a"); err != nil {
		t.Fatalf("Rollback failed: %v", err)
	}
	if _, err := x.Retire("cell-a"); err != nil {
		t.Fatalf("Retire failed: %v", err)
	}
	if !x.Retired("cell-a") {
		t.Fatalf("Retired() = false, want true")
	}
	tombstone, ok := x.Tombstone("cell-a")
	if !ok || tombstone.ID != "cell-a" || tombstone.Generation != 1 || tombstone.Edges != 0 {
		t.Fatalf("Tombstone() = %+v/%v, want a clean tombstone of generation 1", tombstone, ok)
	}
	if _, err := x.Attach("cell-a", "cell-b", 1); !errors.Is(err, impl.ErrCellRetired) {
		t.Fatalf("attach after retire error = %v, want ErrCellRetired", err)
	}
	for _, id := range []string{"cell-b", "cell-c"} {
		if id == "cell-c" {
			openCell(t, x, id, 1)
		}
		if _, err := x.Retire(id); err != nil {
			t.Fatalf("Retire(%q) failed: %v", id, err)
		}
	}
	if got := len(x.Tombstones()); got != 3 {
		t.Fatalf("len(Tombstones()) = %d, want 3", got)
	}
	if got := x.PruneTombstones(2); got != 1 {
		t.Fatalf("PruneTombstones(2) = %d, want 1", got)
	}
	if got := len(x.Tombstones()); got != 2 {
		t.Fatalf("len(Tombstones()) = %d, want 2", got)
	}
	if _, ok := x.Tombstone("cell-a"); ok {
		t.Fatalf("Tombstone() still reports the pruned cell")
	}
	if got := x.PruneTombstones(0); got != 2 {
		t.Fatalf("PruneTombstones(0) = %d, want 2", got)
	}
	if got := len(x.Tombstones()); got != 0 {
		t.Fatalf("len(Tombstones()) = %d, want 0", got)
	}
}

// Export and load.

func TestExportLoadRestoresAdjacencyAndTombstones(t *testing.T) {
	x := newTestIndex()
	openCell(t, x, "cell-a", 1)
	openCell(t, x, "cell-b", 1)
	openCell(t, x, "cell-c", 1)
	attachEdge(t, x, "cell-a", "cell-b", 2)
	attachEdge(t, x, "cell-a", "cell-c", 3)
	commitCell(t, x, "cell-a")
	openCell(t, x, "cell-d", 1)
	attachEdge(t, x, "cell-d", "cell-b", 1)
	commitCell(t, x, "cell-d")
	if _, err := x.Retire("cell-c"); err != nil {
		t.Fatalf("Retire failed: %v", err)
	}
	snapshot, err := x.ExportLedger()
	if err != nil {
		t.Fatalf("ExportLedger failed: %v", err)
	}
	restored := impl.NewNavGridIndex(testNavLimits())
	if err := restored.LoadLedger(snapshot); err != nil {
		t.Fatalf("LoadLedger failed: %v", err)
	}
	if got := restored.Limits(); got != testNavLimits() {
		t.Fatalf("restored Limits() = %+v, want %+v", got, testNavLimits())
	}
	if got := restored.Generation("cell-a"); got != 2 {
		t.Fatalf("restored Generation() = %d, want 2", got)
	}
	neighbors := restored.Neighbors("cell-a")
	if len(neighbors) != 2 || neighbors[0] != "cell-b" || neighbors[1] != "cell-c" {
		t.Fatalf("restored Neighbors() = %v, want cell-b then cell-c", neighbors)
	}
	if got := restored.EdgeTotal(); got != 3 {
		t.Fatalf("restored EdgeTotal() = %d, want 3", got)
	}
	if tombstones := restored.Tombstones(); len(tombstones) != 1 || tombstones[0] != "cell-c" {
		t.Fatalf("restored Tombstones() = %v, want [cell-c]", tombstones)
	}
	if restored.Stats() != x.Stats() {
		t.Fatalf("restored stats = %+v, want %+v", restored.Stats(), x.Stats())
	}
	if got := restored.CachedBytes(); got <= 0 {
		t.Fatalf("restored CachedBytes() = %d, want a positive byte count", got)
	}
	attachEdge(t, restored, "cell-a", "cell-d", 4)
	view := commitCell(t, restored, "cell-a")
	if view.Generation != 3 || view.Edges != 3 {
		t.Fatalf("cell after restore commit = %+v, want three edges in generation 3", view)
	}
}

func TestLoadRejectsMalformedAndKeepsState(t *testing.T) {
	x := newTestIndex()
	openCell(t, x, "cell-a", 1)
	openCell(t, x, "cell-b", 1)
	attachEdge(t, x, "cell-a", "cell-b", 2)
	commitCell(t, x, "cell-a")
	if err := x.LoadLedger(impl.GridSnapshot{}); !errors.Is(err, impl.ErrBadSnapshot) {
		t.Fatalf("empty snapshot error = %v, want ErrBadSnapshot", err)
	}
	if got := x.Generation("cell-a"); got != 2 {
		t.Fatalf("Generation() after rejected load = %d, want 2", got)
	}
	if neighbors := x.Neighbors("cell-a"); len(neighbors) != 1 || neighbors[0] != "cell-b" {
		t.Fatalf("Neighbors() after rejected load = %v, want [cell-b]", neighbors)
	}
	if ids := x.CellIDs(); len(ids) != 2 {
		t.Fatalf("len(CellIDs()) after rejected load = %d, want 2", len(ids))
	}
}

// Concurrency.

func TestConcurrentDistinctEdgesAllMerged(t *testing.T) {
	limits := testNavLimits()
	limits.MaxCells = 32
	limits.MaxEdgesTotal = 32
	x := impl.NewNavGridIndex(limits)
	openCell(t, x, "hub", 1)
	const workers = 8
	for i := 0; i < workers; i++ {
		openCell(t, x, "leaf-"+string(rune('a'+i)), 1)
	}
	var wg sync.WaitGroup
	errs := make([]error, workers)
	wg.Add(workers)
	for i := 0; i < workers; i++ {
		go func(i int) {
			defer wg.Done()
			leaf := "leaf-" + string(rune('a'+i))
			if _, err := x.Attach(leaf, "hub", 1); err != nil {
				errs[i] = err
				return
			}
			_, errs[i] = x.Commit(leaf)
		}(i)
	}
	wg.Wait()
	for i, err := range errs {
		if err != nil {
			t.Fatalf("leaf %d failed: %v", i, err)
		}
	}
	if got := x.EdgeTotal(); got != workers {
		t.Fatalf("EdgeTotal() = %d, want %d", got, workers)
	}
	if stats := x.Stats(); stats.Committed != workers || stats.Edges != workers {
		t.Fatalf("stats = %+v, want %d commits with %d edges", stats, workers, workers)
	}
	for i := 0; i < workers; i++ {
		leaf := "leaf-" + string(rune('a'+i))
		view, ok := x.Cell(leaf)
		if !ok || view.Generation != 2 || view.Edges != 1 {
			t.Fatalf("cell %s = %+v/%v, want one edge in generation 2", leaf, view, ok)
		}
	}
}
