package task

import (
	"errors"
	"sync"
	"testing"

	impl "gsb/batch70-go-infra-neighbor-table-generation"
)

func testNeighborLimits() impl.NeighborLimits {
	return impl.NeighborLimits{
		MaxTables:            8,
		MaxNeighborsPerTable: 6,
		MaxLinkCost:          64,
		MaxVersion:           50,
		MaxTombstones:        6,
	}
}

func newTestBook() *impl.NeighborTableBook {
	return impl.NewNeighborTableBook(testNeighborLimits())
}

func openTable(t *testing.T, book *impl.NeighborTableBook, id string, generation uint64) impl.TableView {
	t.Helper()
	view, err := book.Open(id, generation)
	if err != nil {
		t.Fatalf("Open(%q, %d) failed: %v", id, generation, err)
	}
	return view
}

func attachPeer(t *testing.T, book *impl.NeighborTableBook, tableID, peer string, cost int) impl.NeighborView {
	t.Helper()
	view, err := book.Attach(tableID, peer, cost)
	if err != nil {
		t.Fatalf("Attach(%q, %q, %d) failed: %v", tableID, peer, cost, err)
	}
	return view
}

func advancePeer(t *testing.T, book *impl.NeighborTableBook, tableID, peer string, from uint64) impl.NeighborView {
	t.Helper()
	view, err := book.Commit(tableID, peer, from)
	if err != nil {
		t.Fatalf("Commit(%q, %q, %d) failed: %v", tableID, peer, from, err)
	}
	return view
}

// Construction and limits.

func TestNewBookStartsEmpty(t *testing.T) {
	book := newTestBook()
	if got := len(book.TableIDs()); got != 0 {
		t.Fatalf("len(TableIDs()) = %d, want 0", got)
	}
	if view, ok := book.Table("table-a"); ok {
		t.Fatalf("Table() = %+v, want no table", view)
	}
	if got := book.Generation("table-a"); got != 0 {
		t.Fatalf("Generation() = %d, want 0", got)
	}
	if got := book.TableCount(); got != 0 {
		t.Fatalf("TableCount() = %d, want 0", got)
	}
	if got := book.CachedBytes(); got != 0 {
		t.Fatalf("CachedBytes() = %d, want 0", got)
	}
	view := openTable(t, book, "table-a", 1)
	if view.ID != "table-a" || view.Generation != 1 || view.Neighbors != 0 || view.Versions != 0 || view.Retired {
		t.Fatalf("table view = %+v, want an empty first generation", view)
	}
}

