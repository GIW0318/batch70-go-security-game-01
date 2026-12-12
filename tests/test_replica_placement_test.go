package task

import (
	"errors"
	"sync"
	"testing"

	impl "gsb/batch70-go-infra-replica-placement-tombstone"
)

func testPlacementLimits() impl.PlacementLimits {
	return impl.PlacementLimits{
		MaxReplicas:             8,
		MaxPlacementsPerReplica: 8,
		MaxReplicaBytes:         1 << 20,
		MaxPendingMoves:         8,
		MaxTombstones:           8,
	}
}

func newTestBook() *impl.ReplicaPlacementBook {
	return impl.NewReplicaPlacementBook(testPlacementLimits())
}

func openReplica(t *testing.T, book *impl.ReplicaPlacementBook, id string, generation uint64, bytes int64) impl.ReplicaView {
	t.Helper()
	view, err := book.Open(id, generation, bytes)
	if err != nil {
		t.Fatalf("Open(%q, %d, %d) failed: %v", id, generation, bytes, err)
	}
	return view
}

func attachPlacement(t *testing.T, book *impl.ReplicaPlacementBook, id, node string, weight int) impl.PlacementView {
	t.Helper()
	view, err := book.Attach(id, node, weight)
	if err != nil {
		t.Fatalf("Attach(%q, %q, %d) failed: %v", id, node, weight, err)
	}
	return view
}

func commitMove(t *testing.T, book *impl.ReplicaPlacementBook, move uint64, id, from, to string, weight int) impl.MoveView {
	t.Helper()
	view, err := book.Commit(move, id, from, to, weight)
	if err != nil {
		t.Fatalf("Commit(%d, %q, %q, %q, %d) failed: %v", move, id, from, to, weight, err)
	}
	return view
}

// Construction.

func TestNewBookStartsEmptyAndOpensReplica(t *testing.T) {
	book := newTestBook()
	if got := len(book.ReplicaIDs()); got != 0 {
		t.Fatalf("len(ReplicaIDs()) = %d, want 0", got)
	}
	if got := book.Generation("replica-a"); got != 0 {
		t.Fatalf("Generation() = %d, want 0 before Open", got)
	}
	view := openReplica(t, book, "replica-a", 1, 1024)
	if view.ID != "replica-a" || view.Generation != 1 || view.Bytes != 1024 || view.Placements != 0 || view.Moves != 0 || view.Retired {
		t.Fatalf("replica view = %+v, want a fresh generation 1 replica of 1024 bytes", view)
	}
	if stored, ok := book.Replica("replica-a"); !ok || stored.Bytes != 1024 || stored.Generation != 1 {
		t.Fatalf("Replica() = %+v/%v, want the registered replica", stored, ok)
	}
	if got := book.Generation("replica-a"); got != 1 {
		t.Fatalf("Generation() = %d, want 1", got)
	}
	if stats := book.Stats(); stats.Replicas != 1 || stats.Placements != 0 || stats.Moves != 0 {
		t.Fatalf("stats = %+v, want one replica without placements", stats)
	}
}

