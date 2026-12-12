package task

import (
	"errors"
	"sync"
	"testing"

	impl "gsb/batch70-go-security-process-integrity-ledger"
)

func testIntegrityLimits() impl.IntegrityLimits {
	return impl.IntegrityLimits{
		MaxProcesses:              6,
		MaxMeasurementsPerProcess: 6,
		MaxWeightPerProcess:       1000,
		MaxOutstandingBatch:       4,
		MaxTombstones:             6,
	}
}

func newTestLedger() *impl.ProcessIntegrityLedger {
	return impl.NewProcessIntegrityLedger(testIntegrityLimits())
}

func openProcess(t *testing.T, ledger *impl.ProcessIntegrityLedger, process string, generation uint64, capacity int) impl.ProcessView {
	t.Helper()
	view, err := ledger.Open(process, generation, capacity)
	if err != nil {
		t.Fatalf("Open(%q, %d, %d) failed: %v", process, generation, capacity, err)
	}
	return view
}

func attachMeasurement(t *testing.T, ledger *impl.ProcessIntegrityLedger, process, measurement, digest string, weight int) impl.MeasurementView {
	t.Helper()
	view, err := ledger.Attach(process, measurement, digest, weight)
	if err != nil {
		t.Fatalf("Attach(%q, %q, %q, %d) failed: %v", process, measurement, digest, weight, err)
	}
	return view
}

func commitCheckpoint(t *testing.T, ledger *impl.ProcessIntegrityLedger, process string, generation uint64, batch uint64, measurement string) impl.CheckpointView {
	t.Helper()
	sealed, err := ledger.Commit(process, generation, batch, measurement)
	if err != nil {
		t.Fatalf("Commit(%q, %d, %d, %q) failed: %v", process, generation, batch, measurement, err)
	}
	return sealed
}

func committedCount(ledger *impl.ProcessIntegrityLedger, process string) int {
	count := 0
	for _, measurement := range ledger.Measurements(process) {
		if measurement.Committed {
			count++
		}
	}
	return count
}

// Construction and limits.

func TestNewLedgerStartsEmptyAndOpensProcess(t *testing.T) {
	ledger := newTestLedger()
	if got := len(ledger.ProcessIDs()); got != 0 {
		t.Fatalf("len(ProcessIDs()) = %d, want 0", got)
	}
	if got := ledger.Limits(); got != testIntegrityLimits() {
		t.Fatalf("Limits() = %+v, want %+v", got, testIntegrityLimits())
	}
	view := openProcess(t, ledger, "proc-agent", 1, 200)
	if view.ID != "proc-agent" || view.Generation != 1 || view.Capacity != 200 || view.Used != 0 || view.Measurements != 0 || view.Batches != 0 || view.Retired {
		t.Fatalf("process view = %+v, want generation 1 with a capacity of 200", view)
	}
	if got := ledger.Generation("proc-agent"); got != 1 {
		t.Fatalf("Generation() = %d, want 1", got)
	}
	if stats := ledger.Stats(); stats.Processes != 1 || stats.Measurements != 0 || stats.Weight != 0 {
		t.Fatalf("stats = %+v, want one process without measurements", stats)
	}
}

