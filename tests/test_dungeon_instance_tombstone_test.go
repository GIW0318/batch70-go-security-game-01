package task

import (
	"errors"
	"sync"
	"testing"

	impl "gsb/batch70-go-game-dungeon-instance-tombstone"
)

func testDungeonLimits() impl.DungeonLimits {
	return impl.DungeonLimits{
		MaxInstances:          8,
		MaxClassesPerInstance: 4,
		MaxSlotsPerInstance:   1000,
		MaxBatchSlots:         64,
		MaxOutstandingBatch:   16,
		MaxRetainedSlots:      200,
		MaxTombstones:         8,
	}
}

func newTestIndex() *impl.DungeonInstanceIndex {
	return impl.NewDungeonInstanceIndex(testDungeonLimits())
}

func openInstance(t *testing.T, index *impl.DungeonInstanceIndex, id, dungeon string, generation uint64, slots int) impl.InstanceView {
	t.Helper()
	view, err := index.Open(id, dungeon, generation, slots)
	if err != nil {
		t.Fatalf("Open(%q, %q, %d, %d) failed: %v", id, dungeon, generation, slots, err)
	}
	return view
}

func attachClass(t *testing.T, index *impl.DungeonInstanceIndex, id, class string, weight int) impl.SlotClassView {
	t.Helper()
	view, err := index.Attach(id, class, weight)
	if err != nil {
		t.Fatalf("Attach(%q, %q, %d) failed: %v", id, class, weight, err)
	}
	return view
}

func commitReservation(t *testing.T, index *impl.DungeonInstanceIndex, id string, batch uint64, class string, count int) impl.ReservationView {
	t.Helper()
	reserved, err := index.Commit(id, batch, class, count)
	if err != nil {
		t.Fatalf("Commit(%q, %d, %q, %d) failed: %v", id, batch, class, count, err)
	}
	return reserved
}

// Construction and limits.

func TestNewIndexStartsEmptyAndOpensInstance(t *testing.T) {
	index := newTestIndex()
	if got := len(index.InstanceIDs()); got != 0 {
		t.Fatalf("len(InstanceIDs()) = %d, want 0", got)
	}
	if got := index.Reserved("instance-a"); got != 0 {
		t.Fatalf("Reserved() = %d, want 0", got)
	}
	view := openInstance(t, index, "instance-a", "dungeon-a", 1, 40)
	if view.ID != "instance-a" || view.Dungeon != "dungeon-a" || view.Generation != 1 || view.Slots != 40 || view.Reserved != 0 || view.Classes != 0 || view.Retired {
		t.Fatalf("instance view = %+v, want generation 1 with forty slots", view)
	}
	if got := index.Generation("instance-a"); got != 1 {
		t.Fatalf("Generation() = %d, want 1", got)
	}
	if got := index.Available("instance-a"); got != 40 {
		t.Fatalf("Available() = %d, want 40", got)
	}
	if stats := index.Stats(); stats.Instances != 1 || stats.Reserved != 0 || stats.Committed != 0 {
		t.Fatalf("stats = %+v, want one instance without reservations", stats)
	}
}

