package task

import (
	"errors"
	"sync"
	"testing"

	impl "gsb/batch70-go-infra-snapshot-chain-generation"
)

func testChainLimits() impl.ChainLimits {
	return impl.ChainLimits{
		MaxSnapshots:          8,
		MaxDepth:              6,
		MaxExtentsPerSnapshot: 4,
		MaxBytesPerSnapshot:   512,
		MaxChainBytes:         2048,
		MaxTombstones:         4,
	}
}

func newTestLedger() *impl.SnapshotChainLedger {
	return impl.NewSnapshotChainLedger(testChainLimits())
}

func openSnapshot(t *testing.T, ledger *impl.SnapshotChainLedger, id, parent string, generation uint64) impl.SnapshotView {
	t.Helper()
	view, err := ledger.Open(id, parent, generation)
	if err != nil {
		t.Fatalf("Open(%q, %q, %d) failed: %v", id, parent, generation, err)
	}
	return view
}

func attachExtent(t *testing.T, ledger *impl.SnapshotChainLedger, id, extent string, bytes int) impl.ExtentView {
	t.Helper()
	view, err := ledger.Attach(id, extent, bytes)
	if err != nil {
		t.Fatalf("Attach(%q, %q, %d) failed: %v", id, extent, bytes, err)
	}
	return view
}

// Construction and limits.

func TestNewLedgerStartsEmptyAndOpensRoot(t *testing.T) {
	ledger := newTestLedger()
	if got := len(ledger.SnapshotIDs()); got != 0 {
		t.Fatalf("len(SnapshotIDs()) = %d, want 0", got)
	}
	if got := ledger.ChainBytes(); got != 0 {
		t.Fatalf("ChainBytes() = %d, want 0", got)
	}
	view := openSnapshot(t, ledger, "snap-root", "", 1)
	if view.ID != "snap-root" || view.Parent != "" || view.Generation != 1 || view.Depth != 1 || view.Extents != 0 || view.Bytes != 0 || view.Sealed || view.Retired {
		t.Fatalf("snapshot view = %+v, want a clean root at generation 1", view)
	}
	if got := ledger.Generation("snap-root"); got != 1 {
		t.Fatalf("Generation() = %d, want 1", got)
	}
	if stored, ok := ledger.Snapshot("snap-root"); !ok || stored.Depth != 1 || stored.Bytes != 0 {
		t.Fatalf("Snapshot() = %+v/%v, want the registered root", stored, ok)
	}
	if stats := ledger.Stats(); stats.Snapshots != 1 || stats.Sealed != 0 || stats.Bytes != 0 {
		t.Fatalf("stats = %+v, want one snapshot without bytes", stats)
	}
}

func TestApplyLimitsReplacesAndReportsLimits(t *testing.T) {
	ledger := newTestLedger()
	limits := impl.ChainLimits{
		MaxSnapshots:          3,
		MaxDepth:              2,
		MaxExtentsPerSnapshot: 2,
		MaxBytesPerSnapshot:   64,
		MaxChainBytes:         128,
		MaxTombstones:         2,
	}
	applied, err := ledger.ApplyLimits(limits)
	if err != nil {
		t.Fatalf("ApplyLimits failed: %v", err)
	}
	if applied != limits {
		t.Fatalf("applied limits = %+v, want %+v", applied, limits)
	}
	if got := ledger.Limits(); got != limits {
		t.Fatalf("Limits() = %+v, want %+v", got, limits)
	}
	openSnapshot(t, ledger, "snap-root", "", 1)
	view := attachExtent(t, ledger, "snap-root", "ext-a", 64)
	if view.Bytes != 64 || view.Generation != 1 {
		t.Fatalf("extent = %+v, want 64 bytes of generation 1", view)
	}
	if got := ledger.Limits(); got != limits {
		t.Fatalf("Limits() after attach = %+v, want the accepted bounds", got)
	}
}

