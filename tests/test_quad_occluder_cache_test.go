package task

import (
	"errors"
	"fmt"
	"sync"
	"testing"

	impl "gsb/batch70-go-game-quad-occluder-cache"
)

func testOccluderLimits() impl.OccluderLimits {
	return impl.OccluderLimits{
		MaxActiveNodes:      8,
		MaxOccludersPerNode: 4,
		MaxDepth:            3,
	}
}

func mustOpenNode(t *testing.T, x *impl.QuadOccluderIndex, id, parent string, depth int) impl.OccluderNode {
	t.Helper()
	node, err := x.Open(id, parent, depth)
	if err != nil {
		t.Fatalf("Open(%q, %q, %d) failed: %v", id, parent, depth, err)
	}
	return node
}

func mustAttachOccluder(t *testing.T, x *impl.QuadOccluderIndex, id, occluder string) impl.OccluderRef {
	t.Helper()
	ref, err := x.Attach(id, occluder)
	if err != nil {
		t.Fatalf("Attach(%q, %q) failed: %v", id, occluder, err)
	}
	return ref
}

// Construction.

func TestOpenRootStartsVisible(t *testing.T) {
	x := impl.NewQuadOccluderIndex(testOccluderLimits())
	root := mustOpenNode(t, x, "root", "", 0)
	if root.ID != "root" || root.Parent != "" || root.Depth != 0 || !root.Visible ||
		root.State != impl.NodeActive || root.Occluders != 0 || root.Generation != 0 || root.RetiredAt != 0 {
		t.Fatalf("root = %+v, want a fresh visible root", root)
	}
	stored, ok := x.Node("root")
	if !ok || stored.ID != "root" || !stored.Visible || stored.State != impl.NodeActive {
		t.Fatalf("stored root = %+v/%v, want the active root", stored, ok)
	}
	if children := x.Children("root"); len(children) != 0 {
		t.Fatalf("children = %v, want none", children)
	}
	if stats := x.Stats(); stats.Nodes != 1 || stats.Active != 1 || stats.Retired != 0 || stats.Occluders != 0 {
		t.Fatalf("stats = %+v, want one active node without occluders", stats)
	}
	if gen := x.LedgerGeneration(); gen != 1 {
		t.Fatalf("ledger generation = %d, want 1 after the first registration", gen)
	}
}

func TestOpenChildInheritsParentVisibility(t *testing.T) {
	x := impl.NewQuadOccluderIndex(testOccluderLimits())
	mustOpenNode(t, x, "root", "", 0)
	if _, err := x.SetCulled("root", true); err != nil {
		t.Fatalf("SetCulled(root, true) failed: %v", err)
	}
	child := mustOpenNode(t, x, "child", "root", 1)
	if child.Parent != "root" || child.Depth != 1 || child.Visible {
		t.Fatalf("child = %+v, want a hidden depth-one child", child)
	}
	grand := mustOpenNode(t, x, "grand", "child", 2)
	if grand.Depth != 2 || grand.Visible {
		t.Fatalf("grandchild = %+v, want a hidden depth-two node", grand)
	}
	if children := x.Children("root"); len(children) != 1 || children[0] != "child" {
		t.Fatalf("root children = %v, want only child", children)
	}
	if visible := x.VisibleNodes(); len(visible) != 0 {
		t.Fatalf("visible nodes = %v, want none under a culled root", visible)
	}
	if _, err := x.SetCulled("root", false); err != nil {
		t.Fatalf("SetCulled(root, false) failed: %v", err)
	}
	visible := x.VisibleNodes()
	if len(visible) != 3 || visible[0] != "root" || visible[1] != "child" || visible[2] != "grand" {
		t.Fatalf("visible nodes = %v, want root, child and grand in registration order", visible)
	}
}