func TestApplyLimitsReplacesAndRejectsInvalid(t *testing.T) {
	ledger := newTestLedger()
	limits := impl.IntegrityLimits{
		MaxProcesses:              3,
		MaxMeasurementsPerProcess: 2,
		MaxWeightPerProcess:       70,
		MaxOutstandingBatch:       2,
		MaxTombstones:             1,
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
	cases := []impl.IntegrityLimits{
		{MaxProcesses: 0, MaxMeasurementsPerProcess: 2, MaxWeightPerProcess: 70, MaxOutstandingBatch: 2, MaxTombstones: 1},
		{MaxProcesses: 3, MaxMeasurementsPerProcess: 0, MaxWeightPerProcess: 70, MaxOutstandingBatch: 2, MaxTombstones: 1},
		{MaxProcesses: 3, MaxMeasurementsPerProcess: 2, MaxWeightPerProcess: 0, MaxOutstandingBatch: 2, MaxTombstones: 1},
		{MaxProcesses: 3, MaxMeasurementsPerProcess: 2, MaxWeightPerProcess: 70, MaxOutstandingBatch: 0, MaxTombstones: 1},
		{MaxProcesses: 3, MaxMeasurementsPerProcess: 2, MaxWeightPerProcess: 70, MaxOutstandingBatch: 2, MaxTombstones: 0},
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

func TestOpenRejectsDuplicateAndStaleGeneration(t *testing.T) {
	ledger := newTestLedger()
	openProcess(t, ledger, "proc-agent", 1, 100)
	if _, err := ledger.Open("proc-agent", 1, 100); !errors.Is(err, impl.ErrProcessExists) {
		t.Fatalf("duplicate generation error = %v, want ErrProcessExists", err)
	}
	if _, err := ledger.Open("proc-agent", 0, 100); !errors.Is(err, impl.ErrInvalidArgument) {
		t.Fatalf("zero generation error = %v, want ErrInvalidArgument", err)
	}
	next := openProcess(t, ledger, "proc-agent", 2, 120)
	if next.Generation != 2 || next.Capacity != 120 {
		t.Fatalf("next generation = %+v, want generation 2 with a capacity of 120", next)
	}
	if _, err := ledger.Open("proc-agent", 1, 100); !errors.Is(err, impl.ErrStaleGeneration) {
		t.Fatalf("stale generation error = %v, want ErrStaleGeneration", err)
	}
}

// Main lifecycle.

func TestAttachRegistersMeasurement(t *testing.T) {
	ledger := newTestLedger()
	openProcess(t, ledger, "proc-agent", 1, 300)
	measurement := attachMeasurement(t, ledger, "proc-agent", "image-hash", "sha256:aa", 40)
	if measurement.Process != "proc-agent" || measurement.Measurement != "image-hash" || measurement.Digest != "sha256:aa" || measurement.Weight != 40 || measurement.Generation != 1 || measurement.Committed {
		t.Fatalf("measurement = %+v, want a pending forty point measurement", measurement)
	}
	if stored, ok := ledger.Measurement("proc-agent", "image-hash"); !ok || stored.Weight != 40 || stored.Committed {
		t.Fatalf("Measurement() = %+v/%v, want the registered measurement", stored, ok)
	}
	if measurements := ledger.Measurements("proc-agent"); len(measurements) != 1 || measurements[0].Measurement != "image-hash" {
		t.Fatalf("Measurements() = %+v, want one measurement", measurements)
	}
	if stats := ledger.Stats(); stats.Measurements != 1 || stats.Weight != 40 {
		t.Fatalf("stats = %+v, want one measurement holding forty weight", stats)
	}
}

func TestCommitSealsCheckpointAndRollback(t *testing.T) {
	ledger := newTestLedger()
	openProcess(t, ledger, "proc-agent", 1, 300)
	attachMeasurement(t, ledger, "proc-agent", "image-hash", "sha256:aa", 40)
	sealed := commitCheckpoint(t, ledger, "proc-agent", 1, 9, "image-hash")
	if sealed.Process != "proc-agent" || sealed.Batch != 9 || sealed.Measurement != "image-hash" || sealed.Weight != 40 || sealed.Generation != 1 {
		t.Fatalf("checkpoint = %+v, want batch 9 sealing image-hash", sealed)
	}
	if got := committedCount(ledger, "proc-agent"); got != 1 {
		t.Fatalf("committed measurements = %d, want 1", got)
	}
	if measurement, ok := ledger.Measurement("proc-agent", "image-hash"); !ok || !measurement.Committed {
		t.Fatalf("Measurement() = %+v/%v, want a sealed measurement", measurement, ok)
	}
	if err := ledger.Rollback("proc-agent", 9); err != nil {
		t.Fatalf("Rollback failed: %v", err)
	}
	if measurement, ok := ledger.Measurement("proc-agent", "image-hash"); !ok || measurement.Committed {
		t.Fatalf("Measurement() after rollback = %+v/%v, want a pending measurement", measurement, ok)
	}
	if got := committedCount(ledger, "proc-agent"); got != 0 {
		t.Fatalf("committed measurements after rollback = %d, want 0", got)
	}
	if err := ledger.Rollback("proc-agent", 10); !errors.Is(err, impl.ErrBatchNotFound) {
		t.Fatalf("unknown batch rollback error = %v, want ErrBatchNotFound", err)
	}
	if stats := ledger.Stats(); stats.RolledBack != 1 || stats.Sealed != 0 || stats.Weight != 40 {
		t.Fatalf("stats = %+v, want one rollback with the measurement still holding forty", stats)
	}
}

// Rejections.

func TestAttachRejectsDuplicateAndInvalid(t *testing.T) {
	ledger := newTestLedger()
	openProcess(t, ledger, "proc-agent", 1, 200)
	attachMeasurement(t, ledger, "proc-agent", "image-hash", "sha256:aa", 40)
	if _, err := ledger.Attach("proc-agent", "image-hash", "sha256:bb", 10); !errors.Is(err, impl.ErrMeasurementExists) {
		t.Fatalf("duplicate measurement error = %v, want ErrMeasurementExists", err)
	}
	if _, err := ledger.Attach("proc-agent", "image-path", "sha256:bb", 0); !errors.Is(err, impl.ErrInvalidArgument) {
		t.Fatalf("zero weight error = %v, want ErrInvalidArgument", err)
	}
	if _, err := ledger.Attach("proc-agent", "", "sha256:bb", 10); !errors.Is(err, impl.ErrInvalidArgument) {
		t.Fatalf("empty measurement error = %v, want ErrInvalidArgument", err)
	}
	if _, err := ledger.Attach("proc-agent", "image-path", "", 10); !errors.Is(err, impl.ErrInvalidArgument) {
		t.Fatalf("empty digest error = %v, want ErrInvalidArgument", err)
	}
	if _, err := ledger.Attach("proc-missing", "image-hash", "sha256:bb", 10); !errors.Is(err, impl.ErrProcessNotFound) {
		t.Fatalf("unknown process error = %v, want ErrProcessNotFound", err)
	}
	if got := len(ledger.Measurements("proc-agent")); got != 1 {
		t.Fatalf("len(Measurements()) after rejections = %d, want 1", got)
	}
}

func TestCommitRejectsDuplicateBatchAndCommittedMeasurement(t *testing.T) {
	ledger := newTestLedger()
	openProcess(t, ledger, "proc-agent", 1, 200)
	attachMeasurement(t, ledger, "proc-agent", "image-hash", "sha256:aa", 20)
	attachMeasurement(t, ledger, "proc-agent", "config-hash", "sha256:bb", 20)
	if _, err := ledger.Commit("proc-agent", 2, 1, "image-hash"); !errors.Is(err, impl.ErrStaleGeneration) {
		t.Fatalf("stale generation error = %v, want ErrStaleGeneration", err)
	}
	if _, err := ledger.Commit("proc-agent", 1, 1, "module-hash"); !errors.Is(err, impl.ErrMeasurementNotFound) {
		t.Fatalf("unknown measurement error = %v, want ErrMeasurementNotFound", err)
	}
	commitCheckpoint(t, ledger, "proc-agent", 1, 1, "image-hash")
	if _, err := ledger.Commit("proc-agent", 1, 1, "config-hash"); !errors.Is(err, impl.ErrBatchExists) {
		t.Fatalf("duplicate batch error = %v, want ErrBatchExists", err)
	}
	if _, err := ledger.Commit("proc-agent", 1, 2, "image-hash"); !errors.Is(err, impl.ErrMeasurementCommitted) {
		t.Fatalf("repeated measurement error = %v, want ErrMeasurementCommitted", err)
	}
	if got := committedCount(ledger, "proc-agent"); got != 1 {
		t.Fatalf("committed measurements after rejections = %d, want 1", got)
	}
	if stats := ledger.Stats(); stats.Rejected == 0 || stats.Sealed != 1 {
		t.Fatalf("stats = %+v, want one seal and recorded rejections", stats)
	}
}

// Generation and retirement.

func TestOpenNextGenerationClearsMeasurements(t *testing.T) {
	ledger := newTestLedger()
	openProcess(t, ledger, "proc-agent", 1, 50)
	attachMeasurement(t, ledger, "proc-agent", "image-hash", "sha256:aa", 10)
	attachMeasurement(t, ledger, "proc-agent", "config-hash", "sha256:bb", 10)
	commitCheckpoint(t, ledger, "proc-agent", 1, 1, "image-hash")
	if got := committedCount(ledger, "proc-agent"); got != 1 {
		t.Fatalf("committed measurements = %d, want 1", got)
	}
	next := openProcess(t, ledger, "proc-agent", 2, 80)
	if next.Generation != 2 || next.Capacity != 80 || next.Used != 0 || next.Measurements != 0 || next.Batches != 0 {
		t.Fatalf("process view = %+v, want a clean generation 2 with a capacity of 80", next)
	}
	if got := committedCount(ledger, "proc-agent"); got != 0 {
		t.Fatalf("committed measurements after the switch = %d, want 0", got)
	}
	if _, ok := ledger.Measurement("proc-agent", "image-hash"); ok {
		t.Fatalf("Measurement() still reports a measurement of the old generation")
	}
	attachMeasurement(t, ledger, "proc-agent", "image-hash", "sha256:cc", 4)
	commitCheckpoint(t, ledger, "proc-agent", 2, 3, "image-hash")
	if got := committedCount(ledger, "proc-agent"); got != 1 {
		t.Fatalf("committed measurements after reattaching = %d, want 1", got)
	}
}

func TestRetireWritesTombstone(t *testing.T) {
	ledger := newTestLedger()
	openProcess(t, ledger, "proc-agent", 1, 20)
	attachMeasurement(t, ledger, "proc-agent", "image-hash", "sha256:aa", 5)
	commitCheckpoint(t, ledger, "proc-agent", 1, 1, "image-hash")
	if err := ledger.Retire("proc-agent"); !errors.Is(err, impl.ErrProcessBusy) {
		t.Fatalf("retire with sealed checkpoints error = %v, want ErrProcessBusy", err)
	}
	if err := ledger.Rollback("proc-agent", 1); err != nil {
		t.Fatalf("Rollback failed: %v", err)
	}
	if err := ledger.Retire("proc-agent"); err != nil {
		t.Fatalf("Retire failed: %v", err)
	}
	if !ledger.Retired("proc-agent") {
		t.Fatalf("Retired() = false, want true")
	}
	if view, ok := ledger.Process("proc-agent"); !ok || !view.Retired {
		t.Fatalf("Process() = %+v/%v, want a retired process", view, ok)
	}
	tombstone, ok := ledger.Tombstone("proc-agent")
	if !ok || tombstone.ID != "proc-agent" || tombstone.Generation != 1 || tombstone.Measurements != 1 || tombstone.Weight != 5 || tombstone.Batches != 0 {
		t.Fatalf("Tombstone() = %+v/%v, want a clean tombstone of generation 1", tombstone, ok)
	}
	if got := len(ledger.Tombstones()); got != 1 {
		t.Fatalf("len(Tombstones()) = %d, want 1", got)
	}
	if _, err := ledger.Attach("proc-agent", "config-hash", "sha256:bb", 1); !errors.Is(err, impl.ErrProcessRetired) {
		t.Fatalf("attach after retire error = %v, want ErrProcessRetired", err)
	}
}

func TestRetireRejectsUnknownAndRetired(t *testing.T) {
	ledger := newTestLedger()
	if err := ledger.Retire("proc-missing"); !errors.Is(err, impl.ErrProcessNotFound) {
		t.Fatalf("unknown retire error = %v, want ErrProcessNotFound", err)
	}
	openProcess(t, ledger, "proc-agent", 1, 20)
	if err := ledger.Retire("proc-agent"); err != nil {
		t.Fatalf("Retire failed: %v", err)
	}
	if err := ledger.Retire("proc-agent"); !errors.Is(err, impl.ErrProcessRetired) {
		t.Fatalf("repeated retire error = %v, want ErrProcessRetired", err)
	}
	if got := len(ledger.Tombstones()); got != 1 {
		t.Fatalf("len(Tombstones()) = %d, want 1", got)
	}
}

func TestRetireRejectsTombstoneOverCapacity(t *testing.T) {
	limits := testIntegrityLimits()
	limits.MaxTombstones = 1
	ledger := impl.NewProcessIntegrityLedger(limits)
	openProcess(t, ledger, "proc-a", 1, 20)
	openProcess(t, ledger, "proc-b", 1, 20)
	if err := ledger.Retire("proc-a"); err != nil {
		t.Fatalf("Retire(proc-a) failed: %v", err)
	}
	if err := ledger.Retire("proc-b"); !errors.Is(err, impl.ErrTombstoneCap) {
		t.Fatalf("tombstone over capacity error = %v, want ErrTombstoneCap", err)
	}
	if ledger.Retired("proc-b") {
		t.Fatalf("Retired() = true after a rejected retire")
	}
	if got := len(ledger.Tombstones()); got != 1 {
		t.Fatalf("len(Tombstones()) = %d, want 1", got)
	}
}

// Quotas.

func TestProcessQuotaRejectsExtraProcess(t *testing.T) {
	limits := testIntegrityLimits()
	limits.MaxProcesses = 2
	ledger := impl.NewProcessIntegrityLedger(limits)
	openProcess(t, ledger, "proc-a", 1, 50)
	openProcess(t, ledger, "proc-b", 1, 50)
	if _, err := ledger.Open("proc-c", 1, 50); !errors.Is(err, impl.ErrProcessCap) {
		t.Fatalf("process over capacity error = %v, want ErrProcessCap", err)
	}
	if err := ledger.Retire("proc-a"); err != nil {
		t.Fatalf("Retire failed: %v", err)
	}
	openProcess(t, ledger, "proc-c", 1, 50)
	if got := len(ledger.ProcessIDs()); got != 2 {
		t.Fatalf("len(ProcessIDs()) = %d, want 2 active processes", got)
	}
}

func TestMeasurementAndBatchQuotaRejectsExtra(t *testing.T) {
	limits := testIntegrityLimits()
	limits.MaxMeasurementsPerProcess = 4
	limits.MaxWeightPerProcess = 100
	limits.MaxOutstandingBatch = 2
	ledger := impl.NewProcessIntegrityLedger(limits)
	openProcess(t, ledger, "proc-agent", 1, 100)
	attachMeasurement(t, ledger, "proc-agent", "image-hash", "sha256:aa", 10)
	attachMeasurement(t, ledger, "proc-agent", "config-hash", "sha256:bb", 10)
	commitCheckpoint(t, ledger, "proc-agent", 1, 1, "image-hash")
	commitCheckpoint(t, ledger, "proc-agent", 1, 2, "config-hash")
	attachMeasurement(t, ledger, "proc-agent", "module-hash", "sha256:cc", 5)
	if _, err := ledger.Commit("proc-agent", 1, 3, "module-hash"); !errors.Is(err, impl.ErrBatchCap) {
		t.Fatalf("batch over capacity error = %v, want ErrBatchCap", err)
	}
	if _, err := ledger.Attach("proc-agent", "driver-hash", "sha256:dd", 95); !errors.Is(err, impl.ErrWeightExhausted) {
		t.Fatalf("weight over capacity error = %v, want ErrWeightExhausted", err)
	}
	if got := committedCount(ledger, "proc-agent"); got != 2 {
		t.Fatalf("committed measurements = %d, want 2", got)
	}
}

// Export and load.

func TestExportLoadRoundTripRestoresLedger(t *testing.T) {
	ledger := newTestLedger()
	openProcess(t, ledger, "proc-agent", 1, 60)
	attachMeasurement(t, ledger, "proc-agent", "image-hash", "sha256:aa", 20)
	attachMeasurement(t, ledger, "proc-agent", "config-hash", "sha256:bb", 10)
	commitCheckpoint(t, ledger, "proc-agent", 1, 5, "image-hash")
	openProcess(t, ledger, "proc-worker", 1, 30)
	attachMeasurement(t, ledger, "proc-worker", "module-hash", "sha256:cc", 15)
	commitCheckpoint(t, ledger, "proc-worker", 1, 6, "module-hash")
	if err := ledger.Rollback("proc-worker", 6); err != nil {
		t.Fatalf("Rollback failed: %v", err)
	}
	if err := ledger.Retire("proc-worker"); err != nil {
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
	restored := impl.NewProcessIntegrityLedger(testIntegrityLimits())
	if err := restored.LoadLedger(snapshot); err != nil {
		t.Fatalf("LoadLedger failed: %v", err)
	}
	if got := restored.Limits(); got != testIntegrityLimits() {
		t.Fatalf("restored Limits() = %+v, want %+v", got, testIntegrityLimits())
	}
	if got := restored.Generation("proc-agent"); got != 1 {
		t.Fatalf("restored Generation() = %d, want 1", got)
	}
	if measurement, ok := restored.Measurement("proc-agent", "image-hash"); !ok || !measurement.Committed || measurement.Weight != 20 {
		t.Fatalf("restored Measurement() = %+v/%v, want the sealed image-hash", measurement, ok)
	}
	if measurements := restored.Measurements("proc-agent"); len(measurements) != 2 {
		t.Fatalf("restored Measurements() = %+v, want two measurements", measurements)
	}
	if got := committedCount(restored, "proc-agent"); got != 1 {
		t.Fatalf("restored committed measurements = %d, want 1", got)
	}
	tombstones := restored.Tombstones()
	if len(tombstones) != 1 || tombstones[0].ID != "proc-worker" || tombstones[0].Measurements != 1 {
		t.Fatalf("restored Tombstones() = %+v, want the proc-worker tombstone", tombstones)
	}
	if stats := restored.Stats(); stats.Measurements != 2 || stats.Sealed != 1 || stats.Tombstones != 1 {
		t.Fatalf("restored stats = %+v, want two measurements with one seal and one tombstone", stats)
	}
	commitCheckpoint(t, restored, "proc-agent", 1, 7, "config-hash")
	if got := committedCount(restored, "proc-agent"); got != 2 {
		t.Fatalf("committed measurements after restore and commit = %d, want 2", got)
	}
}

func TestLoadLedgerRejectsMalformedAndKeepsState(t *testing.T) {
	ledger := newTestLedger()
	openProcess(t, ledger, "proc-agent", 1, 40)
	attachMeasurement(t, ledger, "proc-agent", "image-hash", "sha256:aa", 15)
	commitCheckpoint(t, ledger, "proc-agent", 1, 1, "image-hash")
	if err := ledger.LoadLedger(impl.ProcessSnapshot{}); !errors.Is(err, impl.ErrBadSnapshot) {
		t.Fatalf("empty snapshot error = %v, want ErrBadSnapshot", err)
	}
	if got := committedCount(ledger, "proc-agent"); got != 1 {
		t.Fatalf("committed measurements after rejected load = %d, want 1", got)
	}
	if measurement, ok := ledger.Measurement("proc-agent", "image-hash"); !ok || !measurement.Committed {
		t.Fatalf("Measurement() missing after rejected load")
	}
	if got := len(ledger.ProcessIDs()); got != 1 {
		t.Fatalf("len(ProcessIDs()) after rejected load = %d, want 1", got)
	}
}

// Concurrency.

func TestConcurrentAttachDifferentMeasurements(t *testing.T) {
	limits := testIntegrityLimits()
	limits.MaxMeasurementsPerProcess = 8
	limits.MaxWeightPerProcess = 1000
	ledger := impl.NewProcessIntegrityLedger(limits)
	openProcess(t, ledger, "proc-agent", 1, 800)
	const workers = 8
	var wg sync.WaitGroup
	errs := make([]error, workers)
	wg.Add(workers)
	for i := 0; i < workers; i++ {
		go func(i int) {
			defer wg.Done()
			_, errs[i] = ledger.Attach("proc-agent", measurementID(i), "sha256:digest", 10)
		}(i)
	}
	wg.Wait()
	for i, err := range errs {
		if err != nil {
			t.Fatalf("measurement %d attach failed: %v", i, err)
		}
	}
	if got := len(ledger.Measurements("proc-agent")); got != workers {
		t.Fatalf("len(Measurements()) = %d, want %d", got, workers)
	}
	if stats := ledger.Stats(); stats.Measurements != workers || stats.Weight != workers*10 || stats.Rejected != 0 {
		t.Fatalf("stats = %+v, want %d measurements holding %d weight", stats, workers, workers*10)
	}
	for i := 0; i < workers; i++ {
		if measurement, ok := ledger.Measurement("proc-agent", measurementID(i)); !ok || measurement.Weight != 10 {
			t.Fatalf("measurement %d = %+v/%v, want the registered measurement", i+1, measurement, ok)
		}
	}
}

func measurementID(i int) string {
	return "measurement-" + string(rune('a'+i))
}