func TestApplyLimitsReplacesAndRejectsInvalid(t *testing.T) {
	book := newTestBook()
	limits := impl.PlacementLimits{
		MaxReplicas:             3,
		MaxPlacementsPerReplica: 2,
		MaxReplicaBytes:         512,
		MaxPendingMoves:         1,
		MaxTombstones:           2,
	}
	applied, err := book.ApplyLimits(limits)
	if err != nil {
		t.Fatalf("ApplyLimits failed: %v", err)
	}
	if applied != limits {
		t.Fatalf("applied limits = %+v, want %+v", applied, limits)
	}
	if got := book.Limits(); got != limits {
		t.Fatalf("Limits() = %+v, want %+v", got, limits)
	}
	cases := []impl.PlacementLimits{
		{MaxReplicas: 0, MaxPlacementsPerReplica: 2, MaxReplicaBytes: 512, MaxPendingMoves: 1, MaxTombstones: 2},
		{MaxReplicas: 3, MaxPlacementsPerReplica: 0, MaxReplicaBytes: 512, MaxPendingMoves: 1, MaxTombstones: 2},
		{MaxReplicas: 3, MaxPlacementsPerReplica: 2, MaxReplicaBytes: 0, MaxPendingMoves: 1, MaxTombstones: 2},
		{MaxReplicas: 3, MaxPlacementsPerReplica: 2, MaxReplicaBytes: 512, MaxPendingMoves: 0, MaxTombstones: 2},
		{MaxReplicas: 3, MaxPlacementsPerReplica: 2, MaxReplicaBytes: 512, MaxPendingMoves: 1, MaxTombstones: 0},
	}
	for i, invalid := range cases {
		if _, err := book.ApplyLimits(invalid); !errors.Is(err, impl.ErrInvalidArgument) {
			t.Fatalf("case %d: ApplyLimits error = %v, want ErrInvalidArgument", i, err)
		}
	}
	if got := book.Limits(); got != limits {
		t.Fatalf("Limits() = %+v, want the accepted bounds", got)
	}
}

// Main lifecycle.

func TestAttachRegistersPlacement(t *testing.T) {
	book := newTestBook()
	openReplica(t, book, "replica-a", 1, 2048)
	first := attachPlacement(t, book, "replica-a", "node-1", 3)
	if first.Replica != "replica-a" || first.Node != "node-1" || first.Weight != 3 || first.Generation != 1 {
		t.Fatalf("placement = %+v, want node-1 with weight 3", first)
	}
	attachPlacement(t, book, "replica-a", "node-2", 5)
	if stored, ok := book.Placement("replica-a", "node-1"); !ok || stored.Weight != 3 {
		t.Fatalf("Placement() = %+v/%v, want the first placement", stored, ok)
	}
	if got := book.PlacementCount("replica-a"); got != 2 {
		t.Fatalf("PlacementCount() = %d, want 2", got)
	}
	nodes := book.PlacementNodes("replica-a")
	if len(nodes) != 2 || nodes[0] != "node-1" || nodes[1] != "node-2" {
		t.Fatalf("PlacementNodes() = %+v, want node-1 then node-2", nodes)
	}
	if placements := book.Placements("replica-a"); len(placements) != 2 {
		t.Fatalf("Placements() = %+v, want two placements", placements)
	}
	if view, ok := book.Replica("replica-a"); !ok || view.Placements != 2 {
		t.Fatalf("Replica() = %+v/%v, want two placements", view, ok)
	}
	if stats := book.Stats(); stats.Placements != 2 {
		t.Fatalf("stats = %+v, want two placements", stats)
	}
}

func TestCommitMoveReplacesPlacement(t *testing.T) {
	book := newTestBook()
	openReplica(t, book, "replica-a", 1, 2048)
	attachPlacement(t, book, "replica-a", "node-1", 3)
	attachPlacement(t, book, "replica-a", "node-2", 5)
	view := commitMove(t, book, 7, "replica-a", "node-1", "node-3", 2)
	if view.Move != 7 || view.Replica != "replica-a" || view.From != "node-1" || view.To != "node-3" || view.Weight != 2 || view.Generation != 1 || view.RolledBack {
		t.Fatalf("move = %+v, want move 7 from node-1 to node-3", view)
	}
	if _, ok := book.Placement("replica-a", "node-1"); ok {
		t.Fatalf("Placement() still reports the source node")
	}
	if stored, ok := book.Placement("replica-a", "node-3"); !ok || stored.Weight != 2 {
		t.Fatalf("Placement() = %+v/%v, want the target placement", stored, ok)
	}
	if got := book.PlacementCount("replica-a"); got != 2 {
		t.Fatalf("PlacementCount() = %d, want 2", got)
	}
	if got := book.Pending("replica-a"); got != 1 {
		t.Fatalf("Pending() = %d, want 1", got)
	}
	if stored, ok := book.Move(7); !ok || stored.To != "node-3" {
		t.Fatalf("Move() = %+v/%v, want move 7", stored, ok)
	}
	if moves := book.Moves("replica-a"); len(moves) != 1 || moves[0].Move != 7 {
		t.Fatalf("Moves() = %+v, want move 7", moves)
	}
	if view, ok := book.Replica("replica-a"); !ok || view.Moves != 1 || view.Placements != 2 {
		t.Fatalf("Replica() = %+v/%v, want one move and two placements", view, ok)
	}
	if stats := book.Stats(); stats.Moves != 1 || stats.Placements != 2 {
		t.Fatalf("stats = %+v, want one move and two placements", stats)
	}
}

