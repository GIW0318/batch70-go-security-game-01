package task

import (
	"errors"
	"sync"
	"testing"

	impl "gsb/batch70-go-game-path-node-index"
)

// Rejections.

func TestAttachRejectsBadTargetsAndWeights(t *testing.T) {
	x := newTestIndex()
	openNode(t, x, "node-a", 1)
	if _, err := x.Attach("node-missing", "node-a", 1); !errors.Is(err, impl.ErrNodeNotFound) {
		t.Fatalf("unknown node error = %v, want ErrNodeNotFound", err)
	}
	if _, err := x.Attach("node-a", "", 1); !errors.Is(err, impl.ErrInvalidArgument) {
		t.Fatalf("empty target error = %v, want ErrInvalidArgument", err)
	}
	if _, err := x.Attach("node-a", "node-a", 1); !errors.Is(err, impl.ErrSelfEdge) {
		t.Fatalf("self edge error = %v, want ErrSelfEdge", err)
	}
	for _, weight := range []int{0, -1, 13} {
		if _, err := x.Attach("node-a", "node-b", weight); !errors.Is(err, impl.ErrInvalidArgument) {
			t.Fatalf("weight %d error = %v, want ErrInvalidArgument", weight, err)
		}
	}
	if stats := x.Stats(); stats.Edges != 0 || stats.Rejected < 5 {
		t.Fatalf("stats = %+v, want no edges and at least five rejections", stats)
	}
}

// Quotas.

func TestSampleCapAndTargetCap(t *testing.T) {
	limits := testPathLimits()
	limits.MaxWeightSample = 2
	limits.MaxEdgeTargets = 2
	x := impl.NewPathNodeIndex(limits)
	openNode(t, x, "node-a", 1)
	openNode(t, x, "node-b", 1)
	openNode(t, x, "node-c", 1)
	openNode(t, x, "node-d", 1)
	attachSample(t, x, "node-a", "node-b", 1)
	attachSample(t, x, "node-a", "node-b", 2)
	if _, err := x.Attach("node-a", "node-b", 3); !errors.Is(err, impl.ErrSampleCap) {
		t.Fatalf("third sample error = %v, want ErrSampleCap", err)
	}
	attachSample(t, x, "node-a", "node-c", 1)
	if _, err := x.Attach("node-a", "node-d", 1); !errors.Is(err, impl.ErrEdgeCap) {
		t.Fatalf("extra target error = %v, want ErrEdgeCap", err)
	}
	if _, ok := x.Edge("node-a", "node-b"); ok {
		t.Fatalf("Edge() reports an edge before the commit")
	}
	if stats := x.Stats(); stats.Edges != 0 || stats.Rejected != 2 {
		t.Fatalf("stats = %+v, want no edges and two rejections", stats)
	}
}

func TestGlobalEdgeQuota(t *testing.T) {
	limits := testPathLimits()
	limits.MaxNodes = 4
	limits.MaxEdgeTargets = 3
	limits.MaxEdgesTotal = 2
	limits.MaxWeightSample = 2
	x := impl.NewPathNodeIndex(limits)
	openNode(t, x, "node-a", 1)
	openNode(t, x, "node-b", 1)
	openNode(t, x, "node-c", 1)
	attachSample(t, x, "node-a", "node-b", 1)
	attachSample(t, x, "node-a", "node-c", 1)
	if _, err := x.Attach("node-b", "node-c", 1); !errors.Is(err, impl.ErrEdgeTotalCap) {
		t.Fatalf("index over capacity error = %v, want ErrEdgeTotalCap", err)
	}
	if _, err := x.Rollback("node-a"); err != nil {
		t.Fatalf("Rollback failed: %v", err)
	}
	attachSample(t, x, "node-b", "node-c", 1)
	commitNode(t, x, "node-b")
	if got := x.EdgeTotal(); got != 1 {
		t.Fatalf("EdgeTotal() = %d, want 1 after the commit", got)
	}
	attachSample(t, x, "node-a", "node-b", 1)
	if _, err := x.Attach("node-a", "node-c", 1); !errors.Is(err, impl.ErrEdgeTotalCap) {
		t.Fatalf("index over capacity with a committed edge error = %v, want ErrEdgeTotalCap", err)
	}
	if stats := x.Stats(); stats.RolledBack != 1 || stats.Committed != 1 {
		t.Fatalf("stats = %+v, want one rollback and one commit", stats)
	}
}

// Retirement and tombstones.

