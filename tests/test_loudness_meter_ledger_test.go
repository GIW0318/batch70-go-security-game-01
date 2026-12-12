package task

import (
	"errors"
	"sync"
	"testing"

	impl "gsb/batch70-go-game-loudness-meter-ledger"
)

func testLoudnessLimits() impl.LoudnessLimits {
	return impl.LoudnessLimits{
		MaxBuses:            8,
		MaxPointsPerBus:     4,
		MaxEnergyPerBus:     1000,
		MaxBatchSize:        64,
		MaxOutstandingBatch: 16,
		MaxTombstones:       8,
	}
}

func newTestLedger() *impl.LoudnessMeterLedger {
	return impl.NewLoudnessMeterLedger(testLoudnessLimits())
}

func openBus(t *testing.T, ledger *impl.LoudnessMeterLedger, id string, generation uint64, budget int) impl.BusView {
	t.Helper()
	view, err := ledger.Open(id, generation, budget)
	if err != nil {
		t.Fatalf("Open(%q, %d, %d) failed: %v", id, generation, budget, err)
	}
	return view
}

func attachPoint(t *testing.T, ledger *impl.LoudnessMeterLedger, id, point string, weight int) impl.MeterPointView {
	t.Helper()
	view, err := ledger.Attach(id, point, weight)
	if err != nil {
		t.Fatalf("Attach(%q, %q, %d) failed: %v", id, point, weight, err)
	}
	return view
}

func commitBatch(t *testing.T, ledger *impl.LoudnessMeterLedger, id, point string, batch uint64, samples int) impl.EnergyBatchView {
	t.Helper()
	view, err := ledger.Commit(id, point, batch, samples)
	if err != nil {
		t.Fatalf("Commit(%q, %q, %d, %d) failed: %v", id, point, batch, samples, err)
	}
	return view
}

// Construction and limits.

func TestNewLedgerStartsEmptyAndRegistersBus(t *testing.T) {
	ledger := newTestLedger()
	if got := len(ledger.BusIDs()); got != 0 {
		t.Fatalf("len(BusIDs()) = %d, want 0", got)
	}
	if got := ledger.Limits(); got != testLoudnessLimits() {
		t.Fatalf("Limits() = %+v, want %+v", got, testLoudnessLimits())
	}
	view := openBus(t, ledger, "bus-a", 1, 200)
	if view.ID != "bus-a" || view.Generation != 1 || view.Budget != 200 || view.Energy != 0 || view.Points != 0 || view.Sealed != 0 {
		t.Fatalf("bus view = %+v, want generation 1 with a budget of 200", view)
	}
	if got := ledger.Generation("bus-a"); got != 1 {
		t.Fatalf("Generation() = %d, want 1", got)
	}
	if got := ledger.Energy("bus-a"); got != 0 {
		t.Fatalf("Energy() = %d, want 0", got)
	}
	if stats := ledger.Stats(); stats.Buses != 1 || stats.Points != 0 || stats.Energy != 0 {
		t.Fatalf("stats = %+v, want one bus without energy", stats)
	}
}

