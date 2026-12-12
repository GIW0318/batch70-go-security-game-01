package task

import (
	"errors"
	"sync"
	"testing"

	impl "gsb/batch70-go-game-inventory-slot-quota"
)

func testSlotLimits() impl.SlotLimits {
	return impl.SlotLimits{
		MaxContainers:          8,
		MaxClassesPerContainer: 4,
		MaxSlotsPerContainer:   1000,
		MaxBatchSlots:          64,
		MaxOutstandingBatch:    16,
		MaxTombstones:          8,
	}
}

func newTestBook() *impl.InventorySlotBook {
	return impl.NewInventorySlotBook(testSlotLimits())
}

func openContainer(t *testing.T, book *impl.InventorySlotBook, id string, generation uint64, slots int) impl.ContainerView {
	t.Helper()
	view, err := book.Open(id, generation, slots)
	if err != nil {
		t.Fatalf("Open(%q, %d, %d) failed: %v", id, generation, slots, err)
	}
	return view
}

func attachClass(t *testing.T, book *impl.InventorySlotBook, id, class string, width int) impl.SlotClassView {
	t.Helper()
	view, err := book.Attach(id, class, width)
	if err != nil {
		t.Fatalf("Attach(%q, %q, %d) failed: %v", id, class, width, err)
	}
	return view
}

func commitHolding(t *testing.T, book *impl.InventorySlotBook, id string, batch uint64, class string, count int) impl.HoldingView {
	t.Helper()
	holding, err := book.Commit(id, batch, class, count)
	if err != nil {
		t.Fatalf("Commit(%q, %d, %q, %d) failed: %v", id, batch, class, count, err)
	}
	return holding
}

// Construction and limits.

func TestNewBookStartsEmptyAndOpensContainer(t *testing.T) {
	book := newTestBook()
	if got := len(book.ContainerIDs()); got != 0 {
		t.Fatalf("len(ContainerIDs()) = %d, want 0", got)
	}
	if got := book.Occupied("container-a"); got != 0 {
		t.Fatalf("Occupied() = %d, want 0", got)
	}
	view := openContainer(t, book, "container-a", 1, 40)
	if view.ID != "container-a" || view.Generation != 1 || view.Slots != 40 || view.Occupied != 0 || view.Classes != 0 || view.Retired {
		t.Fatalf("container view = %+v, want generation 1 with forty slots", view)
	}
	if got := book.Generation("container-a"); got != 1 {
		t.Fatalf("Generation() = %d, want 1", got)
	}
	if got := book.Available("container-a"); got != 40 {
		t.Fatalf("Available() = %d, want 40", got)
	}
	if stats := book.Stats(); stats.Containers != 1 || stats.Occupied != 0 || stats.Committed != 0 {
		t.Fatalf("stats = %+v, want one container without holdings", stats)
	}
}