func TestRetireWritesTombstoneAndBlocksWrites(t *testing.T) {
	limits := testPathLimits()
	limits.MaxNodes = 2
	x := impl.NewPathNodeIndex(limits)
	openNode(t, x, "node-a", 1)
	openNode(t, x, "node-b", 1)
	attachSample(t, x, "node-a", "node-b", 3)
	if err := x.Retire("node-a"); !errors.Is(err, impl.ErrEdgeBusy) {
		t.Fatalf("retire with a staged sample error = %v, want ErrEdgeBusy", err)
	}
	if _, err := x.Rollback("node-a"); err != nil {
		t.Fatalf("Rollback failed: %v", err)
	}
	attachSample(t, x, "node-a", "node-b", 3)
	commitNode(t, x, "node-a")
	if err := x.Retire("node-a"); err != nil {
		t.Fatalf("Retire failed: %v", err)
	}
	view, ok := x.Node("node-a")
	if !ok || !view.Retired || view.Edges != 0 || view.Weight != 0 {
		t.Fatalf("Node() = %+v/%v, want a retired node with no edges", view, ok)
	}
	tombstone, ok := x.Tombstone("node-a")
	if !ok || tombstone.ID != "node-a" || tombstone.Generation != 2 || tombstone.Edges != 1 || tombstone.Weight != 3 {
		t.Fatalf("Tombstone() = %+v/%v, want the retired edge record", tombstone, ok)
	}
	if !x.Retired("node-a") {
		t.Fatalf("Retired() = false, want true")
	}
	if tombstones := x.Tombstones(); len(tombstones) != 1 || tombstones[0] != "node-a" {
		t.Fatalf("Tombstones() = %v, want [node-a]", tombstones)
	}
	if _, err := x.Attach("node-a", "node-b", 1); !errors.Is(err, impl.ErrNodeRetired) {
		t.Fatalf("attach after retire error = %v, want ErrNodeRetired", err)
	}
	if _, err := x.Commit("node-a"); !errors.Is(err, impl.ErrNodeRetired) {
		t.Fatalf("commit after retire error = %v, want ErrNodeRetired", err)
	}
	if _, err := x.Rollback("node-a"); !errors.Is(err, impl.ErrNodeRetired) {
		t.Fatalf("rollback after retire error = %v, want ErrNodeRetired", err)
	}
	if _, err := x.Open("node-a", 3); !errors.Is(err, impl.ErrNodeExists) {
		t.Fatalf("reopen after retire error = %v, want ErrNodeExists", err)
	}
	if err := x.Retire("node-a"); !errors.Is(err, impl.ErrNodeRetired) {
		t.Fatalf("second retire error = %v, want ErrNodeRetired", err)
	}
	openNode(t, x, "node-c", 1)
	if ids := x.NodeIDs(); len(ids) != 2 || ids[0] != "node-b" || ids[1] != "node-c" {
		t.Fatalf("NodeIDs() = %v, want node-b then node-c", ids)
	}
	if got := x.EdgeTotal(); got != 0 {
		t.Fatalf("EdgeTotal() = %d, want the retired edge released", got)
	}
	if stats := x.Stats(); stats.Nodes != 3 || stats.Retired != 1 || stats.Tombstones != 1 {
		t.Fatalf("stats = %+v, want three nodes with one retired", stats)
	}
}

func TestPruneTombstonesKeepsNewest(t *testing.T) {
	limits := testPathLimits()
	limits.MaxTombstones = 2
	x := impl.NewPathNodeIndex(limits)
	openNode(t, x, "node-a", 1)
	openNode(t, x, "node-b", 1)
	openNode(t, x, "node-c", 1)
	if err := x.Retire("node-a"); err != nil {
		t.Fatalf("Retire(node-a) failed: %v", err)
	}
	if err := x.Retire("node-b"); err != nil {
		t.Fatalf("Retire(node-b) failed: %v", err)
	}
	openNode(t, x, "node-d", 1)
	if err := x.Retire("node-d"); !errors.Is(err, impl.ErrTombstoneCap) {
		t.Fatalf("tombstone over capacity error = %v, want ErrTombstoneCap", err)
	}
	if got := x.PruneTombstones(1); got != 1 {
		t.Fatalf("PruneTombstones(1) = %d, want 1", got)
	}
	if tombstones := x.Tombstones(); len(tombstones) != 1 || tombstones[0] != "node-b" {
		t.Fatalf("Tombstones() = %v, want [node-b]", tombstones)
	}
	if _, ok := x.Tombstone("node-a"); ok {
		t.Fatalf("Tombstone() still reports the pruned node")
	}
	if got := x.PruneTombstones(0); got != 1 {
		t.Fatalf("PruneTombstones(0) = %d, want 1", got)
	}
	if got := len(x.Tombstones()); got != 0 {
		t.Fatalf("len(Tombstones()) = %d, want 0", got)
	}
	if err := x.Retire("node-d"); err != nil {
		t.Fatalf("Retire(node-d) after pruning failed: %v", err)
	}
	if stats := x.Stats(); stats.Tombstones != 1 || stats.Retired != 3 {
		t.Fatalf("stats = %+v, want three retired nodes with one live tombstone", stats)
	}
}