func TestApplyLimitsRejectsInvalidAndKeepsOld(t *testing.T) {
	ledger := newTestLedger()
	cases := []impl.ChainLimits{
		{MaxSnapshots: 0, MaxDepth: 6, MaxExtentsPerSnapshot: 4, MaxBytesPerSnapshot: 512, MaxChainBytes: 2048, MaxTombstones: 4},
		{MaxSnapshots: 8, MaxDepth: 0, MaxExtentsPerSnapshot: 4, MaxBytesPerSnapshot: 512, MaxChainBytes: 2048, MaxTombstones: 4},
		{MaxSnapshots: 8, MaxDepth: 6, MaxExtentsPerSnapshot: 0, MaxBytesPerSnapshot: 512, MaxChainBytes: 2048, MaxTombstones: 4},
		{MaxSnapshots: 8, MaxDepth: 6, MaxExtentsPerSnapshot: 4, MaxBytesPerSnapshot: 0, MaxChainBytes: 2048, MaxTombstones: 4},
		{MaxSnapshots: 8, MaxDepth: 6, MaxExtentsPerSnapshot: 4, MaxBytesPerSnapshot: 512, MaxChainBytes: 0, MaxTombstones: 4},
		{MaxSnapshots: 8, MaxDepth: 6, MaxExtentsPerSnapshot: 4, MaxBytesPerSnapshot: 512, MaxChainBytes: 2048, MaxTombstones: 0},
	}
	for i, invalid := range cases {
		if _, err := ledger.ApplyLimits(invalid); !errors.Is(err, impl.ErrInvalidArgument) {
			t.Fatalf("case %d: ApplyLimits error = %v, want ErrInvalidArgument", i, err)
		}
	}
	if got := ledger.Limits(); got != testChainLimits() {
		t.Fatalf("Limits() = %+v, want the original bounds", got)
	}
}

// Main lifecycle.

func TestOpenRegistersSnapshotUnderParent(t *testing.T) {
	ledger := newTestLedger()
	root := openSnapshot(t, ledger, "snap-root", "", 1)
	if root.Parent != "" || root.Depth != 1 {
		t.Fatalf("root = %+v, want depth 1 without a parent", root)
	}
	child := openSnapshot(t, ledger, "snap-child", "snap-root", 2)
	if child.Parent != "snap-root" || child.Depth != 2 || child.Generation != 2 {
		t.Fatalf("child = %+v, want generation 2 under the root", child)
	}
	grand := openSnapshot(t, ledger, "snap-grand", "snap-child", 3)
	if grand.Depth != 3 || grand.Generation != 3 {
		t.Fatalf("grandchild = %+v, want generation 3 at depth 3", grand)
	}
	lineage := ledger.Lineage("snap-grand")
	if len(lineage) != 3 || lineage[0] != "snap-root" || lineage[1] != "snap-child" || lineage[2] != "snap-grand" {
		t.Fatalf("Lineage() = %+v, want root, child, grandchild", lineage)
	}
	children := ledger.Children("snap-root")
	if len(children) != 1 || children[0] != "snap-child" {
		t.Fatalf("Children(root) = %+v, want [snap-child]", children)
	}
	if got := ledger.Generation("snap-grand"); got != 3 {
		t.Fatalf("Generation() = %d, want 3", got)
	}
	if stats := ledger.Stats(); stats.Snapshots != 3 || stats.Sealed != 0 {
		t.Fatalf("stats = %+v, want three open snapshots", stats)
	}
}