func TestRollbackMoveRestoresPlacement(t *testing.T) {
	book := newTestBook()
	openReplica(t, book, "replica-a", 1, 2048)
	attachPlacement(t, book, "replica-a", "node-1", 3)
	attachPlacement(t, book, "replica-a", "node-2", 5)
	commitMove(t, book, 7, "replica-a", "node-1", "node-3", 2)
	if err := book.Rollback(7); err != nil {
		t.Fatalf("Rollback failed: %v", err)
	}
	if stored, ok := book.Move(7); !ok || !stored.RolledBack {
		t.Fatalf("Move() = %+v/%v, want a rolled back move", stored, ok)
	}
	if _, ok := book.Placement("replica-a", "node-3"); ok {
		t.Fatalf("Placement() still reports the target node")
	}
	if stored, ok := book.Placement("replica-a", "node-1"); !ok || stored.Weight != 3 {
		t.Fatalf("Placement() = %+v/%v, want the restored source placement", stored, ok)
	}
	if got := book.PlacementCount("replica-a"); got != 2 {
		t.Fatalf("PlacementCount() = %d, want 2", got)
	}
	if got := book.Pending("replica-a"); got != 0 {
		t.Fatalf("Pending() = %d, want 0 after the rollback", got)
	}
	if stats := book.Stats(); stats.RolledBack != 1 {
		t.Fatalf("stats = %+v, want one rollback", stats)
	}
	if err := book.Rollback(7); !errors.Is(err, impl.ErrMoveState) {
		t.Fatalf("repeated rollback error = %v, want ErrMoveState", err)
	}
	if err := book.Rollback(99); !errors.Is(err, impl.ErrMoveNotFound) {
		t.Fatalf("unknown rollback error = %v, want ErrMoveNotFound", err)
	}
}

func TestRetireWritesTombstoneAndCompacts(t *testing.T) {
	book := newTestBook()
	openReplica(t, book, "replica-a", 1, 1000)
	attachPlacement(t, book, "replica-a", "node-1", 1)
	attachPlacement(t, book, "replica-a", "node-2", 1)
	commitMove(t, book, 1, "replica-a", "node-1", "node-3", 1)
	if err := book.Retire("replica-a"); !errors.Is(err, impl.ErrMovesPending) {
		t.Fatalf("retire with pending moves error = %v, want ErrMovesPending", err)
	}
	if err := book.Rollback(1); err != nil {
		t.Fatalf("Rollback failed: %v", err)
	}
	if err := book.Retire("replica-a"); err != nil {
		t.Fatalf("Retire failed: %v", err)
	}
	if !book.Retired("replica-a") {
		t.Fatalf("Retired() = false, want true")
	}
	if _, ok := book.Replica("replica-a"); ok {
		t.Fatalf("Replica() still reports the retired replica")
	}
	tombstone, ok := book.Tombstone("replica-a")
	if !ok || tombstone.ID != "replica-a" || tombstone.Generation != 1 || tombstone.Placements != 2 || tombstone.Moves != 1 || tombstone.Bytes != 1000 {
		t.Fatalf("Tombstone() = %+v/%v, want two placements, one move and 1000 bytes", tombstone, ok)
	}
	openReplica(t, book, "replica-b", 1, 200)
	if err := book.Retire("replica-b"); err != nil {
		t.Fatalf("Retire failed: %v", err)
	}
	openReplica(t, book, "replica-c", 1, 300)
	if err := book.Retire("replica-c"); err != nil {
		t.Fatalf("Retire failed: %v", err)
	}
	if got := len(book.Tombstones()); got != 3 {
		t.Fatalf("len(Tombstones()) = %d, want 3", got)
	}
	if got := book.CompactTombstones(1); got != 1200 {
		t.Fatalf("CompactTombstones(1) = %d, want 1200 released bytes", got)
	}
	if got := len(book.Tombstones()); got != 1 {
		t.Fatalf("len(Tombstones()) = %d, want 1", got)
	}
	if _, ok := book.Tombstone("replica-c"); !ok {
		t.Fatalf("Tombstone() missing for the newest record")
	}
	pruneBook := newTestBook()
	for _, id := range []string{"replica-x", "replica-y", "replica-z"} {
		openReplica(t, pruneBook, id, 1, 16)
		if err := pruneBook.Retire(id); err != nil {
			t.Fatalf("Retire(%q) failed: %v", id, err)
		}
	}
	if got := pruneBook.PruneTombstones(2); got != 1 {
		t.Fatalf("PruneTombstones(2) = %d, want 1", got)
	}
	if got := len(pruneBook.Tombstones()); got != 2 {
		t.Fatalf("len(Tombstones()) = %d, want 2", got)
	}
	if _, ok := pruneBook.Tombstone("replica-x"); ok {
		t.Fatalf("Tombstone() still reports the pruned replica")
	}
}

