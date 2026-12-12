package task

import (
	"errors"
	"testing"

	impl "gsb/batch70-go-game-path-node-index"
)

func testPathLimits() impl.PathLimits {
	return impl.PathLimits{
		MaxNodes:        16,
		MaxEdgeTargets:  4,
		MaxWeightSample: 3,
		MaxEdgesTotal:   32,
		MaxWeight:       12,
		MaxTombstones:   8,
	}
}

func newTestIndex() *impl.PathNodeIndex {
	return impl.NewPathNodeIndex(testPathLimits())
}

func openNode(t *testing.T, x *impl.PathNodeIndex, id string, generation uint64) impl.NodeView {
	t.Helper()
	view, err := x.Open(id, generation)
	if err != nil {
		t.Fatalf("Open(%q, %d) failed: %v", id, generation, err)
	}
	return view
}

func attachSample(t *testing.T, x *impl.PathNodeIndex, nodeID, target string, weight int) impl.EdgeView {
	t.Helper()
	edge, err := x.Attach(nodeID, target, weight)
	if err != nil {
		t.Fatalf("Attach(%q, %q, %d) failed: %v", nodeID, target, weight, err)
	}
	return edge
}

func commitNode(t *testing.T, x *impl.PathNodeIndex, nodeID string) impl.NodeView {
	t.Helper()
	view, err := x.Commit(nodeID)
	if err != nil {
		t.Fatalf("Commit(%q) failed: %v", nodeID, err)
	}
	return view
}

// Construction and limits.

func TestNewIndexStartsEmptyAndOpensNode(t *testing.T) {
	x := newTestIndex()
	if got := len(x.NodeIDs()); got != 0 {
		t.Fatalf("len(NodeIDs()) = %d, want 0", got)
	}
	if got := x.EdgeTotal(); got != 0 {
		t.Fatalf("EdgeTotal() = %d, want 0", got)
	}
	if got := x.Limits(); got != testPathLimits() {
		t.Fatalf("Limits() = %+v, want %+v", got, testPathLimits())
	}
	view := openNode(t, x, "node-a", 1)
	if view.ID != "node-a" || view.Generation != 1 || view.Edges != 0 || view.Weight != 0 || view.Retired {
		t.Fatalf("node view = %+v, want generation 1 without edges", view)
	}
	if stored, ok := x.Node("node-a"); !ok || stored.Generation != 1 || stored.Edges != 0 {
		t.Fatalf("Node() = %+v/%v, want the registered node", stored, ok)
	}
	if got := x.Generation("node-a"); got != 1 {
		t.Fatalf("Generation() = %d, want 1", got)
	}
	if stats := x.Stats(); stats.Nodes != 1 || stats.Edges != 0 || stats.Committed != 0 {
		t.Fatalf("stats = %+v, want one node without edges", stats)
	}
}

func TestApplyLimitsReplacesAndRejectsInvalid(t *testing.T) {
	x := newTestIndex()
	limits := impl.PathLimits{
		MaxNodes:        20,
		MaxEdgeTargets:  6,
		MaxWeightSample: 4,
		MaxEdgesTotal:   40,
		MaxWeight:       16,
		MaxTombstones:   10,
	}
	if err := x.ApplyLimits(limits); err != nil {
		t.Fatalf("ApplyLimits failed: %v", err)
	}
	if got := x.Limits(); got != limits {
		t.Fatalf("Limits() = %+v, want %+v", got, limits)
	}
	cases := []impl.PathLimits{
		{MaxNodes: 0, MaxEdgeTargets: limits.MaxEdgeTargets, MaxWeightSample: limits.MaxWeightSample, MaxEdgesTotal: limits.MaxEdgesTotal, MaxWeight: limits.MaxWeight, MaxTombstones: limits.MaxTombstones},
		{MaxNodes: 2, MaxEdgeTargets: 0, MaxWeightSample: limits.MaxWeightSample, MaxEdgesTotal: limits.MaxEdgesTotal, MaxWeight: limits.MaxWeight, MaxTombstones: limits.MaxTombstones},
		{MaxNodes: 2, MaxEdgeTargets: 2, MaxWeightSample: 0, MaxEdgesTotal: limits.MaxEdgesTotal, MaxWeight: limits.MaxWeight, MaxTombstones: limits.MaxTombstones},
		{MaxNodes: 2, MaxEdgeTargets: 2, MaxWeightSample: 2, MaxEdgesTotal: 0, MaxWeight: limits.MaxWeight, MaxTombstones: limits.MaxTombstones},
		{MaxNodes: 2, MaxEdgeTargets: 2, MaxWeightSample: 2, MaxEdgesTotal: 4, MaxWeight: 0, MaxTombstones: limits.MaxTombstones},
		{MaxNodes: 2, MaxEdgeTargets: 2, MaxWeightSample: 2, MaxEdgesTotal: 4, MaxWeight: 4, MaxTombstones: 0},
	}
	for i, invalid := range cases {
		if err := x.ApplyLimits(invalid); !errors.Is(err, impl.ErrInvalidArgument) {
			t.Fatalf("case %d: ApplyLimits error = %v, want ErrInvalidArgument", i, err)
		}
	}
	if got := x.Limits(); got != limits {
		t.Fatalf("Limits() = %+v, want the applied bounds to survive rejected replacements", got)
	}
}