func TestAttachAddsExtentAndChargesBytes(t *testing.T) {
	ledger := newTestLedger()
	openSnapshot(t, ledger, "snap-root", "", 1)
	view := attachExtent(t, ledger, "snap-root", "ext-a", 100)
	if view.Snapshot != "snap-root" || view.Extent != "ext-a" || view.Bytes != 100 || view.Generation != 1 {
		t.Fatalf("extent = %+v, want ext-a with 100 bytes", view)
	}
	attachExtent(t, ledger, "snap-root", "ext-b", 40)
	stored, ok := ledger.Extent("snap-root", "ext-a")
	if !ok || stored.Bytes != 100 {
		t.Fatalf("Extent() = %+v/%v, want the hundred byte extent", stored, ok)
	}
	if got := ledger.ExtentCount("snap-root"); got != 2 {
		t.Fatalf("ExtentCount() = %d, want 2", got)
	}
	if extents := ledger.Extents("snap-root"); len(extents) != 2 || extents[1].Extent != "ext-b" {
		t.Fatalf("Extents() = %+v, want ext-a and ext-b", extents)
	}
	snapshotView, ok := ledger.Snapshot("snap-root")
	if !ok || snapshotView.Bytes != 140 || snapshotView.Extents != 2 || snapshotView.Sealed {
		t.Fatalf("Snapshot() = %+v/%v, want 140 bytes over two extents", snapshotView, ok)
	}
	if got := ledger.ChainBytes(); got != 0 {
		t.Fatalf("ChainBytes() = %d, want 0 before the seal", got)
	}
	if stats := ledger.Stats(); stats.Bytes != 140 || stats.Extents != 2 {
		t.Fatalf("stats = %+v, want 140 bytes over two extents", stats)
	}
}

func TestCommitSealsSnapshotAndChargesChain(t *testing.T) {
	ledger := newTestLedger()
	openSnapshot(t, ledger, "snap-root", "", 1)
	attachExtent(t, ledger, "snap-root", "ext-a", 120)
	sealed, err := ledger.Commit("snap-root")
	if err != nil {
		t.Fatalf("Commit failed: %v", err)
	}
	if !sealed.Sealed || sealed.Bytes != 120 || sealed.Generation != 1 {
		t.Fatalf("sealed view = %+v, want 120 sealed bytes of generation 1", sealed)
	}
	if !ledger.Sealed("snap-root") {
		t.Fatalf("Sealed() = false, want true")
	}
	if got := ledger.ChainBytes(); got != 120 {
		t.Fatalf("ChainBytes() = %d, want 120", got)
	}
	if stats := ledger.Stats(); stats.Sealed != 1 || stats.Bytes != 120 {
		t.Fatalf("stats = %+v, want one sealed snapshot holding 120 bytes", stats)
	}
	if _, err := ledger.Attach("snap-root", "ext-b", 10); !errors.Is(err, impl.ErrSnapshotSealed) {
		t.Fatalf("attach after seal error = %v, want ErrSnapshotSealed", err)
	}
}

func TestRollbackDiscardsOpenSnapshot(t *testing.T) {
	ledger := newTestLedger()
	openSnapshot(t, ledger, "snap-root", "", 1)
	openSnapshot(t, ledger, "snap-child", "snap-root", 2)
	if err := ledger.Rollback("snap-root"); !errors.Is(err, impl.ErrSnapshotBusy) {
		t.Fatalf("rollback with a child error = %v, want ErrSnapshotBusy", err)
	}
	if err := ledger.Rollback("snap-child"); err != nil {
		t.Fatalf("Rollback(child) failed: %v", err)
	}
	if _, ok := ledger.Snapshot("snap-child"); ok {
		t.Fatalf("Snapshot() still reports the rolled back child")
	}
	if children := ledger.Children("snap-root"); len(children) != 0 {
		t.Fatalf("Children(root) = %+v, want the child link removed", children)
	}
	attachExtent(t, ledger, "snap-root", "ext-a", 80)
	if err := ledger.Rollback("snap-root"); err != nil {
		t.Fatalf("Rollback(root) failed: %v", err)
	}
	if got := len(ledger.SnapshotIDs()); got != 0 {
		t.Fatalf("len(SnapshotIDs()) = %d, want 0", got)
	}
	if got := ledger.ChainBytes(); got != 0 {
		t.Fatalf("ChainBytes() = %d, want 0", got)
	}
	if stats := ledger.Stats(); stats.RolledBack != 2 || stats.Snapshots != 0 {
		t.Fatalf("stats = %+v, want two rollbacks and no snapshots", stats)
	}
}

