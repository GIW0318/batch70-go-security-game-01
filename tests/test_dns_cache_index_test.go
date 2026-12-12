package task

import (
	"errors"
	"sync"
	"testing"

	impl "gsb/batch70-go-infra-dns-cache-index"
)

func testCacheLimits() impl.CacheLimits {
	return impl.CacheLimits{
		MaxZones:           8,
		MaxRecordsPerZone:  4,
		MaxLifetimePerZone: 1000,
		MaxRecordTTL:       64,
		MaxBatchesPerZone:  16,
		MaxLookupsPerBatch: 32,
		MaxTombstones:      8,
	}
}

func newTestIndex() *impl.DnsCacheIndex {
	return impl.NewDnsCacheIndex(testCacheLimits())
}

func openZone(t *testing.T, index *impl.DnsCacheIndex, id string, generation uint64, capacity int) impl.ZoneView {
	t.Helper()
	view, err := index.Open(id, generation, capacity)
	if err != nil {
		t.Fatalf("Open(%q, %d, %d) failed: %v", id, generation, capacity, err)
	}
	return view
}

func attachRecord(t *testing.T, index *impl.DnsCacheIndex, zone, name, recordType, value string, ttl int) impl.RecordView {
	t.Helper()
	record, err := index.Attach(zone, name, recordType, value, ttl)
	if err != nil {
		t.Fatalf("Attach(%q, %q, %q, %q, %d) failed: %v", zone, name, recordType, value, ttl, err)
	}
	return record
}

func commitBatch(t *testing.T, index *impl.DnsCacheIndex, zone, name, recordType string, batch uint64, lookups int) impl.BatchView {
	t.Helper()
	sealed, err := index.Commit(zone, name, recordType, batch, lookups)
	if err != nil {
		t.Fatalf("Commit(%q, %q, %q, %d, %d) failed: %v", zone, name, recordType, batch, lookups, err)
	}
	return sealed
}

// Construction and limits.

func TestNewIndexStartsEmptyAndOpensZone(t *testing.T) {
	index := newTestIndex()
	if got := len(index.ZoneIDs()); got != 0 {
		t.Fatalf("len(ZoneIDs()) = %d, want 0", got)
	}
	if got := index.Remaining("zone-a"); got != 0 {
		t.Fatalf("Remaining() = %d, want 0", got)
	}
	view := openZone(t, index, "zone-a", 1, 40)
	if view.ID != "zone-a" || view.Generation != 1 || view.Capacity != 40 || view.Used != 0 || view.Records != 0 || view.Batches != 0 || view.Retired {
		t.Fatalf("zone view = %+v, want generation 1 with a lifetime budget of 40", view)
	}
	if got := index.Remaining("zone-a"); got != 40 {
		t.Fatalf("Remaining() = %d, want 40", got)
	}
	if stats := index.Stats(); stats.Zones != 1 || stats.Records != 0 || stats.Lifetime != 0 {
		t.Fatalf("stats = %+v, want one zone without records", stats)
	}
}

