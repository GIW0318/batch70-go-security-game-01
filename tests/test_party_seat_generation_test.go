package task

import (
	"errors"
	"sync"
	"testing"

	impl "gsb/batch70-go-game-party-seat-quota"
)

// Generation and tombstones.

func TestOpenNextGenerationClearsHolds(t *testing.T) {
	book := newTestBook()
	openParty(t, book, "party-a", 1, 50)
	attachRole(t, book, "party-a", "tank", 1)
	commitHolding(t, book, "party-a", 1, "tank", 5)
	commitHolding(t, book, "party-a", 2, "tank", 5)
	if got := book.Occupied("party-a"); got != 10 {
		t.Fatalf("Occupied() = %d, want 10", got)
	}
	next := openParty(t, book, "party-a", 2, 80)
	if next.Generation != 2 || next.Seats != 80 || next.Occupied != 0 || next.Roles != 1 {
		t.Fatalf("party view = %+v, want generation 2 with eighty seats and one role", next)
	}
	if got := book.Occupied("party-a"); got != 0 {
		t.Fatalf("Occupied() after the switch = %d, want 0", got)
	}
	if got := book.Available("party-a"); got != 80 {
		t.Fatalf("Available() after the switch = %d, want 80", got)
	}
	if got := len(book.Holdings("party-a")); got != 0 {
		t.Fatalf("len(Holdings()) after the switch = %d, want 0", got)
	}
	if _, ok := book.Holding("party-a", 1); ok {
		t.Fatalf("Holding() still reports a batch of the old generation")
	}
	if roles := book.Roles("party-a"); len(roles) != 1 {
		t.Fatalf("Roles() = %+v, want the role to survive the switch", roles)
	}
	commitHolding(t, book, "party-a", 3, "tank", 4)
	if got := book.Available("party-a"); got != 76 {
		t.Fatalf("Available() = %d, want 76", got)
	}
}