// Rejections.

func TestOpenRejectsDuplicateAndStaleGeneration(t *testing.T) {
	ledger := newTestLedger()
	openSnapshot(t, ledger, "snap-root", "", 1)
	if _, err := ledger.Open("snap-root", "", 1); !errors.Is(err, impl.ErrSnapshotExists) {
		t.Fatalf("duplicate snapshot error = %v, want ErrSnapshotExists", err)
	}
	if _, err := ledger.Open("snap-zero", "", 0); !errors.Is(err, impl.ErrInvalidArgument) {
		t.Fatalf("zero generation error = %v, want ErrInvalidArgument", err)
	}
	if _, err := ledger.Open("snap-child", "snap-root", 1); !errors.Is(err, impl.ErrStaleGeneration) {
		t.Fatalf("stale generation error = %v, want ErrStaleGeneration", err)
	}
	child := openSnapshot(t, ledger, "snap-child", "snap-root", 2)
	if child.Parent != "snap-root" || child.Generation != 2 {
		t.Fatalf("child = %+v, want generation 2 under the root", child)
	}
	if _, err := ledger.Open("snap-child", "snap-root", 2); !errors.Is(err, impl.ErrSnapshotExists) {
		t.Fatalf("duplicate child error = %v, want ErrSnapshotExists", err)
	}
}

func TestOpenRejectsUnknownParentAndDeepChain(t *testing.T) {
	ledger := newTestLedger()
	if _, err := ledger.Open("snap-orphan", "snap-missing", 1); !errors.Is(err, impl.ErrSnapshotNotFound) {
		t.Fatalf("unknown parent error = %v, want ErrSnapshotNotFound", err)
	}
	limits := testChainLimits()
	limits.MaxDepth = 3
	deep := impl.NewSnapshotChainLedger(limits)
	openSnapshot(t, deep, "snap-a", "", 1)
	openSnapshot(t, deep, "snap-b", "snap-a", 2)
	openSnapshot(t, deep, "snap-c", "snap-b", 3)
	if _, err := deep.Open("snap-d", "snap-c", 4); !errors.Is(err, impl.ErrChainDepth) {
		t.Fatalf("over depth error = %v, want ErrChainDepth", err)
	}
	if got := len(deep.SnapshotIDs()); got != 3 {
		t.Fatalf("len(SnapshotIDs()) = %d, want 3", got)
	}
}

func TestAttachRejectsDuplicateUnknownAndZeroBytes(t *testing.T) {
	ledger := newTestLedger()
	openSnapshot(t, ledger, "snap-root", "", 1)
	if _, err := ledger.Attach("snap-missing", "ext-a", 10); !errors.Is(err, impl.ErrSnapshotNotFound) {
		t.Fatalf("unknown snapshot error = %v, want ErrSnapshotNotFound", err)
	}
	if _, err := ledger.Attach("snap-root", "ext-a", 0); !errors.Is(err, impl.ErrInvalidArgument) {
		t.Fatalf("zero bytes error = %v, want ErrInvalidArgument", err)
	}
	if _, err := ledger.Attach("snap-root", "ext-a", -5); !errors.Is(err, impl.ErrInvalidArgument) {
		t.Fatalf("negative bytes error = %v, want ErrInvalidArgument", err)
	}
	attachExtent(t, ledger, "snap-root", "ext-a", 10)
	if _, err := ledger.Attach("snap-root", "ext-a", 10); !errors.Is(err, impl.ErrExtentExists) {
		t.Fatalf("duplicate extent error = %v, want ErrExtentExists", err)
	}
	if _, err := ledger.Attach("snap-root", "ext-b", 900); !errors.Is(err, impl.ErrExtentTooLarge) {
		t.Fatalf("oversize extent error = %v, want ErrExtentTooLarge", err)
	}
	if got := ledger.ExtentCount("snap-root"); got != 1 {
		t.Fatalf("ExtentCount() = %d, want 1", got)
	}
	if view, ok := ledger.Snapshot("snap-root"); !ok || view.Bytes != 10 {
		t.Fatalf("Snapshot() = %+v/%v, want ten bytes after the rejections", view, ok)
	}
}