func TestApplyLimitsReplacesAndRejectsInvalid(t *testing.T) {
	index := newTestIndex()
	limits := impl.DungeonLimits{
		MaxInstances:          3,
		MaxClassesPerInstance: 2,
		MaxSlotsPerInstance:   50,
		MaxBatchSlots:         8,
		MaxOutstandingBatch:   4,
		MaxRetainedSlots:      25,
		MaxTombstones:         2,
	}
	applied, err := index.ApplyLimits(limits)
	if err != nil {
		t.Fatalf("ApplyLimits failed: %v", err)
	}
	if applied != limits {
		t.Fatalf("applied limits = %+v, want %+v", applied, limits)
	}
	if got := index.Limits(); got != limits {
		t.Fatalf("Limits() = %+v, want %+v", got, limits)
	}
	openInstance(t, index, "instance-a", "dungeon-a", 1, 50)
	if got := index.Available("instance-a"); got != 50 {
		t.Fatalf("Available() = %d, want 50", got)
	}
	base := testDungeonLimits()
	cases := []impl.DungeonLimits{
		{MaxInstances: 0, MaxClassesPerInstance: base.MaxClassesPerInstance, MaxSlotsPerInstance: base.MaxSlotsPerInstance, MaxBatchSlots: base.MaxBatchSlots, MaxOutstandingBatch: base.MaxOutstandingBatch, MaxRetainedSlots: base.MaxRetainedSlots, MaxTombstones: base.MaxTombstones},
		{MaxInstances: 3, MaxClassesPerInstance: 0, MaxSlotsPerInstance: base.MaxSlotsPerInstance, MaxBatchSlots: base.MaxBatchSlots, MaxOutstandingBatch: base.MaxOutstandingBatch, MaxRetainedSlots: base.MaxRetainedSlots, MaxTombstones: base.MaxTombstones},
		{MaxInstances: 3, MaxClassesPerInstance: 2, MaxSlotsPerInstance: 0, MaxBatchSlots: base.MaxBatchSlots, MaxOutstandingBatch: base.MaxOutstandingBatch, MaxRetainedSlots: base.MaxRetainedSlots, MaxTombstones: base.MaxTombstones},
		{MaxInstances: 3, MaxClassesPerInstance: 2, MaxSlotsPerInstance: 50, MaxBatchSlots: 0, MaxOutstandingBatch: base.MaxOutstandingBatch, MaxRetainedSlots: base.MaxRetainedSlots, MaxTombstones: base.MaxTombstones},
		{MaxInstances: 3, MaxClassesPerInstance: 2, MaxSlotsPerInstance: 50, MaxBatchSlots: 8, MaxOutstandingBatch: 0, MaxRetainedSlots: base.MaxRetainedSlots, MaxTombstones: base.MaxTombstones},
		{MaxInstances: 3, MaxClassesPerInstance: 2, MaxSlotsPerInstance: 50, MaxBatchSlots: 8, MaxOutstandingBatch: 4, MaxRetainedSlots: 0, MaxTombstones: base.MaxTombstones},
		{MaxInstances: 3, MaxClassesPerInstance: 2, MaxSlotsPerInstance: 50, MaxBatchSlots: 8, MaxOutstandingBatch: 4, MaxRetainedSlots: 25, MaxTombstones: 0},
	}
	for i, limits := range cases {
		if _, err := index.ApplyLimits(limits); !errors.Is(err, impl.ErrInvalidArgument) {
			t.Fatalf("case %d: ApplyLimits error = %v, want ErrInvalidArgument", i, err)
		}
	}
	if got := index.Limits(); got != testDungeonLimits() {
		t.Fatalf("Limits() = %+v, want the applied bounds", got)
	}
}

// Main lifecycle.

func TestOpenRegistersInstanceSlots(t *testing.T) {
	index := newTestIndex()
	view := openInstance(t, index, "instance-a", "dungeon-a", 1, 60)
	if view.ID != "instance-a" || view.Dungeon != "dungeon-a" || view.Generation != 1 || view.Slots != 60 || view.Reserved != 0 || view.Classes != 0 || view.Retired {
		t.Fatalf("instance view = %+v, want generation 1 with sixty slots", view)
	}
	if stored, ok := index.Instance("instance-a"); !ok || stored.Slots != 60 || stored.Generation != 1 {
		t.Fatalf("Instance() = %+v/%v, want the registered instance", stored, ok)
	}
	if got := index.Generation("instance-a"); got != 1 {
		t.Fatalf("Generation() = %d, want 1", got)
	}
	if stats := index.Stats(); stats.Instances != 1 || stats.Classes != 0 || stats.Reserved != 0 {
		t.Fatalf("stats = %+v, want one instance without classes", stats)
	}
}