// Rejections.

func TestOpenRejectsDuplicateAndInvalidGeneration(t *testing.T) {
	book := newTestBook()
	openReplica(t, book, "replica-a", 1, 512)
	if _, err := book.Open("replica-a", 1, 512); !errors.Is(err, impl.ErrReplicaExists) {
		t.Fatalf("duplicate replica error = %v, want ErrReplicaExists", err)
	}
	if _, err := book.Open("replica-b", 0, 512); !errors.Is(err, impl.ErrInvalidArgument) {
		t.Fatalf("zero generation error = %v, want ErrInvalidArgument", err)
	}
	if _, err := book.Open("replica-b", 1, 0); !errors.Is(err, impl.ErrInvalidArgument) {
		t.Fatalf("zero bytes error = %v, want ErrInvalidArgument", err)
	}
	if _, err := book.Open("replica-b", 1, -1); !errors.Is(err, impl.ErrInvalidArgument) {
		t.Fatalf("negative bytes error = %v, want ErrInvalidArgument", err)
	}
	if _, err := book.Open("", 1, 512); !errors.Is(err, impl.ErrInvalidArgument) {
		t.Fatalf("empty identifier error = %v, want ErrInvalidArgument", err)
	}
	if _, ok := book.Replica("replica-b"); ok {
		t.Fatalf("Replica() reports a replica whose registration was rejected")
	}
}

func TestAttachRejectsDuplicateZeroWeightAndRetired(t *testing.T) {
	book := newTestBook()
	openReplica(t, book, "replica-a", 1, 512)
	attachPlacement(t, book, "replica-a", "node-1", 2)
	if _, err := book.Attach("replica-a", "node-1", 2); !errors.Is(err, impl.ErrPlacementExists) {
		t.Fatalf("duplicate placement error = %v, want ErrPlacementExists", err)
	}
	if _, err := book.Attach("replica-a", "node-2", 0); !errors.Is(err, impl.ErrInvalidArgument) {
		t.Fatalf("zero weight error = %v, want ErrInvalidArgument", err)
	}
	if _, err := book.Attach("replica-missing", "node-1", 1); !errors.Is(err, impl.ErrReplicaNotFound) {
		t.Fatalf("unknown replica error = %v, want ErrReplicaNotFound", err)
	}
	openReplica(t, book, "replica-b", 1, 128)
	if err := book.Retire("replica-b"); err != nil {
		t.Fatalf("Retire failed: %v", err)
	}
	if _, err := book.Attach("replica-b", "node-1", 1); !errors.Is(err, impl.ErrReplicaRetired) {
		t.Fatalf("retired replica error = %v, want ErrReplicaRetired", err)
	}
	if got := book.PlacementCount("replica-a"); got != 1 {
		t.Fatalf("PlacementCount() = %d, want the rejected attaches to leave one placement", got)
	}
}