func TestCommitRejectsSealedAndEmpty(t *testing.T) {
	ledger := newTestLedger()
	openSnapshot(t, ledger, "snap-root", "", 1)
	if _, err := ledger.Commit("snap-root"); !errors.Is(err, impl.ErrSnapshotEmpty) {
		t.Fatalf("empty commit error = %v, want ErrSnapshotEmpty", err)
	}
	attachExtent(t, ledger, "snap-root", "ext-a", 40)
	if _, err := ledger.Commit("snap-root"); err != nil {
		t.Fatalf("Commit failed: %v", err)
	}
	if _, err := ledger.Commit("snap-root"); !errors.Is(err, impl.ErrSnapshotSealed) {
		t.Fatalf("repeated commit error = %v, want ErrSnapshotSealed", err)
	}
	if err := ledger.Rollback("snap-root"); !errors.Is(err, impl.ErrSnapshotSealed) {
		t.Fatalf("rollback of a sealed snapshot error = %v, want ErrSnapshotSealed", err)
	}
	if err := ledger.Retire("snap-root"); err != nil {
		t.Fatalf("Retire failed: %v", err)
	}
	if _, err := ledger.Commit("snap-root"); !errors.Is(err, impl.ErrSnapshotRetired) {
		t.Fatalf("commit after retire error = %v, want ErrSnapshotRetired", err)
	}
	if _, err := ledger.Attach("snap-root", "ext-b", 10); !errors.Is(err, impl.ErrSnapshotRetired) {
		t.Fatalf("attach after retire error = %v, want ErrSnapshotRetired", err)
	}
	if got := ledger.ChainBytes(); got != 0 {
		t.Fatalf("ChainBytes() = %d, want 0 after the retirement", got)
	}
}

// Quotas.

func TestSnapshotQuotaRejectsExtraSnapshot(t *testing.T) {
	limits := testChainLimits()
	limits.MaxSnapshots = 2
	ledger := impl.NewSnapshotChainLedger(limits)
	openSnapshot(t, ledger, "snap-a", "", 1)
	openSnapshot(t, ledger, "snap-b", "", 1)
	if _, err := ledger.Open("snap-c", "", 1); !errors.Is(err, impl.ErrSnapshotCap) {
		t.Fatalf("snapshot over capacity error = %v, want ErrSnapshotCap", err)
	}
	if got := len(ledger.SnapshotIDs()); got != 2 {
		t.Fatalf("len(SnapshotIDs()) = %d, want 2", got)
	}
	if err := ledger.Retire("snap-a"); err != nil {
		t.Fatalf("Retire failed: %v", err)
	}
	openSnapshot(t, ledger, "snap-c", "", 1)
	if got := len(ledger.SnapshotIDs()); got != 2 {
		t.Fatalf("len(SnapshotIDs()) = %d, want 2 after a retirement", got)
	}
}