func TestApplyLimitsReplacesBounds(t *testing.T) {
	x := impl.NewQuadOccluderIndex(testOccluderLimits())
	limits := impl.OccluderLimits{MaxActiveNodes: 12, MaxOccludersPerNode: 6, MaxDepth: 5}
	if err := x.ApplyLimits(limits); err != nil {
		t.Fatalf("ApplyLimits failed: %v", err)
	}
	if got := x.Limits(); got != limits {
		t.Fatalf("Limits() = %+v, want %+v", got, limits)
	}
	for i := 0; i < 10; i++ {
		mustOpenNode(t, x, fmt.Sprintf("node-%02d", i), "", 0)
	}
	if stats := x.Stats(); stats.Nodes != 10 || stats.Active != 10 {
		t.Fatalf("stats = %+v, want ten active nodes under the new bounds", stats)
	}
}

func TestOpenRejectsBadIdentityAndDuplicate(t *testing.T) {
	x := impl.NewQuadOccluderIndex(testOccluderLimits())
	if _, err := x.Open("", "", 0); !errors.Is(err, impl.ErrInvalidArgument) {
		t.Fatalf("empty identifier error = %v, want ErrInvalidArgument", err)
	}
	if _, err := x.Open("node", "", -1); !errors.Is(err, impl.ErrInvalidArgument) {
		t.Fatalf("negative depth error = %v, want ErrInvalidArgument", err)
	}
	if _, err := x.Open("node", "", 2); !errors.Is(err, impl.ErrInvalidArgument) {
		t.Fatalf("root with non-zero depth error = %v, want ErrInvalidArgument", err)
	}
	if stats := x.Stats(); stats.Nodes != 0 || stats.Rejections != 3 {
		t.Fatalf("stats after rejected opens = %+v, want no nodes and three rejections", stats)
	}
	mustOpenNode(t, x, "root", "", 0)
	if _, err := x.Open("root", "", 0); !errors.Is(err, impl.ErrNodeExists) {
		t.Fatalf("duplicate identifier error = %v, want ErrNodeExists", err)
	}
	if stats := x.Stats(); stats.Nodes != 1 || stats.Rejections != 4 {
		t.Fatalf("stats after duplicate open = %+v, want one node and four rejections", stats)
	}
}

// Main path.

func TestAttachCommitAdvancesGeneration(t *testing.T) {
	x := impl.NewQuadOccluderIndex(testOccluderLimits())
	mustOpenNode(t, x, "root", "", 0)
	first := mustAttachOccluder(t, x, "root", "wall-a")
	if first.NodeID != "root" || first.Occluder != "wall-a" || first.Order != 0 || first.Generation != 0 {
		t.Fatalf("first ref = %+v, want wall-a staged at order 0", first)
	}
	second := mustAttachOccluder(t, x, "root", "wall-b")
	if second.Order != 1 {
		t.Fatalf("second ref = %+v, want order 1", second)
	}
	if count := x.OccluderCount("root"); count != 2 {
		t.Fatalf("occluder count before commit = %d, want 2", count)
	}
	node, err := x.Commit("root")
	if err != nil {
		t.Fatalf("Commit failed: %v", err)
	}
	if node.Occluders != 2 || node.Generation != 1 {
		t.Fatalf("node after commit = %+v, want two occluders at generation 1", node)
	}
	refs := x.Occluders("root")
	if len(refs) != 2 || refs[0].Occluder != "wall-a" || refs[1].Occluder != "wall-b" ||
		refs[0].Generation != 1 || refs[1].Generation != 1 {
		t.Fatalf("occluders = %+v, want wall-a then wall-b sealed in generation 1", refs)
	}
	if gen := x.NodeGeneration("root"); gen != 1 {
		t.Fatalf("node generation = %d, want 1", gen)
	}
	if stats := x.Stats(); stats.Commits != 1 || stats.Occluders != 2 || stats.Nodes != 1 {
		t.Fatalf("stats = %+v, want one commit and two occluders", stats)
	}
}