func TestAttachAddsSlotClassWeight(t *testing.T) {
	index := newTestIndex()
	openInstance(t, index, "instance-a", "dungeon-a", 1, 60)
	attached := attachClass(t, index, "instance-a", "tank", 3)
	if attached.Instance != "instance-a" || attached.Class != "tank" || attached.Weight != 3 || attached.Generation != 1 {
		t.Fatalf("slot class = %+v, want tank with weight 3", attached)
	}
	classes := index.SlotClasses("instance-a")
	if len(classes) != 1 || classes[0].Class != "tank" || classes[0].Weight != 3 {
		t.Fatalf("SlotClasses() = %+v, want one tank class", classes)
	}
	if stats := index.Stats(); stats.Classes != 1 {
		t.Fatalf("stats = %+v, want one attached class", stats)
	}
}

func TestCommitReservesSlots(t *testing.T) {
	index := newTestIndex()
	openInstance(t, index, "instance-a", "dungeon-a", 1, 100)
	attachClass(t, index, "instance-a", "tank", 3)
	reserved := commitReservation(t, index, "instance-a", 7, "tank", 5)
	if reserved.Instance != "instance-a" || reserved.Class != "tank" || reserved.Batch != 7 || reserved.Count != 5 || reserved.Slots != 15 || reserved.Generation != 1 {
		t.Fatalf("reservation = %+v, want 5 tank slots costing 15", reserved)
	}
	if got := index.Reserved("instance-a"); got != 15 {
		t.Fatalf("Reserved() = %d, want 15", got)
	}
	if got := index.Available("instance-a"); got != 85 {
		t.Fatalf("Available() = %d, want 85", got)
	}
	if stored, ok := index.Reservation("instance-a", 7); !ok || stored.Slots != 15 {
		t.Fatalf("Reservation() = %+v/%v, want the recorded batch", stored, ok)
	}
	if reservations := index.Reservations("instance-a"); len(reservations) != 1 || reservations[0].Batch != 7 {
		t.Fatalf("Reservations() = %+v, want batch 7", reservations)
	}
	if stats := index.Stats(); stats.Committed != 1 || stats.Reserved != 15 {
		t.Fatalf("stats = %+v, want one reservation holding 15", stats)
	}
}

func TestRollbackReleasesSlots(t *testing.T) {
	index := newTestIndex()
	openInstance(t, index, "instance-a", "dungeon-a", 1, 100)
	attachClass(t, index, "instance-a", "tank", 2)
	commitReservation(t, index, "instance-a", 4, "tank", 6)
	if err := index.Rollback("instance-a", 4); err != nil {
		t.Fatalf("Rollback failed: %v", err)
	}
	if _, ok := index.Reservation("instance-a", 4); ok {
		t.Fatalf("Reservation() still reports the rolled back batch")
	}
	if got := index.Reserved("instance-a"); got != 0 {
		t.Fatalf("Reserved() = %d, want 0", got)
	}
	if got := index.Available("instance-a"); got != 100 {
		t.Fatalf("Available() = %d, want 100", got)
	}
	if got := len(index.Reservations("instance-a")); got != 0 {
		t.Fatalf("len(Reservations()) = %d, want 0", got)
	}
	if stats := index.Stats(); stats.RolledBack != 1 || stats.Committed != 1 {
		t.Fatalf("stats = %+v, want one rollback after one commit", stats)
	}
}

// Rejections.

func TestOpenRejectsDuplicateAndStaleGeneration(t *testing.T) {
	index := newTestIndex()
	openInstance(t, index, "instance-a", "dungeon-a", 1, 50)
	if _, err := index.Open("instance-a", "dungeon-a", 1, 50); !errors.Is(err, impl.ErrInstanceExists) {
		t.Fatalf("duplicate generation error = %v, want ErrInstanceExists", err)
	}
	if _, err := index.Open("instance-a", "dungeon-a", 0, 50); !errors.Is(err, impl.ErrInvalidArgument) {
		t.Fatalf("zero generation error = %v, want ErrInvalidArgument", err)
	}
	next := openInstance(t, index, "instance-a", "dungeon-a", 2, 60)
	if next.Generation != 2 {
		t.Fatalf("next generation = %d, want 2", next.Generation)
	}
	if _, err := index.Open("instance-a", "dungeon-a", 1, 50); !errors.Is(err, impl.ErrStaleGeneration) {
		t.Fatalf("stale generation error = %v, want ErrStaleGeneration", err)
	}
}

