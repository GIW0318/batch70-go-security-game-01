package task

import (
	"errors"
	"sync"
	"testing"

	impl "gsb/batch70-go-game-spawner-tombstone"
)

func testSpawnerLimits() impl.SpawnerLimits {
	return impl.SpawnerLimits{
		MaxSpawners:        8,
		MaxSlotsPerSpawner: 4,
		MaxOutstanding:     16,
		MaxTombstones:      8,
	}
}

func newTestBook() *impl.SpawnerTombstoneBook {
	return impl.NewSpawnerTombstoneBook(testSpawnerLimits())
}

func openSpawner(t *testing.T, book *impl.SpawnerTombstoneBook, id, region string, generation uint64) impl.SpawnerView {
	t.Helper()
	view, err := book.Open(id, region, generation)
	if err != nil {
		t.Fatalf("Open(%q, %q, %d) failed: %v", id, region, generation, err)
	}
	return view
}

func attachSlot(t *testing.T, book *impl.SpawnerTombstoneBook, id, slot string, weight int) impl.SlotView {
	t.Helper()
	view, err := book.Attach(id, slot, weight)
	if err != nil {
		t.Fatalf("Attach(%q, %q, %d) failed: %v", id, slot, weight, err)
	}
	return view
}

func commitBurst(t *testing.T, book *impl.SpawnerTombstoneBook, id, slot string, burst uint64, count int) impl.BurstView {
	t.Helper()
	view, err := book.Commit(id, slot, burst, count)
	if err != nil {
		t.Fatalf("Commit(%q, %q, %d, %d) failed: %v", id, slot, burst, count, err)
	}
	return view
}

// Construction.

func TestNewBookStartsEmptyAndHoldsLimits(t *testing.T) {
	book := newTestBook()
	if got := len(book.SpawnerIDs()); got != 0 {
		t.Fatalf("len(SpawnerIDs()) = %d, want 0", got)
	}
	if got := book.Outstanding("spawner-a"); got != 0 {
		t.Fatalf("Outstanding() = %d, want 0", got)
	}
	if got := book.Limits(); got != testSpawnerLimits() {
		t.Fatalf("Limits() = %+v, want the construction bounds", got)
	}
	view := openSpawner(t, book, "spawner-a", "forest", 1)
	if view.ID != "spawner-a" || view.Region != "forest" || view.Generation != 1 || view.Slots != 0 || view.Outstanding != 0 || view.State != impl.SpawnerActive {
		t.Fatalf("spawner view = %+v, want an active forest spawner of generation 1", view)
	}
}