func TestDetachRenumbersStagedOccluders(t *testing.T) {
	x := impl.NewQuadOccluderIndex(testOccluderLimits())
	mustOpenNode(t, x, "root", "", 0)
	mustAttachOccluder(t, x, "root", "wall-a")
	mustAttachOccluder(t, x, "root", "wall-b")
	mustAttachOccluder(t, x, "root", "wall-c")
	removed, err := x.Detach("root", "wall-b")
	if err != nil {
		t.Fatalf("Detach failed: %v", err)
	}
	if removed.Occluder != "wall-b" || removed.Order != 1 {
		t.Fatalf("removed ref = %+v, want wall-b removed from order 1", removed)
	}
	if count := x.OccluderCount("root"); count != 2 {
		t.Fatalf("occluder count after detach = %d, want 2", count)
	}
	node, err := x.Commit("root")
	if err != nil {
		t.Fatalf("Commit failed: %v", err)
	}
	if node.Occluders != 2 || node.Generation != 1 {
		t.Fatalf("node after commit = %+v, want two occluders at generation 1", node)
	}
	refs := x.Occluders("root")
	if len(refs) != 2 || refs[0].Occluder != "wall-a" || refs[1].Occluder != "wall-c" ||
		refs[0].Order != 0 || refs[1].Order != 1 {
		t.Fatalf("occluders = %+v, want wall-a then wall-c renumbered from zero", refs)
	}
}

func TestRollbackDiscardsStagedBatch(t *testing.T) {
	x := impl.NewQuadOccluderIndex(testOccluderLimits())
	mustOpenNode(t, x, "root", "", 0)
	mustAttachOccluder(t, x, "root", "wall-a")
	if _, err := x.Commit("root"); err != nil {
		t.Fatalf("first Commit failed: %v", err)
	}
	mustAttachOccluder(t, x, "root", "wall-b")
	node, err := x.Rollback("root")
	if err != nil {
		t.Fatalf("Rollback failed: %v", err)
	}
	if node.Occluders != 1 || node.Generation != 1 {
		t.Fatalf("node after rollback = %+v, want one sealed occluder at generation 1", node)
	}
	if refs := x.Occluders("root"); len(refs) != 1 || refs[0].Occluder != "wall-a" {
		t.Fatalf("occluders = %+v, want only the sealed wall-a", refs)
	}
	if count := x.OccluderCount("root"); count != 1 {
		t.Fatalf("occluder count after rollback = %d, want 1", count)
	}
	again, err := x.Commit("root")
	if err != nil {
		t.Fatalf("empty Commit failed: %v", err)
	}
	if again.Generation != 1 {
		t.Fatalf("generation after empty commit = %d, want 1", again.Generation)
	}
	if stats := x.Stats(); stats.Commits != 1 || stats.Rollbacks != 1 {
		t.Fatalf("stats = %+v, want one commit and one rollback", stats)
	}
}

func TestSetCulledRefreshesDescendants(t *testing.T) {
	x := impl.NewQuadOccluderIndex(testOccluderLimits())
	mustOpenNode(t, x, "root", "", 0)
	mustOpenNode(t, x, "child", "root", 1)
	mustOpenNode(t, x, "grand", "child", 2)
	mustOpenNode(t, x, "sibling", "root", 1)
	if _, err := x.SetCulled("child", true); err != nil {
		t.Fatalf("SetCulled(child, true) failed: %v", err)
	}
	if node, ok := x.Node("grand"); !ok || node.Visible {
		t.Fatalf("grandchild after culling = %+v/%v, want hidden", node, ok)
	}
	visible := x.VisibleNodes()
	if len(visible) != 2 || visible[0] != "root" || visible[1] != "sibling" {
		t.Fatalf("visible nodes = %v, want root and sibling", visible)
	}
	if _, err := x.RefreshVisibility("root"); err != nil {
		t.Fatalf("RefreshVisibility failed: %v", err)
	}
	if visible := x.VisibleNodes(); len(visible) != 2 {
		t.Fatalf("visible nodes after refresh = %v, want the culled subtree still hidden", visible)
	}
	if _, err := x.SetCulled("child", false); err != nil {
		t.Fatalf("SetCulled(child, false) failed: %v", err)
	}
	visible = x.VisibleNodes()
	if len(visible) != 4 || visible[0] != "root" || visible[1] != "child" ||
		visible[2] != "grand" || visible[3] != "sibling" {
		t.Fatalf("visible nodes = %v, want the whole tree in registration order", visible)
	}
}

