package task

import (
	"errors"
	"testing"

	impl "gsb/batch70-go-game-party-seat-quota"
)

func testSeatLimits() impl.SeatLimits {
	return impl.SeatLimits{
		MaxParties:          8,
		MaxRolesPerParty:    4,
		MaxSeatsPerParty:    1000,
		MaxBatchSeats:       64,
		MaxOutstandingBatch: 16,
		MaxTombstones:       8,
	}
}

func newTestBook() *impl.PartySeatBook {
	return impl.NewPartySeatBook(testSeatLimits())
}

func openParty(t *testing.T, book *impl.PartySeatBook, id string, generation uint64, seats int) impl.PartyView {
	t.Helper()
	view, err := book.Open(id, generation, seats)
	if err != nil {
		t.Fatalf("Open(%q, %d, %d) failed: %v", id, generation, seats, err)
	}
	return view
}

func attachRole(t *testing.T, book *impl.PartySeatBook, id, role string, weight int) impl.RoleView {
	t.Helper()
	view, err := book.Attach(id, role, weight)
	if err != nil {
		t.Fatalf("Attach(%q, %q, %d) failed: %v", id, role, weight, err)
	}
	return view
}

func commitHolding(t *testing.T, book *impl.PartySeatBook, id string, batch uint64, role string, count int) impl.SeatHoldView {
	t.Helper()
	holding, err := book.Commit(id, batch, role, count)
	if err != nil {
		t.Fatalf("Commit(%q, %d, %q, %d) failed: %v", id, batch, role, count, err)
	}
	return holding
}

// Construction and limits.

func TestNewBookStartsEmptyAndOpensParty(t *testing.T) {
	book := newTestBook()
	if got := len(book.PartyIDs()); got != 0 {
		t.Fatalf("len(PartyIDs()) = %d, want 0", got)
	}
	if got := book.Occupied("party-a"); got != 0 {
		t.Fatalf("Occupied() = %d, want 0", got)
	}
	view := openParty(t, book, "party-a", 1, 40)
	if view.ID != "party-a" || view.Generation != 1 || view.Seats != 40 || view.Occupied != 0 || view.Roles != 0 || view.Retired {
		t.Fatalf("party view = %+v, want generation 1 with forty seats", view)
	}
	if got := book.Generation("party-a"); got != 1 {
		t.Fatalf("Generation() = %d, want 1", got)
	}
	if got := book.Available("party-a"); got != 40 {
		t.Fatalf("Available() = %d, want 40", got)
	}
	if stats := book.Stats(); stats.Parties != 1 || stats.Occupied != 0 || stats.Committed != 0 {
		t.Fatalf("stats = %+v, want one party without holdings", stats)
	}
}