func TestCommitRejectsDuplicateMoveAndMissingPlacement(t *testing.T) {
	book := newTestBook()
	openReplica(t, book, "replica-a", 1, 1024)
	attachPlacement(t, book, "replica-a", "node-1", 1)
	attachPlacement(t, book, "replica-a", "node-2", 1)
	commitMove(t, book, 5, "replica-a", "node-1", "node-3", 1)
	if _, err := book.Commit(5, "replica-a", "node-2", "node-4", 1); !errors.Is(err, impl.ErrMoveExists) {
		t.Fatalf("duplicate move error = %v, want ErrMoveExists", err)
	}
	if _, err := book.Commit(6, "replica-missing", "node-1", "node-2", 1); !errors.Is(err, impl.ErrReplicaNotFound) {
		t.Fatalf("unknown replica error = %v, want ErrReplicaNotFound", err)
	}
	if _, err := book.Commit(7, "replica-a", "node-9", "node-10", 1); !errors.Is(err, impl.ErrPlacementNotFound) {
		t.Fatalf("missing source placement error = %v, want ErrPlacementNotFound", err)
	}
	if _, err := book.Commit(8, "replica-a", "node-2", "node-2", 1); !errors.Is(err, impl.ErrInvalidArgument) {
		t.Fatalf("same source and target error = %v, want ErrInvalidArgument", err)
	}
	if _, err := book.Commit(9, "replica-a", "node-2", "node-3", 1); !errors.Is(err, impl.ErrPlacementExists) {
		t.Fatalf("occupied target error = %v, want ErrPlacementExists", err)
	}
	if _, err := book.Commit(0, "replica-a", "node-2", "node-4", 1); !errors.Is(err, impl.ErrInvalidArgument) {
		t.Fatalf("zero move identifier error = %v, want ErrInvalidArgument", err)
	}
	openReplica(t, book, "replica-b", 1, 128)
	if err := book.Retire("replica-b"); err != nil {
		t.Fatalf("Retire failed: %v", err)
	}
	if _, err := book.Commit(10, "replica-b", "node-1", "node-2", 1); !errors.Is(err, impl.ErrReplicaRetired) {
		t.Fatalf("retired replica error = %v, want ErrReplicaRetired", err)
	}
	if got := book.Pending("replica-a"); got != 1 {
		t.Fatalf("Pending() = %d, want the rejected commits to leave one move", got)
	}
}

// Quotas.

func TestReplicaQuotaRejectsExtraReplica(t *testing.T) {
	limits := testPlacementLimits()
	limits.MaxReplicas = 2
	book := impl.NewReplicaPlacementBook(limits)
	openReplica(t, book, "replica-a", 1, 128)
	openReplica(t, book, "replica-b", 1, 128)
	if _, err := book.Open("replica-c", 1, 128); !errors.Is(err, impl.ErrReplicaCap) {
		t.Fatalf("replica over capacity error = %v, want ErrReplicaCap", err)
	}
	if got := len(book.ReplicaIDs()); got != 2 {
		t.Fatalf("len(ReplicaIDs()) = %d, want 2", got)
	}
}

func TestPlacementMoveAndBytesQuotaRejectExtra(t *testing.T) {
	limits := testPlacementLimits()
	limits.MaxPlacementsPerReplica = 2
	limits.MaxPendingMoves = 1
	book := impl.NewReplicaPlacementBook(limits)
	openReplica(t, book, "replica-a", 1, 256)
	attachPlacement(t, book, "replica-a", "node-1", 1)
	attachPlacement(t, book, "replica-a", "node-2", 1)
	if _, err := book.Attach("replica-a", "node-3", 1); !errors.Is(err, impl.ErrPlacementCap) {
		t.Fatalf("placement over capacity error = %v, want ErrPlacementCap", err)
	}
	commitMove(t, book, 1, "replica-a", "node-1", "node-3", 1)
	if _, err := book.Commit(2, "replica-a", "node-2", "node-4", 1); !errors.Is(err, impl.ErrMoveCap) {
		t.Fatalf("move over capacity error = %v, want ErrMoveCap", err)
	}
	byteLimits := testPlacementLimits()
	byteLimits.MaxReplicaBytes = 512
	byteBook := impl.NewReplicaPlacementBook(byteLimits)
	if _, err := byteBook.Open("replica-a", 1, 1024); !errors.Is(err, impl.ErrReplicaCap) {
		t.Fatalf("replica bytes over capacity error = %v, want ErrReplicaCap", err)
	}
}

