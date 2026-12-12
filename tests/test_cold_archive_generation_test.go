package task

import (
	"errors"
	"sync"
	"testing"

	impl "gsb/batch70-go-infra-cold-archive-generation"
)

func testArchiveLimits() impl.ArchiveLimits {
	return impl.ArchiveLimits{
		MaxArchives:          8,
		MaxClassesPerArchive: 4,
		MaxBatchesPerArchive: 8,
		MaxBatchRecords:      64,
		MaxTombstones:        8,
	}
}

func newTestLedger() *impl.ColdArchiveLedger {
	return impl.NewColdArchiveLedger(testArchiveLimits())
}

func openArchive(t *testing.T, ledger *impl.ColdArchiveLedger, id string, generation uint64, capacity int) impl.ArchiveView {
	t.Helper()
	view, err := ledger.Open(id, generation, capacity)
	if err != nil {
		t.Fatalf("Open(%q, %d, %d) failed: %v", id, generation, capacity, err)
	}
	return view
}

func attachClass(t *testing.T, ledger *impl.ColdArchiveLedger, id, class string, weight int) impl.ClassView {
	t.Helper()
	view, err := ledger.Attach(id, class, weight)
	if err != nil {
		t.Fatalf("Attach(%q, %q, %d) failed: %v", id, class, weight, err)
	}
	return view
}

func sealBatch(t *testing.T, ledger *impl.ColdArchiveLedger, id, class string, batch uint64, records int) impl.BatchView {
	t.Helper()
	view, err := ledger.Commit(id, class, batch, records)
	if err != nil {
		t.Fatalf("Commit(%q, %q, %d, %d) failed: %v", id, class, batch, records, err)
	}
	return view
}

// Construction and limits.

func TestNewLedgerStartsEmptyAndOpensArchive(t *testing.T) {
	ledger := newTestLedger()
	if got := len(ledger.ArchiveIDs()); got != 0 {
		t.Fatalf("len(ArchiveIDs()) = %d, want 0", got)
	}
	if got := ledger.Sealed("arch-a"); got != 0 {
		t.Fatalf("Sealed() = %d, want 0", got)
	}
	view := openArchive(t, ledger, "arch-a", 1, 8)
	if view.ID != "arch-a" || view.Generation != 1 || view.Capacity != 8 || view.Sealed != 0 || view.Records != 0 || view.Version != 0 || view.Retired {
		t.Fatalf("archive view = %+v, want generation 1 with eight batch slots", view)
	}
	if got := ledger.Generation("arch-a"); got != 1 {
		t.Fatalf("Generation() = %d, want 1", got)
	}
	if got := ledger.Remaining("arch-a"); got != 8 {
		t.Fatalf("Remaining() = %d, want 8", got)
	}
	if got := ledger.Outstanding("arch-a"); got != 0 {
		t.Fatalf("Outstanding() = %d, want 0", got)
	}
	if stats := ledger.Stats(); stats.Archives != 1 || stats.Sealed != 0 || stats.Records != 0 {
		t.Fatalf("stats = %+v, want one empty archive", stats)
	}
}