func TestApplyLimitsReplacesAndReportsLimits(t *testing.T) {
	book := newTestBook()
	limits := impl.SpawnerLimits{
		MaxSpawners:        3,
		MaxSlotsPerSpawner: 2,
		MaxOutstanding:     4,
		MaxTombstones:      2,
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
	openSpawner(t, book, "spawner-a", "cave", 1)
	if got := book.Generation("spawner-a"); got != 1 {
		t.Fatalf("Generation() = %d, want 1", got)
	}
}

func TestApplyLimitsRejectsInvalidAndKeepsOld(t *testing.T) {
	book := newTestBook()
	cases := []impl.SpawnerLimits{
		{MaxSpawners: 0, MaxSlotsPerSpawner: 2, MaxOutstanding: 4, MaxTombstones: 2},
		{MaxSpawners: 3, MaxSlotsPerSpawner: 0, MaxOutstanding: 4, MaxTombstones: 2},
		{MaxSpawners: 3, MaxSlotsPerSpawner: 2, MaxOutstanding: 0, MaxTombstones: 2},
		{MaxSpawners: 3, MaxSlotsPerSpawner: 2, MaxOutstanding: 4, MaxTombstones: 0},
	}
	for i, limits := range cases {
		if _, err := book.ApplyLimits(limits); !errors.Is(err, impl.ErrInvalidArgument) {
			t.Fatalf("case %d: ApplyLimits error = %v, want ErrInvalidArgument", i, err)
		}
	}
	if got := book.Limits(); got != testSpawnerLimits() {
		t.Fatalf("Limits() = %+v, want the original bounds", got)
	}
}

// Main lifecycle.

func TestOpenRegistersSpawner(t *testing.T) {
	book := newTestBook()
	view := openSpawner(t, book, "spawner-a", "forest", 1)
	if view.ID != "spawner-a" || view.Region != "forest" || view.Generation != 1 || view.Slots != 0 || view.Outstanding != 0 || view.State != impl.SpawnerActive {
		t.Fatalf("spawner view = %+v, want an active forest spawner of generation 1", view)
	}
	if stored, ok := book.Spawner("spawner-a"); !ok || stored.Region != "forest" || stored.Generation != 1 {
		t.Fatalf("Spawner() = %+v/%v, want the registered spawner", stored, ok)
	}
	if got := book.Generation("spawner-a"); got != 1 {
		t.Fatalf("Generation() = %d, want 1", got)
	}
	if ids := book.SpawnerIDs(); len(ids) != 1 || ids[0] != "spawner-a" {
		t.Fatalf("SpawnerIDs() = %+v, want [spawner-a]", ids)
	}
	if stats := book.Stats(); stats.Spawners != 1 || stats.Invalidated != 0 || stats.Outstanding != 0 {
		t.Fatalf("stats = %+v, want one active spawner with no bursts", stats)
	}
}

func TestAttachRegistersSlotWeight(t *testing.T) {
	book := newTestBook()
	openSpawner(t, book, "spawner-a", "forest", 1)
	slot := attachSlot(t, book, "spawner-a", "wolf", 3)
	if slot.Spawner != "spawner-a" || slot.Name != "wolf" || slot.Weight != 3 || slot.Generation != 1 {
		t.Fatalf("slot = %+v, want the wolf slot with weight 3", slot)
	}
	if stored, ok := book.Slot("spawner-a", "wolf"); !ok || stored.Weight != 3 {
		t.Fatalf("Slot() = %+v/%v, want the attached slot", stored, ok)
	}
	if slots := book.Slots("spawner-a"); len(slots) != 1 || slots[0].Name != "wolf" {
		t.Fatalf("Slots() = %+v, want one wolf slot", slots)
	}
	if got := book.SlotWeight("spawner-a", "wolf"); got != 3 {
		t.Fatalf("SlotWeight() = %d, want 3", got)
	}
	if stats := book.Stats(); stats.Slots != 1 {
		t.Fatalf("stats = %+v, want one slot", stats)
	}
}

func TestCommitSealsBurstAndAdvancesGeneration(t *testing.T) {
	book := newTestBook()
	openSpawner(t, book, "spawner-a", "forest", 1)
	attachSlot(t, book, "spawner-a", "wolf", 1)
	burst := commitBurst(t, book, "spawner-a", "wolf", 7, 5)
	if burst.Spawner != "spawner-a" || burst.Slot != "wolf" || burst.Burst != 7 || burst.Count != 5 || burst.Generation != 2 {
		t.Fatalf("burst = %+v, want burst 7 with five monsters in generation 2", burst)
	}
	if got := book.Generation("spawner-a"); got != 2 {
		t.Fatalf("Generation() = %d, want 2", got)
	}
	if got := book.Outstanding("spawner-a"); got != 1 {
		t.Fatalf("Outstanding() = %d, want 1", got)
	}
	if stored, ok := book.Burst("spawner-a", 7); !ok || stored.Count != 5 {
		t.Fatalf("Burst() = %+v/%v, want the committed burst", stored, ok)
	}
	if bursts := book.Bursts("spawner-a"); len(bursts) != 1 || bursts[0].Burst != 7 {
		t.Fatalf("Bursts() = %+v, want burst 7", bursts)
	}
	commitBurst(t, book, "spawner-a", "wolf", 8, 2)
	if got := book.Generation("spawner-a"); got != 3 {
		t.Fatalf("Generation() after the second commit = %d, want 3", got)
	}
	if got := book.Outstanding("spawner-a"); got != 2 {
		t.Fatalf("Outstanding() = %d, want 2", got)
	}
	if stats := book.Stats(); stats.Commits != 2 || stats.Outstanding != 2 {
		t.Fatalf("stats = %+v, want two commits and two outstanding bursts", stats)
	}
}

func TestRollbackDiscardsBurst(t *testing.T) {
	book := newTestBook()
	openSpawner(t, book, "spawner-a", "cave", 1)
	attachSlot(t, book, "spawner-a", "bat", 2)
	commitBurst(t, book, "spawner-a", "bat", 4, 6)
	if err := book.Rollback("spawner-a", 4); err != nil {
		t.Fatalf("Rollback failed: %v", err)
	}
	if _, ok := book.Burst("spawner-a", 4); ok {
		t.Fatalf("Burst() still reports the rolled back burst")
	}
	if got := book.Outstanding("spawner-a"); got != 0 {
		t.Fatalf("Outstanding() = %d, want 0", got)
	}
	if stats := book.Stats(); stats.Rollbacks != 1 || stats.Commits != 1 {
		t.Fatalf("stats = %+v, want one rollback after one commit", stats)
	}
	if err := book.Rollback("spawner-a", 99); !errors.Is(err, impl.ErrBurstNotFound) {
		t.Fatalf("rollback of unknown burst error = %v, want ErrBurstNotFound", err)
	}
}

func TestRetireInvalidatesAndWritesTombstone(t *testing.T) {
	book := newTestBook()
	openSpawner(t, book, "spawner-a", "cave", 1)
	attachSlot(t, book, "spawner-a", "bat", 1)
	commitBurst(t, book, "spawner-a", "bat", 1, 2)
	if err := book.Retire("spawner-a"); !errors.Is(err, impl.ErrOutstandingBusy) {
		t.Fatalf("retire with committed bursts error = %v, want ErrOutstandingBusy", err)
	}
	if err := book.Rollback("spawner-a", 1); err != nil {
		t.Fatalf("Rollback failed: %v", err)
	}
	if err := book.Retire("spawner-a"); err != nil {
		t.Fatalf("Retire failed: %v", err)
	}
	if !book.Retired("spawner-a") {
		t.Fatalf("Retired() = false, want true")
	}
	view, ok := book.Spawner("spawner-a")
	if !ok || view.State != impl.SpawnerInvalidated || view.Outstanding != 0 {
		t.Fatalf("Spawner() = %+v/%v, want an invalidated spawner without bursts", view, ok)
	}
	tombstone, ok := book.Tombstone("spawner-a")
	if !ok || tombstone.ID != "spawner-a" || tombstone.Region != "cave" || tombstone.Generation != 2 || tombstone.Bursts != 1 || tombstone.Outstanding != 0 {
		t.Fatalf("Tombstone() = %+v/%v, want the cave tombstone of generation 2 with one burst", tombstone, ok)
	}
	if _, err := book.Commit("spawner-a", "bat", 2, 1); !errors.Is(err, impl.ErrSpawnerInvalidated) {
		t.Fatalf("commit after retire error = %v, want ErrSpawnerInvalidated", err)
	}
	if _, err := book.Attach("spawner-a", "bat", 1); !errors.Is(err, impl.ErrSpawnerInvalidated) {
		t.Fatalf("attach after retire error = %v, want ErrSpawnerInvalidated", err)
	}
	for _, id := range []string{"spawner-b", "spawner-c"} {
		openSpawner(t, book, id, "desert", 1)
		if err := book.Retire(id); err != nil {
			t.Fatalf("Retire(%q) failed: %v", id, err)
		}
	}
	if got := book.Tombstones(); len(got) != 3 || got[0] != "spawner-a" || got[2] != "spawner-c" {
		t.Fatalf("Tombstones() = %+v, want [spawner-a spawner-b spawner-c]", got)
	}
	if got := book.PruneTombstones(2); got != 1 {
		t.Fatalf("PruneTombstones(2) = %d, want 1", got)
	}
	if got := book.Tombstones(); len(got) != 2 || got[0] != "spawner-b" {
		t.Fatalf("Tombstones() after pruning = %+v, want [spawner-b spawner-c]", got)
	}
	if _, ok := book.Tombstone("spawner-a"); ok {
		t.Fatalf("Tombstone() still reports the pruned spawner")
	}
	if got := book.PruneTombstones(0); got != 2 {
		t.Fatalf("PruneTombstones(0) = %d, want 2", got)
	}
	if got := len(book.Tombstones()); got != 0 {
		t.Fatalf("len(Tombstones()) = %d, want 0", got)
	}
	if stats := book.Stats(); stats.Invalidated != 3 || stats.Tombstones != 0 {
		t.Fatalf("stats = %+v, want three invalidated spawners and no tombstones", stats)
	}
}

// Rejections.

func TestOpenRejectsDuplicateBlankAndStaleGeneration(t *testing.T) {
	book := newTestBook()
	openSpawner(t, book, "spawner-a", "forest", 1)
	if _, err := book.Open("spawner-a", "forest", 1); !errors.Is(err, impl.ErrSpawnerExists) {
		t.Fatalf("duplicate generation error = %v, want ErrSpawnerExists", err)
	}
	if _, err := book.Open("spawner-a", "forest", 0); !errors.Is(err, impl.ErrInvalidArgument) {
		t.Fatalf("zero generation error = %v, want ErrInvalidArgument", err)
	}
	if _, err := book.Open("", "forest", 1); !errors.Is(err, impl.ErrInvalidArgument) {
		t.Fatalf("blank identifier error = %v, want ErrInvalidArgument", err)
	}
	if _, err := book.Open("spawner-b", "", 1); !errors.Is(err, impl.ErrInvalidArgument) {
		t.Fatalf("blank region error = %v, want ErrInvalidArgument", err)
	}
	next := openSpawner(t, book, "spawner-a", "forest", 2)
	if next.Generation != 2 {
		t.Fatalf("next generation = %d, want 2", next.Generation)
	}
	if _, err := book.Open("spawner-a", "forest", 1); !errors.Is(err, impl.ErrStaleGeneration) {
		t.Fatalf("stale generation error = %v, want ErrStaleGeneration", err)
	}
}

func TestAttachRejectsUnknownDuplicateAndZeroWeight(t *testing.T) {
	book := newTestBook()
	openSpawner(t, book, "spawner-a", "forest", 1)
	attachSlot(t, book, "spawner-a", "wolf", 2)
	if _, err := book.Attach("spawner-a", "wolf", 2); !errors.Is(err, impl.ErrSlotExists) {
		t.Fatalf("duplicate slot error = %v, want ErrSlotExists", err)
	}
	if _, err := book.Attach("spawner-a", "bat", 0); !errors.Is(err, impl.ErrInvalidArgument) {
		t.Fatalf("zero weight error = %v, want ErrInvalidArgument", err)
	}
	if _, err := book.Attach("spawner-a", "bat", -2); !errors.Is(err, impl.ErrInvalidArgument) {
		t.Fatalf("negative weight error = %v, want ErrInvalidArgument", err)
	}
	if _, err := book.Attach("spawner-a", "", 1); !errors.Is(err, impl.ErrInvalidArgument) {
		t.Fatalf("blank slot error = %v, want ErrInvalidArgument", err)
	}
	if _, err := book.Attach("spawner-missing", "wolf", 1); !errors.Is(err, impl.ErrSpawnerNotFound) {
		t.Fatalf("unknown spawner error = %v, want ErrSpawnerNotFound", err)
	}
	if slots := book.Slots("spawner-a"); len(slots) != 1 {
		t.Fatalf("Slots() = %+v, want one slot", slots)
	}
}

func TestCommitRejectsUnknownAndDuplicateBurst(t *testing.T) {
	book := newTestBook()
	openSpawner(t, book, "spawner-a", "forest", 1)
	attachSlot(t, book, "spawner-a", "wolf", 1)
	commitBurst(t, book, "spawner-a", "wolf", 7, 4)
	if _, err := book.Commit("spawner-a", "wolf", 7, 4); !errors.Is(err, impl.ErrBurstExists) {
		t.Fatalf("duplicate burst error = %v, want ErrBurstExists", err)
	}
	if got := book.Outstanding("spawner-a"); got != 1 {
		t.Fatalf("Outstanding() = %d, want 1", got)
	}
	if _, err := book.Commit("spawner-a", "ghost", 8, 1); !errors.Is(err, impl.ErrSlotNotFound) {
		t.Fatalf("unknown slot error = %v, want ErrSlotNotFound", err)
	}
	if _, err := book.Commit("spawner-missing", "wolf", 8, 1); !errors.Is(err, impl.ErrSpawnerNotFound) {
		t.Fatalf("unknown spawner error = %v, want ErrSpawnerNotFound", err)
	}
	if _, err := book.Commit("spawner-a", "wolf", 0, 1); !errors.Is(err, impl.ErrInvalidArgument) {
		t.Fatalf("zero burst number error = %v, want ErrInvalidArgument", err)
	}
	if _, err := book.Commit("spawner-a", "wolf", 8, 0); !errors.Is(err, impl.ErrInvalidArgument) {
		t.Fatalf("zero count error = %v, want ErrInvalidArgument", err)
	}
	if stats := book.Stats(); stats.Commits != 1 {
		t.Fatalf("stats = %+v, want one commit", stats)
	}
}

// Quotas.

func TestSpawnerQuotaRejectsExtraSpawner(t *testing.T) {
	limits := testSpawnerLimits()
	limits.MaxSpawners = 2
	book := impl.NewSpawnerTombstoneBook(limits)
	openSpawner(t, book, "spawner-a", "forest", 1)
	openSpawner(t, book, "spawner-b", "cave", 1)
	if _, err := book.Open("spawner-c", "desert", 1); !errors.Is(err, impl.ErrSpawnerCap) {
		t.Fatalf("spawner over capacity error = %v, want ErrSpawnerCap", err)
	}
	if got := len(book.SpawnerIDs()); got != 2 {
		t.Fatalf("len(SpawnerIDs()) = %d, want 2", got)
	}
	if err := book.Retire("spawner-a"); err != nil {
		t.Fatalf("Retire failed: %v", err)
	}
	openSpawner(t, book, "spawner-c", "desert", 1)
	if got := len(book.SpawnerIDs()); got != 2 {
		t.Fatalf("len(SpawnerIDs()) after retiring one = %d, want 2", got)
	}
}

func TestSlotAndOutstandingQuotaRejectsExtra(t *testing.T) {
	limits := testSpawnerLimits()
	limits.MaxSlotsPerSpawner = 2
	limits.MaxOutstanding = 2
	book := impl.NewSpawnerTombstoneBook(limits)
	openSpawner(t, book, "spawner-a", "forest", 1)
	attachSlot(t, book, "spawner-a", "wolf", 1)
	attachSlot(t, book, "spawner-a", "bat", 1)
	if _, err := book.Attach("spawner-a", "spider", 1); !errors.Is(err, impl.ErrSlotCap) {
		t.Fatalf("slot over capacity error = %v, want ErrSlotCap", err)
	}
	commitBurst(t, book, "spawner-a", "wolf", 1, 1)
	commitBurst(t, book, "spawner-a", "bat", 2, 1)
	if _, err := book.Commit("spawner-a", "wolf", 3, 1); !errors.Is(err, impl.ErrOutstandingCap) {
		t.Fatalf("outstanding over capacity error = %v, want ErrOutstandingCap", err)
	}
	if got := book.Outstanding("spawner-a"); got != 2 {
		t.Fatalf("Outstanding() = %d, want 2", got)
	}
}

// Export and load.

func TestExportLoadRoundTripRestoresBook(t *testing.T) {
	book := newTestBook()
	openSpawner(t, book, "spawner-a", "forest", 1)
	attachSlot(t, book, "spawner-a", "wolf", 2)
	commitBurst(t, book, "spawner-a", "wolf", 5, 4)
	openSpawner(t, book, "spawner-b", "cave", 1)
	attachSlot(t, book, "spawner-b", "bat", 1)
	commitBurst(t, book, "spawner-b", "bat", 6, 3)
	if err := book.Rollback("spawner-b", 6); err != nil {
		t.Fatalf("Rollback failed: %v", err)
	}
	if err := book.Retire("spawner-b"); err != nil {
		t.Fatalf("Retire failed: %v", err)
	}
	snapshot, err := book.ExportLedger()
	if err != nil {
		t.Fatalf("ExportLedger failed: %v", err)
	}
	restored := impl.NewSpawnerTombstoneBook(testSpawnerLimits())
	if err := restored.LoadLedger(snapshot); err != nil {
		t.Fatalf("LoadLedger failed: %v", err)
	}
	if got := restored.Limits(); got != testSpawnerLimits() {
		t.Fatalf("restored Limits() = %+v, want %+v", got, testSpawnerLimits())
	}
	if got := restored.Generation("spawner-a"); got != 2 {
		t.Fatalf("restored Generation() = %d, want 2", got)
	}
	if got := restored.Outstanding("spawner-a"); got != 1 {
		t.Fatalf("restored Outstanding() = %d, want 1", got)
	}
	if burst, ok := restored.Burst("spawner-a", 5); !ok || burst.Count != 4 {
		t.Fatalf("restored Burst() = %+v/%v, want the four-monster burst", burst, ok)
	}
	if view, ok := restored.Spawner("spawner-a"); !ok || view.Region != "forest" || view.State != impl.SpawnerActive {
		t.Fatalf("restored Spawner() = %+v/%v, want the active forest spawner", view, ok)
	}
	if tombstones := restored.Tombstones(); len(tombstones) != 1 || tombstones[0] != "spawner-b" {
		t.Fatalf("restored Tombstones() = %+v, want [spawner-b]", tombstones)
	}
	if tombstone, ok := restored.Tombstone("spawner-b"); !ok || tombstone.Region != "cave" || tombstone.Bursts != 1 {
		t.Fatalf("restored Tombstone() = %+v/%v, want the cave tombstone with one burst", tombstone, ok)
	}
	if stats := restored.Stats(); stats.Spawners != 1 || stats.Invalidated != 1 || stats.Outstanding != 1 || stats.Tombstones != 1 {
		t.Fatalf("restored stats = %+v, want one active, one invalidated and one tombstone", stats)
	}
	if got := restored.CachedBytes(); got <= 0 {
		t.Fatalf("CachedBytes() = %d, want a positive byte count", got)
	}
	commitBurst(t, restored, "spawner-a", "wolf", 7, 2)
	if got := restored.Generation("spawner-a"); got != 3 {
		t.Fatalf("Generation() after restore and commit = %d, want 3", got)
	}
	if got := restored.Outstanding("spawner-a"); got != 2 {
		t.Fatalf("Outstanding() after restore and commit = %d, want 2", got)
	}
}

func TestLoadRejectsMalformedAndKeepsState(t *testing.T) {
	book := newTestBook()
	openSpawner(t, book, "spawner-a", "forest", 1)
	attachSlot(t, book, "spawner-a", "wolf", 1)
	commitBurst(t, book, "spawner-a", "wolf", 1, 2)
	if err := book.LoadLedger(impl.LedgerSnapshot{}); !errors.Is(err, impl.ErrBadSnapshot) {
		t.Fatalf("empty snapshot error = %v, want ErrBadSnapshot", err)
	}
	if got := book.Outstanding("spawner-a"); got != 1 {
		t.Fatalf("Outstanding() after rejected load = %d, want 1", got)
	}
	if _, ok := book.Burst("spawner-a", 1); !ok {
		t.Fatalf("Burst() missing after rejected load")
	}
	if got := len(book.SpawnerIDs()); got != 1 {
		t.Fatalf("len(SpawnerIDs()) after rejected load = %d, want 1", got)
	}
	if got := book.Generation("spawner-a"); got != 2 {
		t.Fatalf("Generation() after rejected load = %d, want 2", got)
	}
}

// Concurrency.

func TestConcurrentCommitDifferentBursts(t *testing.T) {
	book := newTestBook()
	openSpawner(t, book, "spawner-a", "forest", 1)
	attachSlot(t, book, "spawner-a", "wolf", 1)
	const workers = 8
	var wg sync.WaitGroup
	errs := make([]error, workers)
	wg.Add(workers)
	for i := 0; i < workers; i++ {
		go func(i int) {
			defer wg.Done()
			_, errs[i] = book.Commit("spawner-a", "wolf", uint64(i+1), 1)
		}(i)
	}
	wg.Wait()
	for i, err := range errs {
		if err != nil {
			t.Fatalf("burst %d failed: %v", i, err)
		}
	}
	if got := book.Outstanding("spawner-a"); got != workers {
		t.Fatalf("Outstanding() = %d, want %d", got, workers)
	}
	if stats := book.Stats(); stats.Commits != workers {
		t.Fatalf("stats = %+v, want %d commits", stats, workers)
	}
	for i := 0; i < workers; i++ {
		if _, ok := book.Burst("spawner-a", uint64(i+1)); !ok {
			t.Fatalf("burst %d missing from the book", i+1)
		}
	}
}

func TestConcurrentRetireDifferentSpawners(t *testing.T) {
	book := newTestBook()
	ids := []string{"spawner-a", "spawner-b", "spawner-c", "spawner-d"}
	for _, id := range ids {
		openSpawner(t, book, id, "ruins", 1)
	}
	var wg sync.WaitGroup
	errs := make([]error, len(ids))
	wg.Add(len(ids))
	for i, id := range ids {
		go func(i int, id string) {
			defer wg.Done()
			errs[i] = book.Retire(id)
		}(i, id)
	}
	wg.Wait()
	for i, err := range errs {
		if err != nil {
			t.Fatalf("retire of %q failed: %v", ids[i], err)
		}
	}
	if got := len(book.Tombstones()); got != len(ids) {
		t.Fatalf("len(Tombstones()) = %d, want %d", got, len(ids))
	}
	for _, id := range ids {
		if !book.Retired(id) {
			t.Fatalf("Retired(%q) = false, want true", id)
		}
	}
	if stats := book.Stats(); stats.Invalidated != len(ids) || stats.Tombstones != len(ids) {
		t.Fatalf("stats = %+v, want %d invalidated spawners and tombstones", stats, len(ids))
	}
}
