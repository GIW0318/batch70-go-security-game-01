package task

import (
	"errors"
	"sync"
	"testing"

	impl "gsb/batch70-go-game-vehicle-mount-quota"
)

func testMountLimits() impl.VehicleLimits {
	return impl.VehicleLimits{
		MaxVehicles:            8,
		MaxMountsPerVehicle:    4,
		MaxLoadPerVehicle:      1000,
		MaxBatchLoad:           64,
		MaxOutstandingMounting: 16,
		MaxTombstones:          8,
	}
}

func newTestBook() *impl.VehicleMountBook {
	return impl.NewVehicleMountBook(testMountLimits())
}

func openVehicle(t *testing.T, book *impl.VehicleMountBook, id string, capacity int) impl.VehicleView {
	t.Helper()
	view, err := book.Open(id, capacity)
	if err != nil {
		t.Fatalf("Open(%q, %d) failed: %v", id, capacity, err)
	}
	return view
}

func attachMount(t *testing.T, book *impl.VehicleMountBook, vehicleID, mountID string, capacity int) impl.MountView {
	t.Helper()
	view, err := book.Attach(vehicleID, mountID, capacity)
	if err != nil {
		t.Fatalf("Attach(%q, %q, %d) failed: %v", vehicleID, mountID, capacity, err)
	}
	return view
}

func commitMounting(t *testing.T, book *impl.VehicleMountBook, vehicleID string, batch uint64, mountID string, load int) impl.MountingView {
	t.Helper()
	view, err := book.Commit(vehicleID, batch, mountID, load)
	if err != nil {
		t.Fatalf("Commit(%q, %d, %q, %d) failed: %v", vehicleID, batch, mountID, load, err)
	}
	return view
}

// Construction.

func TestNewBookStartsEmpty(t *testing.T) {
	book := newTestBook()
	if got := len(book.VehicleIDs()); got != 0 {
		t.Fatalf("len(VehicleIDs()) = %d, want 0", got)
	}
	if got := book.Limits(); got != testMountLimits() {
		t.Fatalf("Limits() = %+v, want %+v", got, testMountLimits())
	}
	if got := book.Load("vehicle-a"); got != 0 {
		t.Fatalf("Load() = %d, want 0", got)
	}
	if got := book.Available("vehicle-a"); got != 0 {
		t.Fatalf("Available() = %d, want 0", got)
	}
}