func TestRetireWritesTombstoneAndPrunes(t *testing.T) {
	book := newTestBook()
	openParty(t, book, "party-a", 1, 20)
	attachRole(t, book, "party-a", "tank", 1)
	commitHolding(t, book, "party-a", 1, "tank", 2)
	if err := book.Retire("party-a"); !errors.Is(err, impl.ErrPartyBusy) {
		t.Fatalf("retire with a holding error = %v, want ErrPartyBusy", err)
	}
	if err := book.Rollback("party-a", 1); err != nil {
		t.Fatalf("Rollback failed: %v", err)
	}
	if err := book.Retire("party-a"); err != nil {
		t.Fatalf("Retire failed: %v", err)
	}
	if !book.Retired("party-a") {
		t.Fatalf("Retired() = false, want true")
	}
	if view, ok := book.Party("party-a"); !ok || !view.Retired {
		t.Fatalf("Party() = %+v/%v, want a retired party", view, ok)
	}
	tombstone, ok := book.Tombstone("party-a")
	if !ok || tombstone.ID != "party-a" || tombstone.Generation != 1 || tombstone.Occupied != 0 {
		t.Fatalf("Tombstone() = %+v/%v, want a clean tombstone of generation 1", tombstone, ok)
	}
	if got := len(book.Tombstones()); got != 1 {
		t.Fatalf("len(Tombstones()) = %d, want 1", got)
	}
	if _, err := book.Commit("party-a", 2, "tank", 1); !errors.Is(err, impl.ErrPartyRetired) {
		t.Fatalf("commit after retire error = %v, want ErrPartyRetired", err)
	}
	if _, err := book.Attach("party-a", "healer", 1); !errors.Is(err, impl.ErrPartyRetired) {
		t.Fatalf("attach after retire error = %v, want ErrPartyRetired", err)
	}
	for _, id := range []string{"party-b", "party-c"} {
		openParty(t, book, id, 1, 20)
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
	if _, ok := book.Tombstone("party-a"); ok {
		t.Fatalf("Tombstone() still reports the pruned party")
	}
	if got := book.PruneTombstones(0); got != 2 {
		t.Fatalf("PruneTombstones(0) = %d, want 2", got)
	}
	if got := len(book.Tombstones()); got != 0 {
		t.Fatalf("len(Tombstones()) = %d, want 0", got)
	}
}

// Export and load.

func TestExportLoadRoundTripRestoresBook(t *testing.T) {
	book := newTestBook()
	openParty(t, book, "party-a", 1, 60)
	attachRole(t, book, "party-a", "tank", 2)
	commitHolding(t, book, "party-a", 5, "tank", 4)
	openParty(t, book, "party-b", 1, 30)
	attachRole(t, book, "party-b", "healer", 1)
	commitHolding(t, book, "party-b", 6, "healer", 3)
	if err := book.Rollback("party-b", 6); err != nil {
		t.Fatalf("Rollback failed: %v", err)
	}
	if err := book.Retire("party-b"); err != nil {
		t.Fatalf("Retire failed: %v", err)
	}
	snapshot, err := book.ExportLedger()
	if err != nil {
		t.Fatalf("ExportLedger failed: %v", err)
	}
	restored := impl.NewPartySeatBook(testSeatLimits())
	if err := restored.LoadLedger(snapshot); err != nil {
		t.Fatalf("LoadLedger failed: %v", err)
	}
	if got := restored.Limits(); got != testSeatLimits() {
		t.Fatalf("restored Limits() = %+v, want %+v", got, testSeatLimits())
	}
	if got := restored.Generation("party-a"); got != 1 {
		t.Fatalf("restored Generation() = %d, want 1", got)
	}
	if got := restored.Occupied("party-a"); got != 8 {
		t.Fatalf("restored Occupied() = %d, want 8", got)
	}
	if got := restored.Available("party-a"); got != 52 {
		t.Fatalf("restored Available() = %d, want 52", got)
	}
	if holding, ok := restored.Holding("party-a", 5); !ok || holding.Seats != 8 {
		t.Fatalf("restored Holding() = %+v/%v, want the eight-seat batch", holding, ok)
	}
	if roles := restored.Roles("party-a"); len(roles) != 1 || roles[0].Weight != 2 {
		t.Fatalf("restored Roles() = %+v, want the weight-2 role", roles)
	}
	if tombstones := restored.Tombstones(); len(tombstones) != 1 || tombstones[0] != "party-b" {
		t.Fatalf("restored Tombstones() = %+v, want [party-b]", tombstones)
	}
	if stats := restored.Stats(); stats.Occupied != 8 || stats.Tombstones != 1 {
		t.Fatalf("restored stats = %+v, want eight occupied and one tombstone", stats)
	}
	commitHolding(t, restored, "party-a", 7, "tank", 2)
	if got := restored.Occupied("party-a"); got != 12 {
		t.Fatalf("Occupied() after restore and commit = %d, want 12", got)
	}
}

func TestLoadLedgerRejectsMalformedAndKeepsState(t *testing.T) {
	book := newTestBook()
	openParty(t, book, "party-a", 1, 40)
	attachRole(t, book, "party-a", "tank", 1)
	commitHolding(t, book, "party-a", 1, "tank", 2)
	if err := book.LoadLedger(impl.SeatSnapshot{}); !errors.Is(err, impl.ErrBadSnapshot) {
		t.Fatalf("empty snapshot error = %v, want ErrBadSnapshot", err)
	}
	if got := book.Occupied("party-a"); got != 2 {
		t.Fatalf("Occupied() after rejected load = %d, want 2", got)
	}
	if _, ok := book.Holding("party-a", 1); !ok {
		t.Fatalf("Holding() missing after rejected load")
	}
	if got := len(book.PartyIDs()); got != 1 {
		t.Fatalf("len(PartyIDs()) after rejected load = %d, want 1", got)
	}
}

// Concurrency.

func TestConcurrentDistinctHoldingsAllCommitted(t *testing.T) {
	book := newTestBook()
	openParty(t, book, "party-a", 1, 1000)
	attachRole(t, book, "party-a", "tank", 1)
	const workers = 8
	var wg sync.WaitGroup
	errs := make([]error, workers)
	wg.Add(workers)
	for i := 0; i < workers; i++ {
		go func(i int) {
			defer wg.Done()
			_, errs[i] = book.Commit("party-a", uint64(i+1), "tank", 1)
		}(i)
	}
	wg.Wait()
	for i, err := range errs {
		if err != nil {
			t.Fatalf("batch %d failed: %v", i, err)
		}
	}
	if got := book.Occupied("party-a"); got != workers {
		t.Fatalf("Occupied() = %d, want %d", got, workers)
	}
	if got := len(book.Holdings("party-a")); got != workers {
		t.Fatalf("len(Holdings()) = %d, want %d", got, workers)
	}
	if stats := book.Stats(); stats.Committed != workers {
		t.Fatalf("stats = %+v, want %d commits", stats, workers)
	}
	for i := 0; i < workers; i++ {
		if _, ok := book.Holding("party-a", uint64(i+1)); !ok {
			t.Fatalf("batch %d missing from the book", i+1)
		}
	}
}