// Export and load.

func TestExportLoadRoundTripRestoresBook(t *testing.T) {
	book := newTestBook()
	openReplica(t, book, "replica-a", 1, 1000)
	attachPlacement(t, book, "replica-a", "node-1", 3)
	attachPlacement(t, book, "replica-a", "node-2", 5)
	commitMove(t, book, 11, "replica-a", "node-1", "node-3", 2)
	openReplica(t, book, "replica-b", 1, 400)
	attachPlacement(t, book, "replica-b", "node-7", 1)
	if err := book.Retire("replica-b"); err != nil {
		t.Fatalf("Retire failed: %v", err)
	}
	snapshot, err := book.ExportLedger()
	if err != nil {
		t.Fatalf("ExportLedger failed: %v", err)
	}
	if got := book.EncodedSize(); got <= 0 {
		t.Fatalf("EncodedSize() = %d, want a positive byte count", got)
	}
	if got := book.CachedBytes(); got <= 0 {
		t.Fatalf("CachedBytes() = %d, want a positive byte count", got)
	}
	restored := impl.NewReplicaPlacementBook(testPlacementLimits())
	if err := restored.LoadLedger(snapshot); err != nil {
		t.Fatalf("LoadLedger failed: %v", err)
	}
	if got := restored.Limits(); got != testPlacementLimits() {
		t.Fatalf("restored Limits() = %+v, want %+v", got, testPlacementLimits())
	}
	if got := restored.Generation("replica-a"); got != 1 {
		t.Fatalf("restored Generation() = %d, want 1", got)
	}
	if got := restored.PlacementCount("replica-a"); got != 2 {
		t.Fatalf("restored PlacementCount() = %d, want 2", got)
	}
	if stored, ok := restored.Placement("replica-a", "node-3"); !ok || stored.Weight != 2 {
		t.Fatalf("restored Placement() = %+v/%v, want the target placement", stored, ok)
	}
	if _, ok := restored.Placement("replica-a", "node-1"); ok {
		t.Fatalf("restored Placement() still reports the moved source node")
	}
	if stored, ok := restored.Move(11); !ok || stored.From != "node-1" || stored.To != "node-3" || stored.RolledBack {
		t.Fatalf("restored Move() = %+v/%v, want move 11", stored, ok)
	}
	if got := restored.Pending("replica-a"); got != 1 {
		t.Fatalf("restored Pending() = %d, want 1", got)
	}
	if tombstones := restored.Tombstones(); len(tombstones) != 1 || tombstones[0] != "replica-b" {
		t.Fatalf("restored Tombstones() = %+v, want [replica-b]", tombstones)
	}
	if tombstone, ok := restored.Tombstone("replica-b"); !ok || tombstone.Placements != 1 || tombstone.Bytes != 400 {
		t.Fatalf("restored Tombstone() = %+v/%v, want one placement and 400 bytes", tombstone, ok)
	}
	if stats := restored.Stats(); stats.Replicas != 1 || stats.Placements != 2 || stats.Moves != 1 || stats.Tombstones != 1 {
		t.Fatalf("restored stats = %+v, want one replica, two placements, one move and one tombstone", stats)
	}
	attachPlacement(t, restored, "replica-a", "node-4", 1)
	if got := restored.PlacementCount("replica-a"); got != 3 {
		t.Fatalf("PlacementCount() after restore and attach = %d, want 3", got)
	}
}

