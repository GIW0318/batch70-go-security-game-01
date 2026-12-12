package task

import (
	"errors"
	"sync"
	"testing"

	impl "gsb/batch70-go-game-audio-bus-ledger"
)

func testBusLimits() impl.BusLimits {
	return impl.BusLimits{
		MaxBuses:            8,
		MaxSourcesPerBus:    4,
		MaxGainPerBus:       1000,
		MaxBatchSize:        64,
		MaxOutstandingBatch: 16,
		MaxTombstones:       8,
	}
}

func newTestLedger() *impl.AudioBusLedger {
	return impl.NewAudioBusLedger(testBusLimits())
}

func openBus(t *testing.T, ledger *impl.AudioBusLedger, id string, generation uint64, capacity int) impl.BusView {
	t.Helper()
	view, err := ledger.Open(id, generation, capacity)
	if err != nil {
		t.Fatalf("Open(%q, %d, %d) failed: %v", id, generation, capacity, err)
	}
	return view
}

func attachSource(t *testing.T, ledger *impl.AudioBusLedger, id, source string, weight int) impl.SourceView {
	t.Helper()
	view, err := ledger.Attach(id, source, weight)
	if err != nil {
		t.Fatalf("Attach(%q, %q, %d) failed: %v", id, source, weight, err)
	}
	return view
}

func commitBatch(t *testing.T, ledger *impl.AudioBusLedger, id, source string, batch uint64, count int) impl.GainView {
	t.Helper()
	sealed, err := ledger.Commit(id, source, batch, count)
	if err != nil {
		t.Fatalf("Commit(%q, %q, %d, %d) failed: %v", id, source, batch, count, err)
	}
	return sealed
}

// Construction and limits.

func TestNewLedgerStartsEmptyAndOpensBus(t *testing.T) {
	ledger := newTestLedger()
	if got := len(ledger.BusIDs()); got != 0 {
		t.Fatalf("len(BusIDs()) = %d, want 0", got)
	}
	if got := ledger.Spent("bus-a"); got != 0 {
		t.Fatalf("Spent() = %d, want 0", got)
	}
	view := openBus(t, ledger, "bus-a", 1, 48)
	if view.ID != "bus-a" || view.Generation != 1 || view.Capacity != 48 || view.Spent != 0 || view.Sources != 0 || view.Retired {
		t.Fatalf("bus view = %+v, want generation 1 with a capacity of 48", view)
	}
	if got := ledger.Generation("bus-a"); got != 1 {
		t.Fatalf("Generation() = %d, want 1", got)
	}
	if stats := ledger.Stats(); stats.Buses != 1 || stats.Gain != 0 || stats.Sealed != 0 {
		t.Fatalf("stats = %+v, want one bus with no batches", stats)
	}
}