// Main lifecycle.

func TestOpenRejectsDuplicateStaleAndRetired(t *testing.T) {
	x := newTestIndex()
	if _, err := x.Open("", 1); !errors.Is(err, impl.ErrInvalidArgument) {
		t.Fatalf("empty identifier error = %v, want ErrInvalidArgument", err)
	}
	if _, err := x.Open("node-a", 0); !errors.Is(err, impl.ErrInvalidArgument) {
		t.Fatalf("zero generation error = %v, want ErrInvalidArgument", err)
	}
	openNode(t, x, "node-a", 1)
	if _, err := x.Open("node-a", 1); !errors.Is(err, impl.ErrNodeExists) {
		t.Fatalf("duplicate generation error = %v, want ErrNodeExists", err)
	}
	next := openNode(t, x, "node-a", 2)
	if next.Generation != 2 {
		t.Fatalf("next generation = %d, want 2", next.Generation)
	}
	if _, err := x.Open("node-a", 1); !errors.Is(err, impl.ErrStaleGeneration) {
		t.Fatalf("stale generation error = %v, want ErrStaleGeneration", err)
	}
	if err := x.Retire("node-a"); err != nil {
		t.Fatalf("Retire failed: %v", err)
	}
	if _, err := x.Open("node-a", 3); !errors.Is(err, impl.ErrNodeExists) {
		t.Fatalf("reopen tombstoned identifier error = %v, want ErrNodeExists", err)
	}
	if stats := x.Stats(); stats.Rejected < 4 {
		t.Fatalf("stats = %+v, want at least four rejections", stats)
	}
}

func TestOpenAdvancesGenerationAndClearsEdges(t *testing.T) {
	x := newTestIndex()
	openNode(t, x, "node-a", 1)
	openNode(t, x, "node-b", 1)
	attachSample(t, x, "node-a", "node-b", 5)
	attachSample(t, x, "node-a", "node-b", 2)
	view := commitNode(t, x, "node-a")
	if view.Generation != 2 || view.Edges != 1 || view.Weight != 2 || view.Samples != 2 {
		t.Fatalf("node after commit = %+v, want one edge of weight 2 from two samples", view)
	}
	rebuilt := openNode(t, x, "node-a", 3)
	if rebuilt.Generation != 3 || rebuilt.Edges != 0 || rebuilt.Weight != 0 || rebuilt.Samples != 0 {
		t.Fatalf("node after rebuild = %+v, want a clean generation 3", rebuilt)
	}
	if edges := x.Edges("node-a"); len(edges) != 0 {
		t.Fatalf("Edges() = %+v, want none after the rebuild", edges)
	}
	if got := x.EdgeTotal(); got != 0 {
		t.Fatalf("EdgeTotal() = %d, want 0 after the rebuild", got)
	}
	if stats := x.Stats(); stats.Rebuilt != 1 {
		t.Fatalf("stats = %+v, want one rebuild", stats)
	}
	if _, err := x.Open("node-a", 2); !errors.Is(err, impl.ErrStaleGeneration) {
		t.Fatalf("stale rebuild error = %v, want ErrStaleGeneration", err)
	}
	attachSample(t, x, "node-a", "node-b", 3)
	if _, err := x.Open("node-a", 4); !errors.Is(err, impl.ErrEdgeBusy) {
		t.Fatalf("rebuild with staged samples error = %v, want ErrEdgeBusy", err)
	}
	if got := x.Generation("node-a"); got != 3 {
		t.Fatalf("Generation() after rejected rebuild = %d, want 3", got)
	}
	if _, err := x.Rollback("node-a"); err != nil {
		t.Fatalf("Rollback failed: %v", err)
	}
	reopened := openNode(t, x, "node-a", 4)
	if reopened.Generation != 4 || reopened.Edges != 0 {
		t.Fatalf("node after second rebuild = %+v, want generation 4 without edges", reopened)
	}
}

func TestAttachCollectsWeightSamples(t *testing.T) {
	x := newTestIndex()
	openNode(t, x, "node-a", 1)
	openNode(t, x, "node-b", 1)
	edge := attachSample(t, x, "node-a", "node-b", 9)
	if edge.Node != "node-a" || edge.Target != "node-b" || edge.Weight != 9 || edge.Samples != 1 || edge.Generation != 1 {
		t.Fatalf("edge = %+v, want one sample of weight 9", edge)
	}
	merged := attachSample(t, x, "node-a", "node-b", 4)
	if merged.Weight != 4 || merged.Samples != 2 {
		t.Fatalf("edge after the second sample = %+v, want weight 4 from two samples", merged)
	}
	if _, ok := x.Edge("node-a", "node-b"); ok {
		t.Fatalf("Edge() reports an edge before the commit")
	}
	if edges := x.Edges("node-a"); len(edges) != 0 {
		t.Fatalf("Edges() = %+v, want no committed edge yet", edges)
	}
	if got := x.EdgeCount("node-a"); got != 0 {
		t.Fatalf("EdgeCount() = %d, want 0 before the commit", got)
	}
	if view, ok := x.Node("node-a"); !ok || view.Edges != 0 || view.Samples != 2 {
		t.Fatalf("Node() = %+v/%v, want two staged samples", view, ok)
	}
}