func TestAttachRejectsDuplicateAndZeroWeight(t *testing.T) {
	index := newTestIndex()
	openInstance(t, index, "instance-a", "dungeon-a", 1, 60)
	attachClass(t, index, "instance-a", "tank", 2)
	if _, err := index.Attach("instance-a", "tank", 2); !errors.Is(err, impl.ErrClassExists) {
		t.Fatalf("duplicate class error = %v, want ErrClassExists", err)
	}
	if _, err := index.Attach("instance-a", "healer", 0); !errors.Is(err, impl.ErrInvalidArgument) {
		t.Fatalf("zero weight error = %v, want ErrInvalidArgument", err)
	}
	if _, err := index.Attach("instance-missing", "tank", 1); !errors.Is(err, impl.ErrInstanceNotFound) {
		t.Fatalf("unknown instance error = %v, want ErrInstanceNotFound", err)
	}
	if classes := index.SlotClasses("instance-a"); len(classes) != 1 {
		t.Fatalf("SlotClasses() = %+v, want one class", classes)
	}
}

func TestCommitRejectsDuplicateBatch(t *testing.T) {
	index := newTestIndex()
	openInstance(t, index, "instance-a", "dungeon-a", 1, 100)
	attachClass(t, index, "instance-a", "tank", 1)
	commitReservation(t, index, "instance-a", 7, "tank", 4)
	if _, err := index.Commit("instance-a", 7, "tank", 4); !errors.Is(err, impl.ErrReservationExists) {
		t.Fatalf("duplicate batch error = %v, want ErrReservationExists", err)
	}
	if got := index.Reserved("instance-a"); got != 4 {
		t.Fatalf("Reserved() = %d, want 4", got)
	}
	if got := len(index.Reservations("instance-a")); got != 1 {
		t.Fatalf("len(Reservations()) = %d, want 1", got)
	}
	if stats := index.Stats(); stats.Committed != 1 {
		t.Fatalf("stats = %+v, want one commit", stats)
	}
}

func TestCommitRejectsSlotOverdraft(t *testing.T) {
	index := newTestIndex()
	openInstance(t, index, "instance-a", "dungeon-a", 1, 10)
	attachClass(t, index, "instance-a", "tank", 2)
	if _, err := index.Commit("instance-a", 1, "tank", 6); !errors.Is(err, impl.ErrSlotsExhausted) {
		t.Fatalf("over slot error = %v, want ErrSlotsExhausted", err)
	}
	if got := index.Reserved("instance-a"); got != 0 {
		t.Fatalf("Reserved() after rejection = %d, want 0", got)
	}
	if stats := index.Stats(); stats.Committed != 0 || stats.Rejected == 0 {
		t.Fatalf("stats = %+v, want a recorded rejection", stats)
	}
	commitReservation(t, index, "instance-a", 1, "tank", 5)
	if got := index.Available("instance-a"); got != 0 {
		t.Fatalf("Available() = %d, want 0", got)
	}
	if _, err := index.Commit("instance-a", 2, "tank", 1); !errors.Is(err, impl.ErrSlotsExhausted) {
		t.Fatalf("exhausted slots error = %v, want ErrSlotsExhausted", err)
	}
	if _, err := index.Commit("instance-a", 3, "tank", 65); !errors.Is(err, impl.ErrBatchTooLarge) {
		t.Fatalf("oversized batch error = %v, want ErrBatchTooLarge", err)
	}
}