func TestApplyLimitsReplacesAndRejectsInvalid(t *testing.T) {
	ledger := newTestLedger()
	limits := impl.BusLimits{
		MaxBuses:            3,
		MaxSourcesPerBus:    2,
		MaxGainPerBus:       50,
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
	cases := []impl.BusLimits{
		{MaxBuses: 0, MaxSourcesPerBus: 2, MaxGainPerBus: 50, MaxBatchSize: 8, MaxOutstandingBatch: 4, MaxTombstones: 2},
		{MaxBuses: 3, MaxSourcesPerBus: 0, MaxGainPerBus: 50, MaxBatchSize: 8, MaxOutstandingBatch: 4, MaxTombstones: 2},
		{MaxBuses: 3, MaxSourcesPerBus: 2, MaxGainPerBus: 0, MaxBatchSize: 8, MaxOutstandingBatch: 4, MaxTombstones: 2},
		{MaxBuses: 3, MaxSourcesPerBus: 2, MaxGainPerBus: 50, MaxBatchSize: 0, MaxOutstandingBatch: 4, MaxTombstones: 2},
		{MaxBuses: 3, MaxSourcesPerBus: 2, MaxGainPerBus: 50, MaxBatchSize: 8, MaxOutstandingBatch: 0, MaxTombstones: 2},
		{MaxBuses: 3, MaxSourcesPerBus: 2, MaxGainPerBus: 50, MaxBatchSize: 8, MaxOutstandingBatch: 4, MaxTombstones: 0},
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

func TestOpenRegistersBusGeneration(t *testing.T) {
	ledger := newTestLedger()
	view := openBus(t, ledger, "bus-a", 1, 64)
	if view.ID != "bus-a" || view.Generation != 1 || view.Capacity != 64 || view.Spent != 0 || view.Sources != 0 || view.Retired {
		t.Fatalf("bus view = %+v, want generation 1 with a capacity of 64", view)
	}
	if stored, ok := ledger.Bus("bus-a"); !ok || stored.Capacity != 64 || stored.Generation != 1 {
		t.Fatalf("Bus() = %+v/%v, want the registered bus", stored, ok)
	}
	if ids := ledger.BusIDs(); len(ids) != 1 || ids[0] != "bus-a" {
		t.Fatalf("BusIDs() = %+v, want [bus-a]", ids)
	}
	if got := ledger.Remaining("bus-a"); got != 64 {
		t.Fatalf("Remaining() = %d, want 64", got)
	}
	if stats := ledger.Stats(); stats.Buses != 1 || stats.Sources != 0 || stats.Gain != 0 {
		t.Fatalf("stats = %+v, want one bus without sources", stats)
	}
}

func TestAttachRegistersSourceWeight(t *testing.T) {
	ledger := newTestLedger()
	openBus(t, ledger, "bus-a", 1, 64)
	view := attachSource(t, ledger, "bus-a", "dialogue", 3)
	if view.Bus != "bus-a" || view.Source != "dialogue" || view.Weight != 3 || view.Generation != 1 {
		t.Fatalf("source = %+v, want dialogue with weight 3", view)
	}
	if got := ledger.SourceWeight("bus-a", "dialogue"); got != 3 {
		t.Fatalf("SourceWeight() = %d, want 3", got)
	}
	if sources := ledger.Sources("bus-a"); len(sources) != 1 || sources[0].Source != "dialogue" {
		t.Fatalf("Sources() = %+v, want one dialogue source", sources)
	}
	if view, ok := ledger.Bus("bus-a"); !ok || view.Sources != 1 {
		t.Fatalf("Bus() = %+v/%v, want one attached source", view, ok)
	}
	if stats := ledger.Stats(); stats.Sources != 1 {
		t.Fatalf("stats = %+v, want one source", stats)
	}
}

func TestCommitSealsGainBatchAndConsumesBudget(t *testing.T) {
	ledger := newTestLedger()
	openBus(t, ledger, "bus-a", 1, 100)
	attachSource(t, ledger, "bus-a", "dialogue", 4)
	sealed := commitBatch(t, ledger, "bus-a", "dialogue", 9, 5)
	if sealed.Bus != "bus-a" || sealed.Source != "dialogue" || sealed.Batch != 9 || sealed.Count != 5 || sealed.Gain != 20 || sealed.Generation != 1 {
		t.Fatalf("gain batch = %+v, want five dialogue frames costing 20", sealed)
	}
	if got := ledger.Spent("bus-a"); got != 20 {
		t.Fatalf("Spent() = %d, want 20", got)
	}
	if got := ledger.Remaining("bus-a"); got != 80 {
		t.Fatalf("Remaining() = %d, want 80", got)
	}
	if stored, ok := ledger.Batch("bus-a", 9); !ok || stored.Gain != 20 {
		t.Fatalf("Batch() = %+v/%v, want the sealed batch", stored, ok)
	}
	if batches := ledger.Batches("bus-a"); len(batches) != 1 || batches[0].Batch != 9 {
		t.Fatalf("Batches() = %+v, want batch 9", batches)
	}
	if stats := ledger.Stats(); stats.Sealed != 1 || stats.Gain != 20 {
		t.Fatalf("stats = %+v, want one sealed batch holding 20", stats)
	}
}

func TestRollbackReturnsGain(t *testing.T) {
	ledger := newTestLedger()
	openBus(t, ledger, "bus-a", 1, 100)
	attachSource(t, ledger, "bus-a", "dialogue", 2)
	commitBatch(t, ledger, "bus-a", "dialogue", 4, 6)
	if err := ledger.Rollback("bus-a", 4); err != nil {
		t.Fatalf("Rollback failed: %v", err)
	}
	if _, ok := ledger.Batch("bus-a", 4); ok {
		t.Fatalf("Batch() still reports the rolled back batch")
	}
	if got := ledger.Spent("bus-a"); got != 0 {
		t.Fatalf("Spent() = %d, want 0", got)
	}
	if got := ledger.Remaining("bus-a"); got != 100 {
		t.Fatalf("Remaining() = %d, want 100", got)
	}
	if stats := ledger.Stats(); stats.RolledBack != 1 || stats.Gain != 0 {
		t.Fatalf("stats = %+v, want one rollback and no held gain", stats)
	}
}

func TestOpenNextGenerationClearsBatches(t *testing.T) {
	ledger := newTestLedger()
	openBus(t, ledger, "bus-a", 1, 50)
	attachSource(t, ledger, "bus-a", "dialogue", 1)
	commitBatch(t, ledger, "bus-a", "dialogue", 1, 5)
	commitBatch(t, ledger, "bus-a", "dialogue", 2, 5)
	if got := ledger.Spent("bus-a"); got != 10 {
		t.Fatalf("Spent() = %d, want 10", got)
	}
	next := openBus(t, ledger, "bus-a", 2, 80)
	if next.Generation != 2 || next.Capacity != 80 || next.Spent != 0 || next.Sources != 1 {
		t.Fatalf("bus view = %+v, want generation 2 with a capacity of 80 and one source", next)
	}
	if got := ledger.Remaining("bus-a"); got != 80 {
		t.Fatalf("Remaining() after the switch = %d, want 80", got)
	}
	if _, ok := ledger.Batch("bus-a", 1); ok {
		t.Fatalf("Batch() still reports a batch of the old generation")
	}
	if sources := ledger.Sources("bus-a"); len(sources) != 1 {
		t.Fatalf("Sources() = %+v, want the source to survive the switch", sources)
	}
	commitBatch(t, ledger, "bus-a", "dialogue", 3, 2)
	if got := ledger.Remaining("bus-a"); got != 78 {
		t.Fatalf("Remaining() = %d, want 78", got)
	}
}

// Rejections.

func TestOpenRejectsDuplicateAndStaleGeneration(t *testing.T) {
	ledger := newTestLedger()
	openBus(t, ledger, "bus-a", 1, 50)
	if _, err := ledger.Open("bus-a", 1, 50); !errors.Is(err, impl.ErrBusExists) {
		t.Fatalf("duplicate generation error = %v, want ErrBusExists", err)
	}
	if _, err := ledger.Open("bus-a", 0, 50); !errors.Is(err, impl.ErrInvalidArgument) {
		t.Fatalf("zero generation error = %v, want ErrInvalidArgument", err)
	}
	next := openBus(t, ledger, "bus-a", 2, 70)
	if next.Generation != 2 {
		t.Fatalf("next generation = %d, want 2", next.Generation)
	}
	if _, err := ledger.Open("bus-a", 1, 50); !errors.Is(err, impl.ErrStaleGeneration) {
		t.Fatalf("stale generation error = %v, want ErrStaleGeneration", err)
	}
}

func TestAttachRejectsDuplicateZeroAndUnknown(t *testing.T) {
	ledger := newTestLedger()
	openBus(t, ledger, "bus-a", 1, 60)
	attachSource(t, ledger, "bus-a", "dialogue", 2)
	if _, err := ledger.Attach("bus-a", "dialogue", 2); !errors.Is(err, impl.ErrSourceExists) {
		t.Fatalf("duplicate source error = %v, want ErrSourceExists", err)
	}
	if _, err := ledger.Attach("bus-a", "music", 0); !errors.Is(err, impl.ErrInvalidArgument) {
		t.Fatalf("zero weight error = %v, want ErrInvalidArgument", err)
	}
	if _, err := ledger.Attach("bus-missing", "music", 1); !errors.Is(err, impl.ErrBusNotFound) {
		t.Fatalf("unknown bus error = %v, want ErrBusNotFound", err)
	}
	if sources := ledger.Sources("bus-a"); len(sources) != 1 {
		t.Fatalf("Sources() = %+v, want one source", sources)
	}
}

func TestCommitRejectsDuplicateExhaustedAndOversize(t *testing.T) {
	ledger := newTestLedger()
	openBus(t, ledger, "bus-a", 1, 10)
	attachSource(t, ledger, "bus-a", "dialogue", 2)
	commitBatch(t, ledger, "bus-a", "dialogue", 1, 5)
	if _, err := ledger.Commit("bus-a", "dialogue", 1, 5); !errors.Is(err, impl.ErrBatchExists) {
		t.Fatalf("duplicate batch error = %v, want ErrBatchExists", err)
	}
	if _, err := ledger.Commit("bus-a", "dialogue", 2, 1); !errors.Is(err, impl.ErrGainExhausted) {
		t.Fatalf("exhausted gain error = %v, want ErrGainExhausted", err)
	}
	if _, err := ledger.Commit("bus-a", "dialogue", 3, 65); !errors.Is(err, impl.ErrBatchTooLarge) {
		t.Fatalf("oversize batch error = %v, want ErrBatchTooLarge", err)
	}
	if _, err := ledger.Commit("bus-a", "music", 4, 1); !errors.Is(err, impl.ErrSourceNotFound) {
		t.Fatalf("unknown source error = %v, want ErrSourceNotFound", err)
	}
	if got := ledger.Spent("bus-a"); got != 10 {
		t.Fatalf("Spent() after rejections = %d, want 10", got)
	}
	if stats := ledger.Stats(); stats.Sealed != 1 || stats.Rejected == 0 {
		t.Fatalf("stats = %+v, want one seal and recorded rejections", stats)
	}
}

func TestRetireRejectsBusyUnknownAndRetired(t *testing.T) {
	ledger := newTestLedger()
	if err := ledger.Retire("bus-missing"); !errors.Is(err, impl.ErrBusNotFound) {
		t.Fatalf("unknown retire error = %v, want ErrBusNotFound", err)
	}
	openBus(t, ledger, "bus-a", 1, 20)
	attachSource(t, ledger, "bus-a", "dialogue", 1)
	commitBatch(t, ledger, "bus-a", "dialogue", 1, 2)
	if err := ledger.Retire("bus-a"); !errors.Is(err, impl.ErrBusBusy) {
		t.Fatalf("retire with a sealed batch error = %v, want ErrBusBusy", err)
	}
	if err := ledger.Rollback("bus-a", 1); err != nil {
		t.Fatalf("Rollback failed: %v", err)
	}
	if err := ledger.Retire("bus-a"); err != nil {
		t.Fatalf("Retire failed: %v", err)
	}
	if !ledger.Retired("bus-a") {
		t.Fatalf("Retired() = false, want true")
	}
	if _, err := ledger.Commit("bus-a", "dialogue", 2, 1); !errors.Is(err, impl.ErrBusRetired) {
		t.Fatalf("commit after retire error = %v, want ErrBusRetired", err)
	}
	if err := ledger.Retire("bus-a"); !errors.Is(err, impl.ErrBusRetired) {
		t.Fatalf("repeated retire error = %v, want ErrBusRetired", err)
	}
}

// Quotas.

func TestBusQuotaRejectsExtraBus(t *testing.T) {
	limits := testBusLimits()
	limits.MaxBuses = 2
	ledger := impl.NewAudioBusLedger(limits)
	openBus(t, ledger, "bus-a", 1, 20)
	openBus(t, ledger, "bus-b", 1, 20)
	if _, err := ledger.Open("bus-c", 1, 20); !errors.Is(err, impl.ErrBusCap) {
		t.Fatalf("bus over capacity error = %v, want ErrBusCap", err)
	}
	if got := len(ledger.BusIDs()); got != 2 {
		t.Fatalf("len(BusIDs()) = %d, want 2", got)
	}
}

func TestSourceQuotaRejectsExtraSource(t *testing.T) {
	limits := testBusLimits()
	limits.MaxSourcesPerBus = 2
	ledger := impl.NewAudioBusLedger(limits)
	openBus(t, ledger, "bus-a", 1, 60)
	attachSource(t, ledger, "bus-a", "dialogue", 1)
	attachSource(t, ledger, "bus-a", "music", 1)
	if _, err := ledger.Attach("bus-a", "ambience", 1); !errors.Is(err, impl.ErrSourceCap) {
		t.Fatalf("source over capacity error = %v, want ErrSourceCap", err)
	}
	if sources := ledger.Sources("bus-a"); len(sources) != 2 {
		t.Fatalf("Sources() = %+v, want two sources", sources)
	}
}

func TestBatchQuotaRejectsExtraBatch(t *testing.T) {
	limits := testBusLimits()
	limits.MaxOutstandingBatch = 2
	ledger := impl.NewAudioBusLedger(limits)
	openBus(t, ledger, "bus-a", 1, 100)
	attachSource(t, ledger, "bus-a", "dialogue", 1)
	commitBatch(t, ledger, "bus-a", "dialogue", 1, 1)
	commitBatch(t, ledger, "bus-a", "dialogue", 2, 1)
	if _, err := ledger.Commit("bus-a", "dialogue", 3, 1); !errors.Is(err, impl.ErrBatchCap) {
		t.Fatalf("batch over capacity error = %v, want ErrBatchCap", err)
	}
	if batches := ledger.Batches("bus-a"); len(batches) != 2 {
		t.Fatalf("Batches() = %+v, want two sealed batches", batches)
	}
}

func TestRetireReleasesCapacityAndTombstoneQuota(t *testing.T) {
	limits := testBusLimits()
	limits.MaxBuses = 2
	limits.MaxTombstones = 1
	ledger := impl.NewAudioBusLedger(limits)
	openBus(t, ledger, "bus-a", 1, 20)
	openBus(t, ledger, "bus-b", 1, 20)
	if err := ledger.Retire("bus-a"); err != nil {
		t.Fatalf("Retire failed: %v", err)
	}
	if got := len(ledger.BusIDs()); got != 1 {
		t.Fatalf("len(BusIDs()) after retire = %d, want 1", got)
	}
	openBus(t, ledger, "bus-c", 1, 20)
	if err := ledger.Retire("bus-b"); !errors.Is(err, impl.ErrTombstoneCap) {
		t.Fatalf("tombstone over capacity error = %v, want ErrTombstoneCap", err)
	}
	if ledger.Retired("bus-b") {
		t.Fatalf("Retired() = true after a rejected retire")
	}
	if got := len(ledger.Tombstones()); got != 1 {
		t.Fatalf("len(Tombstones()) = %d, want 1", got)
	}
}

// Export and load.

func TestExportLoadRoundTripRestoresLedger(t *testing.T) {
	ledger := newTestLedger()
	openBus(t, ledger, "bus-a", 1, 120)
	attachSource(t, ledger, "bus-a", "dialogue", 2)
	commitBatch(t, ledger, "bus-a", "dialogue", 5, 4)
	openBus(t, ledger, "bus-b", 1, 60)
	attachSource(t, ledger, "bus-b", "music", 1)
	commitBatch(t, ledger, "bus-b", "music", 6, 3)
	if err := ledger.Rollback("bus-b", 6); err != nil {
		t.Fatalf("Rollback failed: %v", err)
	}
	if err := ledger.Retire("bus-b"); err != nil {
		t.Fatalf("Retire failed: %v", err)
	}
	snapshot, err := ledger.ExportLedger()
	if err != nil {
		t.Fatalf("ExportLedger failed: %v", err)
	}
	restored := impl.NewAudioBusLedger(testBusLimits())
	if err := restored.LoadLedger(snapshot); err != nil {
		t.Fatalf("LoadLedger failed: %v", err)
	}
	if got := restored.Limits(); got != testBusLimits() {
		t.Fatalf("restored Limits() = %+v, want %+v", got, testBusLimits())
	}
	if got := restored.Generation("bus-a"); got != 1 {
		t.Fatalf("restored Generation() = %d, want 1", got)
	}
	if got := restored.Spent("bus-a"); got != 8 {
		t.Fatalf("restored Spent() = %d, want 8", got)
	}
	if got := restored.Remaining("bus-a"); got != 112 {
		t.Fatalf("restored Remaining() = %d, want 112", got)
	}
	if batch, ok := restored.Batch("bus-a", 5); !ok || batch.Gain != 8 {
		t.Fatalf("restored Batch() = %+v/%v, want the eight-point batch", batch, ok)
	}
	if tombstones := restored.Tombstones(); len(tombstones) != 1 || tombstones[0] != "bus-b" {
		t.Fatalf("restored Tombstones() = %+v, want [bus-b]", tombstones)
	}
	if stats := restored.Stats(); stats.Gain != 8 || stats.Tombstones != 1 {
		t.Fatalf("restored stats = %+v, want eight held gain and one tombstone", stats)
	}
	commitBatch(t, restored, "bus-a", "dialogue", 7, 2)
	if got := restored.Spent("bus-a"); got != 12 {
		t.Fatalf("Spent() after restore and commit = %d, want 12", got)
	}
}

func TestLoadLedgerRejectsMalformedAndKeepsState(t *testing.T) {
	ledger := newTestLedger()
	openBus(t, ledger, "bus-a", 1, 40)
	attachSource(t, ledger, "bus-a", "dialogue", 1)
	commitBatch(t, ledger, "bus-a", "dialogue", 1, 2)
	if err := ledger.LoadLedger(impl.BusSnapshot{}); !errors.Is(err, impl.ErrBadSnapshot) {
		t.Fatalf("empty snapshot error = %v, want ErrBadSnapshot", err)
	}
	if got := ledger.Spent("bus-a"); got != 2 {
		t.Fatalf("Spent() after rejected load = %d, want 2", got)
	}
	if _, ok := ledger.Batch("bus-a", 1); !ok {
		t.Fatalf("Batch() missing after rejected load")
	}
	if got := len(ledger.BusIDs()); got != 1 {
		t.Fatalf("len(BusIDs()) after rejected load = %d, want 1", got)
	}
}

// Concurrency.

func TestConcurrentCommitDifferentBatches(t *testing.T) {
	ledger := newTestLedger()
	openBus(t, ledger, "bus-a", 1, 1000)
	attachSource(t, ledger, "bus-a", "dialogue", 1)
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
			t.Fatalf("batch %d failed: %v", i, err)
		}
	}
	if got := ledger.Spent("bus-a"); got != workers {
		t.Fatalf("Spent() = %d, want %d", got, workers)
	}
	if stats := ledger.Stats(); stats.Sealed != workers {
		t.Fatalf("stats = %+v, want %d seals", stats, workers)
	}
	for i := 0; i < workers; i++ {
		if _, ok := ledger.Batch("bus-a", uint64(i+1)); !ok {
			t.Fatalf("batch %d missing from the ledger", i+1)
		}
	}
}