func TestApplyLimitsReplacesAndRejectsInvalid(t *testing.T) {
	ledger := newTestLedger()
	limits := impl.ArchiveLimits{
		MaxArchives:          3,
		MaxClassesPerArchive: 2,
		MaxBatchesPerArchive: 4,
		MaxBatchRecords:      32,
		MaxTombstones:        2,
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
	cases := []impl.ArchiveLimits{
		{MaxArchives: 0, MaxClassesPerArchive: 2, MaxBatchesPerArchive: 4, MaxBatchRecords: 32, MaxTombstones: 2},
		{MaxArchives: 3, MaxClassesPerArchive: 0, MaxBatchesPerArchive: 4, MaxBatchRecords: 32, MaxTombstones: 2},
		{MaxArchives: 3, MaxClassesPerArchive: 2, MaxBatchesPerArchive: 0, MaxBatchRecords: 32, MaxTombstones: 2},
		{MaxArchives: 3, MaxClassesPerArchive: 2, MaxBatchesPerArchive: 4, MaxBatchRecords: 0, MaxTombstones: 2},
		{MaxArchives: 3, MaxClassesPerArchive: 2, MaxBatchesPerArchive: 4, MaxBatchRecords: 32, MaxTombstones: 0},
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

func TestAttachRegistersClassWeight(t *testing.T) {
	ledger := newTestLedger()
	openArchive(t, ledger, "arch-a", 1, 8)
	view := attachClass(t, ledger, "arch-a", "cold", 3)
	if view.Archive != "arch-a" || view.Class != "cold" || view.Weight != 3 || view.Generation != 1 {
		t.Fatalf("class = %+v, want cold with weight 3", view)
	}
	if stored, ok := ledger.Class("arch-a", "cold"); !ok || stored.Weight != 3 {
		t.Fatalf("Class() = %+v/%v, want the attached class", stored, ok)
	}
	if classes := ledger.Classes("arch-a"); len(classes) != 1 || classes[0].Class != "cold" {
		t.Fatalf("Classes() = %+v, want one cold class", classes)
	}
	if stats := ledger.Stats(); stats.Classes != 1 || stats.Archives != 1 {
		t.Fatalf("stats = %+v, want one class on one archive", stats)
	}
}

func TestCommitSealsBatchAndAdvancesVersion(t *testing.T) {
	ledger := newTestLedger()
	openArchive(t, ledger, "arch-a", 1, 8)
	attachClass(t, ledger, "arch-a", "cold", 4)
	first := sealBatch(t, ledger, "arch-a", "cold", 11, 5)
	if first.Archive != "arch-a" || first.Batch != 11 || first.Class != "cold" || first.Records != 5 || first.Mass != 20 || first.Version != 1 || first.Generation != 1 {
		t.Fatalf("batch = %+v, want batch 11 with mass 20 at version 1", first)
	}
	archive, ok := ledger.Archive("arch-a")
	if !ok || archive.Sealed != 1 || archive.Records != 5 || archive.Version != 1 || archive.Capacity != 8 {
		t.Fatalf("Archive() = %+v/%v, want one sealed batch at version 1", archive, ok)
	}
	if got := ledger.Remaining("arch-a"); got != 7 {
		t.Fatalf("Remaining() = %d, want 7", got)
	}
	if got := ledger.Outstanding("arch-a"); got != 1 {
		t.Fatalf("Outstanding() = %d, want 1", got)
	}
	if stored, ok := ledger.Batch("arch-a", 11); !ok || stored.Mass != 20 {
		t.Fatalf("Batch() = %+v/%v, want the sealed batch", stored, ok)
	}
	if batches := ledger.Batches("arch-a"); len(batches) != 1 || batches[0].Batch != 11 {
		t.Fatalf("Batches() = %+v, want batch 11", batches)
	}
	second := sealBatch(t, ledger, "arch-a", "cold", 12, 3)
	if second.Version != 2 || second.Mass != 12 {
		t.Fatalf("batch = %+v, want version 2 with mass 12", second)
	}
	archive, ok = ledger.Archive("arch-a")
	if !ok || archive.Sealed != 2 || archive.Records != 8 || archive.Version != 2 {
		t.Fatalf("Archive() = %+v/%v, want two sealed batches at version 2", archive, ok)
	}
	if got := ledger.Remaining("arch-a"); got != 6 {
		t.Fatalf("Remaining() = %d, want 6", got)
	}
	if stats := ledger.Stats(); stats.Sealed != 2 || stats.Records != 8 || stats.Mass != 32 {
		t.Fatalf("stats = %+v, want two batches holding eight records", stats)
	}
}

func TestRollbackUnsealsBatchAndReturnsCapacity(t *testing.T) {
	ledger := newTestLedger()
	openArchive(t, ledger, "arch-a", 1, 6)
	attachClass(t, ledger, "arch-a", "cold", 2)
	sealBatch(t, ledger, "arch-a", "cold", 1, 4)
	sealBatch(t, ledger, "arch-a", "cold", 2, 2)
	if err := ledger.Rollback("arch-a", 1); err != nil {
		t.Fatalf("Rollback failed: %v", err)
	}
	archive, ok := ledger.Archive("arch-a")
	if !ok || archive.Sealed != 1 || archive.Records != 2 || archive.Version != 2 {
		t.Fatalf("Archive() = %+v/%v, want one sealed batch with the version unchanged", archive, ok)
	}
	if got := ledger.Remaining("arch-a"); got != 5 {
		t.Fatalf("Remaining() = %d, want 5", got)
	}
	if err := ledger.Rollback("arch-a", 1); !errors.Is(err, impl.ErrBatchNotFound) {
		t.Fatalf("repeated rollback error = %v, want ErrBatchNotFound", err)
	}
	if _, ok := ledger.Batch("arch-a", 1); ok {
		t.Fatalf("Batch() still reports the rolled back batch")
	}
	if got := ledger.Outstanding("arch-a"); got != 1 {
		t.Fatalf("Outstanding() = %d, want 1", got)
	}
	if err := ledger.Rollback("arch-a", 2); err != nil {
		t.Fatalf("Rollback(batch 2) failed: %v", err)
	}
	archive, ok = ledger.Archive("arch-a")
	if !ok || archive.Sealed != 0 || archive.Records != 0 {
		t.Fatalf("Archive() = %+v/%v, want an empty archive", archive, ok)
	}
	if stats := ledger.Stats(); stats.RolledBack != 2 || stats.Sealed != 0 || stats.Records != 0 || stats.Mass != 0 {
		t.Fatalf("stats = %+v, want two rollbacks and no sealed batches", stats)
	}
}

// Rejections.

func TestOpenRejectsDuplicateStaleAndZeroGeneration(t *testing.T) {
	ledger := newTestLedger()
	openArchive(t, ledger, "arch-a", 1, 4)
	if _, err := ledger.Open("arch-a", 1, 4); !errors.Is(err, impl.ErrArchiveExists) {
		t.Fatalf("duplicate generation error = %v, want ErrArchiveExists", err)
	}
	if _, err := ledger.Open("arch-a", 0, 4); !errors.Is(err, impl.ErrInvalidArgument) {
		t.Fatalf("zero generation error = %v, want ErrInvalidArgument", err)
	}
	if _, err := ledger.Open("arch-a", 2, 0); !errors.Is(err, impl.ErrInvalidArgument) {
		t.Fatalf("zero capacity error = %v, want ErrInvalidArgument", err)
	}
	if _, err := ledger.Open("arch-a", 2, 9); !errors.Is(err, impl.ErrInvalidArgument) {
		t.Fatalf("capacity over the limit error = %v, want ErrInvalidArgument", err)
	}
	next := openArchive(t, ledger, "arch-a", 2, 6)
	if next.Generation != 2 || next.Capacity != 6 {
		t.Fatalf("next generation = %+v, want generation 2 with six slots", next)
	}
	if _, err := ledger.Open("arch-a", 1, 4); !errors.Is(err, impl.ErrStaleGeneration) {
		t.Fatalf("stale generation error = %v, want ErrStaleGeneration", err)
	}
	if got := ledger.Generation("arch-a"); got != 2 {
		t.Fatalf("Generation() = %d, want 2", got)
	}
	if got := len(ledger.Tombstones()); got != 0 {
		t.Fatalf("len(Tombstones()) = %d, want 0 for an empty superseded generation", got)
	}
}

func TestAttachRejectsDuplicateZeroWeightAndUnknown(t *testing.T) {
	ledger := newTestLedger()
	if _, err := ledger.Attach("arch-missing", "cold", 1); !errors.Is(err, impl.ErrArchiveNotFound) {
		t.Fatalf("unknown archive error = %v, want ErrArchiveNotFound", err)
	}
	openArchive(t, ledger, "arch-a", 1, 4)
	if _, err := ledger.Attach("arch-a", "", 1); !errors.Is(err, impl.ErrInvalidArgument) {
		t.Fatalf("empty class error = %v, want ErrInvalidArgument", err)
	}
	if _, err := ledger.Attach("arch-a", "cold", 0); !errors.Is(err, impl.ErrInvalidArgument) {
		t.Fatalf("zero weight error = %v, want ErrInvalidArgument", err)
	}
	attachClass(t, ledger, "arch-a", "cold", 2)
	if _, err := ledger.Attach("arch-a", "cold", 3); !errors.Is(err, impl.ErrClassExists) {
		t.Fatalf("duplicate class error = %v, want ErrClassExists", err)
	}
	if err := ledger.Retire("arch-a"); err != nil {
		t.Fatalf("Retire failed: %v", err)
	}
	if _, err := ledger.Attach("arch-a", "warm", 1); !errors.Is(err, impl.ErrArchiveRetired) {
		t.Fatalf("attach after retire error = %v, want ErrArchiveRetired", err)
	}
	if got := len(ledger.Classes("arch-a")); got != 0 {
		t.Fatalf("len(Classes()) = %d, want 0 after retire", got)
	}
}

func TestCommitRejectsUnknownClassDuplicateAndTooManyRecords(t *testing.T) {
	ledger := newTestLedger()
	if _, err := ledger.Commit("arch-missing", "cold", 1, 1); !errors.Is(err, impl.ErrArchiveNotFound) {
		t.Fatalf("unknown archive error = %v, want ErrArchiveNotFound", err)
	}
	openArchive(t, ledger, "arch-a", 1, 4)
	attachClass(t, ledger, "arch-a", "cold", 2)
	if _, err := ledger.Commit("arch-a", "hot", 1, 1); !errors.Is(err, impl.ErrClassNotFound) {
		t.Fatalf("unknown class error = %v, want ErrClassNotFound", err)
	}
	if _, err := ledger.Commit("arch-a", "cold", 1, 0); !errors.Is(err, impl.ErrInvalidArgument) {
		t.Fatalf("zero records error = %v, want ErrInvalidArgument", err)
	}
	if _, err := ledger.Commit("arch-a", "cold", 1, 65); !errors.Is(err, impl.ErrBatchRecords) {
		t.Fatalf("oversized batch error = %v, want ErrBatchRecords", err)
	}
	if _, err := ledger.Commit("arch-a", "cold", 0, 1); !errors.Is(err, impl.ErrInvalidArgument) {
		t.Fatalf("zero batch error = %v, want ErrInvalidArgument", err)
	}
	sealBatch(t, ledger, "arch-a", "cold", 1, 4)
	if _, err := ledger.Commit("arch-a", "cold", 1, 4); !errors.Is(err, impl.ErrBatchExists) {
		t.Fatalf("duplicate batch error = %v, want ErrBatchExists", err)
	}
	archive, ok := ledger.Archive("arch-a")
	if !ok || archive.Sealed != 1 || archive.Records != 4 {
		t.Fatalf("Archive() = %+v/%v, want one four-record batch", archive, ok)
	}
	if stats := ledger.Stats(); stats.Rejected == 0 || stats.Sealed != 1 {
		t.Fatalf("stats = %+v, want recorded rejections and one seal", stats)
	}
}

func TestCommitRejectsExhaustedBatchCapacity(t *testing.T) {
	limits := testArchiveLimits()
	limits.MaxBatchesPerArchive = 2
	ledger := impl.NewColdArchiveLedger(limits)
	openArchive(t, ledger, "arch-a", 1, 2)
	attachClass(t, ledger, "arch-a", "cold", 1)
	sealBatch(t, ledger, "arch-a", "cold", 1, 1)
	sealBatch(t, ledger, "arch-a", "cold", 2, 1)
	if _, err := ledger.Commit("arch-a", "cold", 3, 1); !errors.Is(err, impl.ErrBatchCap) {
		t.Fatalf("batch over capacity error = %v, want ErrBatchCap", err)
	}
	if got := ledger.Remaining("arch-a"); got != 0 {
		t.Fatalf("Remaining() = %d, want 0", got)
	}
	if got := ledger.Outstanding("arch-a"); got != 2 {
		t.Fatalf("Outstanding() = %d, want 2", got)
	}
	if stats := ledger.Stats(); stats.Rejected == 0 || stats.Sealed != 2 {
		t.Fatalf("stats = %+v, want two seals and a recorded rejection", stats)
	}
}

// Quotas.

func TestArchiveQuotaRejectsExtraArchive(t *testing.T) {
	limits := testArchiveLimits()
	limits.MaxArchives = 2
	ledger := impl.NewColdArchiveLedger(limits)
	openArchive(t, ledger, "arch-a", 1, 4)
	openArchive(t, ledger, "arch-b", 1, 4)
	if _, err := ledger.Open("arch-c", 1, 4); !errors.Is(err, impl.ErrArchiveCap) {
		t.Fatalf("archive over capacity error = %v, want ErrArchiveCap", err)
	}
	if got := len(ledger.ArchiveIDs()); got != 2 {
		t.Fatalf("len(ArchiveIDs()) = %d, want 2", got)
	}
	if err := ledger.Retire("arch-a"); err != nil {
		t.Fatalf("Retire failed: %v", err)
	}
	openArchive(t, ledger, "arch-c", 1, 4)
	if got := len(ledger.ArchiveIDs()); got != 2 {
		t.Fatalf("len(ArchiveIDs()) = %d, want 2 after retiring one archive", got)
	}
	if stats := ledger.Stats(); stats.Archives != 2 || stats.Retired != 1 {
		t.Fatalf("stats = %+v, want two active archives and one retired", stats)
	}
}

func TestClassQuotaRejectsExtraClass(t *testing.T) {
	limits := testArchiveLimits()
	limits.MaxClassesPerArchive = 2
	ledger := impl.NewColdArchiveLedger(limits)
	openArchive(t, ledger, "arch-a", 1, 4)
	attachClass(t, ledger, "arch-a", "cold", 1)
	attachClass(t, ledger, "arch-a", "warm", 1)
	if _, err := ledger.Attach("arch-a", "hot", 1); !errors.Is(err, impl.ErrClassCap) {
		t.Fatalf("class over capacity error = %v, want ErrClassCap", err)
	}
	if got := len(ledger.Classes("arch-a")); got != 2 {
		t.Fatalf("len(Classes()) = %d, want 2", got)
	}
	if stats := ledger.Stats(); stats.Classes != 2 {
		t.Fatalf("stats = %+v, want two classes", stats)
	}
}

// Generation and tombstones.

func TestOpenNextGenerationClearsBatchesAndWritesTombstone(t *testing.T) {
	ledger := newTestLedger()
	openArchive(t, ledger, "arch-a", 1, 6)
	attachClass(t, ledger, "arch-a", "cold", 2)
	sealBatch(t, ledger, "arch-a", "cold", 1, 5)
	sealBatch(t, ledger, "arch-a", "cold", 2, 3)
	next := openArchive(t, ledger, "arch-a", 2, 4)
	if next.Generation != 2 || next.Capacity != 4 || next.Sealed != 0 || next.Records != 0 || next.Version != 0 || next.Retired {
		t.Fatalf("next generation = %+v, want an empty generation 2 with four slots", next)
	}
	if got := ledger.Remaining("arch-a"); got != 4 {
		t.Fatalf("Remaining() = %d, want 4", got)
	}
	if got := ledger.Outstanding("arch-a"); got != 0 {
		t.Fatalf("Outstanding() = %d, want 0", got)
	}
	if batches := ledger.Batches("arch-a"); len(batches) != 0 {
		t.Fatalf("Batches() = %+v, want no batch of the old generation", batches)
	}
	if _, ok := ledger.Batch("arch-a", 1); ok {
		t.Fatalf("Batch() still reports a batch of the old generation")
	}
	tombstone, ok := ledger.Tombstone("arch-a")
	if !ok || tombstone.ID != "arch-a" || tombstone.Generation != 1 || tombstone.Batches != 2 || tombstone.Records != 8 || tombstone.Version != 2 || tombstone.Retired {
		t.Fatalf("Tombstone() = %+v/%v, want the superseded generation 1 record", tombstone, ok)
	}
	if got := len(ledger.Tombstones()); got != 1 {
		t.Fatalf("len(Tombstones()) = %d, want 1", got)
	}
	if stored, ok := ledger.Class("arch-a", "cold"); !ok || stored.Weight != 2 {
		t.Fatalf("Class() = %+v/%v, want the class to survive the switch", stored, ok)
	}
	sealed := sealBatch(t, ledger, "arch-a", "cold", 3, 2)
	if sealed.Version != 1 || sealed.Mass != 4 {
		t.Fatalf("batch = %+v, want version 1 of the new generation", sealed)
	}
	if stats := ledger.Stats(); stats.Tombstones != 1 || stats.Sealed != 1 || stats.Records != 2 || stats.Classes != 1 {
		t.Fatalf("stats = %+v, want one tombstone and one new seal", stats)
	}
}

func TestRetireRejectsBusyUnknownAndRetired(t *testing.T) {
	ledger := newTestLedger()
	if err := ledger.Retire("arch-missing"); !errors.Is(err, impl.ErrArchiveNotFound) {
		t.Fatalf("unknown retire error = %v, want ErrArchiveNotFound", err)
	}
	openArchive(t, ledger, "arch-a", 1, 4)
	attachClass(t, ledger, "arch-a", "cold", 1)
	sealBatch(t, ledger, "arch-a", "cold", 1, 2)
	if err := ledger.Retire("arch-a"); !errors.Is(err, impl.ErrBatchBusy) {
		t.Fatalf("retire with a sealed batch error = %v, want ErrBatchBusy", err)
	}
	if ledger.Retired("arch-a") {
		t.Fatalf("Retired() = true after a rejected retire")
	}
	if err := ledger.Rollback("arch-a", 1); err != nil {
		t.Fatalf("Rollback failed: %v", err)
	}
	if err := ledger.Retire("arch-a"); err != nil {
		t.Fatalf("Retire failed: %v", err)
	}
	if !ledger.Retired("arch-a") {
		t.Fatalf("Retired() = false, want true")
	}
	if err := ledger.Retire("arch-a"); !errors.Is(err, impl.ErrArchiveRetired) {
		t.Fatalf("repeated retire error = %v, want ErrArchiveRetired", err)
	}
	if _, err := ledger.Commit("arch-a", "cold", 2, 1); !errors.Is(err, impl.ErrArchiveRetired) {
		t.Fatalf("commit after retire error = %v, want ErrArchiveRetired", err)
	}
	if stats := ledger.Stats(); stats.Retired != 1 || stats.Sealed != 0 || stats.Classes != 0 {
		t.Fatalf("stats = %+v, want one retired archive with released state", stats)
	}
}

func TestRetireWritesTombstoneAndPrune(t *testing.T) {
	limits := testArchiveLimits()
	limits.MaxTombstones = 2
	ledger := impl.NewColdArchiveLedger(limits)
	openArchive(t, ledger, "arch-a", 1, 4)
	attachClass(t, ledger, "arch-a", "cold", 2)
	sealBatch(t, ledger, "arch-a", "cold", 1, 4)
	if err := ledger.Rollback("arch-a", 1); err != nil {
		t.Fatalf("Rollback failed: %v", err)
	}
	sealBatch(t, ledger, "arch-a", "cold", 2, 2)
	if err := ledger.Rollback("arch-a", 2); err != nil {
		t.Fatalf("Rollback failed: %v", err)
	}
	if err := ledger.Retire("arch-a"); err != nil {
		t.Fatalf("Retire failed: %v", err)
	}
	tombstone, ok := ledger.Tombstone("arch-a")
	if !ok || tombstone.ID != "arch-a" || tombstone.Generation != 1 || tombstone.Batches != 0 || tombstone.Records != 0 || tombstone.Version != 2 || !tombstone.Retired {
		t.Fatalf("Tombstone() = %+v/%v, want a retired generation 1 record at version 2", tombstone, ok)
	}
	if got := len(ledger.Tombstones()); got != 1 || ledger.Tombstones()[0] != "arch-a" {
		t.Fatalf("Tombstones() = %+v, want [arch-a]", ledger.Tombstones())
	}
	if archive, ok := ledger.Archive("arch-a"); !ok || !archive.Retired {
		t.Fatalf("Archive() = %+v/%v, want a retired archive", archive, ok)
	}
	openArchive(t, ledger, "arch-b", 1, 2)
	if err := ledger.Retire("arch-b"); err != nil {
		t.Fatalf("Retire(arch-b) failed: %v", err)
	}
	openArchive(t, ledger, "arch-c", 1, 2)
	if err := ledger.Retire("arch-c"); !errors.Is(err, impl.ErrTombstoneCap) {
		t.Fatalf("tombstone over capacity error = %v, want ErrTombstoneCap", err)
	}
	if ledger.Retired("arch-c") {
		t.Fatalf("Retired() = true after a rejected retire")
	}
	if got := ledger.PruneTombstones(1); got != 1 {
		t.Fatalf("PruneTombstones(1) = %d, want 1", got)
	}
	if _, ok := ledger.Tombstone("arch-a"); ok {
		t.Fatalf("Tombstone() still reports the pruned archive")
	}
	if err := ledger.Retire("arch-c"); err != nil {
		t.Fatalf("Retire after pruning failed: %v", err)
	}
	if got := ledger.PruneTombstones(0); got != 2 {
		t.Fatalf("PruneTombstones(0) = %d, want 2", got)
	}
	if got := len(ledger.Tombstones()); got != 0 {
		t.Fatalf("len(Tombstones()) = %d, want 0", got)
	}
}

func TestTombstoneQuotaRejectsRetireAndGenerationSwitch(t *testing.T) {
	limits := testArchiveLimits()
	limits.MaxTombstones = 1
	ledger := impl.NewColdArchiveLedger(limits)
	openArchive(t, ledger, "arch-a", 1, 4)
	attachClass(t, ledger, "arch-a", "cold", 1)
	sealBatch(t, ledger, "arch-a", "cold", 1, 2)
	openArchive(t, ledger, "arch-a", 2, 4)
	if got := len(ledger.Tombstones()); got != 1 {
		t.Fatalf("len(Tombstones()) = %d, want 1", got)
	}
	openArchive(t, ledger, "arch-b", 1, 4)
	attachClass(t, ledger, "arch-b", "cold", 1)
	sealBatch(t, ledger, "arch-b", "cold", 1, 2)
	if _, err := ledger.Open("arch-b", 2, 4); !errors.Is(err, impl.ErrTombstoneCap) {
		t.Fatalf("generation switch over the tombstone cap error = %v, want ErrTombstoneCap", err)
	}
	if got := ledger.Generation("arch-b"); got != 1 {
		t.Fatalf("Generation() = %d, want 1 after a rejected switch", got)
	}
	if got := ledger.Outstanding("arch-b"); got != 1 {
		t.Fatalf("Outstanding() = %d, want 1 after a rejected switch", got)
	}
	if err := ledger.Retire("arch-b"); !errors.Is(err, impl.ErrBatchBusy) {
		t.Fatalf("retire with a sealed batch error = %v, want ErrBatchBusy", err)
	}
	if err := ledger.Retire("arch-a"); !errors.Is(err, impl.ErrTombstoneCap) {
		t.Fatalf("retire over the tombstone cap error = %v, want ErrTombstoneCap", err)
	}
	if got := ledger.PruneTombstones(0); got != 1 {
		t.Fatalf("PruneTombstones(0) = %d, want 1", got)
	}
	if _, err := ledger.Open("arch-b", 2, 4); err != nil {
		t.Fatalf("Open after pruning failed: %v", err)
	}
	tombstone, ok := ledger.Tombstone("arch-b")
	if !ok || tombstone.Generation != 1 || tombstone.Batches != 1 || tombstone.Records != 2 || tombstone.Version != 1 || tombstone.Retired {
		t.Fatalf("Tombstone() = %+v/%v, want the superseded generation 1 record", tombstone, ok)
	}
	if got := len(ledger.Tombstones()); got != 1 {
		t.Fatalf("len(Tombstones()) = %d, want 1", got)
	}
}

// Export and load.

func TestExportLoadRoundTripRestoresLedger(t *testing.T) {
	ledger := newTestLedger()
	openArchive(t, ledger, "arch-a", 1, 8)
	attachClass(t, ledger, "arch-a", "cold", 3)
	attachClass(t, ledger, "arch-a", "warm", 2)
	sealBatch(t, ledger, "arch-a", "cold", 7, 4)
	sealBatch(t, ledger, "arch-a", "warm", 8, 2)
	openArchive(t, ledger, "arch-b", 1, 4)
	attachClass(t, ledger, "arch-b", "cold", 1)
	sealBatch(t, ledger, "arch-b", "cold", 5, 2)
	if err := ledger.Rollback("arch-b", 5); err != nil {
		t.Fatalf("Rollback failed: %v", err)
	}
	if err := ledger.Retire("arch-b"); err != nil {
		t.Fatalf("Retire failed: %v", err)
	}
	openArchive(t, ledger, "arch-a", 2, 6)
	sealBatch(t, ledger, "arch-a", "cold", 9, 5)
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
	restored := impl.NewColdArchiveLedger(testArchiveLimits())
	if err := restored.LoadLedger(snapshot); err != nil {
		t.Fatalf("LoadLedger failed: %v", err)
	}
	if got := restored.Limits(); got != testArchiveLimits() {
		t.Fatalf("restored Limits() = %+v, want %+v", got, testArchiveLimits())
	}
	if got := restored.Generation("arch-a"); got != 2 {
		t.Fatalf("restored Generation() = %d, want 2", got)
	}
	archive, ok := restored.Archive("arch-a")
	if !ok || archive.Sealed != 1 || archive.Records != 5 || archive.Version != 1 || archive.Capacity != 6 || archive.Retired {
		t.Fatalf("restored Archive() = %+v/%v, want one five-record batch at version 1", archive, ok)
	}
	if got := restored.Remaining("arch-a"); got != 5 {
		t.Fatalf("restored Remaining() = %d, want 5", got)
	}
	if batch, ok := restored.Batch("arch-a", 9); !ok || batch.Records != 5 || batch.Mass != 15 || batch.Generation != 2 {
		t.Fatalf("restored Batch() = %+v/%v, want the five-record batch", batch, ok)
	}
	if batches := restored.Batches("arch-a"); len(batches) != 1 || batches[0].Batch != 9 {
		t.Fatalf("restored Batches() = %+v, want batch 9", batches)
	}
	if tombstones := restored.Tombstones(); len(tombstones) != 2 || tombstones[0] != "arch-a" || tombstones[1] != "arch-b" {
		t.Fatalf("restored Tombstones() = %+v, want [arch-a arch-b]", tombstones)
	}
	superseded, ok := restored.Tombstone("arch-a")
	if !ok || superseded.Generation != 1 || superseded.Batches != 2 || superseded.Records != 6 || superseded.Version != 2 || superseded.Retired {
		t.Fatalf("restored Tombstone(arch-a) = %+v/%v, want the superseded generation 1 record", superseded, ok)
	}
	retired, ok := restored.Tombstone("arch-b")
	if !ok || retired.Generation != 1 || retired.Retired != true {
		t.Fatalf("restored Tombstone(arch-b) = %+v/%v, want the retired record", retired, ok)
	}
	if stats := restored.Stats(); stats.Archives != 1 || stats.Retired != 1 || stats.Classes != 2 || stats.Sealed != 1 || stats.Records != 5 || stats.Mass != 15 || stats.Tombstones != 2 {
		t.Fatalf("restored stats = %+v, want the exported counters", stats)
	}
	sealed := sealBatch(t, restored, "arch-a", "cold", 10, 1)
	if sealed.Version != 2 || sealed.Mass != 3 {
		t.Fatalf("batch = %+v, want version 2 with mass 3", sealed)
	}
	if got := restored.Remaining("arch-a"); got != 4 {
		t.Fatalf("Remaining() after restore and seal = %d, want 4", got)
	}
}

func TestLoadLedgerRejectsMalformedAndKeepsState(t *testing.T) {
	ledger := newTestLedger()
	openArchive(t, ledger, "arch-a", 1, 4)
	attachClass(t, ledger, "arch-a", "cold", 2)
	sealBatch(t, ledger, "arch-a", "cold", 1, 2)
	if err := ledger.LoadLedger(impl.ArchiveSnapshot{}); !errors.Is(err, impl.ErrBadSnapshot) {
		t.Fatalf("empty snapshot error = %v, want ErrBadSnapshot", err)
	}
	archive, ok := ledger.Archive("arch-a")
	if !ok || archive.Sealed != 1 || archive.Records != 2 {
		t.Fatalf("Archive() after rejected load = %+v/%v, want the original batch", archive, ok)
	}
	if got := ledger.Remaining("arch-a"); got != 3 {
		t.Fatalf("Remaining() after rejected load = %d, want 3", got)
	}
	if got := len(ledger.Classes("arch-a")); got != 1 {
		t.Fatalf("len(Classes()) after rejected load = %d, want 1", got)
	}
	if got := ledger.Generation("arch-a"); got != 1 {
		t.Fatalf("Generation() after rejected load = %d, want 1", got)
	}
	if got := len(ledger.ArchiveIDs()); got != 1 {
		t.Fatalf("len(ArchiveIDs()) after rejected load = %d, want 1", got)
	}
	if stats := ledger.Stats(); stats.Sealed != 1 || stats.Records != 2 {
		t.Fatalf("stats after rejected load = %+v, want the original counters", stats)
	}
}

// Concurrency.

func TestConcurrentCommitDifferentBatches(t *testing.T) {
	ledger := newTestLedger()
	openArchive(t, ledger, "arch-a", 1, 16)
	attachClass(t, ledger, "arch-a", "cold", 2)
	const workers = 8
	var wg sync.WaitGroup
	errs := make([]error, workers)
	wg.Add(workers)
	for i := 0; i < workers; i++ {
		go func(i int) {
			defer wg.Done()
			_, errs[i] = ledger.Commit("arch-a", "cold", uint64(i+1), 1)
		}(i)
	}
	wg.Wait()
	for i, err := range errs {
		if err != nil {
			t.Fatalf("batch %d failed: %v", i+1, err)
		}
	}
	archive, ok := ledger.Archive("arch-a")
	if !ok || archive.Sealed != workers || archive.Records != workers || archive.Version != workers {
		t.Fatalf("Archive() = %+v/%v, want %d sealed batches at version %d", archive, ok, workers, workers)
	}
	if got := ledger.Remaining("arch-a"); got != 16-workers {
		t.Fatalf("Remaining() = %d, want %d", got, 16-workers)
	}
	if stats := ledger.Stats(); stats.Sealed != workers || stats.Mass != workers*2 || stats.Rejected != 0 {
		t.Fatalf("stats = %+v, want %d batches with mass %d", stats, workers, workers*2)
	}
	for i := 0; i < workers; i++ {
		if _, ok := ledger.Batch("arch-a", uint64(i+1)); !ok {
			t.Fatalf("batch %d missing from the ledger", i+1)
		}
	}
}