// Quotas.

func TestQuotasRejectExtraInstanceClassAndBatch(t *testing.T) {
	limits := testDungeonLimits()
	limits.MaxInstances = 2
	limits.MaxClassesPerInstance = 2
	limits.MaxOutstandingBatch = 2
	index := impl.NewDungeonInstanceIndex(limits)
	openInstance(t, index, "instance-a", "dungeon-a", 1, 500)
	openInstance(t, index, "instance-b", "dungeon-a", 1, 500)
	if _, err := index.Open("instance-c", "dungeon-a", 1, 500); !errors.Is(err, impl.ErrInstanceCap) {
		t.Fatalf("instance over capacity error = %v, want ErrInstanceCap", err)
	}
	attachClass(t, index, "instance-a", "tank", 1)
	attachClass(t, index, "instance-a", "healer", 1)
	if _, err := index.Attach("instance-a", "dps", 1); !errors.Is(err, impl.ErrClassCap) {
		t.Fatalf("class over capacity error = %v, want ErrClassCap", err)
	}
	commitReservation(t, index, "instance-a", 1, "tank", 1)
	commitReservation(t, index, "instance-a", 2, "healer", 1)
	if _, err := index.Commit("instance-a", 3, "tank", 1); !errors.Is(err, impl.ErrBatchCap) {
		t.Fatalf("batch over capacity error = %v, want ErrBatchCap", err)
	}
	if got := len(index.InstanceIDs()); got != 2 {
		t.Fatalf("len(InstanceIDs()) = %d, want 2", got)
	}
	if got := index.Reserved("instance-a"); got != 2 {
		t.Fatalf("Reserved() = %d, want 2", got)
	}
}

// Generation and tombstones.

func TestOpenNextGenerationClearsReservations(t *testing.T) {
	index := newTestIndex()
	openInstance(t, index, "instance-a", "dungeon-a", 1, 50)
	attachClass(t, index, "instance-a", "tank", 1)
	commitReservation(t, index, "instance-a", 1, "tank", 5)
	commitReservation(t, index, "instance-a", 2, "tank", 5)
	if got := index.Reserved("instance-a"); got != 10 {
		t.Fatalf("Reserved() = %d, want 10", got)
	}
	next := openInstance(t, index, "instance-a", "dungeon-a", 2, 80)
	if next.Generation != 2 || next.Slots != 80 || next.Reserved != 0 || next.Classes != 1 {
		t.Fatalf("instance view = %+v, want generation 2 with eighty slots and one class", next)
	}
	if got := index.Reserved("instance-a"); got != 0 {
		t.Fatalf("Reserved() after the switch = %d, want 0", got)
	}
	if got := index.Available("instance-a"); got != 80 {
		t.Fatalf("Available() after the switch = %d, want 80", got)
	}
	if got := len(index.Reservations("instance-a")); got != 0 {
		t.Fatalf("len(Reservations()) after the switch = %d, want 0", got)
	}
	if _, ok := index.Reservation("instance-a", 1); ok {
		t.Fatalf("Reservation() still reports a batch of the old generation")
	}
	commitReservation(t, index, "instance-a", 3, "tank", 4)
	if got := index.Available("instance-a"); got != 76 {
		t.Fatalf("Available() = %d, want 76", got)
	}
}

