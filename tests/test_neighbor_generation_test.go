package task

import (
	"errors"
	"testing"

	impl "gsb/batch70-go-infra-neighbor-table-generation"
)

// Generation, tombstone, export and load.

func TestOpenNextGenerationRetiresNeighbors(t *testing.T) {
	book := newTestBook()
	openTable(t, book, "table-a", 1)
	attachPeer(t, book, "table-a", "peer-1", 2)
	advancePeer(t, book, "table-a", "peer-1", 0)
	next := openTable(t, book, "table-a", 2)
	if next.Generation != 2 || next.Neighbors != 0 || next.Versions != 0 {
		t.Fatalf("table view = %+v, want a fresh second generation", next)
	}
	if _, ok := book.Neighbor("table-a", "peer-1"); ok {
		t.Fatalf("Neighbor() still reports a peer of the old generation")
	}
	if got := book.Generation("table-a"); got != 2 {
		t.Fatalf("Generation() = %d, want 2", got)
	}
	tombstone, ok := book.Tombstone("table-a")
	if !ok || tombstone.Generation != 1 || tombstone.Neighbors != 1 || tombstone.Versions != 1 {
		t.Fatalf("Tombstone() = %+v/%v, want the retired first generation", tombstone, ok)
	}
	if stats := book.Stats(); stats.Tombstones != 1 {
		t.Fatalf("stats = %+v, want one generation tombstone", stats)
	}
	attachPeer(t, book, "table-a", "peer-2", 3)
	renewed := advancePeer(t, book, "table-a", "peer-2", 0)
	if renewed.Version != 1 || renewed.Generation != 2 {
		t.Fatalf("renewed neighbor = %+v, want version 1 in generation 2", renewed)
	}
}

func TestRetireWritesTombstoneAndPrune(t *testing.T) {
	book := newTestBook()
	openTable(t, book, "table-a", 1)
	attachPeer(t, book, "table-a", "peer-1", 2)
	advancePeer(t, book, "table-a", "peer-1", 0)
	if err := book.Retire("table-a"); !errors.Is(err, impl.ErrTableBusy) {
		t.Fatalf("retire with a live version error = %v, want ErrTableBusy", err)
	}
	if err := book.Rollback("table-a", "peer-1"); err != nil {
		t.Fatalf("Rollback failed: %v", err)
	}
	if err := book.Retire("table-a"); err != nil {
		t.Fatalf("Retire failed: %v", err)
	}
	if !book.Retired("table-a") {
		t.Fatalf("Retired() = false, want true")
	}
	if view, ok := book.Table("table-a"); !ok || !view.Retired {
		t.Fatalf("Table() = %+v/%v, want a retired table", view, ok)
	}
	tombstone, ok := book.Tombstone("table-a")
	if !ok || tombstone.ID != "table-a" || tombstone.Generation != 1 || tombstone.Neighbors != 1 || tombstone.Versions != 0 {
		t.Fatalf("Tombstone() = %+v/%v, want a clean tombstone of generation 1", tombstone, ok)
	}
	if _, err := book.Commit("table-a", "peer-1", 0); !errors.Is(err, impl.ErrTableRetired) {
		t.Fatalf("commit after retire error = %v, want ErrTableRetired", err)
	}
	if err := book.Retire("table-a"); !errors.Is(err, impl.ErrTableRetired) {
		t.Fatalf("second retire error = %v, want ErrTableRetired", err)
	}
	for _, id := range []string{"table-b", "table-c"} {
		openTable(t, book, id, 1)
		if err := book.Retire(id); err != nil {
			t.Fatalf("Retire(%q) failed: %v", id, err)
		}
	}
	if got := len(book.Tombstones()); got != 3 {
		t.Fatalf("len(Tombstones()) = %d, want 3", got)
	}
	if got := book.PruneTombstones(2); got != 1 {
		t.Fatalf("PruneTombstones(2) = %d, want 1", got)
	}
	if got := len(book.Tombstones()); got != 2 {
		t.Fatalf("len(Tombstones()) = %d, want 2", got)
	}
	if _, ok := book.Tombstone("table-a"); ok {
		t.Fatalf("Tombstone() still reports the pruned table")
	}
	if got := book.PruneTombstones(0); got != 2 {
		t.Fatalf("PruneTombstones(0) = %d, want 2", got)
	}
	if got := len(book.Tombstones()); got != 0 {
		t.Fatalf("len(Tombstones()) = %d, want 0", got)
	}
}