func TestExtentCountBytesAndChainQuotasReject(t *testing.T) {
	countLimits := testChainLimits()
	countLimits.MaxExtentsPerSnapshot = 2
	countLedger := impl.NewSnapshotChainLedger(countLimits)
	openSnapshot(t, countLedger, "snap-root", "", 1)
	attachExtent(t, countLedger, "snap-root", "ext-a", 10)
	attachExtent(t, countLedger, "snap-root", "ext-b", 10)
	if _, err := countLedger.Attach("snap-root", "ext-c", 10); !errors.Is(err, impl.ErrExtentCap) {
		t.Fatalf("extent count error = %v, want ErrExtentCap", err)
	}

	byteLimits := testChainLimits()
	byteLimits.MaxExtentsPerSnapshot = 3
	byteLimits.MaxBytesPerSnapshot = 100
	byteLedger := impl.NewSnapshotChainLedger(byteLimits)
	openSnapshot(t, byteLedger, "snap-root", "", 1)
	attachExtent(t, byteLedger, "snap-root", "ext-a", 60)
	if _, err := byteLedger.Attach("snap-root", "ext-b", 50); !errors.Is(err, impl.ErrExtentCap) {
		t.Fatalf("snapshot byte error = %v, want ErrExtentCap", err)
	}

	chainLimits := testChainLimits()
	chainLimits.MaxChainBytes = 100
	chainLedger := impl.NewSnapshotChainLedger(chainLimits)
	openSnapshot(t, chainLedger, "snap-a", "", 1)
	attachExtent(t, chainLedger, "snap-a", "ext-a", 60)
	if _, err := chainLedger.Commit("snap-a"); err != nil {
		t.Fatalf("Commit(a) failed: %v", err)
	}
	openSnapshot(t, chainLedger, "snap-b", "", 1)
	attachExtent(t, chainLedger, "snap-b", "ext-b", 60)
	if _, err := chainLedger.Commit("snap-b"); !errors.Is(err, impl.ErrChainBytes) {
		t.Fatalf("chain byte error = %v, want ErrChainBytes", err)
	}
	if chainLedger.Sealed("snap-b") {
		t.Fatalf("Sealed() = true after a rejected commit")
	}
	if got := chainLedger.ChainBytes(); got != 60 {
		t.Fatalf("ChainBytes() = %d, want 60", got)
	}
}

func TestTombstoneQuotaRejectsRetire(t *testing.T) {
	limits := testChainLimits()
	limits.MaxTombstones = 1
	ledger := impl.NewSnapshotChainLedger(limits)
	openSnapshot(t, ledger, "snap-a", "", 1)
	openSnapshot(t, ledger, "snap-b", "", 1)
	if err := ledger.Retire("snap-a"); err != nil {
		t.Fatalf("Retire(a) failed: %v", err)
	}
	if err := ledger.Retire("snap-b"); !errors.Is(err, impl.ErrTombstoneCap) {
		t.Fatalf("tombstone over capacity error = %v, want ErrTombstoneCap", err)
	}
	if ledger.Retired("snap-b") {
		t.Fatalf("Retired(b) = true after a rejected retire")
	}
	if got := ledger.PruneTombstones(0); got != 1 {
		t.Fatalf("PruneTombstones(0) = %d, want 1", got)
	}
	if err := ledger.Retire("snap-b"); err != nil {
		t.Fatalf("Retire(b) after pruning failed: %v", err)
	}
}

// Retirement.