func TestApplyLimitsReplacesAndReportsLimits(t *testing.T) {
	index := newTestIndex()
	limits := impl.CacheLimits{
		MaxZones:           3,
		MaxRecordsPerZone:  2,
		MaxLifetimePerZone: 50,
		MaxRecordTTL:       16,
		MaxBatchesPerZone:  4,
		MaxLookupsPerBatch: 8,
		MaxTombstones:      2,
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
	openZone(t, index, "zone-a", 1, 50)
	if got := index.Remaining("zone-a"); got != 50 {
		t.Fatalf("Remaining() = %d, want 50", got)
	}
}

func TestApplyLimitsRejectsInvalidAndKeepsOld(t *testing.T) {
	index := newTestIndex()
	cases := []impl.CacheLimits{
		{MaxZones: 0, MaxRecordsPerZone: 2, MaxLifetimePerZone: 50, MaxRecordTTL: 16, MaxBatchesPerZone: 4, MaxLookupsPerBatch: 8, MaxTombstones: 2},
		{MaxZones: 3, MaxRecordsPerZone: 0, MaxLifetimePerZone: 50, MaxRecordTTL: 16, MaxBatchesPerZone: 4, MaxLookupsPerBatch: 8, MaxTombstones: 2},
		{MaxZones: 3, MaxRecordsPerZone: 2, MaxLifetimePerZone: 0, MaxRecordTTL: 16, MaxBatchesPerZone: 4, MaxLookupsPerBatch: 8, MaxTombstones: 2},
		{MaxZones: 3, MaxRecordsPerZone: 2, MaxLifetimePerZone: 50, MaxRecordTTL: 0, MaxBatchesPerZone: 4, MaxLookupsPerBatch: 8, MaxTombstones: 2},
		{MaxZones: 3, MaxRecordsPerZone: 2, MaxLifetimePerZone: 50, MaxRecordTTL: 16, MaxBatchesPerZone: 0, MaxLookupsPerBatch: 8, MaxTombstones: 2},
		{MaxZones: 3, MaxRecordsPerZone: 2, MaxLifetimePerZone: 50, MaxRecordTTL: 16, MaxBatchesPerZone: 4, MaxLookupsPerBatch: 0, MaxTombstones: 2},
		{MaxZones: 3, MaxRecordsPerZone: 2, MaxLifetimePerZone: 50, MaxRecordTTL: 16, MaxBatchesPerZone: 4, MaxLookupsPerBatch: 8, MaxTombstones: 0},
	}
	for i, limits := range cases {
		if _, err := index.ApplyLimits(limits); !errors.Is(err, impl.ErrInvalidArgument) {
			t.Fatalf("case %d: ApplyLimits error = %v, want ErrInvalidArgument", i, err)
		}
	}
	if got := index.Limits(); got != testCacheLimits() {
		t.Fatalf("Limits() = %+v, want the original bounds", got)
	}
}

// Main lifecycle.

func TestOpenRegistersZoneGeneration(t *testing.T) {
	index := newTestIndex()
	view := openZone(t, index, "zone-a", 1, 60)
	if view.ID != "zone-a" || view.Generation != 1 || view.Capacity != 60 || view.Used != 0 || view.Records != 0 || view.Batches != 0 || view.Retired {
		t.Fatalf("zone view = %+v, want generation 1 with a lifetime budget of 60", view)
	}
	if stored, ok := index.Zone("zone-a"); !ok || stored.Capacity != 60 || stored.Generation != 1 {
		t.Fatalf("Zone() = %+v/%v, want the registered zone", stored, ok)
	}
	if ids := index.ZoneIDs(); len(ids) != 1 || ids[0] != "zone-a" {
		t.Fatalf("ZoneIDs() = %+v, want [zone-a]", ids)
	}
	if stats := index.Stats(); stats.Zones != 1 || stats.Retired != 0 || stats.Lifetime != 0 {
		t.Fatalf("stats = %+v, want one active zone without lifetime use", stats)
	}
}

func TestAttachRegistersRecordAndIndexesValue(t *testing.T) {
	index := newTestIndex()
	openZone(t, index, "zone-a", 1, 100)
	record := attachRecord(t, index, "zone-a", "api", "A", "10.0.0.7", 20)
	if record.Zone != "zone-a" || record.Name != "api" || record.Type != "A" || record.Value != "10.0.0.7" || record.TTL != 20 || record.Generation != 1 {
		t.Fatalf("record = %+v, want api A 10.0.0.7 with a lifetime of 20", record)
	}
	if stored, ok := index.Record("zone-a", "api", "A"); !ok || stored.Value != "10.0.0.7" || stored.TTL != 20 {
		t.Fatalf("Record() = %+v/%v, want the cached record", stored, ok)
	}
	if records := index.Records("zone-a"); len(records) != 1 || records[0].Name != "api" {
		t.Fatalf("Records() = %+v, want one api record", records)
	}
	if got := index.Remaining("zone-a"); got != 80 {
		t.Fatalf("Remaining() = %d, want 80", got)
	}
	if keys := index.LookupValue("10.0.0.7"); len(keys) != 1 || keys[0] != "zone-a/api/A" {
		t.Fatalf("LookupValue() = %+v, want [zone-a/api/A]", keys)
	}
	if stats := index.Stats(); stats.Records != 1 || stats.Lifetime != 20 {
		t.Fatalf("stats = %+v, want one record holding twenty lifetime units", stats)
	}
}

func TestAttachMergesSameKeyLifetime(t *testing.T) {
	index := newTestIndex()
	openZone(t, index, "zone-a", 1, 100)
	attachRecord(t, index, "zone-a", "api", "A", "10.0.0.7", 20)
	merged := attachRecord(t, index, "zone-a", "api", "A", "10.0.0.9", 12)
	if merged.Value != "10.0.0.9" || merged.TTL != 20 {
		t.Fatalf("merged record = %+v, want the longer lifetime of 20 kept", merged)
	}
	if got := index.Remaining("zone-a"); got != 80 {
		t.Fatalf("Remaining() after a shorter merge = %d, want 80", got)
	}
	if keys := index.LookupValue("10.0.0.7"); len(keys) != 0 {
		t.Fatalf("LookupValue(10.0.0.7) = %+v, want the stale value to be gone", keys)
	}
	if keys := index.LookupValue("10.0.0.9"); len(keys) != 1 || keys[0] != "zone-a/api/A" {
		t.Fatalf("LookupValue(10.0.0.9) = %+v, want [zone-a/api/A]", keys)
	}
	lengthened := attachRecord(t, index, "zone-a", "api", "A", "10.0.0.9", 30)
	if lengthened.TTL != 30 {
		t.Fatalf("lengthened record = %+v, want a lifetime of 30", lengthened)
	}
	if got := index.Remaining("zone-a"); got != 70 {
		t.Fatalf("Remaining() after a longer merge = %d, want 70", got)
	}
	if stats := index.Stats(); stats.Records != 1 || stats.Merged != 2 || stats.Lifetime != 30 {
		t.Fatalf("stats = %+v, want one record, two merges and thirty lifetime units", stats)
	}
}

func TestCommitSealsBatchAndCounts(t *testing.T) {
	index := newTestIndex()
	openZone(t, index, "zone-a", 1, 100)
	attachRecord(t, index, "zone-a", "api", "A", "10.0.0.7", 20)
	sealed := commitBatch(t, index, "zone-a", "api", "A", 7, 5)
	if sealed.Zone != "zone-a" || sealed.Name != "api" || sealed.Type != "A" || sealed.Batch != 7 || sealed.Lookups != 5 || sealed.Generation != 1 {
		t.Fatalf("batch = %+v, want five lookups in batch 7 of generation 1", sealed)
	}
	if got := index.Outstanding("zone-a"); got != 1 {
		t.Fatalf("Outstanding() = %d, want 1", got)
	}
	if got := index.Remaining("zone-a"); got != 80 {
		t.Fatalf("Remaining() = %d, want the batch to leave the lifetime quota alone", got)
	}
	if view, ok := index.Zone("zone-a"); !ok || view.Batches != 1 || view.Records != 1 {
		t.Fatalf("Zone() = %+v/%v, want one record and one batch", view, ok)
	}
	if stats := index.Stats(); stats.Sealed != 1 || stats.Lifetime != 20 {
		t.Fatalf("stats = %+v, want one sealed batch over twenty lifetime units", stats)
	}
}

func TestRollbackReleasesBatch(t *testing.T) {
	index := newTestIndex()
	openZone(t, index, "zone-a", 1, 100)
	attachRecord(t, index, "zone-a", "api", "A", "10.0.0.7", 20)
	commitBatch(t, index, "zone-a", "api", "A", 4, 3)
	if err := index.Rollback("zone-a", 4); err != nil {
		t.Fatalf("Rollback failed: %v", err)
	}
	if got := index.Outstanding("zone-a"); got != 0 {
		t.Fatalf("Outstanding() = %d, want 0", got)
	}
	if got := index.Remaining("zone-a"); got != 80 {
		t.Fatalf("Remaining() = %d, want the record lifetime to survive the rollback", got)
	}
	if stats := index.Stats(); stats.RolledBack != 1 || stats.Sealed != 1 {
		t.Fatalf("stats = %+v, want one rollback after one seal", stats)
	}
	commitBatch(t, index, "zone-a", "api", "A", 4, 3)
	if got := index.Outstanding("zone-a"); got != 1 {
		t.Fatalf("Outstanding() after reusing the batch number = %d, want 1", got)
	}
	if err := index.Rollback("zone-a", 9); !errors.Is(err, impl.ErrBatchNotFound) {
		t.Fatalf("unknown batch error = %v, want ErrBatchNotFound", err)
	}
}

func TestOpenNextGenerationInvalidatesRecords(t *testing.T) {
	index := newTestIndex()
	openZone(t, index, "zone-a", 1, 50)
	attachRecord(t, index, "zone-a", "api", "A", "10.0.0.7", 20)
	commitBatch(t, index, "zone-a", "api", "A", 1, 2)
	if err := index.Rollback("zone-a", 1); err != nil {
		t.Fatalf("Rollback failed: %v", err)
	}
	next := openZone(t, index, "zone-a", 2, 80)
	if next.Generation != 2 || next.Capacity != 80 || next.Used != 0 || next.Records != 0 || next.Batches != 0 {
		t.Fatalf("zone view = %+v, want a clean generation 2 with a budget of 80", next)
	}
	if got := index.Remaining("zone-a"); got != 80 {
		t.Fatalf("Remaining() after the switch = %d, want 80", got)
	}
	if records := index.Records("zone-a"); len(records) != 0 {
		t.Fatalf("Records() after the switch = %+v, want none", records)
	}
	if _, ok := index.Record("zone-a", "api", "A"); ok {
		t.Fatalf("Record() still reports a record of the old generation")
	}
	if keys := index.LookupValue("10.0.0.7"); len(keys) != 0 {
		t.Fatalf("LookupValue() = %+v, want the old value index to be cleared", keys)
	}
	attachRecord(t, index, "zone-a", "api", "A", "10.0.0.8", 25)
	if got := index.Remaining("zone-a"); got != 55 {
		t.Fatalf("Remaining() = %d, want 55", got)
	}
}

// Rejections.

func TestOpenRejectsStaleAndDuplicateGeneration(t *testing.T) {
	index := newTestIndex()
	openZone(t, index, "zone-a", 1, 50)
	if _, err := index.Open("zone-a", 1, 50); !errors.Is(err, impl.ErrZoneExists) {
		t.Fatalf("duplicate generation error = %v, want ErrZoneExists", err)
	}
	if _, err := index.Open("zone-a", 0, 50); !errors.Is(err, impl.ErrInvalidArgument) {
		t.Fatalf("zero generation error = %v, want ErrInvalidArgument", err)
	}
	if _, err := index.Open("zone-a", 2, 0); !errors.Is(err, impl.ErrInvalidArgument) {
		t.Fatalf("zero capacity error = %v, want ErrInvalidArgument", err)
	}
	next := openZone(t, index, "zone-a", 2, 60)
	if next.Generation != 2 || next.Capacity != 60 {
		t.Fatalf("next generation = %+v, want generation 2 with a budget of 60", next)
	}
	if _, err := index.Open("zone-a", 1, 50); !errors.Is(err, impl.ErrStaleGeneration) {
		t.Fatalf("stale generation error = %v, want ErrStaleGeneration", err)
	}
	attachRecord(t, index, "zone-a", "api", "A", "10.0.0.7", 5)
	commitBatch(t, index, "zone-a", "api", "A", 1, 1)
	if _, err := index.Open("zone-a", 3, 70); !errors.Is(err, impl.ErrZoneBusy) {
		t.Fatalf("switch with an outstanding batch error = %v, want ErrZoneBusy", err)
	}
	if err := index.Rollback("zone-a", 1); err != nil {
		t.Fatalf("Rollback failed: %v", err)
	}
	openZone(t, index, "zone-a", 3, 70)
}

func TestAttachRejectsInvalidAndOverCapacity(t *testing.T) {
	index := newTestIndex()
	if _, err := index.Attach("zone-missing", "api", "A", "10.0.0.7", 10); !errors.Is(err, impl.ErrZoneNotFound) {
		t.Fatalf("unknown zone error = %v, want ErrZoneNotFound", err)
	}
	openZone(t, index, "zone-a", 1, 30)
	if _, err := index.Attach("zone-a", "", "A", "10.0.0.7", 10); !errors.Is(err, impl.ErrInvalidArgument) {
		t.Fatalf("empty name error = %v, want ErrInvalidArgument", err)
	}
	if _, err := index.Attach("zone-a", "api", "", "10.0.0.7", 10); !errors.Is(err, impl.ErrInvalidArgument) {
		t.Fatalf("empty type error = %v, want ErrInvalidArgument", err)
	}
	if _, err := index.Attach("zone-a", "api", "A", "", 10); !errors.Is(err, impl.ErrInvalidArgument) {
		t.Fatalf("empty value error = %v, want ErrInvalidArgument", err)
	}
	if _, err := index.Attach("zone-a", "api", "A", "10.0.0.7", 0); !errors.Is(err, impl.ErrInvalidArgument) {
		t.Fatalf("zero lifetime error = %v, want ErrInvalidArgument", err)
	}
	if _, err := index.Attach("zone-a", "api", "A", "10.0.0.7", 65); !errors.Is(err, impl.ErrRecordTooLong) {
		t.Fatalf("over long lifetime error = %v, want ErrRecordTooLong", err)
	}
	attachRecord(t, index, "zone-a", "api", "A", "10.0.0.7", 20)
	if _, err := index.Attach("zone-a", "cdn", "CNAME", "edge.api", 20); !errors.Is(err, impl.ErrLifetimeCap) {
		t.Fatalf("lifetime over quota error = %v, want ErrLifetimeCap", err)
	}
	if got := index.Remaining("zone-a"); got != 10 {
		t.Fatalf("Remaining() after rejections = %d, want 10", got)
	}
	small := impl.NewDnsCacheIndex(impl.CacheLimits{
		MaxZones:           2,
		MaxRecordsPerZone:  1,
		MaxLifetimePerZone: 100,
		MaxRecordTTL:       16,
		MaxBatchesPerZone:  2,
		MaxLookupsPerBatch: 4,
		MaxTombstones:      2,
	})
	openZone(t, small, "zone-b", 1, 90)
	attachRecord(t, small, "zone-b", "api", "A", "10.0.0.7", 10)
	if _, err := small.Attach("zone-b", "cdn", "CNAME", "edge.api", 10); !errors.Is(err, impl.ErrRecordCap) {
		t.Fatalf("record over capacity error = %v, want ErrRecordCap", err)
	}
	attachRecord(t, small, "zone-b", "api", "A", "10.0.0.8", 12)
	if err := small.Retire("zone-b"); err != nil {
		t.Fatalf("Retire failed: %v", err)
	}
	if _, err := small.Attach("zone-b", "api", "A", "10.0.0.9", 5); !errors.Is(err, impl.ErrZoneRetired) {
		t.Fatalf("attach after retire error = %v, want ErrZoneRetired", err)
	}
}

func TestCommitRejectsDuplicateBatchAndUnknownRecord(t *testing.T) {
	index := newTestIndex()
	openZone(t, index, "zone-a", 1, 100)
	attachRecord(t, index, "zone-a", "api", "A", "10.0.0.7", 20)
	commitBatch(t, index, "zone-a", "api", "A", 1, 2)
	if _, err := index.Commit("zone-a", "api", "A", 1, 2); !errors.Is(err, impl.ErrBatchExists) {
		t.Fatalf("duplicate batch error = %v, want ErrBatchExists", err)
	}
	if _, err := index.Commit("zone-a", "api", "A", 2, 0); !errors.Is(err, impl.ErrInvalidArgument) {
		t.Fatalf("zero lookups error = %v, want ErrInvalidArgument", err)
	}
	if _, err := index.Commit("zone-a", "api", "A", 3, 33); !errors.Is(err, impl.ErrInvalidArgument) {
		t.Fatalf("over many lookups error = %v, want ErrInvalidArgument", err)
	}
	if _, err := index.Commit("zone-a", "cdn", "CNAME", 4, 1); !errors.Is(err, impl.ErrRecordNotFound) {
		t.Fatalf("unknown record error = %v, want ErrRecordNotFound", err)
	}
	if _, err := index.Commit("zone-missing", "api", "A", 5, 1); !errors.Is(err, impl.ErrZoneNotFound) {
		t.Fatalf("unknown zone error = %v, want ErrZoneNotFound", err)
	}
	if got := index.Outstanding("zone-a"); got != 1 {
		t.Fatalf("Outstanding() after rejections = %d, want 1", got)
	}
	if stats := index.Stats(); stats.Sealed != 1 || stats.Rejected == 0 {
		t.Fatalf("stats = %+v, want one seal and recorded rejections", stats)
	}
}

func TestRetireWritesTombstoneAndRejectsBusy(t *testing.T) {
	index := newTestIndex()
	openZone(t, index, "zone-a", 1, 20)
	attachRecord(t, index, "zone-a", "api", "A", "10.0.0.7", 15)
	commitBatch(t, index, "zone-a", "api", "A", 1, 2)
	if err := index.Retire("zone-a"); !errors.Is(err, impl.ErrZoneBusy) {
		t.Fatalf("retire with a sealed batch error = %v, want ErrZoneBusy", err)
	}
	if err := index.Rollback("zone-a", 1); err != nil {
		t.Fatalf("Rollback failed: %v", err)
	}
	if err := index.Retire("zone-a"); err != nil {
		t.Fatalf("Retire failed: %v", err)
	}
	if !index.Retired("zone-a") {
		t.Fatalf("Retired() = false, want true")
	}
	if view, ok := index.Zone("zone-a"); !ok || !view.Retired || view.Used != 0 || view.Records != 0 {
		t.Fatalf("Zone() = %+v/%v, want a clean retired zone", view, ok)
	}
	tombstone, ok := index.Tombstone("zone-a")
	if !ok || tombstone.ID != "zone-a" || tombstone.Generation != 1 || tombstone.Records != 1 || tombstone.Lifetime != 15 {
		t.Fatalf("Tombstone() = %+v/%v, want one record and fifteen lifetime units", tombstone, ok)
	}
	if got := len(index.Tombstones()); got != 1 {
		t.Fatalf("len(Tombstones()) = %d, want 1", got)
	}
	if _, err := index.Commit("zone-a", "api", "A", 2, 1); !errors.Is(err, impl.ErrZoneRetired) {
		t.Fatalf("commit after retire error = %v, want ErrZoneRetired", err)
	}
	if err := index.Retire("zone-a"); !errors.Is(err, impl.ErrZoneRetired) {
		t.Fatalf("repeated retire error = %v, want ErrZoneRetired", err)
	}
	if err := index.Retire("zone-missing"); !errors.Is(err, impl.ErrZoneNotFound) {
		t.Fatalf("unknown retire error = %v, want ErrZoneNotFound", err)
	}
	for _, id := range []string{"zone-b", "zone-c"} {
		openZone(t, index, id, 1, 20)
		if err := index.Retire(id); err != nil {
			t.Fatalf("Retire(%q) failed: %v", id, err)
		}
	}
	if got := len(index.Tombstones()); got != 3 {
		t.Fatalf("len(Tombstones()) = %d, want 3", got)
	}
	if got := index.PruneTombstones(2); got != 1 {
		t.Fatalf("PruneTombstones(2) = %d, want 1", got)
	}
	if _, ok := index.Tombstone("zone-a"); ok {
		t.Fatalf("Tombstone() still reports the pruned zone")
	}
	if got := index.PruneTombstones(0); got != 2 {
		t.Fatalf("PruneTombstones(0) = %d, want 2", got)
	}
}

// Quotas.

func TestZoneAndRecordQuotaRejectsExtra(t *testing.T) {
	small := impl.NewDnsCacheIndex(impl.CacheLimits{
		MaxZones:           2,
		MaxRecordsPerZone:  2,
		MaxLifetimePerZone: 100,
		MaxRecordTTL:       16,
		MaxBatchesPerZone:  2,
		MaxLookupsPerBatch: 4,
		MaxTombstones:      1,
	})
	openZone(t, small, "zone-a", 1, 20)
	openZone(t, small, "zone-b", 1, 20)
	if _, err := small.Open("zone-c", 1, 20); !errors.Is(err, impl.ErrZoneCap) {
		t.Fatalf("zone over capacity error = %v, want ErrZoneCap", err)
	}
	if err := small.Retire("zone-a"); err != nil {
		t.Fatalf("Retire failed: %v", err)
	}
	openZone(t, small, "zone-d", 1, 100)
	if got := len(small.ZoneIDs()); got != 2 {
		t.Fatalf("len(ZoneIDs()) = %d, want 2 active zones", got)
	}
	attachRecord(t, small, "zone-d", "api", "A", "10.0.0.7", 10)
	attachRecord(t, small, "zone-d", "cdn", "CNAME", "edge.api", 10)
	if _, err := small.Attach("zone-d", "mail", "MX", "mx.api", 10); !errors.Is(err, impl.ErrRecordCap) {
		t.Fatalf("record over capacity error = %v, want ErrRecordCap", err)
	}
	attachRecord(t, small, "zone-d", "api", "A", "10.0.0.8", 12)
	commitBatch(t, small, "zone-d", "api", "A", 1, 1)
	commitBatch(t, small, "zone-d", "api", "A", 2, 1)
	if _, err := small.Commit("zone-d", "api", "A", 3, 1); !errors.Is(err, impl.ErrBatchCap) {
		t.Fatalf("batch over capacity error = %v, want ErrBatchCap", err)
	}
	if err := small.Rollback("zone-d", 1); err != nil {
		t.Fatalf("Rollback failed: %v", err)
	}
	commitBatch(t, small, "zone-d", "api", "A", 3, 1)
	if err := small.Retire("zone-b"); err != nil {
		t.Fatalf("Retire failed: %v", err)
	}
	if err := small.Retire("zone-d"); !errors.Is(err, impl.ErrTombstoneCap) {
		t.Fatalf("tombstone over capacity error = %v, want ErrTombstoneCap", err)
	}
	if small.Retired("zone-d") {
		t.Fatalf("Retired() = true after a rejected retire")
	}
	if got := small.PruneTombstones(0); got != 1 {
		t.Fatalf("PruneTombstones(0) = %d, want 1", got)
	}
	if err := small.Retire("zone-d"); err != nil {
		t.Fatalf("Retire after pruning failed: %v", err)
	}
}

// Export and load.

func TestExportLoadRoundTripRestoresIndex(t *testing.T) {
	index := newTestIndex()
	openZone(t, index, "zone-a", 1, 90)
	attachRecord(t, index, "zone-a", "api", "A", "10.0.0.7", 25)
	commitBatch(t, index, "zone-a", "api", "A", 1, 3)
	openZone(t, index, "zone-b", 1, 40)
	attachRecord(t, index, "zone-b", "cdn", "CNAME", "edge.api", 10)
	commitBatch(t, index, "zone-b", "cdn", "CNAME", 2, 2)
	if err := index.Rollback("zone-b", 2); err != nil {
		t.Fatalf("Rollback failed: %v", err)
	}
	if err := index.Retire("zone-b"); err != nil {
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
	restored := impl.NewDnsCacheIndex(testCacheLimits())
	if err := restored.LoadLedger(snapshot); err != nil {
		t.Fatalf("LoadLedger failed: %v", err)
	}
	if got := restored.Limits(); got != testCacheLimits() {
		t.Fatalf("restored Limits() = %+v, want %+v", got, testCacheLimits())
	}
	if view, ok := restored.Zone("zone-a"); !ok || view.Generation != 1 || view.Used != 25 || view.Records != 1 || view.Batches != 1 {
		t.Fatalf("restored Zone() = %+v/%v, want one record, one batch and twenty-five lifetime units", view, ok)
	}
	if record, ok := restored.Record("zone-a", "api", "A"); !ok || record.Value != "10.0.0.7" || record.TTL != 25 {
		t.Fatalf("restored Record() = %+v/%v, want the twenty-five unit record", record, ok)
	}
	if keys := restored.LookupValue("10.0.0.7"); len(keys) != 1 || keys[0] != "zone-a/api/A" {
		t.Fatalf("restored LookupValue() = %+v, want [zone-a/api/A]", keys)
	}
	if got := restored.Outstanding("zone-a"); got != 1 {
		t.Fatalf("restored Outstanding() = %d, want 1", got)
	}
	if tombstones := restored.Tombstones(); len(tombstones) != 1 || tombstones[0] != "zone-b" {
		t.Fatalf("restored Tombstones() = %+v, want [zone-b]", tombstones)
	}
	if tombstone, ok := restored.Tombstone("zone-b"); !ok || tombstone.Records != 1 || tombstone.Lifetime != 10 {
		t.Fatalf("restored Tombstone() = %+v/%v, want one record and no outstanding lifetime", tombstone, ok)
	}
	if stats := restored.Stats(); stats.Lifetime != 25 || stats.Tombstones != 1 {
		t.Fatalf("restored stats = %+v, want twenty-five lifetime units and one tombstone", stats)
	}
	attachRecord(t, restored, "zone-a", "api", "A", "10.0.0.8", 30)
	if got := restored.Remaining("zone-a"); got != 60 {
		t.Fatalf("Remaining() after restore and merge = %d, want 60", got)
	}
	commitBatch(t, restored, "zone-a", "api", "A", 3, 1)
}

func TestLoadLedgerRejectsMalformedAndKeepsState(t *testing.T) {
	index := newTestIndex()
	openZone(t, index, "zone-a", 1, 40)
	attachRecord(t, index, "zone-a", "api", "A", "10.0.0.7", 10)
	commitBatch(t, index, "zone-a", "api", "A", 1, 2)
	if err := index.LoadLedger(impl.CacheSnapshot{}); !errors.Is(err, impl.ErrBadSnapshot) {
		t.Fatalf("empty snapshot error = %v, want ErrBadSnapshot", err)
	}
	if got := index.Remaining("zone-a"); got != 30 {
		t.Fatalf("Remaining() after rejected load = %d, want 30", got)
	}
	if _, ok := index.Record("zone-a", "api", "A"); !ok {
		t.Fatalf("Record() missing after rejected load")
	}
	if got := index.Outstanding("zone-a"); got != 1 {
		t.Fatalf("Outstanding() after rejected load = %d, want 1", got)
	}
	if got := len(index.ZoneIDs()); got != 1 {
		t.Fatalf("len(ZoneIDs()) after rejected load = %d, want 1", got)
	}
}

// Concurrency.

func TestConcurrentAttachDifferentKeys(t *testing.T) {
	index := newTestIndex()
	openZone(t, index, "zone-a", 1, 1000)
	const workers = 8
	var wg sync.WaitGroup
	errs := make([]error, workers)
	wg.Add(workers)
	for i := 0; i < workers; i++ {
		go func(i int) {
			defer wg.Done()
			name := "host-" + string(rune('a'+i))
			_, errs[i] = index.Attach("zone-a", name, "A", "10.0.0."+string(rune('1'+i)), 1)
		}(i)
	}
	wg.Wait()
	for i, err := range errs {
		if err != nil {
			t.Fatalf("record %d failed: %v", i, err)
		}
	}
	if got := index.Remaining("zone-a"); got != 992 {
		t.Fatalf("Remaining() = %d, want 992", got)
	}
	if records := index.Records("zone-a"); len(records) != workers {
		t.Fatalf("Records() = %d, want %d", len(records), workers)
	}
	for i := 0; i < workers; i++ {
		name := "host-" + string(rune('a'+i))
		if _, ok := index.Record("zone-a", name, "A"); !ok {
			t.Fatalf("record %q missing from the index", name)
		}
	}
	if stats := index.Stats(); stats.Records != workers || stats.Lifetime != workers {
		t.Fatalf("stats = %+v, want %d records holding %d lifetime units", stats, workers, workers)
	}
}