func TestExportLoadRoundTripRestoresBook(t *testing.T) {
	book := newTestBook()
	openTable(t, book, "table-a", 1)
	attachPeer(t, book, "table-a", "peer-1", 2)
	advancePeer(t, book, "table-a", "peer-1", 0)
	advancePeer(t, book, "table-a", "peer-1", 1)
	attachPeer(t, book, "table-a", "peer-2", 9)
	openTable(t, book, "table-b", 1)
	attachPeer(t, book, "table-b", "peer-3", 4)
	advancePeer(t, book, "table-b", "peer-3", 0)
	openTable(t, book, "table-b", 2)
	openTable(t, book, "table-c", 1)
	if err := book.Retire("table-c"); err != nil {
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
	restored := impl.NewNeighborTableBook(testNeighborLimits())
	if err := restored.LoadLedger(snapshot); err != nil {
		t.Fatalf("LoadLedger failed: %v", err)
	}
	if got := restored.Limits(); got != testNeighborLimits() {
		t.Fatalf("restored Limits() = %+v, want %+v", got, testNeighborLimits())
	}
	if got := restored.Generation("table-a"); got != 1 {
		t.Fatalf("restored Generation() = %d, want 1", got)
	}
	if got := restored.NeighborVersion("table-a", "peer-1"); got != 2 {
		t.Fatalf("restored NeighborVersion() = %d, want 2", got)
	}
	if neighbor, ok := restored.Neighbor("table-a", "peer-2"); !ok || neighbor.Cost != 9 || neighbor.Version != 0 {
		t.Fatalf("restored Neighbor() = %+v/%v, want the untouched peer-2", neighbor, ok)
	}
	if neighbors := restored.Neighbors("table-a"); len(neighbors) != 2 {
		t.Fatalf("restored Neighbors() = %+v, want two peers", neighbors)
	}
	if tombstone, ok := restored.Tombstone("table-b"); !ok || tombstone.Generation != 1 || tombstone.Versions != 1 {
		t.Fatalf("restored Tombstone() = %+v/%v, want the first generation of table-b", tombstone, ok)
	}
	if tombstones := restored.Tombstones(); len(tombstones) != 2 {
		t.Fatalf("restored Tombstones() = %+v, want two records", tombstones)
	}
	if stats := restored.Stats(); stats.Versions != 3 || stats.Tombstones != 2 {
		t.Fatalf("restored stats = %+v, want three advances and two tombstones", stats)
	}
	advancePeer(t, restored, "table-a", "peer-2", 0)
	if got := restored.NeighborVersion("table-a", "peer-2"); got != 1 {
		t.Fatalf("NeighborVersion() after restore and commit = %d, want 1", got)
	}
}

func TestLoadLedgerRejectsMalformedAndKeepsState(t *testing.T) {
	book := newTestBook()
	openTable(t, book, "table-a", 1)
	attachPeer(t, book, "table-a", "peer-1", 3)
	advancePeer(t, book, "table-a", "peer-1", 0)
	if err := book.LoadLedger(impl.NeighborSnapshot{}); !errors.Is(err, impl.ErrBadSnapshot) {
		t.Fatalf("empty snapshot error = %v, want ErrBadSnapshot", err)
	}
	if got := book.Generation("table-a"); got != 1 {
		t.Fatalf("Generation() after rejected load = %d, want 1", got)
	}
	if got := book.NeighborVersion("table-a", "peer-1"); got != 1 {
		t.Fatalf("NeighborVersion() after rejected load = %d, want 1", got)
	}
	if neighbors := book.Neighbors("table-a"); len(neighbors) != 1 {
		t.Fatalf("Neighbors() after rejected load = %+v, want one peer", neighbors)
	}
	if ids := book.TableIDs(); len(ids) != 1 {
		t.Fatalf("TableIDs() after rejected load = %v, want one table", ids)
	}
}