func TestRetireWritesTombstoneAndPrune(t *testing.T) {
	ledger := newTestLedger()
	openSnapshot(t, ledger, "snap-root", "", 1)
	openSnapshot(t, ledger, "snap-child", "snap-root", 2)
	if err := ledger.Retire("snap-root"); !errors.Is(err, impl.ErrSnapshotBusy) {
		t.Fatalf("retire with a child error = %v, want ErrSnapshotBusy", err)
	}
	attachExtent(t, ledger, "snap-child", "ext-a", 30)
	if _, err := ledger.Commit("snap-child"); err != nil {
		t.Fatalf("Commit(child) failed: %v", err)
	}
	if err := ledger.Retire("snap-child"); err != nil {
		t.Fatalf("Retire(child) failed: %v", err)
	}
	tombstone, ok := ledger.Tombstone("snap-child")
	if !ok || tombstone.ID != "snap-child" || tombstone.Generation != 2 || tombstone.Depth != 2 || tombstone.Extents != 1 || tombstone.Bytes != 30 {
		t.Fatalf("Tombstone() = %+v/%v, want the sealed child record", tombstone, ok)
	}
	if err := ledger.Retire("snap-child"); !errors.Is(err, impl.ErrSnapshotRetired) {
		t.Fatalf("repeated retire error = %v, want ErrSnapshotRetired", err)
	}
	if err := ledger.Retire("snap-missing"); !errors.Is(err, impl.ErrSnapshotNotFound) {
		t.Fatalf("unknown retire error = %v, want ErrSnapshotNotFound", err)
	}
	if err := ledger.Retire("snap-root"); err != nil {
		t.Fatalf("Retire(root) failed: %v", err)
	}
	if tombstones := ledger.Tombstones(); len(tombstones) != 2 || tombstones[0] != "snap-child" || tombstones[1] != "snap-root" {
		t.Fatalf("Tombstones() = %+v, want the child then the root", tombstones)
	}
	if got := ledger.ChainBytes(); got != 0 {
		t.Fatalf("ChainBytes() = %d, want 0 after both retirements", got)
	}
	if got := ledger.PruneTombstones(1); got != 1 {
		t.Fatalf("PruneTombstones(1) = %d, want 1", got)
	}
	if _, ok := ledger.Tombstone("snap-child"); ok {
		t.Fatalf("Tombstone() still reports the pruned child")
	}
	if ledger.Retired("snap-child") {
		t.Fatalf("Retired() = true after the tombstone was pruned")
	}
}

// Export and load.

func TestExportLoadRoundTripRestoresLedger(t *testing.T) {
	ledger := newTestLedger()
	openSnapshot(t, ledger, "snap-root", "", 1)
	attachExtent(t, ledger, "snap-root", "ext-a", 100)
	if _, err := ledger.Commit("snap-root"); err != nil {
		t.Fatalf("Commit(root) failed: %v", err)
	}
	openSnapshot(t, ledger, "snap-child", "snap-root", 2)
	attachExtent(t, ledger, "snap-child", "ext-b", 50)
	if _, err := ledger.Commit("snap-child"); err != nil {
		t.Fatalf("Commit(child) failed: %v", err)
	}
	openSnapshot(t, ledger, "snap-grand", "snap-child", 3)
	attachExtent(t, ledger, "snap-grand", "ext-c", 20)
	if err := ledger.Retire("snap-grand"); err != nil {
		t.Fatalf("Retire(grand) failed: %v", err)
	}
	snapshot, err := ledger.ExportLedger()
	if err != nil {
		t.Fatalf("ExportLedger failed: %v", err)
	}
	if got := ledger.EncodedSize(); got <= 0 {
		t.Fatalf("EncodedSize() = %d, want a positive byte count", got)
	}
	if got := ledger.CachedBytes(); got <= 0 {
		t.Fatalf("CachedBytes() = %d, want a positive byte count", got)
	}
	restored := impl.NewSnapshotChainLedger(testChainLimits())
	if err := restored.LoadLedger(snapshot); err != nil {
		t.Fatalf("LoadLedger failed: %v", err)
	}
	if got := restored.Limits(); got != testChainLimits() {
		t.Fatalf("restored Limits() = %+v, want %+v", got, testChainLimits())
	}
	if got := restored.Generation("snap-child"); got != 2 {
		t.Fatalf("restored Generation() = %d, want 2", got)
	}
	child, ok := restored.Snapshot("snap-child")
	if !ok || child.Parent != "snap-root" || child.Depth != 2 || child.Bytes != 50 || !child.Sealed {
		t.Fatalf("restored child = %+v/%v, want the sealed generation 2 snapshot", child, ok)
	}
	if got := restored.ChainBytes(); got != 150 {
		t.Fatalf("restored ChainBytes() = %d, want 150", got)
	}
	if extent, ok := restored.Extent("snap-root", "ext-a"); !ok || extent.Bytes != 100 {
		t.Fatalf("restored Extent() = %+v/%v, want the hundred byte extent", extent, ok)
	}
	if children := restored.Children("snap-root"); len(children) != 1 || children[0] != "snap-child" {
		t.Fatalf("restored Children(root) = %+v, want [snap-child]", children)
	}
	if tombstones := restored.Tombstones(); len(tombstones) != 1 || tombstones[0] != "snap-grand" {
		t.Fatalf("restored Tombstones() = %+v, want [snap-grand]", tombstones)
	}
	if stats := restored.Stats(); stats.Bytes != 150 || stats.Sealed != 2 || stats.Tombstones != 1 {
		t.Fatalf("restored stats = %+v, want 150 bytes, two seals and one tombstone", stats)
	}
	openSnapshot(t, restored, "snap-leaf", "snap-child", 3)
	attachExtent(t, restored, "snap-leaf", "ext-d", 10)
	if _, err := restored.Commit("snap-leaf"); err != nil {
		t.Fatalf("Commit(leaf) after restore failed: %v", err)
	}
	if got := restored.ChainBytes(); got != 160 {
		t.Fatalf("ChainBytes() after restore and commit = %d, want 160", got)
	}
}