func TestApplyLimitsReplacesBounds(t *testing.T) {
	book := newTestBook()
	limits := impl.NeighborLimits{
		MaxTables:            4,
		MaxNeighborsPerTable: 3,
		MaxLinkCost:          32,
		MaxVersion:           10,
		MaxTombstones:        2,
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
	openTable(t, book, "table-a", 1)
}

func TestApplyLimitsRejectsInvalidAndKeepsOld(t *testing.T) {
	book := newTestBook()
	cases := []impl.NeighborLimits{
		{MaxTables: 0, MaxNeighborsPerTable: 3, MaxLinkCost: 32, MaxVersion: 10, MaxTombstones: 2},
		{MaxTables: 4, MaxNeighborsPerTable: 0, MaxLinkCost: 32, MaxVersion: 10, MaxTombstones: 2},
		{MaxTables: 4, MaxNeighborsPerTable: 3, MaxLinkCost: 0, MaxVersion: 10, MaxTombstones: 2},
		{MaxTables: 4, MaxNeighborsPerTable: 3, MaxLinkCost: 32, MaxVersion: 0, MaxTombstones: 2},
		{MaxTables: 4, MaxNeighborsPerTable: 3, MaxLinkCost: 32, MaxVersion: 10, MaxTombstones: 0},
	}
	for i, limits := range cases {
		if _, err := book.ApplyLimits(limits); !errors.Is(err, impl.ErrInvalidArgument) {
			t.Fatalf("case %d: ApplyLimits error = %v, want ErrInvalidArgument", i, err)
		}
	}
	if got := book.Limits(); got != testNeighborLimits() {
		t.Fatalf("Limits() = %+v, want the original bounds", got)
	}
}

// Main lifecycle.

func TestOpenRegistersTableGeneration(t *testing.T) {
	book := newTestBook()
	view := openTable(t, book, "table-a", 1)
	if view.ID != "table-a" || view.Generation != 1 || view.Neighbors != 0 || view.Versions != 0 || view.Retired {
		t.Fatalf("table view = %+v, want generation 1 without neighbors", view)
	}
	stored, ok := book.Table("table-a")
	if !ok || stored.Generation != 1 || stored.Neighbors != 0 {
		t.Fatalf("Table() = %+v/%v, want the registered table", stored, ok)
	}
	if got := book.Generation("table-a"); got != 1 {
		t.Fatalf("Generation() = %d, want 1", got)
	}
	if ids := book.TableIDs(); len(ids) != 1 || ids[0] != "table-a" {
		t.Fatalf("TableIDs() = %v, want [table-a]", ids)
	}
	if stats := book.Stats(); stats.Tables != 1 || stats.Neighbors != 0 || stats.Versions != 0 {
		t.Fatalf("stats = %+v, want one table without neighbors", stats)
	}
}

func TestAttachRegistersNeighbor(t *testing.T) {
	book := newTestBook()
	openTable(t, book, "table-a", 1)
	view := attachPeer(t, book, "table-a", "peer-1", 7)
	if view.Table != "table-a" || view.Peer != "peer-1" || view.Generation != 1 || view.Cost != 7 || view.Version != 0 {
		t.Fatalf("neighbor = %+v, want peer-1 at cost 7 with version 0", view)
	}
	if stored, ok := book.Neighbor("table-a", "peer-1"); !ok || stored.Cost != 7 || stored.Version != 0 {
		t.Fatalf("Neighbor() = %+v/%v, want the attached neighbor", stored, ok)
	}
	if neighbors := book.Neighbors("table-a"); len(neighbors) != 1 || neighbors[0].Peer != "peer-1" {
		t.Fatalf("Neighbors() = %+v, want one peer", neighbors)
	}
	if got := book.NeighborVersion("table-a", "peer-1"); got != 0 {
		t.Fatalf("NeighborVersion() = %d, want 0", got)
	}
	if got := book.NeighborCount("table-a"); got != 1 {
		t.Fatalf("NeighborCount() = %d, want 1", got)
	}
	if stats := book.Stats(); stats.Neighbors != 1 {
		t.Fatalf("stats = %+v, want one neighbor", stats)
	}
}

func TestCommitAdvancesVersion(t *testing.T) {
	book := newTestBook()
	openTable(t, book, "table-a", 1)
	attachPeer(t, book, "table-a", "peer-1", 4)
	first := advancePeer(t, book, "table-a", "peer-1", 0)
	if first.Version != 1 {
		t.Fatalf("first version = %d, want 1", first.Version)
	}
	second := advancePeer(t, book, "table-a", "peer-1", 1)
	if second.Version != 2 {
		t.Fatalf("second version = %d, want 2", second.Version)
	}
	if got := book.NeighborVersion("table-a", "peer-1"); got != 2 {
		t.Fatalf("NeighborVersion() = %d, want 2", got)
	}
	if view, ok := book.Table("table-a"); !ok || view.Versions != 2 || view.Neighbors != 1 {
		t.Fatalf("Table() = %+v/%v, want two versions on one neighbor", view, ok)
	}
	if stats := book.Stats(); stats.Versions != 2 {
		t.Fatalf("stats = %+v, want two version advances", stats)
	}
}

func TestRollbackRewindsVersion(t *testing.T) {
	book := newTestBook()
	openTable(t, book, "table-a", 1)
	attachPeer(t, book, "table-a", "peer-1", 4)
	advancePeer(t, book, "table-a", "peer-1", 0)
	advancePeer(t, book, "table-a", "peer-1", 1)
	if err := book.Rollback("table-a", "peer-1"); err != nil {
		t.Fatalf("Rollback failed: %v", err)
	}
	if got := book.NeighborVersion("table-a", "peer-1"); got != 1 {
		t.Fatalf("NeighborVersion() = %d, want 1", got)
	}
	if err := book.Rollback("table-a", "peer-1"); err != nil {
		t.Fatalf("second Rollback failed: %v", err)
	}
	if got := book.NeighborVersion("table-a", "peer-1"); got != 0 {
		t.Fatalf("NeighborVersion() = %d, want 0", got)
	}
	if err := book.Rollback("table-a", "peer-1"); !errors.Is(err, impl.ErrVersionZero) {
		t.Fatalf("third rollback error = %v, want ErrVersionZero", err)
	}
	if stats := book.Stats(); stats.RolledBack != 2 || stats.Versions != 2 {
		t.Fatalf("stats = %+v, want two rollbacks after two advances", stats)
	}
}

// Rejections.

func TestOpenRejectsDuplicateAndStaleGeneration(t *testing.T) {
	book := newTestBook()
	openTable(t, book, "table-a", 1)
	if _, err := book.Open("table-a", 1); !errors.Is(err, impl.ErrTableExists) {
		t.Fatalf("duplicate generation error = %v, want ErrTableExists", err)
	}
	if _, err := book.Open("table-a", 0); !errors.Is(err, impl.ErrInvalidArgument) {
		t.Fatalf("zero generation error = %v, want ErrInvalidArgument", err)
	}
	openTable(t, book, "table-a", 2)
	if _, err := book.Open("table-a", 1); !errors.Is(err, impl.ErrStaleGeneration) {
		t.Fatalf("stale generation error = %v, want ErrStaleGeneration", err)
	}
}

func TestAttachRejectsUnknownDuplicateAndBadCost(t *testing.T) {
	book := newTestBook()
	openTable(t, book, "table-a", 1)
	attachPeer(t, book, "table-a", "peer-1", 5)
	if _, err := book.Attach("table-a", "peer-1", 5); !errors.Is(err, impl.ErrNeighborExists) {
		t.Fatalf("duplicate neighbor error = %v, want ErrNeighborExists", err)
	}
	if _, err := book.Attach("table-missing", "peer-1", 5); !errors.Is(err, impl.ErrTableNotFound) {
		t.Fatalf("unknown table error = %v, want ErrTableNotFound", err)
	}
	if _, err := book.Attach("table-a", "peer-2", 0); !errors.Is(err, impl.ErrInvalidArgument) {
		t.Fatalf("zero cost error = %v, want ErrInvalidArgument", err)
	}
	if _, err := book.Attach("table-a", "peer-2", 65); !errors.Is(err, impl.ErrLinkCost) {
		t.Fatalf("large cost error = %v, want ErrLinkCost", err)
	}
	if neighbors := book.Neighbors("table-a"); len(neighbors) != 1 {
		t.Fatalf("Neighbors() = %+v, want the single attached peer", neighbors)
	}
}

func TestCommitRejectsStaleUnknownAndCappedVersion(t *testing.T) {
	book := newTestBook()
	openTable(t, book, "table-a", 1)
	attachPeer(t, book, "table-a", "peer-1", 3)
	if _, err := book.Commit("table-a", "peer-1", 1); !errors.Is(err, impl.ErrStaleVersion) {
		t.Fatalf("stale version error = %v, want ErrStaleVersion", err)
	}
	if _, err := book.Commit("table-a", "peer-2", 0); !errors.Is(err, impl.ErrNeighborNotFound) {
		t.Fatalf("unknown neighbor error = %v, want ErrNeighborNotFound", err)
	}
	if _, err := book.Commit("table-missing", "peer-1", 0); !errors.Is(err, impl.ErrTableNotFound) {
		t.Fatalf("unknown table error = %v, want ErrTableNotFound", err)
	}
	limits := testNeighborLimits()
	limits.MaxVersion = 1
	capped := impl.NewNeighborTableBook(limits)
	openTable(t, capped, "table-a", 1)
	attachPeer(t, capped, "table-a", "peer-1", 1)
	advancePeer(t, capped, "table-a", "peer-1", 0)
	if _, err := capped.Commit("table-a", "peer-1", 1); !errors.Is(err, impl.ErrVersionCap) {
		t.Fatalf("capped version error = %v, want ErrVersionCap", err)
	}
	if got := capped.NeighborVersion("table-a", "peer-1"); got != 1 {
		t.Fatalf("NeighborVersion() after cap = %d, want 1", got)
	}
}

// Quotas.

func TestTableQuotaRejectsExtraTable(t *testing.T) {
	limits := testNeighborLimits()
	limits.MaxTables = 2
	book := impl.NewNeighborTableBook(limits)
	openTable(t, book, "table-a", 1)
	openTable(t, book, "table-b", 1)
	if _, err := book.Open("table-c", 1); !errors.Is(err, impl.ErrTableCap) {
		t.Fatalf("table over capacity error = %v, want ErrTableCap", err)
	}
	if got := len(book.TableIDs()); got != 2 {
		t.Fatalf("len(TableIDs()) = %d, want 2", got)
	}
}

func TestNeighborQuotaRejectsExtraNeighbor(t *testing.T) {
	limits := testNeighborLimits()
	limits.MaxNeighborsPerTable = 2
	book := impl.NewNeighborTableBook(limits)
	openTable(t, book, "table-a", 1)
	attachPeer(t, book, "table-a", "peer-1", 1)
	attachPeer(t, book, "table-a", "peer-2", 1)
	if _, err := book.Attach("table-a", "peer-3", 1); !errors.Is(err, impl.ErrNeighborCap) {
		t.Fatalf("neighbor over capacity error = %v, want ErrNeighborCap", err)
	}
	if got := book.NeighborCount("table-a"); got != 2 {
		t.Fatalf("NeighborCount() = %d, want 2", got)
	}
}

// Concurrency.

func TestConcurrentCommitDifferentPeers(t *testing.T) {
	limits := testNeighborLimits()
	limits.MaxNeighborsPerTable = 8
	book := impl.NewNeighborTableBook(limits)
	openTable(t, book, "table-a", 1)
	const workers = 6
	for i := 0; i < workers; i++ {
		attachPeer(t, book, "table-a", peerName(i), 2)
	}
	var wg sync.WaitGroup
	errs := make([]error, workers)
	wg.Add(workers)
	for i := 0; i < workers; i++ {
		go func(i int) {
			defer wg.Done()
			_, errs[i] = book.Commit("table-a", peerName(i), 0)
		}(i)
	}
	wg.Wait()
	for i, err := range errs {
		if err != nil {
			t.Fatalf("peer %d failed: %v", i, err)
		}
	}
	for i := 0; i < workers; i++ {
		if got := book.NeighborVersion("table-a", peerName(i)); got != 1 {
			t.Fatalf("NeighborVersion(%d) = %d, want 1", i, got)
		}
	}
	if stats := book.Stats(); stats.Versions != uint64(workers) {
		t.Fatalf("stats = %+v, want %d version advances", stats, workers)
	}
}

func peerName(i int) string {
	return "peer-" + string(rune('a'+i))
}