// Rejection.

func TestOpenRejectsUnknownParentAndDepthJump(t *testing.T) {
	limits := testOccluderLimits()
	limits.MaxDepth = 1
	x := impl.NewQuadOccluderIndex(limits)
	if _, err := x.Open("orphan", "missing", 1); !errors.Is(err, impl.ErrParentMissing) {
		t.Fatalf("unknown parent error = %v, want ErrParentMissing", err)
	}
	mustOpenNode(t, x, "root", "", 0)
	if _, err := x.Open("skip", "root", 2); !errors.Is(err, impl.ErrInvalidArgument) {
		t.Fatalf("depth jump error = %v, want ErrInvalidArgument", err)
	}
	mustOpenNode(t, x, "child", "root", 1)
	if _, err := x.Open("grand", "child", 2); !errors.Is(err, impl.ErrInvalidArgument) {
		t.Fatalf("depth over limit error = %v, want ErrInvalidArgument", err)
	}
	if stats := x.Stats(); stats.Nodes != 2 || stats.Rejections != 3 {
		t.Fatalf("stats = %+v, want two nodes and three rejections", stats)
	}
}

func TestAttachRejectsDuplicateOccluder(t *testing.T) {
	x := impl.NewQuadOccluderIndex(testOccluderLimits())
	mustOpenNode(t, x, "root", "", 0)
	mustAttachOccluder(t, x, "root", "wall-a")
	if _, err := x.Attach("root", "wall-a"); !errors.Is(err, impl.ErrDuplicateOccluder) {
		t.Fatalf("duplicate staged occluder error = %v, want ErrDuplicateOccluder", err)
	}
	if _, err := x.Commit("root"); err != nil {
		t.Fatalf("Commit failed: %v", err)
	}
	if _, err := x.Attach("root", "wall-a"); !errors.Is(err, impl.ErrDuplicateOccluder) {
		t.Fatalf("duplicate sealed occluder error = %v, want ErrDuplicateOccluder", err)
	}
	if count := x.OccluderCount("root"); count != 1 {
		t.Fatalf("occluder count = %d, want 1 after rejected duplicates", count)
	}
	if stats := x.Stats(); stats.Occluders != 1 || stats.Rejections != 2 {
		t.Fatalf("stats = %+v, want one occluder and two rejections", stats)
	}
}

func TestCommitRejectsRetiredNode(t *testing.T) {
	x := impl.NewQuadOccluderIndex(testOccluderLimits())
	if err := x.SetClock(50); err != nil {
		t.Fatalf("SetClock failed: %v", err)
	}
	mustOpenNode(t, x, "root", "", 0)
	mustAttachOccluder(t, x, "root", "wall-a")
	if _, err := x.Commit("root"); err != nil {
		t.Fatalf("first Commit failed: %v", err)
	}
	if _, err := x.Retire("root"); err != nil {
		t.Fatalf("Retire failed: %v", err)
	}
	if _, err := x.Commit("root"); !errors.Is(err, impl.ErrNodeRetired) {
		t.Fatalf("commit after retire error = %v, want ErrNodeRetired", err)
	}
	if _, err := x.Attach("root", "wall-b"); !errors.Is(err, impl.ErrNodeRetired) {
		t.Fatalf("attach after retire error = %v, want ErrNodeRetired", err)
	}
	if _, err := x.Rollback("root"); !errors.Is(err, impl.ErrNodeRetired) {
		t.Fatalf("rollback after retire error = %v, want ErrNodeRetired", err)
	}
	node, ok := x.Node("root")
	if !ok || node.State != impl.NodeRetired || node.RetiredAt != 50 || node.Generation != 1 {
		t.Fatalf("retired node = %+v/%v, want generation 1 stamped at 50", node, ok)
	}
	if retired := x.RetiredNodes(); len(retired) != 1 || retired[0] != "root" {
		t.Fatalf("retired nodes = %v, want only root", retired)
	}
	if stats := x.Stats(); stats.Active != 0 || stats.Retired != 1 || stats.Commits != 1 {
		t.Fatalf("stats = %+v, want one retired node and one commit", stats)
	}
}

