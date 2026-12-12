package task

import (
	"errors"
	"sync"
	"testing"

	impl "gsb/batch70-go-infra-flow-table-ledger"
)

func testFlowLimits() impl.FlowLimits {
	return impl.FlowLimits{
		MaxFlows:         8,
		MaxMetersPerFlow: 6,
		MaxBytesPerFlow:  1000,
		MaxRecordBytes:   64,
		MaxTombstones:    6,
	}
}

func newTestLedger() *impl.FlowTableLedger {
	return impl.NewFlowTableLedger(testFlowLimits())
}

func openFlow(t *testing.T, ledger *impl.FlowTableLedger, id string, generation uint64, capacity int) impl.FlowView {
	t.Helper()
	view, err := ledger.Open(id, generation, capacity)
	if err != nil {
		t.Fatalf("Open(%q, %d, %d) failed: %v", id, generation, capacity, err)
	}
	return view
}

func attachMeter(t *testing.T, ledger *impl.FlowTableLedger, flowID, meter string, weight int) impl.MeterView {
	t.Helper()
	view, err := ledger.Attach(flowID, meter, weight)
	if err != nil {
		t.Fatalf("Attach(%q, %q, %d) failed: %v", flowID, meter, weight, err)
	}
	return view
}

func commitRecord(t *testing.T, ledger *impl.FlowTableLedger, flowID, meter string, seq uint64, units int) impl.RecordView {
	t.Helper()
	view, err := ledger.Commit(flowID, meter, seq, units)
	if err != nil {
		t.Fatalf("Commit(%q, %q, %d, %d) failed: %v", flowID, meter, seq, units, err)
	}
	return view
}

// Construction and limits.

func TestNewLedgerStartsEmpty(t *testing.T) {
	ledger := newTestLedger()
	if got := len(ledger.FlowIDs()); got != 0 {
		t.Fatalf("len(FlowIDs()) = %d, want 0", got)
	}
	if view, ok := ledger.Flow("flow-a"); ok {
		t.Fatalf("Flow() = %+v, want no flow", view)
	}
	if got := ledger.Generation("flow-a"); got != 0 {
		t.Fatalf("Generation() = %d, want 0", got)
	}
	if got := ledger.FlowCount(); got != 0 {
		t.Fatalf("FlowCount() = %d, want 0", got)
	}
	if got := ledger.ByteTotal(); got != 0 {
		t.Fatalf("ByteTotal() = %d, want 0", got)
	}
	if got := ledger.CachedBytes(); got != 0 {
		t.Fatalf("CachedBytes() = %d, want 0", got)
	}
	view := openFlow(t, ledger, "flow-a", 1, 100)
	if view.ID != "flow-a" || view.Generation != 1 || view.Capacity != 100 || view.Bytes != 0 || view.Meters != 0 || view.Retired {
		t.Fatalf("flow view = %+v, want an empty first generation", view)
	}
	if got := ledger.Remaining("flow-a"); got != 100 {
		t.Fatalf("Remaining() = %d, want 100", got)
	}
}