func TestRetireWritesTombstoneAndRetainsSlots(t *testing.T) {
	limits := testDungeonLimits()
	limits.MaxTombstones = 2
	limits.MaxRetainedSlots = 50
	index := impl.NewDungeonInstanceIndex(limits)
	openInstance(t, index, "instance-a", "dungeon-a", 1, 40)
	attachClass(t, index, "instance-a", "tank", 1)
	commitReservation(t, index, "instance-a", 1, "tank", 2)
	if err := index.Retire("instance-a"); !errors.Is(err, impl.ErrInstanceBusy) {
		t.Fatalf("retire with a reservation error = %v, want ErrInstanceBusy", err)
	}
	if err := index.Rollback("instance-a", 1); err != nil {
		t.Fatalf("Rollback failed: %v", err)
	}
	if err := index.Retire("instance-a"); err != nil {
		t.Fatalf("Retire failed: %v", err)
	}
	if !index.Retired("instance-a") {
		t.Fatalf("Retired() = false, want true")
	}
	if _, err := index.Attach("instance-a", "healer", 1); !errors.Is(err, impl.ErrInstanceRetired) {
		t.Fatalf("attach after retire error = %v, want ErrInstanceRetired", err)
	}
	if _, err := index.Commit("instance-a", 2, "tank", 1); !errors.Is(err, impl.ErrInstanceRetired) {
		t.Fatalf("commit after retire error = %v, want ErrInstanceRetired", err)
	}
	if view, ok := index.Instance("instance-a"); !ok || !view.Retired {
		t.Fatalf("Instance() = %+v/%v, want a destroyed instance", view, ok)
	}
	tombstone, ok := index.Tombstone("instance-a")
	if !ok || tombstone.Instance != "instance-a" || tombstone.Generation != 1 || tombstone.Reserved != 0 || tombstone.Retained != 40 {
		t.Fatalf("Tombstone() = %+v/%v, want a clean tombstone retaining forty slots", tombstone, ok)
	}
	if got := len(index.Tombstones()); got != 1 {
		t.Fatalf("len(Tombstones()) = %d, want 1", got)
	}
	if got := index.RetainedSlots(); got != 40 {
		t.Fatalf("RetainedSlots() = %d, want 40", got)
	}
	openInstance(t, index, "instance-b", "dungeon-b", 1, 30)
	if err := index.Retire("instance-b"); !errors.Is(err, impl.ErrRetainedCap) {
		t.Fatalf("retained over capacity error = %v, want ErrRetainedCap", err)
	}
	if got := index.PruneTombstones(0); got != 1 {
		t.Fatalf("PruneTombstones(0) = %d, want 1", got)
	}
	if got := index.RetainedSlots(); got != 0 {
		t.Fatalf("RetainedSlots() after pruning = %d, want 0", got)
	}
	if err := index.Retire("instance-b"); err != nil {
		t.Fatalf("Retire after pruning failed: %v", err)
	}
	if got := index.RetainedSlots(); got != 30 {
		t.Fatalf("RetainedSlots() = %d, want 30", got)
	}
}

// Export and load.