func TestRetireRejectsNodeWithChildren(t *testing.T) {
	x := impl.NewQuadOccluderIndex(testOccluderLimits())
	mustOpenNode(t, x, "root", "", 0)
	mustOpenNode(t, x, "child", "root", 1)
	mustOpenNode(t, x, "grand", "child", 2)
	if _, err := x.Retire("root"); !errors.Is(err, impl.ErrNodeHasChildren) {
		t.Fatalf("retire root error = %v, want ErrNodeHasChildren", err)
	}
	if _, err := x.Retire("child"); !errors.Is(err, impl.ErrNodeHasChildren) {
		t.Fatalf("retire child error = %v, want ErrNodeHasChildren", err)
	}
	if _, err := x.Retire("grand"); err != nil {
		t.Fatalf("Retire(grand) failed: %v", err)
	}
	if _, err := x.Retire("child"); err != nil {
		t.Fatalf("Retire(child) failed: %v", err)
	}
	if _, err := x.Retire("root"); err != nil {
		t.Fatalf("Retire(root) failed: %v", err)
	}
	retired := x.RetiredNodes()
	if len(retired) != 3 || retired[0] != "grand" || retired[1] != "child" || retired[2] != "root" {
		t.Fatalf("retired nodes = %v, want grand, child and root in retire order", retired)
	}
	if stats := x.Stats(); stats.Nodes != 3 || stats.Active != 0 || stats.Retired != 3 {
		t.Fatalf("stats = %+v, want three retired nodes and no active node", stats)
	}
}

// Quota.

func TestAttachEnforcesOccluderLimit(t *testing.T) {
	limits := testOccluderLimits()
	limits.MaxOccludersPerNode = 2
	x := impl.NewQuadOccluderIndex(limits)
	mustOpenNode(t, x, "root", "", 0)
	mustAttachOccluder(t, x, "root", "wall-a")
	mustAttachOccluder(t, x, "root", "wall-b")
	if _, err := x.Attach("root", "wall-c"); !errors.Is(err, impl.ErrOccluderLimit) {
		t.Fatalf("attach over limit error = %v, want ErrOccluderLimit", err)
	}
	if _, err := x.Commit("root"); err != nil {
		t.Fatalf("Commit failed: %v", err)
	}
	if _, err := x.Attach("root", "wall-c"); !errors.Is(err, impl.ErrOccluderLimit) {
		t.Fatalf("attach over sealed limit error = %v, want ErrOccluderLimit", err)
	}
	if count := x.OccluderCount("root"); count != 2 {
		t.Fatalf("occluder count = %d, want 2", count)
	}
	if stats := x.Stats(); stats.Occluders != 2 || stats.Rejections != 2 {
		t.Fatalf("stats = %+v, want two occluders and two rejections", stats)
	}
}

func TestOpenEnforcesActiveNodeQuota(t *testing.T) {
	limits := testOccluderLimits()
	limits.MaxActiveNodes = 2
	x := impl.NewQuadOccluderIndex(limits)
	mustOpenNode(t, x, "node-a", "", 0)
	mustOpenNode(t, x, "node-b", "", 0)
	if _, err := x.Open("node-c", "", 0); !errors.Is(err, impl.ErrNodeQuota) {
		t.Fatalf("open over quota error = %v, want ErrNodeQuota", err)
	}
	if _, err := x.Retire("node-a"); err != nil {
		t.Fatalf("Retire failed: %v", err)
	}
	mustOpenNode(t, x, "node-c", "", 0)
	if stats := x.Stats(); stats.Nodes != 3 || stats.Active != 2 || stats.Retired != 1 {
		t.Fatalf("stats = %+v, want three nodes, two active and one retired", stats)
	}
	if _, err := x.Open("node-a", "", 0); !errors.Is(err, impl.ErrNodeExists) {
		t.Fatalf("reopen tombstoned identifier error = %v, want ErrNodeExists", err)
	}
}