func TestApplyLimitsReplacesAndRejectsInvalid(t *testing.T) {
	book := newTestBook()
	limits := impl.SlotLimits{
		MaxContainers:          3,
		MaxClassesPerContainer: 2,
		MaxSlotsPerContainer:   50,
		MaxBatchSlots:          8,
		MaxOutstandingBatch:    4,
		MaxTombstones:          2,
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
	cases := []impl.SlotLimits{
		{MaxContainers: 0, MaxClassesPerContainer: 2, MaxSlotsPerContainer: 50, MaxBatchSlots: 8, MaxOutstandingBatch: 4, MaxTombstones: 2},
		{MaxContainers: 3, MaxClassesPerContainer: 0, MaxSlotsPerContainer: 50, MaxBatchSlots: 8, MaxOutstandingBatch: 4, MaxTombstones: 2},
		{MaxContainers: 3, MaxClassesPerContainer: 2, MaxSlotsPerContainer: 0, MaxBatchSlots: 8, MaxOutstandingBatch: 4, MaxTombstones: 2},
		{MaxContainers: 3, MaxClassesPerContainer: 2, MaxSlotsPerContainer: 50, MaxBatchSlots: 0, MaxOutstandingBatch: 4, MaxTombstones: 2},
		{MaxContainers: 3, MaxClassesPerContainer: 2, MaxSlotsPerContainer: 50, MaxBatchSlots: 8, MaxOutstandingBatch: 0, MaxTombstones: 2},
		{MaxContainers: 3, MaxClassesPerContainer: 2, MaxSlotsPerContainer: 50, MaxBatchSlots: 8, MaxOutstandingBatch: 4, MaxTombstones: 0},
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

func TestOpenRegistersContainerSlots(t *testing.T) {
	book := newTestBook()
	view := openContainer(t, book, "container-a", 1, 60)
	if view.ID != "container-a" || view.Generation != 1 || view.Slots != 60 || view.Occupied != 0 || view.Classes != 0 || view.Retired {
		t.Fatalf("container view = %+v, want generation 1 with sixty slots", view)
	}
	if stored, ok := book.Container("container-a"); !ok || stored.Slots != 60 || stored.Generation != 1 {
		t.Fatalf("Container() = %+v/%v, want the registered container", stored, ok)
	}
	if got := book.Generation("container-a"); got != 1 {
		t.Fatalf("Generation() = %d, want 1", got)
	}
	if stats := book.Stats(); stats.Containers != 1 || stats.Classes != 0 || stats.Occupied != 0 {
		t.Fatalf("stats = %+v, want one container without classes", stats)
	}
}

func TestAttachRegistersClassWidth(t *testing.T) {
	book := newTestBook()
	openContainer(t, book, "container-a", 1, 60)
	view := attachClass(t, book, "container-a", "weapon", 3)
	if view.Container != "container-a" || view.Class != "weapon" || view.Width != 3 || view.Generation != 1 {
		t.Fatalf("class = %+v, want weapon with width 3", view)
	}
	if stats := book.Stats(); stats.Classes != 1 {
		t.Fatalf("stats = %+v, want one slot class", stats)
	}
	if _, err := book.Attach("container-missing", "weapon", 1); !errors.Is(err, impl.ErrContainerNotFound) {
		t.Fatalf("unknown container error = %v, want ErrContainerNotFound", err)
	}
}

func TestCommitOccupiesSlots(t *testing.T) {
	book := newTestBook()
	openContainer(t, book, "container-a", 1, 100)
	attachClass(t, book, "container-a", "weapon", 3)
	holding := commitHolding(t, book, "container-a", 7, "weapon", 5)
	if holding.Container != "container-a" || holding.Class != "weapon" || holding.Batch != 7 || holding.Count != 5 || holding.Slots != 15 || holding.Generation != 1 {
		t.Fatalf("holding = %+v, want five weapon stacks occupying fifteen slots", holding)
	}
	if got := book.Occupied("container-a"); got != 15 {
		t.Fatalf("Occupied() = %d, want 15", got)
	}
	if got := book.Available("container-a"); got != 85 {
		t.Fatalf("Available() = %d, want 85", got)
	}
	if stored, ok := book.Holding("container-a", 7); !ok || stored.Slots != 15 {
		t.Fatalf("Holding() = %+v/%v, want the holding batch", stored, ok)
	}
	if holdings := book.Holdings("container-a"); len(holdings) != 1 || holdings[0].Batch != 7 {
		t.Fatalf("Holdings() = %+v, want batch 7", holdings)
	}
	if stats := book.Stats(); stats.Committed != 1 || stats.Occupied != 15 {
		t.Fatalf("stats = %+v, want one recorded holding holding fifteen slots", stats)
	}
}

func TestRollbackReleasesSlots(t *testing.T) {
	book := newTestBook()
	openContainer(t, book, "container-a", 1, 100)
	attachClass(t, book, "container-a", "weapon", 2)
	commitHolding(t, book, "container-a", 4, "weapon", 6)
	if err := book.Rollback("container-a", 4); err != nil {
		t.Fatalf("Rollback failed: %v", err)
	}
	if _, ok := book.Holding("container-a", 4); ok {
		t.Fatalf("Holding() still reports the rolled back batch")
	}
	if got := book.Occupied("container-a"); got != 0 {
		t.Fatalf("Occupied() = %d, want 0", got)
	}
	if got := book.Available("container-a"); got != 100 {
		t.Fatalf("Available() = %d, want 100", got)
	}
	if stats := book.Stats(); stats.RolledBack != 1 || stats.Committed != 1 {
		t.Fatalf("stats = %+v, want one rollback after one recorded holding", stats)
	}
}

// Rejections.

func TestOpenRejectsStaleAndDuplicateGeneration(t *testing.T) {
	book := newTestBook()
	openContainer(t, book, "container-a", 1, 50)
	attachClass(t, book, "container-a", "weapon", 1)
	commitHolding(t, book, "container-a", 1, "weapon", 2)
	if _, err := book.Open("container-a", 1, 50); !errors.Is(err, impl.ErrContainerExists) {
		t.Fatalf("duplicate generation error = %v, want ErrContainerExists", err)
	}
	if _, err := book.Open("container-a", 0, 50); !errors.Is(err, impl.ErrInvalidArgument) {
		t.Fatalf("zero generation error = %v, want ErrInvalidArgument", err)
	}
	next := openContainer(t, book, "container-a", 2, 60)
	if next.Generation != 2 || next.Occupied != 0 || next.Classes != 1 {
		t.Fatalf("next generation = %+v, want generation 2 with no occupied slots and one class", next)
	}
	if got := book.Occupied("container-a"); got != 0 {
		t.Fatalf("Occupied() after the switch = %d, want 0", got)
	}
	if _, ok := book.Holding("container-a", 1); ok {
		t.Fatalf("Holding() still reports a batch of the old generation")
	}
	if _, err := book.Open("container-a", 1, 50); !errors.Is(err, impl.ErrStaleGeneration) {
		t.Fatalf("stale generation error = %v, want ErrStaleGeneration", err)
	}
}

func TestAttachRejectsDuplicateAndZeroWidth(t *testing.T) {
	book := newTestBook()
	openContainer(t, book, "container-a", 1, 60)
	attachClass(t, book, "container-a", "weapon", 2)
	if _, err := book.Attach("container-a", "weapon", 2); !errors.Is(err, impl.ErrClassExists) {
		t.Fatalf("duplicate class error = %v, want ErrClassExists", err)
	}
	if _, err := book.Attach("container-a", "armor", 0); !errors.Is(err, impl.ErrInvalidArgument) {
		t.Fatalf("zero width error = %v, want ErrInvalidArgument", err)
	}
	if stats := book.Stats(); stats.Classes != 1 {
		t.Fatalf("stats = %+v, want one class after the rejections", stats)
	}
}

func TestCommitRejectsDuplicateAndOverCapacity(t *testing.T) {
	book := newTestBook()
	openContainer(t, book, "container-a", 1, 10)
	attachClass(t, book, "container-a", "weapon", 2)
	commitHolding(t, book, "container-a", 1, "weapon", 5)
	if _, err := book.Commit("container-a", 1, "weapon", 5); !errors.Is(err, impl.ErrHoldingExists) {
		t.Fatalf("duplicate holding error = %v, want ErrHoldingExists", err)
	}
	if _, err := book.Commit("container-a", 2, "weapon", 1); !errors.Is(err, impl.ErrSlotsExhausted) {
		t.Fatalf("over capacity error = %v, want ErrSlotsExhausted", err)
	}
	if got := book.Occupied("container-a"); got != 10 {
		t.Fatalf("Occupied() after rejections = %d, want 10", got)
	}
	if stats := book.Stats(); stats.Committed != 1 || stats.Rejected == 0 {
		t.Fatalf("stats = %+v, want one recorded holding and recorded rejections", stats)
	}
}

// Quotas.

func TestContainerQuotaRejectsExtra(t *testing.T) {
	limits := testSlotLimits()
	limits.MaxContainers = 2
	book := impl.NewInventorySlotBook(limits)
	openContainer(t, book, "container-a", 1, 20)
	openContainer(t, book, "container-b", 1, 20)
	if _, err := book.Open("container-c", 1, 20); !errors.Is(err, impl.ErrContainerCap) {
		t.Fatalf("container over capacity error = %v, want ErrContainerCap", err)
	}
	if got := len(book.ContainerIDs()); got != 2 {
		t.Fatalf("len(ContainerIDs()) = %d, want 2", got)
	}
}

func TestClassAndBatchQuotaRejectsExtra(t *testing.T) {
	limits := testSlotLimits()
	limits.MaxClassesPerContainer = 2
	limits.MaxOutstandingBatch = 2
	book := impl.NewInventorySlotBook(limits)
	openContainer(t, book, "container-a", 1, 100)
	attachClass(t, book, "container-a", "weapon", 1)
	attachClass(t, book, "container-a", "armor", 1)
	if _, err := book.Attach("container-a", "potion", 1); !errors.Is(err, impl.ErrClassCap) {
		t.Fatalf("class over capacity error = %v, want ErrClassCap", err)
	}
	commitHolding(t, book, "container-a", 1, "weapon", 1)
	commitHolding(t, book, "container-a", 2, "armor", 1)
	if _, err := book.Commit("container-a", 3, "weapon", 1); !errors.Is(err, impl.ErrBatchCap) {
		t.Fatalf("batch over capacity error = %v, want ErrBatchCap", err)
	}
	if got := book.Occupied("container-a"); got != 2 {
		t.Fatalf("Occupied() = %d, want 2", got)
	}
}

// Tombstone, export and load.

func TestRetireWritesTombstoneAndPrune(t *testing.T) {
	book := newTestBook()
	openContainer(t, book, "container-a", 1, 20)
	attachClass(t, book, "container-a", "weapon", 1)
	commitHolding(t, book, "container-a", 1, "weapon", 2)
	if err := book.Retire("container-a"); !errors.Is(err, impl.ErrSlotsBusy) {
		t.Fatalf("retire with occupied slots error = %v, want ErrSlotsBusy", err)
	}
	if err := book.Rollback("container-a", 1); err != nil {
		t.Fatalf("Rollback failed: %v", err)
	}
	if err := book.Retire("container-a"); err != nil {
		t.Fatalf("Retire failed: %v", err)
	}
	if !book.Retired("container-a") {
		t.Fatalf("Retired() = false, want true")
	}
	if view, ok := book.Container("container-a"); !ok || !view.Retired {
		t.Fatalf("Container() = %+v/%v, want a retired container", view, ok)
	}
	tombstone, ok := book.Tombstone("container-a")
	if !ok || tombstone.ID != "container-a" || tombstone.Generation != 1 || tombstone.Occupied != 0 {
		t.Fatalf("Tombstone() = %+v/%v, want a clean tombstone of generation 1", tombstone, ok)
	}
	if got := len(book.Tombstones()); got != 1 {
		t.Fatalf("len(Tombstones()) = %d, want 1", got)
	}
	if _, err := book.Commit("container-a", 2, "weapon", 1); !errors.Is(err, impl.ErrContainerRetired) {
		t.Fatalf("commit after retire error = %v, want ErrContainerRetired", err)
	}
	for _, id := range []string{"container-b", "container-c"} {
		openContainer(t, book, id, 1, 20)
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
	if _, ok := book.Tombstone("container-a"); ok {
		t.Fatalf("Tombstone() still reports the pruned container")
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
	openContainer(t, book, "container-a", 1, 60)
	attachClass(t, book, "container-a", "weapon", 2)
	commitHolding(t, book, "container-a", 5, "weapon", 4)
	openContainer(t, book, "container-b", 1, 30)
	attachClass(t, book, "container-b", "potion", 1)
	commitHolding(t, book, "container-b", 6, "potion", 3)
	if err := book.Rollback("container-b", 6); err != nil {
		t.Fatalf("Rollback failed: %v", err)
	}
	if err := book.Retire("container-b"); err != nil {
		t.Fatalf("Retire failed: %v", err)
	}
	snapshot, err := book.ExportLedger()
	if err != nil {
		t.Fatalf("ExportLedger failed: %v", err)
	}
	restored := impl.NewInventorySlotBook(testSlotLimits())
	if err := restored.LoadLedger(snapshot); err != nil {
		t.Fatalf("LoadLedger failed: %v", err)
	}
	if got := restored.Limits(); got != testSlotLimits() {
		t.Fatalf("restored Limits() = %+v, want %+v", got, testSlotLimits())
	}
	if got := restored.Generation("container-a"); got != 1 {
		t.Fatalf("restored Generation() = %d, want 1", got)
	}
	if got := restored.Occupied("container-a"); got != 8 {
		t.Fatalf("restored Occupied() = %d, want 8", got)
	}
	if got := restored.Available("container-a"); got != 52 {
		t.Fatalf("restored Available() = %d, want 52", got)
	}
	if holding, ok := restored.Holding("container-a", 5); !ok || holding.Slots != 8 {
		t.Fatalf("restored Holding() = %+v/%v, want the eight-slot batch", holding, ok)
	}
	if tombstones := restored.Tombstones(); len(tombstones) != 1 || tombstones[0] != "container-b" {
		t.Fatalf("restored Tombstones() = %+v, want [container-b]", tombstones)
	}
	if stats := restored.Stats(); stats.Occupied != 8 || stats.Tombstones != 1 {
		t.Fatalf("restored stats = %+v, want eight occupied and one tombstone", stats)
	}
	commitHolding(t, restored, "container-a", 7, "weapon", 2)
	if got := restored.Occupied("container-a"); got != 12 {
		t.Fatalf("Occupied() after restore and commit = %d, want 12", got)
	}
}

func TestLoadLedgerRejectsMalformedAndKeepsState(t *testing.T) {
	book := newTestBook()
	openContainer(t, book, "container-a", 1, 40)
	attachClass(t, book, "container-a", "weapon", 1)
	commitHolding(t, book, "container-a", 1, "weapon", 2)
	if err := book.LoadLedger(impl.SlotSnapshot{}); !errors.Is(err, impl.ErrBadSnapshot) {
		t.Fatalf("empty snapshot error = %v, want ErrBadSnapshot", err)
	}
	if got := book.Occupied("container-a"); got != 2 {
		t.Fatalf("Occupied() after rejected load = %d, want 2", got)
	}
	if _, ok := book.Holding("container-a", 1); !ok {
		t.Fatalf("Holding() missing after rejected load")
	}
	if got := len(book.ContainerIDs()); got != 1 {
		t.Fatalf("len(ContainerIDs()) after rejected load = %d, want 1", got)
	}
}

// Concurrency.

func TestConcurrentCommitDifferentBatches(t *testing.T) {
	book := newTestBook()
	openContainer(t, book, "container-a", 1, 1000)
	attachClass(t, book, "container-a", "weapon", 1)
	const workers = 8
	var wg sync.WaitGroup
	errs := make([]error, workers)
	wg.Add(workers)
	for i := 0; i < workers; i++ {
		go func(i int) {
			defer wg.Done()
			_, errs[i] = book.Commit("container-a", uint64(i+1), "weapon", 1)
		}(i)
	}
	wg.Wait()
	for i, err := range errs {
		if err != nil {
			t.Fatalf("batch %d failed: %v", i, err)
		}
	}
	if got := book.Occupied("container-a"); got != workers {
		t.Fatalf("Occupied() = %d, want %d", got, workers)
	}
	if stats := book.Stats(); stats.Committed != workers {
		t.Fatalf("stats = %+v, want %d recorded holdings", stats, workers)
	}
	for i := 0; i < workers; i++ {
		if _, ok := book.Holding("container-a", uint64(i+1)); !ok {
			t.Fatalf("batch %d missing from the book", i+1)
		}
	}
}