func TestCommitMergesWeightSamples(t *testing.T) {
	x := newTestIndex()
	openNode(t, x, "node-a", 1)
	openNode(t, x, "node-b", 1)
	openNode(t, x, "node-c", 1)
	attachSample(t, x, "node-a", "node-c", 7)
	attachSample(t, x, "node-a", "node-b", 9)
	attachSample(t, x, "node-a", "node-b", 4)
	view := commitNode(t, x, "node-a")
	if view.Generation != 2 || view.Edges != 2 || view.Weight != 11 || view.Samples != 3 {
		t.Fatalf("node after commit = %+v, want two edges of weight 11 from three samples", view)
	}
	edge, ok := x.Edge("node-a", "node-b")
	if !ok || edge.Weight != 4 || edge.Samples != 2 || edge.Generation != 2 {
		t.Fatalf("Edge(node-a, node-b) = %+v/%v, want the lighter weight in generation 2", edge, ok)
	}
	neighbors := x.Edges("node-a")
	if len(neighbors) != 2 || neighbors[0].Target != "node-b" || neighbors[1].Target != "node-c" {
		t.Fatalf("Edges() = %+v, want node-b then node-c", neighbors)
	}
	if got := x.EdgeCount("node-a"); got != 2 {
		t.Fatalf("EdgeCount() = %d, want 2", got)
	}
	if got := x.EdgeTotal(); got != 2 {
		t.Fatalf("EdgeTotal() = %d, want 2", got)
	}
	if stats := x.Stats(); stats.Committed != 1 || stats.Edges != 2 || stats.Samples != 3 {
		t.Fatalf("stats = %+v, want one commit with two edges and three samples", stats)
	}
	attachSample(t, x, "node-a", "node-b", 3)
	again := commitNode(t, x, "node-a")
	if again.Generation != 3 || again.Edges != 2 || again.Weight != 10 || again.Samples != 4 {
		t.Fatalf("node after the second commit = %+v, want weight 10 from four samples", again)
	}
	merged, ok := x.Edge("node-a", "node-b")
	if !ok || merged.Weight != 3 || merged.Samples != 3 {
		t.Fatalf("Edge(node-a, node-b) = %+v/%v, want the third sample merged into the edge", merged, ok)
	}
}

func TestCommitRejectsEmptyStaging(t *testing.T) {
	x := newTestIndex()
	openNode(t, x, "node-a", 1)
	if _, err := x.Commit("node-a"); !errors.Is(err, impl.ErrNoSamples) {
		t.Fatalf("empty commit error = %v, want ErrNoSamples", err)
	}
	if got := x.Generation("node-a"); got != 1 {
		t.Fatalf("Generation() = %d, want 1 after the rejected commit", got)
	}
	openNode(t, x, "node-b", 1)
	attachSample(t, x, "node-a", "node-b", 2)
	if _, err := x.Rollback("node-a"); err != nil {
		t.Fatalf("Rollback failed: %v", err)
	}
	if _, err := x.Commit("node-a"); !errors.Is(err, impl.ErrNoSamples) {
		t.Fatalf("commit after rollback error = %v, want ErrNoSamples", err)
	}
	if stats := x.Stats(); stats.Committed != 0 || stats.Rejected < 2 {
		t.Fatalf("stats = %+v, want no commit and at least two rejections", stats)
	}
}

func TestRollbackDropsStagedSamples(t *testing.T) {
	x := newTestIndex()
	openNode(t, x, "node-a", 1)
	openNode(t, x, "node-b", 1)
	openNode(t, x, "node-c", 1)
	attachSample(t, x, "node-a", "node-b", 2)
	commitNode(t, x, "node-a")
	attachSample(t, x, "node-a", "node-c", 5)
	view, err := x.Rollback("node-a")
	if err != nil {
		t.Fatalf("Rollback failed: %v", err)
	}
	if view.Generation != 2 || view.Edges != 1 || view.Weight != 2 || view.Samples != 1 {
		t.Fatalf("node after rollback = %+v, want one committed edge of weight 2", view)
	}
	if edges := x.Edges("node-a"); len(edges) != 1 || edges[0].Target != "node-b" {
		t.Fatalf("Edges() = %+v, want only the committed node-b edge", edges)
	}
	if _, err := x.Rollback("node-a"); !errors.Is(err, impl.ErrNoSamples) {
		t.Fatalf("empty rollback error = %v, want ErrNoSamples", err)
	}
	if stats := x.Stats(); stats.RolledBack != 1 || stats.Committed != 1 {
		t.Fatalf("stats = %+v, want one commit and one rollback", stats)
	}
}