func TestLoadLedgerRejectsMalformedAndKeepsState(t *testing.T) {
	book := newTestBook()
	openReplica(t, book, "replica-a", 1, 800)
	attachPlacement(t, book, "replica-a", "node-1", 2)
	if err := book.LoadLedger(impl.PlacementSnapshot{}); !errors.Is(err, impl.ErrBadSnapshot) {
		t.Fatalf("empty snapshot error = %v, want ErrBadSnapshot", err)
	}
	if view, ok := book.Replica("replica-a"); !ok || view.Placements != 1 {
		t.Fatalf("Replica() after rejected load = %+v/%v, want the original replica", view, ok)
	}
	if got := book.PlacementCount("replica-a"); got != 1 {
		t.Fatalf("PlacementCount() after rejected load = %d, want 1", got)
	}
	if got := len(book.ReplicaIDs()); got != 1 {
		t.Fatalf("len(ReplicaIDs()) after rejected load = %d, want 1", got)
	}
}

// Concurrency.

func TestConcurrentAttachDifferentNodes(t *testing.T) {
	limits := testPlacementLimits()
	limits.MaxPlacementsPerReplica = 16
	book := impl.NewReplicaPlacementBook(limits)
	openReplica(t, book, "replica-a", 1, 100000)
	const workers = 8
	var wg sync.WaitGroup
	errs := make([]error, workers)
	wg.Add(workers)
	for i := 0; i < workers; i++ {
		go func(i int) {
			defer wg.Done()
			_, errs[i] = book.Attach("replica-a", nodeName("source", i), 1)
		}(i)
	}
	wg.Wait()
	for i, err := range errs {
		if err != nil {
			t.Fatalf("placement %d failed: %v", i, err)
		}
	}
	if got := book.PlacementCount("replica-a"); got != workers {
		t.Fatalf("PlacementCount() = %d, want %d", got, workers)
	}
	if nodes := book.PlacementNodes("replica-a"); len(nodes) != workers {
		t.Fatalf("len(PlacementNodes()) = %d, want %d", len(nodes), workers)
	}
	if stats := book.Stats(); stats.Placements != workers {
		t.Fatalf("stats = %+v, want %d placements", stats, workers)
	}
}

func TestConcurrentCommitDifferentMoves(t *testing.T) {
	limits := testPlacementLimits()
	limits.MaxPlacementsPerReplica = 16
	book := impl.NewReplicaPlacementBook(limits)
	openReplica(t, book, "replica-a", 1, 100000)
	const workers = 8
	for i := 0; i < workers; i++ {
		attachPlacement(t, book, "replica-a", nodeName("source", i), 1)
	}
	var wg sync.WaitGroup
	errs := make([]error, workers)
	wg.Add(workers)
	for i := 0; i < workers; i++ {
		go func(i int) {
			defer wg.Done()
			_, errs[i] = book.Commit(uint64(i+1), "replica-a", nodeName("source", i), nodeName("target", i), 1)
		}(i)
	}
	wg.Wait()
	for i, err := range errs {
		if err != nil {
			t.Fatalf("move %d failed: %v", i+1, err)
		}
	}
	if got := book.Pending("replica-a"); got != workers {
		t.Fatalf("Pending() = %d, want %d", got, workers)
	}
	if got := book.PlacementCount("replica-a"); got != workers {
		t.Fatalf("PlacementCount() = %d, want %d", got, workers)
	}
	for i := 0; i < workers; i++ {
		if _, ok := book.Placement("replica-a", nodeName("target", i)); !ok {
			t.Fatalf("target node %d missing after the concurrent moves", i)
		}
		if _, ok := book.Placement("replica-a", nodeName("source", i)); ok {
			t.Fatalf("source node %d still holds a placement after the move", i)
		}
	}
	if stats := book.Stats(); stats.Moves != workers || stats.RolledBack != 0 {
		t.Fatalf("stats = %+v, want %d moves and no rollbacks", stats, workers)
	}
}

func nodeName(prefix string, i int) string {
	return prefix + "-" + string(rune('a'+i))
}