func TestLoadLedgerRejectsMalformedAndKeepsState(t *testing.T) {
	ledger := newTestLedger()
	openSnapshot(t, ledger, "snap-root", "", 1)
	attachExtent(t, ledger, "snap-root", "ext-a", 30)
	if _, err := ledger.Commit("snap-root"); err != nil {
		t.Fatalf("Commit failed: %v", err)
	}
	if err := ledger.LoadLedger(impl.ChainSnapshot{}); !errors.Is(err, impl.ErrBadSnapshot) {
		t.Fatalf("empty snapshot error = %v, want ErrBadSnapshot", err)
	}
	if got := ledger.ChainBytes(); got != 30 {
		t.Fatalf("ChainBytes() after rejected load = %d, want 30", got)
	}
	if _, ok := ledger.Extent("snap-root", "ext-a"); !ok {
		t.Fatalf("Extent() missing after rejected load")
	}
	if view, ok := ledger.Snapshot("snap-root"); !ok || !view.Sealed {
		t.Fatalf("Snapshot() = %+v/%v, want the sealed root after rejected load", view, ok)
	}
	if got := len(ledger.SnapshotIDs()); got != 1 {
		t.Fatalf("len(SnapshotIDs()) after rejected load = %d, want 1", got)
	}
}

// Concurrency.

func TestConcurrentOpenDifferentChains(t *testing.T) {
	ledger := newTestLedger()
	const workers = 8
	var wg sync.WaitGroup
	errs := make([]error, workers)
	wg.Add(workers)
	for i := 0; i < workers; i++ {
		go func(i int) {
			defer wg.Done()
			_, errs[i] = ledger.Open(snapshotID(i), "", 1)
		}(i)
	}
	wg.Wait()
	for i, err := range errs {
		if err != nil {
			t.Fatalf("snapshot %d failed: %v", i, err)
		}
	}
	if got := len(ledger.SnapshotIDs()); got != workers {
		t.Fatalf("len(SnapshotIDs()) = %d, want %d", got, workers)
	}
	if stats := ledger.Stats(); stats.Snapshots != workers || stats.Sealed != 0 {
		t.Fatalf("stats = %+v, want %d open snapshots", stats, workers)
	}
	for i := 0; i < workers; i++ {
		if view, ok := ledger.Snapshot(snapshotID(i)); !ok || view.Depth != 1 || view.Generation != 1 {
			t.Fatalf("Snapshot(%q) = %+v/%v, want a root at generation 1", snapshotID(i), view, ok)
		}
	}
}

func snapshotID(i int) string {
	return "snap-" + string(rune('a'+i))
}