func TestApplyLimitsReplacesAndRejectsInvalid(t *testing.T) {
	ledger := newTestLedger()
	limits := impl.LoudnessLimits{
		MaxBuses:            3,
		MaxPointsPerBus:     2,
		MaxEnergyPerBus:     80,
		MaxBatchSize:        8,
		MaxOutstandingBatch: 4,
		MaxTombstones:       2,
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
	cases := []impl.LoudnessLimits{
		{MaxBuses: 0, MaxPointsPerBus: 2, MaxEnergyPerBus: 80, MaxBatchSize: 8, MaxOutstandingBatch: 4, MaxTombstones: 2},
		{MaxBuses: 3, MaxPointsPerBus: 0, MaxEnergyPerBus: 80, MaxBatchSize: 8, MaxOutstandingBatch: 4, MaxTombstones: 2},
		{MaxBuses: 3, MaxPointsPerBus: 2, MaxEnergyPerBus: 0, MaxBatchSize: 8, MaxOutstandingBatch: 4, MaxTombstones: 2},
		{MaxBuses: 3, MaxPointsPerBus: 2, MaxEnergyPerBus: 80, MaxBatchSize: 0, MaxOutstandingBatch: 4, MaxTombstones: 2},
		{MaxBuses: 3, MaxPointsPerBus: 2, MaxEnergyPerBus: 80, MaxBatchSize: 8, MaxOutstandingBatch: 0, MaxTombstones: 2},
		{MaxBuses: 3, MaxPointsPerBus: 2, MaxEnergyPerBus: 80, MaxBatchSize: 8, MaxOutstandingBatch: 4, MaxTombstones: 0},
	}
	for i, invalid := range cases {
		if _, err := ledger.ApplyLimits(invalid); !errors.Is(err, impl.ErrInvalidArgument) {
			t.Fatalf("case %d: ApplyLimits error = %v, want ErrInvalidArgument", i, err)
		}
	}
	if got := ledger.Limits(); got != limits {
		t.Fatalf("Limits() = %+v, want the accepted bounds", got)
	}
}

// Main lifecycle.

func TestOpenRejectsDuplicateAndStaleGeneration(t *testing.T) {
	ledger := newTestLedger()
	openBus(t, ledger, "bus-a", 1, 100)
	if _, err := ledger.Open("bus-a", 1, 100); !errors.Is(err, impl.ErrBusExists) {
		t.Fatalf("duplicate generation error = %v, want ErrBusExists", err)
	}
	if _, err := ledger.Open("bus-a", 0, 100); !errors.Is(err, impl.ErrInvalidArgument) {
		t.Fatalf("zero generation error = %v, want ErrInvalidArgument", err)
	}
	next := openBus(t, ledger, "bus-a", 2, 90)
	if next.Generation != 2 || next.Budget != 90 {
		t.Fatalf("next generation = %+v, want generation 2 with a budget of 90", next)
	}
	if _, err := ledger.Open("bus-a", 1, 100); !errors.Is(err, impl.ErrStaleGeneration) {
		t.Fatalf("stale generation error = %v, want ErrStaleGeneration", err)
	}
}

func TestAttachRegistersMeterPoint(t *testing.T) {
	ledger := newTestLedger()
	openBus(t, ledger, "bus-a", 1, 100)
	view := attachPoint(t, ledger, "bus-a", "dialogue", 3)
	if view.Bus != "bus-a" || view.Point != "dialogue" || view.Weight != 3 || view.Generation != 1 || view.Retired {
		t.Fatalf("meter point = %+v, want dialogue with weight 3", view)
	}
	if points := ledger.Points("bus-a"); len(points) != 1 || points[0].Point != "dialogue" {
		t.Fatalf("Points() = %+v, want one dialogue point", points)
	}
	if got := ledger.Energy("bus-a"); got != 0 {
		t.Fatalf("Energy() = %d, want 0", got)
	}
	if stats := ledger.Stats(); stats.Points != 1 || stats.Sealed != 0 {
		t.Fatalf("stats = %+v, want one point without batches", stats)
	}
}

func TestCommitAccumulatesEnergyAndSealsBatch(t *testing.T) {
	ledger := newTestLedger()
	openBus(t, ledger, "bus-a", 1, 100)
	attachPoint(t, ledger, "bus-a", "dialogue", 3)
	sealed := commitBatch(t, ledger, "bus-a", "dialogue", 7, 5)
	if sealed.Bus != "bus-a" || sealed.Point != "dialogue" || sealed.Batch != 7 || sealed.Samples != 5 || sealed.Energy != 15 || sealed.Generation != 1 {
		t.Fatalf("batch = %+v, want five samples at weight 3 for fifteen energy", sealed)
	}
	if got := ledger.Energy("bus-a"); got != 15 {
		t.Fatalf("Energy() = %d, want 15", got)
	}
	if got := ledger.Outstanding("bus-a"); got != 1 {
		t.Fatalf("Outstanding() = %d, want 1", got)
	}
	if view, ok := ledger.Bus("bus-a"); !ok || view.Energy != 15 || view.Sealed != 1 || view.Points != 1 {
		t.Fatalf("Bus() = %+v/%v, want fifteen energy over one sealed batch", view, ok)
	}
	if stats := ledger.Stats(); stats.Sealed != 1 || stats.Energy != 15 {
		t.Fatalf("stats = %+v, want one seal holding fifteen energy", stats)
	}
}

func TestRollbackReturnsEnergy(t *testing.T) {
	ledger := newTestLedger()
	openBus(t, ledger, "bus-a", 1, 100)
	attachPoint(t, ledger, "bus-a", "music", 4)
	commitBatch(t, ledger, "bus-a", "music", 3, 5)
	if err := ledger.Rollback("bus-a", 3); err != nil {
		t.Fatalf("Rollback failed: %v", err)
	}
	if got := ledger.Energy("bus-a"); got != 0 {
		t.Fatalf("Energy() = %d, want 0", got)
	}
	if got := ledger.Outstanding("bus-a"); got != 0 {
		t.Fatalf("Outstanding() = %d, want 0", got)
	}
	if stats := ledger.Stats(); stats.RolledBack != 1 || stats.Sealed != 0 {
		t.Fatalf("stats = %+v, want one rollback and no seal", stats)
	}
	if err := ledger.Rollback("bus-a", 3); !errors.Is(err, impl.ErrBatchNotFound) {
		t.Fatalf("repeated rollback error = %v, want ErrBatchNotFound", err)
	}
}

// Rejections.

func TestAttachRejectsDuplicateZeroAndUnknownBus(t *testing.T) {
	ledger := newTestLedger()
	openBus(t, ledger, "bus-a", 1, 100)
	attachPoint(t, ledger, "bus-a", "dialogue", 2)
	if _, err := ledger.Attach("bus-a", "dialogue", 2); !errors.Is(err, impl.ErrPointExists) {
		t.Fatalf("duplicate point error = %v, want ErrPointExists", err)
	}
	if _, err := ledger.Attach("bus-a", "effects", 0); !errors.Is(err, impl.ErrInvalidArgument) {
		t.Fatalf("zero weight error = %v, want ErrInvalidArgument", err)
	}
	if _, err := ledger.Attach("bus-missing", "effects", 1); !errors.Is(err, impl.ErrBusNotFound) {
		t.Fatalf("unknown bus error = %v, want ErrBusNotFound", err)
	}
	if points := ledger.Points("bus-a"); len(points) != 1 {
		t.Fatalf("Points() = %+v, want one point", points)
	}
}

func TestCommitRejectsDuplicateBatchAndUnknownPoint(t *testing.T) {
	ledger := newTestLedger()
	openBus(t, ledger, "bus-a", 1, 100)
	attachPoint(t, ledger, "bus-a", "dialogue", 2)
	if _, err := ledger.Commit("bus-a", "missing", 1, 5); !errors.Is(err, impl.ErrPointNotFound) {
		t.Fatalf("unknown point error = %v, want ErrPointNotFound", err)
	}
	commitBatch(t, ledger, "bus-a", "dialogue", 4, 5)
	if _, err := ledger.Commit("bus-a", "dialogue", 4, 5); !errors.Is(err, impl.ErrBatchExists) {
		t.Fatalf("duplicate batch error = %v, want ErrBatchExists", err)
	}
	if got := ledger.Energy("bus-a"); got != 10 {
		t.Fatalf("Energy() after the duplicate = %d, want 10", got)
	}
	if got := ledger.Outstanding("bus-a"); got != 1 {
		t.Fatalf("Outstanding() after the duplicate = %d, want 1", got)
	}
}

func TestCommitRejectsOversizeAndOverBudget(t *testing.T) {
	ledger := newTestLedger()
	openBus(t, ledger, "bus-a", 1, 100)
	attachPoint(t, ledger, "bus-a", "dialogue", 2)
	if _, err := ledger.Commit("bus-a", "dialogue", 8, 0); !errors.Is(err, impl.ErrInvalidArgument) {
		t.Fatalf("zero samples error = %v, want ErrInvalidArgument", err)
	}
	if _, err := ledger.Commit("bus-a", "dialogue", 9, 65); !errors.Is(err, impl.ErrBatchTooLarge) {
		t.Fatalf("oversize batch error = %v, want ErrBatchTooLarge", err)
	}
	if _, err := ledger.Commit("bus-a", "dialogue", 10, 60); !errors.Is(err, impl.ErrEnergyExhausted) {
		t.Fatalf("over budget error = %v, want ErrEnergyExhausted", err)
	}
	if got := ledger.Energy("bus-a"); got != 0 {
		t.Fatalf("Energy() after rejections = %d, want 0", got)
	}
	if stats := ledger.Stats(); stats.Rejected == 0 {
		t.Fatalf("stats = %+v, want recorded rejections", stats)
	}
}

// Generation and tombstones.

func TestOpenNextGenerationClearsBatches(t *testing.T) {
	ledger := newTestLedger()
	openBus(t, ledger, "bus-a", 1, 100)
	attachPoint(t, ledger, "bus-a", "dialogue", 1)
	commitBatch(t, ledger, "bus-a", "dialogue", 1, 30)
	commitBatch(t, ledger, "bus-a", "dialogue", 2, 20)
	if got := ledger.Energy("bus-a"); got != 50 {
		t.Fatalf("Energy() = %d, want 50", got)
	}
	next := openBus(t, ledger, "bus-a", 2, 80)
	if next.Generation != 2 || next.Budget != 80 || next.Energy != 0 || next.Points != 1 || next.Sealed != 0 {
		t.Fatalf("bus view = %+v, want generation 2 with a budget of 80 and one surviving point", next)
	}
	if got := ledger.Energy("bus-a"); got != 0 {
		t.Fatalf("Energy() after the switch = %d, want 0", got)
	}
	if got := ledger.Outstanding("bus-a"); got != 0 {
		t.Fatalf("Outstanding() after the switch = %d, want 0", got)
	}
	points := ledger.Points("bus-a")
	if len(points) != 1 || points[0].Generation != 2 {
		t.Fatalf("Points() = %+v, want the point to move to generation 2", points)
	}
	commitBatch(t, ledger, "bus-a", "dialogue", 3, 10)
	if got := ledger.Energy("bus-a"); got != 10 {
		t.Fatalf("Energy() after a new seal = %d, want 10", got)
	}
}

func TestRetireWritesTombstoneAndReleasesPoint(t *testing.T) {
	ledger := newTestLedger()
	openBus(t, ledger, "bus-a", 1, 100)
	attachPoint(t, ledger, "bus-a", "dialogue", 2)
	commitBatch(t, ledger, "bus-a", "dialogue", 5, 10)
	if err := ledger.Retire("bus-a", "dialogue"); !errors.Is(err, impl.ErrPointBusy) {
		t.Fatalf("retire with a sealed batch error = %v, want ErrPointBusy", err)
	}
	if err := ledger.Rollback("bus-a", 5); err != nil {
		t.Fatalf("Rollback failed: %v", err)
	}
	if err := ledger.Retire("bus-a", "dialogue"); err != nil {
		t.Fatalf("Retire failed: %v", err)
	}
	if !ledger.Retired("bus-a", "dialogue") {
		t.Fatalf("Retired() = false, want true")
	}
	if points := ledger.Points("bus-a"); len(points) != 0 {
		t.Fatalf("Points() = %+v, want the retired point to be gone", points)
	}
	tombstone, ok := ledger.Tombstone("bus-a", "dialogue")
	if !ok || tombstone.Bus != "bus-a" || tombstone.Point != "dialogue" || tombstone.Generation != 1 || tombstone.Energy != 0 {
		t.Fatalf("Tombstone() = %+v/%v, want a clean tombstone of generation 1", tombstone, ok)
	}
	if got := len(ledger.Tombstones()); got != 1 {
		t.Fatalf("len(Tombstones()) = %d, want 1", got)
	}
	if _, err := ledger.Commit("bus-a", "dialogue", 6, 1); !errors.Is(err, impl.ErrPointRetired) {
		t.Fatalf("commit after retire error = %v, want ErrPointRetired", err)
	}
	if _, err := ledger.Attach("bus-a", "dialogue", 2); !errors.Is(err, impl.ErrPointRetired) {
		t.Fatalf("attach after retire error = %v, want ErrPointRetired", err)
	}
	if stats := ledger.Stats(); stats.Retired != 1 || stats.Tombstones != 1 {
		t.Fatalf("stats = %+v, want one retirement and one tombstone", stats)
	}
}

func TestRetireRejectsUnknownRepeatedAndTombstoneCap(t *testing.T) {
	limits := testLoudnessLimits()
	limits.MaxTombstones = 1
	ledger := impl.NewLoudnessMeterLedger(limits)
	if err := ledger.Retire("bus-missing", "dialogue"); !errors.Is(err, impl.ErrPointNotFound) {
		t.Fatalf("unknown retire error = %v, want ErrPointNotFound", err)
	}
	openBus(t, ledger, "bus-a", 1, 50)
	attachPoint(t, ledger, "bus-a", "dialogue", 1)
	if err := ledger.Retire("bus-a", "dialogue"); err != nil {
		t.Fatalf("Retire failed: %v", err)
	}
	if err := ledger.Retire("bus-a", "dialogue"); !errors.Is(err, impl.ErrPointRetired) {
		t.Fatalf("repeated retire error = %v, want ErrPointRetired", err)
	}
	openBus(t, ledger, "bus-b", 1, 50)
	attachPoint(t, ledger, "bus-b", "music", 1)
	if err := ledger.Retire("bus-b", "music"); !errors.Is(err, impl.ErrTombstoneCap) {
		t.Fatalf("tombstone over capacity error = %v, want ErrTombstoneCap", err)
	}
	if ledger.Retired("bus-b", "music") {
		t.Fatalf("Retired() = true after a rejected retire")
	}
	if got := ledger.PruneTombstones(0); got != 1 {
		t.Fatalf("PruneTombstones(0) = %d, want 1", got)
	}
	if err := ledger.Retire("bus-b", "music"); err != nil {
		t.Fatalf("Retire after pruning failed: %v", err)
	}
}

// Quotas.

func TestBusQuotaRejectsExtraBus(t *testing.T) {
	limits := testLoudnessLimits()
	limits.MaxBuses = 2
	ledger := impl.NewLoudnessMeterLedger(limits)
	openBus(t, ledger, "bus-a", 1, 20)
	openBus(t, ledger, "bus-b", 1, 20)
	if _, err := ledger.Open("bus-c", 1, 20); !errors.Is(err, impl.ErrBusCap) {
		t.Fatalf("bus over capacity error = %v, want ErrBusCap", err)
	}
	if got := len(ledger.BusIDs()); got != 2 {
		t.Fatalf("len(BusIDs()) = %d, want 2", got)
	}
}

func TestPointQuotaRejectsExtraPoint(t *testing.T) {
	limits := testLoudnessLimits()
	limits.MaxPointsPerBus = 2
	ledger := impl.NewLoudnessMeterLedger(limits)
	openBus(t, ledger, "bus-a", 1, 50)
	attachPoint(t, ledger, "bus-a", "dialogue", 1)
	attachPoint(t, ledger, "bus-a", "music", 1)
	if _, err := ledger.Attach("bus-a", "effects", 1); !errors.Is(err, impl.ErrPointCap) {
		t.Fatalf("point over capacity error = %v, want ErrPointCap", err)
	}
	if got := len(ledger.Points("bus-a")); got != 2 {
		t.Fatalf("len(Points()) = %d, want 2", got)
	}
}

func TestBatchQuotaRejectsExtraOutstanding(t *testing.T) {
	limits := testLoudnessLimits()
	limits.MaxOutstandingBatch = 2
	ledger := impl.NewLoudnessMeterLedger(limits)
	openBus(t, ledger, "bus-a", 1, 100)
	attachPoint(t, ledger, "bus-a", "dialogue", 1)
	commitBatch(t, ledger, "bus-a", "dialogue", 1, 1)
	commitBatch(t, ledger, "bus-a", "dialogue", 2, 1)
	if _, err := ledger.Commit("bus-a", "dialogue", 3, 1); !errors.Is(err, impl.ErrBatchCap) {
		t.Fatalf("batch over capacity error = %v, want ErrBatchCap", err)
	}
	if err := ledger.Rollback("bus-a", 1); err != nil {
		t.Fatalf("Rollback failed: %v", err)
	}
	commitBatch(t, ledger, "bus-a", "dialogue", 3, 1)
	if got := ledger.Outstanding("bus-a"); got != 2 {
		t.Fatalf("Outstanding() = %d, want 2", got)
	}
}

// Export and load.

func TestExportLoadRoundTripRestoresLedger(t *testing.T) {
	ledger := newTestLedger()
	openBus(t, ledger, "bus-a", 1, 100)
	attachPoint(t, ledger, "bus-a", "dialogue", 2)
	commitBatch(t, ledger, "bus-a", "dialogue", 4, 10)
	openBus(t, ledger, "bus-b", 1, 50)
	attachPoint(t, ledger, "bus-b", "music", 1)
	commitBatch(t, ledger, "bus-b", "music", 6, 5)
	if err := ledger.Rollback("bus-b", 6); err != nil {
		t.Fatalf("Rollback failed: %v", err)
	}
	if err := ledger.Retire("bus-b", "music"); err != nil {
		t.Fatalf("Retire failed: %v", err)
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
	restored := impl.NewLoudnessMeterLedger(testLoudnessLimits())
	if err := restored.LoadLedger(snapshot); err != nil {
		t.Fatalf("LoadLedger failed: %v", err)
	}
	if got := restored.Limits(); got != testLoudnessLimits() {
		t.Fatalf("restored Limits() = %+v, want %+v", got, testLoudnessLimits())
	}
	if got := restored.Generation("bus-a"); got != 1 {
		t.Fatalf("restored Generation() = %d, want 1", got)
	}
	if got := restored.Energy("bus-a"); got != 20 {
		t.Fatalf("restored Energy() = %d, want 20", got)
	}
	if points := restored.Points("bus-a"); len(points) != 1 || points[0].Point != "dialogue" || points[0].Weight != 2 {
		t.Fatalf("restored Points() = %+v, want the dialogue point at weight 2", points)
	}
	tombstone, ok := restored.Tombstone("bus-b", "music")
	if !ok || tombstone.Generation != 1 || tombstone.Energy != 0 {
		t.Fatalf("restored Tombstone() = %+v/%v, want a clean tombstone of generation 1", tombstone, ok)
	}
	if got := len(restored.Tombstones()); got != 1 {
		t.Fatalf("restored len(Tombstones()) = %d, want 1", got)
	}
	if stats := restored.Stats(); stats.Buses != 2 || stats.Points != 1 || stats.Energy != 20 || stats.Tombstones != 1 {
		t.Fatalf("restored stats = %+v, want two buses, one point, twenty energy and one tombstone", stats)
	}
	commitBatch(t, restored, "bus-a", "dialogue", 7, 3)
	if got := restored.Energy("bus-a"); got != 26 {
		t.Fatalf("Energy() after restore and seal = %d, want 26", got)
	}
}

func TestLoadLedgerRejectsMalformedAndKeepsState(t *testing.T) {
	ledger := newTestLedger()
	openBus(t, ledger, "bus-a", 1, 60)
	attachPoint(t, ledger, "bus-a", "dialogue", 2)
	commitBatch(t, ledger, "bus-a", "dialogue", 1, 4)
	if err := ledger.LoadLedger(impl.LoudnessSnapshot{}); !errors.Is(err, impl.ErrBadSnapshot) {
		t.Fatalf("empty snapshot error = %v, want ErrBadSnapshot", err)
	}
	if got := ledger.Energy("bus-a"); got != 8 {
		t.Fatalf("Energy() after rejected load = %d, want 8", got)
	}
	if points := ledger.Points("bus-a"); len(points) != 1 {
		t.Fatalf("Points() after rejected load = %+v, want one point", points)
	}
	if got := len(ledger.BusIDs()); got != 1 {
		t.Fatalf("len(BusIDs()) after rejected load = %d, want 1", got)
	}
}

// Concurrency.

func TestConcurrentCommitDifferentBatches(t *testing.T) {
	ledger := newTestLedger()
	openBus(t, ledger, "bus-a", 1, 1000)
	attachPoint(t, ledger, "bus-a", "dialogue", 1)
	const workers = 8
	var wg sync.WaitGroup
	errs := make([]error, workers)
	wg.Add(workers)
	for i := 0; i < workers; i++ {
		go func(i int) {
			defer wg.Done()
			_, errs[i] = ledger.Commit("bus-a", "dialogue", uint64(i+1), 1)
		}(i)
	}
	wg.Wait()
	for i, err := range errs {
		if err != nil {
			t.Fatalf("batch %d failed: %v", i+1, err)
		}
	}
	if got := ledger.Energy("bus-a"); got != workers {
		t.Fatalf("Energy() = %d, want %d", got, workers)
	}
	if got := ledger.Outstanding("bus-a"); got != workers {
		t.Fatalf("Outstanding() = %d, want %d", got, workers)
	}
	if stats := ledger.Stats(); stats.Sealed != workers {
		t.Fatalf("stats = %+v, want %d seals", stats, workers)
	}
	for i := 0; i < workers; i++ {
		if err := ledger.Rollback("bus-a", uint64(i+1)); err != nil {
			t.Fatalf("rollback of batch %d failed: %v", i+1, err)
		}
	}
	if got := ledger.Energy("bus-a"); got != 0 {
		t.Fatalf("Energy() after rollbacks = %d, want 0", got)
	}
}