func TestExportLoadRoundTripRestoresIndex(t *testing.T) {
	index := newTestIndex()
	openInstance(t, index, "instance-a", "dungeon-a", 1, 60)
	attachClass(t, index, "instance-a", "tank", 2)
	commitReservation(t, index, "instance-a", 5, "tank", 4)
	openInstance(t, index, "instance-b", "dungeon-b", 1, 30)
	attachClass(t, index, "instance-b", "healer", 1)
	commitReservation(t, index, "instance-b", 6, "healer", 3)
	if err := index.Rollback("instance-b", 6); err != nil {
		t.Fatalf("Rollback failed: %v", err)
	}
	if err := index.Retire("instance-b"); err != nil {
		t.Fatalf("Retire failed: %v", err)
	}
	snapshot, err := index.ExportLedger()
	if err != nil {
		t.Fatalf("ExportLedger failed: %v", err)
	}
	if got := index.EncodedSize(); got <= 0 {
		t.Fatalf("EncodedSize() = %d, want a positive byte count", got)
	}
	if got := index.CachedBytes(); got <= 0 {
		t.Fatalf("CachedBytes() = %d, want a positive byte count", got)
	}
	restored := impl.NewDungeonInstanceIndex(testDungeonLimits())
	if err := restored.LoadLedger(snapshot); err != nil {
		t.Fatalf("LoadLedger failed: %v", err)
	}
	if got := restored.Limits(); got != testDungeonLimits() {
		t.Fatalf("restored Limits() = %+v, want %+v", got, testDungeonLimits())
	}
	if got := restored.Generation("instance-a"); got != 1 {
		t.Fatalf("restored Generation() = %d, want 1", got)
	}
	if got := restored.Reserved("instance-a"); got != 8 {
		t.Fatalf("restored Reserved() = %d, want 8", got)
	}
	if got := restored.Available("instance-a"); got != 52 {
		t.Fatalf("restored Available() = %d, want 52", got)
	}
	if reservation, ok := restored.Reservation("instance-a", 5); !ok || reservation.Slots != 8 {
		t.Fatalf("restored Reservation() = %+v/%v, want the eight-slot batch", reservation, ok)
	}
	if classes := restored.SlotClasses("instance-a"); len(classes) != 1 || classes[0].Weight != 2 {
		t.Fatalf("restored SlotClasses() = %+v, want the weight-2 class", classes)
	}
	if tombstones := restored.Tombstones(); len(tombstones) != 1 || tombstones[0] != "instance-b" {
		t.Fatalf("restored Tombstones() = %+v, want [instance-b]", tombstones)
	}
	if got := restored.RetainedSlots(); got != 30 {
		t.Fatalf("restored RetainedSlots() = %d, want 30", got)
	}
	if stats := restored.Stats(); stats.Reserved != 8 || stats.Tombstones != 1 || stats.Retained != 30 {
		t.Fatalf("restored stats = %+v, want eight reserved, one tombstone and thirty retained", stats)
	}
	commitReservation(t, restored, "instance-a", 7, "tank", 2)
	if got := restored.Reserved("instance-a"); got != 12 {
		t.Fatalf("Reserved() after restore and commit = %d, want 12", got)
	}
}

func TestLoadLedgerRejectsMalformedAndKeepsState(t *testing.T) {
	index := newTestIndex()
	openInstance(t, index, "instance-a", "dungeon-a", 1, 40)
	attachClass(t, index, "instance-a", "tank", 1)
	commitReservation(t, index, "instance-a", 1, "tank", 2)
	if err := index.LoadLedger(impl.DungeonSnapshot{}); !errors.Is(err, impl.ErrBadSnapshot) {
		t.Fatalf("empty snapshot error = %v, want ErrBadSnapshot", err)
	}
	if got := index.Reserved("instance-a"); got != 2 {
		t.Fatalf("Reserved() after rejected load = %d, want 2", got)
	}
	if got := len(index.InstanceIDs()); got != 1 {
		t.Fatalf("len(InstanceIDs()) after rejected load = %d, want 1", got)
	}
}

// Concurrency.

func TestConcurrentDistinctBatchesAllCommitted(t *testing.T) {
	index := newTestIndex()
	openInstance(t, index, "instance-a", "dungeon-a", 1, 1000)
	attachClass(t, index, "instance-a", "tank", 1)
	const workers = 8
	var wg sync.WaitGroup
	errs := make([]error, workers)
	wg.Add(workers)
	for i := 0; i < workers; i++ {
		go func(i int) {
			defer wg.Done()
			_, errs[i] = index.Commit("instance-a", uint64(i+1), "tank", 1)
		}(i)
	}
	wg.Wait()
	for i, err := range errs {
		if err != nil {
			t.Fatalf("batch %d failed: %v", i, err)
		}
	}
	if got := index.Reserved("instance-a"); got != workers {
		t.Fatalf("Reserved() = %d, want %d", got, workers)
	}
	if got := len(index.Reservations("instance-a")); got != workers {
		t.Fatalf("len(Reservations()) = %d, want %d", got, workers)
	}
	if stats := index.Stats(); stats.Committed != workers {
		t.Fatalf("stats = %+v, want %d commits", stats, workers)
	}
	for i := 0; i < workers; i++ {
		if _, ok := index.Reservation("instance-a", uint64(i+1)); !ok {
			t.Fatalf("batch %d missing from the index", i+1)
		}
	}
}