func TestApplyLimitsReplacesAndRejectsInvalid(t *testing.T) {
	book := newTestBook()
	limits := impl.VehicleLimits{
		MaxVehicles:            3,
		MaxMountsPerVehicle:    2,
		MaxLoadPerVehicle:      50,
		MaxBatchLoad:           8,
		MaxOutstandingMounting: 4,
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
	cases := []impl.VehicleLimits{
		{MaxVehicles: 0, MaxMountsPerVehicle: 2, MaxLoadPerVehicle: 50, MaxBatchLoad: 8, MaxOutstandingMounting: 4, MaxTombstones: 2},
		{MaxVehicles: 3, MaxMountsPerVehicle: 0, MaxLoadPerVehicle: 50, MaxBatchLoad: 8, MaxOutstandingMounting: 4, MaxTombstones: 2},
		{MaxVehicles: 3, MaxMountsPerVehicle: 2, MaxLoadPerVehicle: 0, MaxBatchLoad: 8, MaxOutstandingMounting: 4, MaxTombstones: 2},
		{MaxVehicles: 3, MaxMountsPerVehicle: 2, MaxLoadPerVehicle: 50, MaxBatchLoad: 0, MaxOutstandingMounting: 4, MaxTombstones: 2},
		{MaxVehicles: 3, MaxMountsPerVehicle: 2, MaxLoadPerVehicle: 50, MaxBatchLoad: 8, MaxOutstandingMounting: 0, MaxTombstones: 2},
		{MaxVehicles: 3, MaxMountsPerVehicle: 2, MaxLoadPerVehicle: 50, MaxBatchLoad: 8, MaxOutstandingMounting: 4, MaxTombstones: 0},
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

func TestOpenRegistersVehicle(t *testing.T) {
	book := newTestBook()
	view := openVehicle(t, book, "vehicle-a", 120)
	if view.ID != "vehicle-a" || view.Capacity != 120 || view.Loaded != 0 || view.Mounts != 0 || view.Generation != 1 || view.Retired {
		t.Fatalf("vehicle view = %+v, want a fresh vehicle with a load budget of 120", view)
	}
	if got := book.Generation("vehicle-a"); got != 1 {
		t.Fatalf("Generation() = %d, want 1", got)
	}
	if got := book.Available("vehicle-a"); got != 120 {
		t.Fatalf("Available() = %d, want 120", got)
	}
	if stats := book.Stats(); stats.Vehicles != 1 || stats.Loaded != 0 || stats.Commits != 0 {
		t.Fatalf("stats = %+v, want one vehicle without load", stats)
	}
}

func TestOpenRejectsDuplicateAndZeroCapacity(t *testing.T) {
	book := newTestBook()
	openVehicle(t, book, "vehicle-a", 120)
	if _, err := book.Open("vehicle-a", 80); !errors.Is(err, impl.ErrVehicleExists) {
		t.Fatalf("duplicate vehicle error = %v, want ErrVehicleExists", err)
	}
	if _, err := book.Open("vehicle-b", 0); !errors.Is(err, impl.ErrInvalidArgument) {
		t.Fatalf("zero capacity error = %v, want ErrInvalidArgument", err)
	}
	if _, err := book.Open("", 10); !errors.Is(err, impl.ErrInvalidArgument) {
		t.Fatalf("empty identifier error = %v, want ErrInvalidArgument", err)
	}
	if got := len(book.VehicleIDs()); got != 1 {
		t.Fatalf("len(VehicleIDs()) = %d, want 1", got)
	}
}

// Main lifecycle.

func TestAttachRegistersMountPoint(t *testing.T) {
	book := newTestBook()
	openVehicle(t, book, "vehicle-a", 120)
	view := attachMount(t, book, "vehicle-a", "saddle", 40)
	if view.Vehicle != "vehicle-a" || view.Mount != "saddle" || view.Capacity != 40 || view.Loaded != 0 || view.Generation != 1 {
		t.Fatalf("mount = %+v, want an empty saddle mount of capacity 40", view)
	}
	attachMount(t, book, "vehicle-a", "rack", 20)
	if stats := book.Stats(); stats.Mounts != 2 {
		t.Fatalf("stats = %+v, want two mount points", stats)
	}
	if view, ok := book.Vehicle("vehicle-a"); !ok || view.Mounts != 2 {
		t.Fatalf("Vehicle() = %+v/%v, want two mounts on the vehicle", view, ok)
	}
}

func TestAttachRejectsDuplicateAndUnknownVehicle(t *testing.T) {
	book := newTestBook()
	openVehicle(t, book, "vehicle-a", 120)
	attachMount(t, book, "vehicle-a", "saddle", 40)
	if _, err := book.Attach("vehicle-a", "saddle", 40); !errors.Is(err, impl.ErrMountExists) {
		t.Fatalf("duplicate mount error = %v, want ErrMountExists", err)
	}
	if _, err := book.Attach("vehicle-a", "rack", 0); !errors.Is(err, impl.ErrInvalidArgument) {
		t.Fatalf("zero mount capacity error = %v, want ErrInvalidArgument", err)
	}
	if _, err := book.Attach("vehicle-missing", "rack", 10); !errors.Is(err, impl.ErrVehicleNotFound) {
		t.Fatalf("unknown vehicle error = %v, want ErrVehicleNotFound", err)
	}
	if stats := book.Stats(); stats.Mounts != 1 {
		t.Fatalf("stats = %+v, want one mount after the rejections", stats)
	}
}

func TestCommitBooksLoad(t *testing.T) {
	book := newTestBook()
	openVehicle(t, book, "vehicle-a", 100)
	attachMount(t, book, "vehicle-a", "saddle", 40)
	booked := commitMounting(t, book, "vehicle-a", 7, "saddle", 5)
	if booked.Vehicle != "vehicle-a" || booked.Mount != "saddle" || booked.Batch != 7 || booked.Units != 1 || booked.Load != 5 || booked.Generation != 2 {
		t.Fatalf("mounting = %+v, want batch 7 charging five units at generation 2", booked)
	}
	if got := book.Load("vehicle-a"); got != 5 {
		t.Fatalf("Load() = %d, want 5", got)
	}
	if got := book.Available("vehicle-a"); got != 95 {
		t.Fatalf("Available() = %d, want 95", got)
	}
	if mount, ok := book.Mount("vehicle-a", "saddle"); !ok || mount.Loaded != 5 {
		t.Fatalf("Mount() = %+v/%v, want five units of load on the saddle", mount, ok)
	}
	if stored, ok := book.Mounting("vehicle-a", 7); !ok || stored.Load != 5 {
		t.Fatalf("Mounting() = %+v/%v, want the booked batch", stored, ok)
	}
	if got := len(book.Mountings("vehicle-a")); got != 1 {
		t.Fatalf("len(Mountings()) = %d, want 1", got)
	}
	if stats := book.Stats(); stats.Commits != 1 || stats.Loaded != 5 {
		t.Fatalf("stats = %+v, want one mounting of five units", stats)
	}
}

func TestRollbackReleasesLoad(t *testing.T) {
	book := newTestBook()
	openVehicle(t, book, "vehicle-a", 100)
	attachMount(t, book, "vehicle-a", "saddle", 40)
	commitMounting(t, book, "vehicle-a", 4, "saddle", 6)
	if err := book.Rollback("vehicle-a", 4); err != nil {
		t.Fatalf("Rollback failed: %v", err)
	}
	if _, ok := book.Mounting("vehicle-a", 4); ok {
		t.Fatalf("Mounting() still reports the rolled back batch")
	}
	if got := book.Load("vehicle-a"); got != 0 {
		t.Fatalf("Load() = %d, want 0", got)
	}
	if got := book.Available("vehicle-a"); got != 100 {
		t.Fatalf("Available() = %d, want the full budget", got)
	}
	if mount, ok := book.Mount("vehicle-a", "saddle"); !ok || mount.Loaded != 0 {
		t.Fatalf("Mount() = %+v/%v, want an empty saddle after rollback", mount, ok)
	}
	if got := book.Generation("vehicle-a"); got != 2 {
		t.Fatalf("Generation() = %d, want the charge generation to survive a rollback", got)
	}
	if stats := book.Stats(); stats.Rollbacks != 1 || stats.Commits != 1 {
		t.Fatalf("stats = %+v, want one rollback after one charge", stats)
	}
}

func TestMountingsReconcileWithVehicle(t *testing.T) {
	book := newTestBook()
	openVehicle(t, book, "vehicle-a", 20)
	attachMount(t, book, "vehicle-a", "saddle", 12)
	commitMounting(t, book, "vehicle-a", 1, "saddle", 3)
	commitMounting(t, book, "vehicle-a", 2, "saddle", 5)
	if got := book.Load("vehicle-a"); got != 8 {
		t.Fatalf("Load() = %d, want 8", got)
	}
	if got := book.Available("vehicle-a"); got != 12 {
		t.Fatalf("Available() = %d, want 12", got)
	}
	if view, ok := book.Vehicle("vehicle-a"); !ok || view.Loaded != 8 || view.Capacity != 20 {
		t.Fatalf("Vehicle() = %+v/%v, want eight of twenty load units", view, ok)
	}
	if got := len(book.Mountings("vehicle-a")); got != 2 {
		t.Fatalf("len(Mountings()) = %d, want 2", got)
	}
	if got := book.Generation("vehicle-a"); got != 3 {
		t.Fatalf("Generation() = %d, want 3 after two charges", got)
	}
	if stats := book.Stats(); stats.Commits != 2 || stats.Loaded != 8 {
		t.Fatalf("stats = %+v, want two charges of eight units", stats)
	}
}

// Rejections.

func TestCommitRejectsUnknownMountAndOverload(t *testing.T) {
	book := newTestBook()
	openVehicle(t, book, "vehicle-a", 100)
	attachMount(t, book, "vehicle-a", "saddle", 10)
	if _, err := book.Commit("vehicle-a", 1, "rack", 1); !errors.Is(err, impl.ErrMountNotFound) {
		t.Fatalf("unknown mount error = %v, want ErrMountNotFound", err)
	}
	commitMounting(t, book, "vehicle-a", 2, "saddle", 6)
	if _, err := book.Commit("vehicle-a", 3, "saddle", 5); !errors.Is(err, impl.ErrLoadExhausted) {
		t.Fatalf("mount overload error = %v, want ErrLoadExhausted", err)
	}
	if _, err := book.Commit("vehicle-a", 4, "saddle", 0); !errors.Is(err, impl.ErrInvalidArgument) {
		t.Fatalf("zero load error = %v, want ErrInvalidArgument", err)
	}
	if _, err := book.Commit("vehicle-a", 5, "saddle", 65); !errors.Is(err, impl.ErrMountingTooLarge) {
		t.Fatalf("oversized batch error = %v, want ErrMountingTooLarge", err)
	}
	if got := book.Load("vehicle-a"); got != 6 {
		t.Fatalf("Load() after rejections = %d, want 6", got)
	}
	if stats := book.Stats(); stats.Commits != 1 || stats.Rejected == 0 {
		t.Fatalf("stats = %+v, want one charge and recorded rejections", stats)
	}
}

func TestCommitRejectsVehicleOverloadAndDuplicateBatch(t *testing.T) {
	book := newTestBook()
	openVehicle(t, book, "vehicle-a", 10)
	attachMount(t, book, "vehicle-a", "saddle", 10)
	commitMounting(t, book, "vehicle-a", 1, "saddle", 6)
	if _, err := book.Commit("vehicle-a", 2, "saddle", 5); !errors.Is(err, impl.ErrLoadExhausted) {
		t.Fatalf("vehicle overload error = %v, want ErrLoadExhausted", err)
	}
	if _, err := book.Commit("vehicle-a", 1, "saddle", 1); !errors.Is(err, impl.ErrMountingExists) {
		t.Fatalf("duplicate batch error = %v, want ErrMountingExists", err)
	}
	if _, err := book.Commit("vehicle-missing", 3, "saddle", 1); !errors.Is(err, impl.ErrVehicleNotFound) {
		t.Fatalf("unknown vehicle error = %v, want ErrVehicleNotFound", err)
	}
	if got := book.Load("vehicle-a"); got != 6 {
		t.Fatalf("Load() = %d, want 6", got)
	}
}

// Quotas.

func TestVehicleQuotaRejectsExtra(t *testing.T) {
	limits := testMountLimits()
	limits.MaxVehicles = 2
	book := impl.NewVehicleMountBook(limits)
	openVehicle(t, book, "vehicle-a", 10)
	openVehicle(t, book, "vehicle-b", 10)
	if _, err := book.Open("vehicle-c", 10); !errors.Is(err, impl.ErrVehicleCap) {
		t.Fatalf("vehicle over capacity error = %v, want ErrVehicleCap", err)
	}
	if got := len(book.VehicleIDs()); got != 2 {
		t.Fatalf("len(VehicleIDs()) = %d, want 2", got)
	}
}

func TestMountAndOutstandingQuotaRejectsExtra(t *testing.T) {
	limits := testMountLimits()
	limits.MaxMountsPerVehicle = 2
	limits.MaxOutstandingMounting = 2
	book := impl.NewVehicleMountBook(limits)
	openVehicle(t, book, "vehicle-a", 100)
	attachMount(t, book, "vehicle-a", "saddle", 40)
	attachMount(t, book, "vehicle-a", "rack", 40)
	if _, err := book.Attach("vehicle-a", "pannier", 40); !errors.Is(err, impl.ErrMountCap) {
		t.Fatalf("mount over capacity error = %v, want ErrMountCap", err)
	}
	commitMounting(t, book, "vehicle-a", 1, "saddle", 1)
	commitMounting(t, book, "vehicle-a", 2, "rack", 1)
	if _, err := book.Commit("vehicle-a", 3, "saddle", 1); !errors.Is(err, impl.ErrMountingCap) {
		t.Fatalf("mounting over capacity error = %v, want ErrMountingCap", err)
	}
	if got := book.Load("vehicle-a"); got != 2 {
		t.Fatalf("Load() = %d, want 2", got)
	}
}

// Retirement.

func TestRetireRefusesBusyAndReleasesSlot(t *testing.T) {
	limits := testMountLimits()
	limits.MaxVehicles = 2
	limits.MaxTombstones = 1
	book := impl.NewVehicleMountBook(limits)
	openVehicle(t, book, "vehicle-a", 100)
	openVehicle(t, book, "vehicle-b", 100)
	attachMount(t, book, "vehicle-a", "saddle", 40)
	commitMounting(t, book, "vehicle-a", 1, "saddle", 5)
	if err := book.Retire("vehicle-a"); !errors.Is(err, impl.ErrVehicleBusy) {
		t.Fatalf("retire with mounted load error = %v, want ErrVehicleBusy", err)
	}
	if err := book.Rollback("vehicle-a", 1); err != nil {
		t.Fatalf("Rollback failed: %v", err)
	}
	if err := book.Retire("vehicle-a"); err != nil {
		t.Fatalf("Retire failed: %v", err)
	}
	if !book.Retired("vehicle-a") {
		t.Fatalf("Retired() = false, want true")
	}
	if view, ok := book.Vehicle("vehicle-a"); !ok || !view.Retired {
		t.Fatalf("Vehicle() = %+v/%v, want a retired vehicle", view, ok)
	}
	if got := len(book.VehicleIDs()); got != 1 {
		t.Fatalf("len(VehicleIDs()) = %d, want the retired vehicle to leave the active table", got)
	}
	if _, err := book.Commit("vehicle-a", 2, "saddle", 1); !errors.Is(err, impl.ErrVehicleRetired) {
		t.Fatalf("commit after retire error = %v, want ErrVehicleRetired", err)
	}
	openVehicle(t, book, "vehicle-c", 100)
	if err := book.Retire("vehicle-b"); !errors.Is(err, impl.ErrTombstoneCap) {
		t.Fatalf("tombstone over capacity error = %v, want ErrTombstoneCap", err)
	}
	if book.Retired("vehicle-b") {
		t.Fatalf("Retired() = true after a rejected retire")
	}
	if stats := book.Stats(); stats.Retired != 1 || stats.Tombstones != 1 {
		t.Fatalf("stats = %+v, want one retired vehicle and one tombstone", stats)
	}
}

// Export and load.

func TestExportLoadRoundTripRestoresBook(t *testing.T) {
	book := newTestBook()
	openVehicle(t, book, "vehicle-a", 100)
	attachMount(t, book, "vehicle-a", "saddle", 40)
	commitMounting(t, book, "vehicle-a", 5, "saddle", 4)
	openVehicle(t, book, "vehicle-b", 60)
	attachMount(t, book, "vehicle-b", "rack", 20)
	commitMounting(t, book, "vehicle-b", 6, "rack", 3)
	if err := book.Rollback("vehicle-b", 6); err != nil {
		t.Fatalf("Rollback failed: %v", err)
	}
	if err := book.Retire("vehicle-b"); err != nil {
		t.Fatalf("Retire failed: %v", err)
	}
	snapshot, err := book.ExportLedger()
	if err != nil {
		t.Fatalf("ExportLedger failed: %v", err)
	}
	restored := impl.NewVehicleMountBook(testMountLimits())
	if err := restored.LoadLedger(snapshot); err != nil {
		t.Fatalf("LoadLedger failed: %v", err)
	}
	if got := restored.Limits(); got != testMountLimits() {
		t.Fatalf("restored Limits() = %+v, want %+v", got, testMountLimits())
	}
	if got := restored.Generation("vehicle-a"); got != 2 {
		t.Fatalf("restored Generation() = %d, want 2", got)
	}
	if got := restored.Load("vehicle-a"); got != 4 {
		t.Fatalf("restored Load() = %d, want 4", got)
	}
	if view, ok := restored.Vehicle("vehicle-a"); !ok || view.Capacity != 100 || view.Loaded != 4 || view.Mounts != 1 {
		t.Fatalf("restored Vehicle() = %+v/%v, want four of one hundred load units", view, ok)
	}
	if mount, ok := restored.Mount("vehicle-a", "saddle"); !ok || mount.Loaded != 4 {
		t.Fatalf("restored Mount() = %+v/%v, want four units on the saddle", mount, ok)
	}
	if mounting, ok := restored.Mounting("vehicle-a", 5); !ok || mounting.Load != 4 {
		t.Fatalf("restored Mounting() = %+v/%v, want the four-unit batch", mounting, ok)
	}
	if !restored.Retired("vehicle-b") {
		t.Fatalf("restored Retired(vehicle-b) = false, want true")
	}
	if stats := restored.Stats(); stats.Loaded != 4 || stats.Tombstones != 1 {
		t.Fatalf("restored stats = %+v, want four load units and one tombstone", stats)
	}
	commitMounting(t, restored, "vehicle-a", 7, "saddle", 2)
	if got := restored.Load("vehicle-a"); got != 6 {
		t.Fatalf("Load() after restore and commit = %d, want 6", got)
	}
	if got := restored.Generation("vehicle-a"); got != 3 {
		t.Fatalf("Generation() after restore and commit = %d, want 3", got)
	}
}

func TestLoadLedgerRejectsMalformedAndKeepsState(t *testing.T) {
	book := newTestBook()
	openVehicle(t, book, "vehicle-a", 100)
	attachMount(t, book, "vehicle-a", "saddle", 40)
	commitMounting(t, book, "vehicle-a", 1, "saddle", 2)
	if err := book.LoadLedger(impl.MountSnapshot{}); !errors.Is(err, impl.ErrBadSnapshot) {
		t.Fatalf("empty snapshot error = %v, want ErrBadSnapshot", err)
	}
	if got := book.Load("vehicle-a"); got != 2 {
		t.Fatalf("Load() after rejected load = %d, want 2", got)
	}
	if _, ok := book.Mounting("vehicle-a", 1); !ok {
		t.Fatalf("Mounting() missing after rejected load")
	}
	if got := len(book.VehicleIDs()); got != 1 {
		t.Fatalf("len(VehicleIDs()) after rejected load = %d, want 1", got)
	}
	if stats := book.Stats(); stats.Commits != 1 || stats.Loaded != 2 {
		t.Fatalf("stats = %+v, want the original charge to survive", stats)
	}
}

// Concurrency.

func TestConcurrentCommitDifferentBatches(t *testing.T) {
	book := newTestBook()
	openVehicle(t, book, "vehicle-a", 1000)
	attachMount(t, book, "vehicle-a", "saddle", 1000)
	const workers = 8
	var wg sync.WaitGroup
	errs := make([]error, workers)
	wg.Add(workers)
	for i := 0; i < workers; i++ {
		go func(i int) {
			defer wg.Done()
			_, errs[i] = book.Commit("vehicle-a", uint64(i+1), "saddle", 1)
		}(i)
	}
	wg.Wait()
	for i, err := range errs {
		if err != nil {
			t.Fatalf("batch %d failed: %v", i, err)
		}
	}
	if got := book.Load("vehicle-a"); got != workers {
		t.Fatalf("Load() = %d, want %d", got, workers)
	}
	if mount, ok := book.Mount("vehicle-a", "saddle"); !ok || mount.Loaded != workers {
		t.Fatalf("Mount() = %+v/%v, want %d units of load", mount, ok, workers)
	}
	if got := book.Generation("vehicle-a"); got != workers+1 {
		t.Fatalf("Generation() = %d, want %d", got, workers+1)
	}
	if stats := book.Stats(); stats.Commits != workers || stats.Loaded != workers {
		t.Fatalf("stats = %+v, want %d charges and load units", stats, workers)
	}
	for i := 0; i < workers; i++ {
		if _, ok := book.Mounting("vehicle-a", uint64(i+1)); !ok {
			t.Fatalf("batch %d missing from the book", i+1)
		}
	}
}