// Export and load.

func TestExportLoadRestoresEdgesAndTombstones(t *testing.T) {
	x := newTestIndex()
	openNode(t, x, "node-a", 1)
	openNode(t, x, "node-b", 1)
	openNode(t, x, "node-c", 1)
	openNode(t, x, "node-d", 1)
	attachSample(t, x, "node-a", "node-b", 5)
	attachSample(t, x, "node-a", "node-b", 2)
	attachSample(t, x, "node-a", "node-c", 7)
	commitNode(t, x, "node-a")
	attachSample(t, x, "node-d", "node-b", 4)
	commitNode(t, x, "node-d")
	if err := x.Retire("node-c"); err != nil {
		t.Fatalf("Retire failed: %v", err)
	}
	snapshot, err := x.ExportLedger()
	if err != nil {
		t.Fatalf("ExportLedger failed: %v", err)
	}
	restored := impl.NewPathNodeIndex(testPathLimits())
	if err := restored.LoadLedger(snapshot); err != nil {
		t.Fatalf("LoadLedger failed: %v", err)
	}
	if got := restored.Limits(); got != testPathLimits() {
		t.Fatalf("restored Limits() = %+v, want %+v", got, testPathLimits())
	}
	if got := restored.Generation("node-a"); got != 2 {
		t.Fatalf("restored Generation() = %d, want 2", got)
	}
	edge, ok := restored.Edge("node-a", "node-b")
	if !ok || edge.Weight != 2 || edge.Samples != 2 || edge.Generation != 2 {
		t.Fatalf("restored Edge(node-a, node-b) = %+v/%v, want weight 2 from two samples", edge, ok)
	}
	edges := restored.Edges("node-a")
	if len(edges) != 2 || edges[0].Target != "node-b" || edges[1].Target != "node-c" {
		t.Fatalf("restored Edges() = %+v, want node-b then node-c", edges)
	}
	if got := restored.EdgeTotal(); got != 3 {
		t.Fatalf("restored EdgeTotal() = %d, want 3", got)
	}
	if tombstones := restored.Tombstones(); len(tombstones) != 1 || tombstones[0] != "node-c" {
		t.Fatalf("restored Tombstones() = %v, want [node-c]", tombstones)
	}
	if tombstone, ok := restored.Tombstone("node-c"); !ok || tombstone.Edges != 0 || tombstone.Generation != 1 {
		t.Fatalf("restored Tombstone() = %+v/%v, want a clean generation 1 record", tombstone, ok)
	}
	if restored.Stats() != x.Stats() {
		t.Fatalf("restored stats = %+v, want %+v", restored.Stats(), x.Stats())
	}
	attachSample(t, restored, "node-a", "node-b", 1)
	view := commitNode(t, restored, "node-a")
	if view.Generation != 3 || view.Edges != 2 || view.Weight != 8 {
		t.Fatalf("node after restore commit = %+v, want two edges of weight 8", view)
	}
	if err := restored.LoadLedger(impl.PathSnapshot{}); !errors.Is(err, impl.ErrBadSnapshot) {
		t.Fatalf("empty snapshot error = %v, want ErrBadSnapshot", err)
	}
	if got := restored.Generation("node-a"); got != 3 {
		t.Fatalf("Generation() after rejected load = %d, want 3", got)
	}
	if edges := restored.Edges("node-a"); len(edges) != 2 {
		t.Fatalf("Edges() after rejected load = %+v, want the two restored edges", edges)
	}
}

// Concurrency.

func TestConcurrentDistinctEdgesAllMerged(t *testing.T) {
	limits := testPathLimits()
	limits.MaxNodes = 32
	limits.MaxEdgeTargets = 4
	limits.MaxEdgesTotal = 32
	limits.MaxWeightSample = 4
	x := impl.NewPathNodeIndex(limits)
	openNode(t, x, "hub", 1)
	const workers = 8
	for i := 0; i < workers; i++ {
		openNode(t, x, "leaf-"+string(rune('a'+i)), 1)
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
	if stats := x.Stats(); stats.Committed != workers || stats.Edges != workers || stats.Samples != workers {
		t.Fatalf("stats = %+v, want %d commits with %d edges", stats, workers, workers)
	}
	for i := 0; i < workers; i++ {
		leaf := "leaf-" + string(rune('a'+i))
		view, ok := x.Node(leaf)
		if !ok || view.Generation != 2 || view.Edges != 1 {
			t.Fatalf("node %s = %+v/%v, want one edge in generation 2", leaf, view, ok)
		}
	}
}