func TestApplyLimitsReplacesAndReportsLimits(t *testing.T) {
	book := newTestBook()
	limits := impl.SeatLimits{
		MaxParties:          3,
		MaxRolesPerParty:    2,
		MaxSeatsPerParty:    50,
		MaxBatchSeats:       8,
		MaxOutstandingBatch: 4,
		MaxTombstones:       2,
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
	openParty(t, book, "party-a", 1, 50)
	if got := book.Available("party-a"); got != 50 {
		t.Fatalf("Available() = %d, want 50", got)
	}
}

func TestApplyLimitsRejectsInvalidAndKeepsOld(t *testing.T) {
	book := newTestBook()
	base := testSeatLimits()
	cases := []impl.SeatLimits{
		{MaxParties: 0, MaxRolesPerParty: base.MaxRolesPerParty, MaxSeatsPerParty: base.MaxSeatsPerParty, MaxBatchSeats: base.MaxBatchSeats, MaxOutstandingBatch: base.MaxOutstandingBatch, MaxTombstones: base.MaxTombstones},
		{MaxParties: 3, MaxRolesPerParty: 0, MaxSeatsPerParty: base.MaxSeatsPerParty, MaxBatchSeats: base.MaxBatchSeats, MaxOutstandingBatch: base.MaxOutstandingBatch, MaxTombstones: base.MaxTombstones},
		{MaxParties: 3, MaxRolesPerParty: 2, MaxSeatsPerParty: 0, MaxBatchSeats: base.MaxBatchSeats, MaxOutstandingBatch: base.MaxOutstandingBatch, MaxTombstones: base.MaxTombstones},
		{MaxParties: 3, MaxRolesPerParty: 2, MaxSeatsPerParty: 50, MaxBatchSeats: 0, MaxOutstandingBatch: base.MaxOutstandingBatch, MaxTombstones: base.MaxTombstones},
		{MaxParties: 3, MaxRolesPerParty: 2, MaxSeatsPerParty: 50, MaxBatchSeats: 8, MaxOutstandingBatch: 0, MaxTombstones: base.MaxTombstones},
		{MaxParties: 3, MaxRolesPerParty: 2, MaxSeatsPerParty: 50, MaxBatchSeats: 8, MaxOutstandingBatch: 4, MaxTombstones: 0},
	}
	for i, limits := range cases {
		if _, err := book.ApplyLimits(limits); !errors.Is(err, impl.ErrInvalidArgument) {
			t.Fatalf("case %d: ApplyLimits error = %v, want ErrInvalidArgument", i, err)
		}
	}
	if got := book.Limits(); got != base {
		t.Fatalf("Limits() = %+v, want the original bounds", got)
	}
}

// Main lifecycle.

func TestOpenRegistersPartySeats(t *testing.T) {
	book := newTestBook()
	view := openParty(t, book, "party-a", 1, 60)
	if view.ID != "party-a" || view.Generation != 1 || view.Seats != 60 || view.Occupied != 0 || view.Roles != 0 || view.Retired {
		t.Fatalf("party view = %+v, want generation 1 with sixty seats", view)
	}
	if stored, ok := book.Party("party-a"); !ok || stored.Seats != 60 || stored.Generation != 1 {
		t.Fatalf("Party() = %+v/%v, want the registered party", stored, ok)
	}
	if got := book.Generation("party-a"); got != 1 {
		t.Fatalf("Generation() = %d, want 1", got)
	}
	if stats := book.Stats(); stats.Parties != 1 || stats.Roles != 0 || stats.Occupied != 0 {
		t.Fatalf("stats = %+v, want one party without roles", stats)
	}
}

func TestAttachAddsRoleWeight(t *testing.T) {
	book := newTestBook()
	openParty(t, book, "party-a", 1, 60)
	attached := attachRole(t, book, "party-a", "tank", 3)
	if attached.Party != "party-a" || attached.Role != "tank" || attached.Weight != 3 || attached.Generation != 1 {
		t.Fatalf("role = %+v, want tank with weight 3", attached)
	}
	roles := book.Roles("party-a")
	if len(roles) != 1 || roles[0].Role != "tank" || roles[0].Weight != 3 {
		t.Fatalf("Roles() = %+v, want one tank role", roles)
	}
	if stats := book.Stats(); stats.Roles != 1 {
		t.Fatalf("stats = %+v, want one attached role", stats)
	}
}

func TestCommitOccupiesSeats(t *testing.T) {
	book := newTestBook()
	openParty(t, book, "party-a", 1, 100)
	attachRole(t, book, "party-a", "tank", 3)
	holding := commitHolding(t, book, "party-a", 7, "tank", 5)
	if holding.Party != "party-a" || holding.Role != "tank" || holding.Batch != 7 || holding.Count != 5 || holding.Seats != 15 || holding.Generation != 1 {
		t.Fatalf("holding = %+v, want 5 tank seats costing 15", holding)
	}
	if got := book.Occupied("party-a"); got != 15 {
		t.Fatalf("Occupied() = %d, want 15", got)
	}
	if got := book.Available("party-a"); got != 85 {
		t.Fatalf("Available() = %d, want 85", got)
	}
	if stored, ok := book.Holding("party-a", 7); !ok || stored.Seats != 15 {
		t.Fatalf("Holding() = %+v/%v, want the recorded holding", stored, ok)
	}
	if holdings := book.Holdings("party-a"); len(holdings) != 1 || holdings[0].Batch != 7 {
		t.Fatalf("Holdings() = %+v, want batch 7", holdings)
	}
	if stats := book.Stats(); stats.Committed != 1 || stats.Occupied != 15 {
		t.Fatalf("stats = %+v, want one holding occupying 15 seats", stats)
	}
}

func TestRollbackReleasesSeats(t *testing.T) {
	book := newTestBook()
	openParty(t, book, "party-a", 1, 100)
	attachRole(t, book, "party-a", "tank", 2)
	commitHolding(t, book, "party-a", 4, "tank", 6)
	if err := book.Rollback("party-a", 4); err != nil {
		t.Fatalf("Rollback failed: %v", err)
	}
	if _, ok := book.Holding("party-a", 4); ok {
		t.Fatalf("Holding() still reports the rolled back batch")
	}
	if got := book.Occupied("party-a"); got != 0 {
		t.Fatalf("Occupied() = %d, want 0", got)
	}
	if got := book.Available("party-a"); got != 100 {
		t.Fatalf("Available() = %d, want 100", got)
	}
	if got := len(book.Holdings("party-a")); got != 0 {
		t.Fatalf("len(Holdings()) = %d, want 0", got)
	}
	if stats := book.Stats(); stats.RolledBack != 1 || stats.Committed != 1 {
		t.Fatalf("stats = %+v, want one rollback after one commit", stats)
	}
}

// Rejections.

func TestOpenRejectsDuplicateAndStaleGeneration(t *testing.T) {
	book := newTestBook()
	openParty(t, book, "party-a", 1, 50)
	if _, err := book.Open("party-a", 1, 50); !errors.Is(err, impl.ErrPartyExists) {
		t.Fatalf("duplicate generation error = %v, want ErrPartyExists", err)
	}
	if _, err := book.Open("party-a", 0, 50); !errors.Is(err, impl.ErrInvalidArgument) {
		t.Fatalf("zero generation error = %v, want ErrInvalidArgument", err)
	}
	next := openParty(t, book, "party-a", 2, 60)
	if next.Generation != 2 {
		t.Fatalf("next generation = %d, want 2", next.Generation)
	}
	if _, err := book.Open("party-a", 1, 50); !errors.Is(err, impl.ErrStaleGeneration) {
		t.Fatalf("stale generation error = %v, want ErrStaleGeneration", err)
	}
}

func TestAttachRejectsDuplicateAndZeroWeight(t *testing.T) {
	book := newTestBook()
	openParty(t, book, "party-a", 1, 60)
	attachRole(t, book, "party-a", "tank", 2)
	if _, err := book.Attach("party-a", "tank", 2); !errors.Is(err, impl.ErrRoleExists) {
		t.Fatalf("duplicate role error = %v, want ErrRoleExists", err)
	}
	if _, err := book.Attach("party-a", "healer", 0); !errors.Is(err, impl.ErrInvalidArgument) {
		t.Fatalf("zero weight error = %v, want ErrInvalidArgument", err)
	}
	if _, err := book.Attach("party-missing", "tank", 1); !errors.Is(err, impl.ErrPartyNotFound) {
		t.Fatalf("unknown party error = %v, want ErrPartyNotFound", err)
	}
	if roles := book.Roles("party-a"); len(roles) != 1 {
		t.Fatalf("Roles() = %+v, want one role", roles)
	}
}

func TestCommitRejectsDuplicateBatch(t *testing.T) {
	book := newTestBook()
	openParty(t, book, "party-a", 1, 100)
	attachRole(t, book, "party-a", "tank", 1)
	commitHolding(t, book, "party-a", 7, "tank", 4)
	if _, err := book.Commit("party-a", 7, "tank", 4); !errors.Is(err, impl.ErrHoldExists) {
		t.Fatalf("duplicate batch error = %v, want ErrHoldExists", err)
	}
	if got := book.Occupied("party-a"); got != 4 {
		t.Fatalf("Occupied() = %d, want 4", got)
	}
	if got := len(book.Holdings("party-a")); got != 1 {
		t.Fatalf("len(Holdings()) = %d, want 1", got)
	}
	if stats := book.Stats(); stats.Committed != 1 {
		t.Fatalf("stats = %+v, want one commit", stats)
	}
}

func TestCommitRejectsSeatOverdraft(t *testing.T) {
	book := newTestBook()
	openParty(t, book, "party-a", 1, 10)
	attachRole(t, book, "party-a", "tank", 2)
	if _, err := book.Commit("party-a", 1, "tank", 6); !errors.Is(err, impl.ErrSeatsExhausted) {
		t.Fatalf("over seat error = %v, want ErrSeatsExhausted", err)
	}
	if got := book.Occupied("party-a"); got != 0 {
		t.Fatalf("Occupied() after rejection = %d, want 0", got)
	}
	if stats := book.Stats(); stats.Committed != 0 || stats.Rejected == 0 {
		t.Fatalf("stats = %+v, want a recorded rejection", stats)
	}
	commitHolding(t, book, "party-a", 1, "tank", 5)
	if got := book.Available("party-a"); got != 0 {
		t.Fatalf("Available() = %d, want 0", got)
	}
	if _, err := book.Commit("party-a", 2, "tank", 1); !errors.Is(err, impl.ErrSeatsExhausted) {
		t.Fatalf("exhausted seats error = %v, want ErrSeatsExhausted", err)
	}
	if _, err := book.Commit("party-a", 3, "tank", 65); !errors.Is(err, impl.ErrBatchTooLarge) {
		t.Fatalf("oversized batch error = %v, want ErrBatchTooLarge", err)
	}
}

// Quotas.

func TestQuotasRejectExtraPartyRoleAndBatch(t *testing.T) {
	limits := testSeatLimits()
	limits.MaxParties = 2
	limits.MaxRolesPerParty = 2
	limits.MaxOutstandingBatch = 2
	book := impl.NewPartySeatBook(limits)
	openParty(t, book, "party-a", 1, 500)
	openParty(t, book, "party-b", 1, 500)
	if _, err := book.Open("party-c", 1, 500); !errors.Is(err, impl.ErrPartyCap) {
		t.Fatalf("party over capacity error = %v, want ErrPartyCap", err)
	}
	attachRole(t, book, "party-a", "tank", 1)
	attachRole(t, book, "party-a", "healer", 1)
	if _, err := book.Attach("party-a", "dps", 1); !errors.Is(err, impl.ErrRoleCap) {
		t.Fatalf("role over capacity error = %v, want ErrRoleCap", err)
	}
	commitHolding(t, book, "party-a", 1, "tank", 1)
	commitHolding(t, book, "party-a", 2, "healer", 1)
	if _, err := book.Commit("party-a", 3, "tank", 1); !errors.Is(err, impl.ErrBatchCap) {
		t.Fatalf("batch over capacity error = %v, want ErrBatchCap", err)
	}
	if got := len(book.PartyIDs()); got != 2 {
		t.Fatalf("len(PartyIDs()) = %d, want 2", got)
	}
	if got := book.Occupied("party-a"); got != 2 {
		t.Fatalf("Occupied() = %d, want 2", got)
	}
}