// Export.

func TestExportLedgerRestoresNodesAndGenerations(t *testing.T) {
	x := impl.NewQuadOccluderIndex(testOccluderLimits())
	mustOpenNode(t, x, "root", "", 0)
	mustOpenNode(t, x, "child", "root", 1)
	mustAttachOccluder(t, x, "root", "wall-a")
	if _, err := x.Commit("root"); err != nil {
		t.Fatalf("root Commit failed: %v", err)
	}
	mustAttachOccluder(t, x, "child", "wall-b")
	if _, err := x.Commit("child"); err != nil {
		t.Fatalf("child Commit failed: %v", err)
	}
	if _, err := x.SetCulled("child", true); err != nil {
		t.Fatalf("SetCulled failed: %v", err)
	}
	data, err := x.ExportLedger()
	if err != nil {
		t.Fatalf("ExportLedger failed: %v", err)
	}
	restored := impl.NewQuadOccluderIndex(testOccluderLimits())
	if err := restored.LoadLedger(data); err != nil {
		t.Fatalf("LoadLedger failed: %v", err)
	}
	root, ok := restored.Node("root")
	if !ok || root.Occluders != 1 || root.Generation != 1 || !root.Visible {
		t.Fatalf("restored root = %+v/%v, want one sealed occluder in generation 1", root, ok)
	}
	child, ok := restored.Node("child")
	if !ok || child.Generation != 1 || child.Visible {
		t.Fatalf("restored child = %+v/%v, want a hidden node in generation 1", child, ok)
	}
	if visible := restored.VisibleNodes(); len(visible) != 1 || visible[0] != "root" {
		t.Fatalf("visible nodes after restore = %v, want only root", visible)
	}
	if gen := restored.NodeGeneration("child"); gen != 1 {
		t.Fatalf("restored child generation = %d, want 1", gen)
	}
	if restored.Stats() != x.Stats() {
		t.Fatalf("restored stats = %+v, want %+v", restored.Stats(), x.Stats())
	}
	if restored.LedgerGeneration() != x.LedgerGeneration() {
		t.Fatalf("restored ledger generation = %d, want %d", restored.LedgerGeneration(), x.LedgerGeneration())
	}
	mustAttachOccluder(t, restored, "root", "wall-c")
	node, err := restored.Commit("root")
	if err != nil {
		t.Fatalf("Commit after restore failed: %v", err)
	}
	if node.Generation != 2 || node.Occluders != 2 {
		t.Fatalf("node after restore commit = %+v, want two occluders in generation 2", node)
	}
}

// Concurrency.

func TestConcurrentDistinctNodesAreIsolated(t *testing.T) {
	limits := testOccluderLimits()
	limits.MaxActiveNodes = 32
	x := impl.NewQuadOccluderIndex(limits)
	const workers = 8
	var wg sync.WaitGroup
	errs := make([]error, workers)
	wg.Add(workers)
	for i := 0; i < workers; i++ {
		go func(i int) {
			defer wg.Done()
			id := fmt.Sprintf("root-%02d", i)
			if _, err := x.Open(id, "", 0); err != nil {
				errs[i] = err
				return
			}
			if _, err := x.Attach(id, fmt.Sprintf("wall-%02d", i)); err != nil {
				errs[i] = err
				return
			}
			_, errs[i] = x.Commit(id)
		}(i)
	}
	wg.Wait()
	for i, err := range errs {
		if err != nil {
			t.Fatalf("node %d failed: %v", i, err)
		}
	}
	if stats := x.Stats(); stats.Nodes != workers || stats.Commits != workers || stats.Occluders != workers {
		t.Fatalf("stats = %+v, want %d nodes with one commit each", stats, workers)
	}
	for i := 0; i < workers; i++ {
		id := fmt.Sprintf("root-%02d", i)
		node, ok := x.Node(id)
		if !ok || node.Generation != 1 || node.Occluders != 1 || !node.Visible {
			t.Fatalf("node %s = %+v/%v, want one sealed occluder in generation 1", id, node, ok)
		}
	}
}