func TestApplyLimitsReplacesBounds(t *testing.T) {
	ledger := newTestLedger()
	limits := impl.FlowLimits{
		MaxFlows:         4,
		MaxMetersPerFlow: 3,
		MaxBytesPerFlow:  500,
		MaxRecordBytes:   32,
		MaxTombstones:    2,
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
	openFlow(t, ledger, "flow-a", 1, 400)
}

func TestApplyLimitsRejectsInvalidAndKeepsOld(t *testing.T) {
	ledger := newTestLedger()
	cases := []impl.FlowLimits{
		{MaxFlows: 0, MaxMetersPerFlow: 3, MaxBytesPerFlow: 500, MaxRecordBytes: 32, MaxTombstones: 2},
		{MaxFlows: 4, MaxMetersPerFlow: 0, MaxBytesPerFlow: 500, MaxRecordBytes: 32, MaxTombstones: 2},
		{MaxFlows: 4, MaxMetersPerFlow: 3, MaxBytesPerFlow: 0, MaxRecordBytes: 32, MaxTombstones: 2},
		{MaxFlows: 4, MaxMetersPerFlow: 3, MaxBytesPerFlow: 500, MaxRecordBytes: 0, MaxTombstones: 2},
		{MaxFlows: 4, MaxMetersPerFlow: 3, MaxBytesPerFlow: 500, MaxRecordBytes: 32, MaxTombstones: 0},
	}
	for i, limits := range cases {
		if _, err := ledger.ApplyLimits(limits); !errors.Is(err, impl.ErrInvalidArgument) {
			t.Fatalf("case %d: ApplyLimits error = %v, want ErrInvalidArgument", i, err)
		}
	}
	if got := ledger.Limits(); got != testFlowLimits() {
		t.Fatalf("Limits() = %+v, want the original bounds", got)
	}
}

// Main lifecycle.

func TestOpenRegistersFlowGeneration(t *testing.T) {
	ledger := newTestLedger()
	view := openFlow(t, ledger, "flow-a", 1, 120)
	if view.ID != "flow-a" || view.Generation != 1 || view.Capacity != 120 || view.Bytes != 0 || view.Meters != 0 || view.Retired {
		t.Fatalf("flow view = %+v, want generation 1 with a capacity of 120", view)
	}
	stored, ok := ledger.Flow("flow-a")
	if !ok || stored.Generation != 1 || stored.Capacity != 120 {
		t.Fatalf("Flow() = %+v/%v, want the registered flow", stored, ok)
	}
	if got := ledger.Generation("flow-a"); got != 1 {
		t.Fatalf("Generation() = %d, want 1", got)
	}
	if ids := ledger.FlowIDs(); len(ids) != 1 || ids[0] != "flow-a" {
		t.Fatalf("FlowIDs() = %v, want [flow-a]", ids)
	}
	if stats := ledger.Stats(); stats.Flows != 1 || stats.Records != 0 || stats.Bytes != 0 {
		t.Fatalf("stats = %+v, want one flow without records", stats)
	}
}

func TestAttachRegistersMeter(t *testing.T) {
	ledger := newTestLedger()
	openFlow(t, ledger, "flow-a", 1, 120)
	view := attachMeter(t, ledger, "flow-a", "ingress", 3)
	if view.Flow != "flow-a" || view.Meter != "ingress" || view.Weight != 3 || view.Generation != 1 {
		t.Fatalf("meter = %+v, want ingress with weight 3 in generation 1", view)
	}
	if meters := ledger.Meters("flow-a"); len(meters) != 1 || meters[0].Meter != "ingress" || meters[0].Weight != 3 {
		t.Fatalf("Meters() = %+v, want one ingress meter", meters)
	}
	if got := len(ledger.FlowIDs()); got != 1 {
		t.Fatalf("len(FlowIDs()) = %d, want 1", got)
	}
	if stats := ledger.Stats(); stats.Meters != 1 {
		t.Fatalf("stats = %+v, want one meter", stats)
	}
}

func TestCommitAccumulatesBytes(t *testing.T) {
	ledger := newTestLedger()
	openFlow(t, ledger, "flow-a", 1, 100)
	attachMeter(t, ledger, "flow-a", "ingress", 4)
	record := commitRecord(t, ledger, "flow-a", "ingress", 7, 5)
	if record.Flow != "flow-a" || record.Meter != "ingress" || record.Seq != 7 || record.Units != 5 || record.Bytes != 20 || record.Generation != 1 {
		t.Fatalf("record = %+v, want five units at weight 4", record)
	}
	if got := ledger.Bytes("flow-a"); got != 20 {
		t.Fatalf("Bytes() = %d, want 20", got)
	}
	if got := ledger.Remaining("flow-a"); got != 80 {
		t.Fatalf("Remaining() = %d, want 80", got)
	}
	if got := ledger.Outstanding("flow-a"); got != 1 {
		t.Fatalf("Outstanding() = %d, want 1", got)
	}
	if stored, ok := ledger.Record("flow-a", 7); !ok || stored.Bytes != 20 {
		t.Fatalf("Record() = %+v/%v, want the committed record", stored, ok)
	}
	if records := ledger.Records("flow-a"); len(records) != 1 || records[0].Seq != 7 {
		t.Fatalf("Records() = %+v, want sequence 7", records)
	}
	if got := ledger.ByteTotal(); got != 20 {
		t.Fatalf("ByteTotal() = %d, want 20", got)
	}
	if stats := ledger.Stats(); stats.Records != 1 || stats.Bytes != 20 {
		t.Fatalf("stats = %+v, want one record holding 20 bytes", stats)
	}
}

func TestRollbackReturnsBytes(t *testing.T) {
	ledger := newTestLedger()
	openFlow(t, ledger, "flow-a", 1, 100)
	attachMeter(t, ledger, "flow-a", "ingress", 2)
	commitRecord(t, ledger, "flow-a", "ingress", 4, 6)
	if err := ledger.Rollback("flow-a", 4); err != nil {
		t.Fatalf("Rollback failed: %v", err)
	}
	if _, ok := ledger.Record("flow-a", 4); ok {
		t.Fatalf("Record() still reports the rolled back sequence")
	}
	if got := ledger.Bytes("flow-a"); got != 0 {
		t.Fatalf("Bytes() = %d, want 0", got)
	}
	if got := ledger.Remaining("flow-a"); got != 100 {
		t.Fatalf("Remaining() = %d, want 100", got)
	}
	if got := ledger.Outstanding("flow-a"); got != 0 {
		t.Fatalf("Outstanding() = %d, want 0", got)
	}
	if stats := ledger.Stats(); stats.RolledBack != 1 || stats.Records != 1 || stats.Bytes != 0 {
		t.Fatalf("stats = %+v, want one rollback after one record", stats)
	}
}

// Rejections.

func TestOpenRejectsDuplicateStaleAndOverCapacity(t *testing.T) {
	ledger := newTestLedger()
	openFlow(t, ledger, "flow-a", 1, 100)
	if _, err := ledger.Open("flow-a", 1, 100); !errors.Is(err, impl.ErrFlowExists) {
		t.Fatalf("duplicate generation error = %v, want ErrFlowExists", err)
	}
	if _, err := ledger.Open("flow-a", 0, 100); !errors.Is(err, impl.ErrInvalidArgument) {
		t.Fatalf("zero generation error = %v, want ErrInvalidArgument", err)
	}
	if _, err := ledger.Open("flow-b", 1, 0); !errors.Is(err, impl.ErrInvalidArgument) {
		t.Fatalf("zero capacity error = %v, want ErrInvalidArgument", err)
	}
	if _, err := ledger.Open("flow-b", 1, 1001); !errors.Is(err, impl.ErrFlowCapacity) {
		t.Fatalf("large capacity error = %v, want ErrFlowCapacity", err)
	}
	openFlow(t, ledger, "flow-a", 2, 100)
	if _, err := ledger.Open("flow-a", 1, 100); !errors.Is(err, impl.ErrStaleGeneration) {
		t.Fatalf("stale generation error = %v, want ErrStaleGeneration", err)
	}
}

func TestAttachRejectsUnknownDuplicateWeightAndOverCapacity(t *testing.T) {
	limits := testFlowLimits()
	limits.MaxMetersPerFlow = 2
	ledger := impl.NewFlowTableLedger(limits)
	openFlow(t, ledger, "flow-a", 1, 100)
	attachMeter(t, ledger, "flow-a", "ingress", 1)
	attachMeter(t, ledger, "flow-a", "egress", 1)
	if _, err := ledger.Attach("flow-a", "ingress", 1); !errors.Is(err, impl.ErrMeterExists) {
		t.Fatalf("duplicate meter error = %v, want ErrMeterExists", err)
	}
	if _, err := ledger.Attach("flow-missing", "ingress", 1); !errors.Is(err, impl.ErrFlowNotFound) {
		t.Fatalf("unknown flow error = %v, want ErrFlowNotFound", err)
	}
	if _, err := ledger.Attach("flow-a", "", 1); !errors.Is(err, impl.ErrInvalidArgument) {
		t.Fatalf("empty meter error = %v, want ErrInvalidArgument", err)
	}
	if _, err := ledger.Attach("flow-a", "probe", 0); !errors.Is(err, impl.ErrInvalidArgument) {
		t.Fatalf("zero weight error = %v, want ErrInvalidArgument", err)
	}
	if _, err := ledger.Attach("flow-a", "probe", 1); !errors.Is(err, impl.ErrMeterCap) {
		t.Fatalf("meter over capacity error = %v, want ErrMeterCap", err)
	}
	if meters := ledger.Meters("flow-a"); len(meters) != 2 {
		t.Fatalf("Meters() = %+v, want two meters", meters)
	}
}

func TestCommitRejectsUnknownDuplicateOversizeAndOverQuota(t *testing.T) {
	ledger := newTestLedger()
	openFlow(t, ledger, "flow-a", 1, 100)
	attachMeter(t, ledger, "flow-a", "ingress", 3)
	if _, err := ledger.Commit("flow-a", "missing", 1, 1); !errors.Is(err, impl.ErrMeterNotFound) {
		t.Fatalf("unknown meter error = %v, want ErrMeterNotFound", err)
	}
	if _, err := ledger.Commit("flow-missing", "ingress", 1, 1); !errors.Is(err, impl.ErrFlowNotFound) {
		t.Fatalf("unknown flow error = %v, want ErrFlowNotFound", err)
	}
	if _, err := ledger.Commit("flow-a", "ingress", 0, 1); !errors.Is(err, impl.ErrInvalidArgument) {
		t.Fatalf("zero sequence error = %v, want ErrInvalidArgument", err)
	}
	if _, err := ledger.Commit("flow-a", "ingress", 1, 0); !errors.Is(err, impl.ErrInvalidArgument) {
		t.Fatalf("zero units error = %v, want ErrInvalidArgument", err)
	}
	commitRecord(t, ledger, "flow-a", "ingress", 7, 10)
	if _, err := ledger.Commit("flow-a", "ingress", 7, 10); !errors.Is(err, impl.ErrRecordExists) {
		t.Fatalf("duplicate sequence error = %v, want ErrRecordExists", err)
	}
	if _, err := ledger.Commit("flow-a", "ingress", 8, 25); !errors.Is(err, impl.ErrRecordTooLarge) {
		t.Fatalf("oversize record error = %v, want ErrRecordTooLarge", err)
	}
	commitRecord(t, ledger, "flow-a", "ingress", 9, 20)
	if _, err := ledger.Commit("flow-a", "ingress", 10, 14); !errors.Is(err, impl.ErrQuotaExhausted) {
		t.Fatalf("exhausted quota error = %v, want ErrQuotaExhausted", err)
	}
	if got := ledger.Outstanding("flow-a"); got != 2 {
		t.Fatalf("Outstanding() after rejections = %d, want 2", got)
	}
}

func TestRollbackRejectsUnknownAndRetired(t *testing.T) {
	ledger := newTestLedger()
	openFlow(t, ledger, "flow-a", 1, 100)
	attachMeter(t, ledger, "flow-a", "ingress", 1)
	if err := ledger.Rollback("flow-a", 9); !errors.Is(err, impl.ErrRecordNotFound) {
		t.Fatalf("unknown record error = %v, want ErrRecordNotFound", err)
	}
	commitRecord(t, ledger, "flow-a", "ingress", 3, 2)
	if err := ledger.Retire("flow-a"); err != nil {
		t.Fatalf("Retire failed: %v", err)
	}
	if err := ledger.Rollback("flow-a", 3); !errors.Is(err, impl.ErrFlowRetired) {
		t.Fatalf("rollback after retire error = %v, want ErrFlowRetired", err)
	}
	if got := ledger.Bytes("flow-a"); got != 2 {
		t.Fatalf("Bytes() after rejected rollback = %d, want 2", got)
	}
}

// Quotas and concurrency.

func TestFlowQuotaRejectsExtraFlow(t *testing.T) {
	limits := testFlowLimits()
	limits.MaxFlows = 2
	ledger := impl.NewFlowTableLedger(limits)
	openFlow(t, ledger, "flow-a", 1, 50)
	openFlow(t, ledger, "flow-b", 1, 50)
	if _, err := ledger.Open("flow-c", 1, 50); !errors.Is(err, impl.ErrFlowCap) {
		t.Fatalf("flow over capacity error = %v, want ErrFlowCap", err)
	}
	if got := len(ledger.FlowIDs()); got != 2 {
		t.Fatalf("len(FlowIDs()) = %d, want 2", got)
	}
}

func TestConcurrentCommitDifferentSeq(t *testing.T) {
	ledger := newTestLedger()
	openFlow(t, ledger, "flow-a", 1, 1000)
	attachMeter(t, ledger, "flow-a", "ingress", 1)
	const workers = 8
	var wg sync.WaitGroup
	errs := make([]error, workers)
	wg.Add(workers)
	for i := 0; i < workers; i++ {
		go func(i int) {
			defer wg.Done()
			_, errs[i] = ledger.Commit("flow-a", "ingress", uint64(i+1), 2)
		}(i)
	}
	wg.Wait()
	for i, err := range errs {
		if err != nil {
			t.Fatalf("sequence %d failed: %v", i+1, err)
		}
	}
	if got := ledger.Bytes("flow-a"); got != workers*2 {
		t.Fatalf("Bytes() = %d, want %d", got, workers*2)
	}
	if got := ledger.Outstanding("flow-a"); got != workers {
		t.Fatalf("Outstanding() = %d, want %d", got, workers)
	}
	if stats := ledger.Stats(); stats.Records != workers || stats.Bytes != workers*2 {
		t.Fatalf("stats = %+v, want %d records holding %d bytes", stats, workers, workers*2)
	}
}

// Generation, tombstone, export and load.

func TestOpenNextGenerationRetiresRecords(t *testing.T) {
	ledger := newTestLedger()
	openFlow(t, ledger, "flow-a", 1, 100)
	attachMeter(t, ledger, "flow-a", "ingress", 2)
	commitRecord(t, ledger, "flow-a", "ingress", 1, 10)
	next := openFlow(t, ledger, "flow-a", 2, 150)
	if next.Generation != 2 || next.Capacity != 150 || next.Bytes != 0 || next.Meters != 1 {
		t.Fatalf("flow view = %+v, want generation 2 with one meter and no bytes", next)
	}
	if got := ledger.Bytes("flow-a"); got != 0 {
		t.Fatalf("Bytes() after the switch = %d, want 0", got)
	}
	if got := ledger.Remaining("flow-a"); got != 150 {
		t.Fatalf("Remaining() after the switch = %d, want 150", got)
	}
	if got := ledger.Outstanding("flow-a"); got != 0 {
		t.Fatalf("Outstanding() after the switch = %d, want 0", got)
	}
	if _, ok := ledger.Record("flow-a", 1); ok {
		t.Fatalf("Record() still reports a record of the old generation")
	}
	if meters := ledger.Meters("flow-a"); len(meters) != 1 || meters[0].Generation != 2 {
		t.Fatalf("Meters() = %+v, want the meter carried into generation 2", meters)
	}
	tombstone, ok := ledger.Tombstone("flow-a")
	if !ok || tombstone.Generation != 1 || tombstone.Records != 1 || tombstone.Bytes != 20 {
		t.Fatalf("Tombstone() = %+v/%v, want the retired first generation", tombstone, ok)
	}
	commitRecord(t, ledger, "flow-a", "ingress", 2, 4)
	if got := ledger.Bytes("flow-a"); got != 8 {
		t.Fatalf("Bytes() after the new generation commit = %d, want 8", got)
	}
}

func TestRetireWritesTombstoneAndRejectsFurtherWrites(t *testing.T) {
	ledger := newTestLedger()
	openFlow(t, ledger, "flow-a", 1, 100)
	attachMeter(t, ledger, "flow-a", "ingress", 2)
	commitRecord(t, ledger, "flow-a", "ingress", 3, 5)
	if err := ledger.Retire("flow-a"); err != nil {
		t.Fatalf("Retire failed: %v", err)
	}
	if !ledger.Retired("flow-a") {
		t.Fatalf("Retired() = false, want true")
	}
	if view, ok := ledger.Flow("flow-a"); !ok || !view.Retired || view.Bytes != 10 {
		t.Fatalf("Flow() = %+v/%v, want a retired flow holding 10 bytes", view, ok)
	}
	tombstone, ok := ledger.Tombstone("flow-a")
	if !ok || tombstone.ID != "flow-a" || tombstone.Generation != 1 || tombstone.Records != 1 || tombstone.Bytes != 10 {
		t.Fatalf("Tombstone() = %+v/%v, want the timeout record", tombstone, ok)
	}
	if tombstones := ledger.Tombstones(); len(tombstones) != 1 || tombstones[0] != "flow-a" {
		t.Fatalf("Tombstones() = %+v, want [flow-a]", tombstones)
	}
	if _, err := ledger.Commit("flow-a", "ingress", 4, 1); !errors.Is(err, impl.ErrFlowRetired) {
		t.Fatalf("commit after retire error = %v, want ErrFlowRetired", err)
	}
	if _, err := ledger.Attach("flow-a", "egress", 1); !errors.Is(err, impl.ErrFlowRetired) {
		t.Fatalf("attach after retire error = %v, want ErrFlowRetired", err)
	}
	if err := ledger.Retire("flow-a"); !errors.Is(err, impl.ErrFlowRetired) {
		t.Fatalf("second retire error = %v, want ErrFlowRetired", err)
	}
	if stats := ledger.Stats(); stats.Retired != 1 || stats.Tombstones != 1 {
		t.Fatalf("stats = %+v, want one retired flow and one tombstone", stats)
	}
}

func TestTombstonePruneKeepsNewest(t *testing.T) {
	ledger := newTestLedger()
	for _, id := range []string{"flow-a", "flow-b", "flow-c"} {
		openFlow(t, ledger, id, 1, 20)
		if err := ledger.Retire(id); err != nil {
			t.Fatalf("Retire(%q) failed: %v", id, err)
		}
	}
	if got := len(ledger.Tombstones()); got != 3 {
		t.Fatalf("len(Tombstones()) = %d, want 3", got)
	}
	if got := ledger.PruneTombstones(2); got != 1 {
		t.Fatalf("PruneTombstones(2) = %d, want 1", got)
	}
	if got := len(ledger.Tombstones()); got != 2 {
		t.Fatalf("len(Tombstones()) = %d, want 2", got)
	}
	if _, ok := ledger.Tombstone("flow-a"); ok {
		t.Fatalf("Tombstone() still reports the pruned flow")
	}
	if got := ledger.PruneTombstones(0); got != 2 {
		t.Fatalf("PruneTombstones(0) = %d, want 2", got)
	}
	if got := len(ledger.Tombstones()); got != 0 {
		t.Fatalf("len(Tombstones()) = %d, want 0", got)
	}
	if got := ledger.ByteTotal(); got != 0 {
		t.Fatalf("ByteTotal() = %d, want 0", got)
	}
}

func TestExportLoadRoundTripRestoresLedger(t *testing.T) {
	ledger := newTestLedger()
	openFlow(t, ledger, "flow-a", 1, 100)
	attachMeter(t, ledger, "flow-a", "ingress", 2)
	commitRecord(t, ledger, "flow-a", "ingress", 5, 4)
	openFlow(t, ledger, "flow-b", 1, 60)
	attachMeter(t, ledger, "flow-b", "egress", 1)
	commitRecord(t, ledger, "flow-b", "egress", 6, 3)
	openFlow(t, ledger, "flow-b", 2, 60)
	openFlow(t, ledger, "flow-c", 1, 30)
	if err := ledger.Retire("flow-c"); err != nil {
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
	restored := impl.NewFlowTableLedger(testFlowLimits())
	if err := restored.LoadLedger(snapshot); err != nil {
		t.Fatalf("LoadLedger failed: %v", err)
	}
	if got := restored.Limits(); got != testFlowLimits() {
		t.Fatalf("restored Limits() = %+v, want %+v", got, testFlowLimits())
	}
	if got := restored.Generation("flow-a"); got != 1 {
		t.Fatalf("restored Generation() = %d, want 1", got)
	}
	if got := restored.Bytes("flow-a"); got != 8 {
		t.Fatalf("restored Bytes() = %d, want 8", got)
	}
	if record, ok := restored.Record("flow-a", 5); !ok || record.Bytes != 8 || record.Meter != "ingress" {
		t.Fatalf("restored Record() = %+v/%v, want the eight-byte record", record, ok)
	}
	if tombstone, ok := restored.Tombstone("flow-b"); !ok || tombstone.Generation != 1 || tombstone.Records != 1 || tombstone.Bytes != 3 {
		t.Fatalf("restored Tombstone() = %+v/%v, want the first generation of flow-b", tombstone, ok)
	}
	if tombstones := restored.Tombstones(); len(tombstones) != 2 {
		t.Fatalf("restored Tombstones() = %+v, want two records", tombstones)
	}
	if stats := restored.Stats(); stats.Records != 1 || stats.Bytes != 8 || stats.Tombstones != 2 {
		t.Fatalf("restored stats = %+v, want one live record and two tombstones", stats)
	}
	commitRecord(t, restored, "flow-a", "ingress", 7, 2)
	if got := restored.Bytes("flow-a"); got != 12 {
		t.Fatalf("Bytes() after restore and commit = %d, want 12", got)
	}
}

func TestLoadLedgerRejectsMalformedAndKeepsState(t *testing.T) {
	ledger := newTestLedger()
	openFlow(t, ledger, "flow-a", 1, 100)
	attachMeter(t, ledger, "flow-a", "ingress", 1)
	commitRecord(t, ledger, "flow-a", "ingress", 1, 2)
	if err := ledger.LoadLedger(impl.FlowSnapshot{}); !errors.Is(err, impl.ErrBadSnapshot) {
		t.Fatalf("empty snapshot error = %v, want ErrBadSnapshot", err)
	}
	if got := ledger.Bytes("flow-a"); got != 2 {
		t.Fatalf("Bytes() after rejected load = %d, want 2", got)
	}
	if _, ok := ledger.Record("flow-a", 1); !ok {
		t.Fatalf("Record() missing after rejected load")
	}
	if ids := ledger.FlowIDs(); len(ids) != 1 {
		t.Fatalf("FlowIDs() after rejected load = %v, want one flow", ids)
	}
	if meters := ledger.Meters("flow-a"); len(meters) != 1 {
		t.Fatalf("Meters() after rejected load = %+v, want one meter", meters)
	}
}
