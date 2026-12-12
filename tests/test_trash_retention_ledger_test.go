package task

import (
	"errors"
	"testing"

	impl "gsb/batch70-go-infra-trash-retention-quota"
)

func testTrashLimits() impl.TrashLimits {
	return impl.TrashLimits{
		MaxEntries:        8,
		MaxBucketsPerItem: 4,
		MaxEntryBytes:     1 << 20,
		MaxRetainedBytes:  1 << 30,
	}
}

func newTestLedger() *impl.TrashRetentionLedger {
	return impl.NewTrashRetentionLedger(testTrashLimits())
}

func openEntry(t *testing.T, ledger *impl.TrashRetentionLedger, id string, generation uint64, bytes int64) impl.EntryView {
	t.Helper()
	view, err := ledger.Open(id, generation, bytes)
	if err != nil {
		t.Fatalf("Open(%q, %d, %d) failed: %v", id, generation, bytes, err)
	}
	return view
}

func attachBucket(t *testing.T, ledger *impl.TrashRetentionLedger, id, bucket string, quota int64) impl.BucketView {
	t.Helper()
	view, err := ledger.Attach(id, bucket, quota)
	if err != nil {
		t.Fatalf("Attach(%q, %q, %d) failed: %v", id, bucket, quota, err)
	}
	return view
}

func commitRetention(t *testing.T, ledger *impl.TrashRetentionLedger, id, bucket string, bytes int64) impl.RetentionView {
	t.Helper()
	view, err := ledger.Commit(id, bucket, bytes)
	if err != nil {
		t.Fatalf("Commit(%q, %q, %d) failed: %v", id, bucket, bytes, err)
	}
	return view
}

// Construction.

func TestNewLedgerStartsEmptyAndOpensEntry(t *testing.T) {
	ledger := newTestLedger()
	if got := len(ledger.EntryIDs()); got != 0 {
		t.Fatalf("len(EntryIDs()) = %d, want 0", got)
	}
	if got := ledger.Generation("entry-a"); got != 0 {
		t.Fatalf("Generation() = %d, want 0 before Open", got)
	}
	view := openEntry(t, ledger, "entry-a", 1, 4096)
	if view.ID != "entry-a" || view.Generation != 1 || view.Bytes != 4096 || view.Buckets != 0 || view.Retained != 0 || view.Purged {
		t.Fatalf("entry view = %+v, want a fresh generation 1 entry of 4096 bytes", view)
	}
	if stored, ok := ledger.Entry("entry-a"); !ok || stored.Bytes != 4096 || stored.Generation != 1 {
		t.Fatalf("Entry() = %+v/%v, want the registered entry", stored, ok)
	}
	if got := ledger.Generation("entry-a"); got != 1 {
		t.Fatalf("Generation() = %d, want 1", got)
	}
	if stats := ledger.Stats(); stats.Entries != 1 || stats.Buckets != 0 || stats.Retained != 0 {
		t.Fatalf("stats = %+v, want one entry without buckets", stats)
	}
}

func TestApplyLimitsReplacesAndRejectsInvalid(t *testing.T) {
	ledger := newTestLedger()
	limits := impl.TrashLimits{
		MaxEntries:        3,
		MaxBucketsPerItem: 2,
		MaxEntryBytes:     512,
		MaxRetainedBytes:  4096,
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
	cases := []impl.TrashLimits{
		{MaxEntries: 0, MaxBucketsPerItem: 2, MaxEntryBytes: 512, MaxRetainedBytes: 4096},
		{MaxEntries: 3, MaxBucketsPerItem: 0, MaxEntryBytes: 512, MaxRetainedBytes: 4096},
		{MaxEntries: 3, MaxBucketsPerItem: 2, MaxEntryBytes: 0, MaxRetainedBytes: 4096},
		{MaxEntries: 3, MaxBucketsPerItem: 2, MaxEntryBytes: 512, MaxRetainedBytes: 0},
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

func TestAttachReservesBucketQuota(t *testing.T) {
	ledger := newTestLedger()
	openEntry(t, ledger, "entry-a", 1, 4096)
	first := attachBucket(t, ledger, "entry-a", "bucket-a", 1024)
	if first.Entry != "entry-a" || first.Bucket != "bucket-a" || first.Quota != 1024 || first.Used != 0 || first.Generation != 1 {
		t.Fatalf("bucket = %+v, want a 1024 byte bucket with nothing used", first)
	}
	attachBucket(t, ledger, "entry-a", "bucket-b", 512)
	if stored, ok := ledger.Bucket("entry-a", "bucket-a"); !ok || stored.Quota != 1024 {
		t.Fatalf("Bucket() = %+v/%v, want the first bucket", stored, ok)
	}
	if buckets := ledger.Buckets("entry-a"); len(buckets) != 2 {
		t.Fatalf("Buckets() = %+v, want two buckets", buckets)
	}
	if view, ok := ledger.Entry("entry-a"); !ok || view.Buckets != 2 {
		t.Fatalf("Entry() = %+v/%v, want two buckets", view, ok)
	}
	if stats := ledger.Stats(); stats.Buckets != 2 || stats.Reserved != 1536 {
		t.Fatalf("stats = %+v, want two buckets reserving 1536 bytes", stats)
	}
}

func TestCommitDeductsRetention(t *testing.T) {
	ledger := newTestLedger()
	openEntry(t, ledger, "entry-a", 1, 4096)
	attachBucket(t, ledger, "entry-a", "bucket-a", 1024)
	first := commitRetention(t, ledger, "entry-a", "bucket-a", 250)
	if first.Entry != "entry-a" || first.Bucket != "bucket-a" || first.Bytes != 250 || first.Retained != 250 {
		t.Fatalf("retention = %+v, want 250 bytes retained", first)
	}
	second := commitRetention(t, ledger, "entry-a", "bucket-a", 100)
	if second.Retained != 350 {
		t.Fatalf("retention = %+v, want 350 bytes retained in total", second)
	}
	if stored, ok := ledger.Bucket("entry-a", "bucket-a"); !ok || stored.Used != 350 {
		t.Fatalf("Bucket() = %+v/%v, want 350 bytes used", stored, ok)
	}
	if view, ok := ledger.Entry("entry-a"); !ok || view.Retained != 350 {
		t.Fatalf("Entry() = %+v/%v, want 350 bytes retained", view, ok)
	}
	if got := ledger.Retained("entry-a"); got != 350 {
		t.Fatalf("Retained() = %d, want 350", got)
	}
	if stats := ledger.Stats(); stats.Retained != 350 {
		t.Fatalf("stats = %+v, want 350 bytes retained", stats)
	}
}

func TestRollbackReturnsRetention(t *testing.T) {
	ledger := newTestLedger()
	openEntry(t, ledger, "entry-a", 1, 1024)
	attachBucket(t, ledger, "entry-a", "bucket-a", 512)
	commitRetention(t, ledger, "entry-a", "bucket-a", 300)
	if err := ledger.Rollback("entry-a", "bucket-a", 120); err != nil {
		t.Fatalf("Rollback failed: %v", err)
	}
	if stored, ok := ledger.Bucket("entry-a", "bucket-a"); !ok || stored.Used != 180 {
		t.Fatalf("Bucket() = %+v/%v, want 180 bytes used", stored, ok)
	}
	if got := ledger.Retained("entry-a"); got != 180 {
		t.Fatalf("Retained() = %d, want 180", got)
	}
	if stats := ledger.Stats(); stats.Returned != 120 || stats.Retained != 180 {
		t.Fatalf("stats = %+v, want 120 returned and 180 retained", stats)
	}
	if err := ledger.Rollback("entry-a", "bucket-a", 200); !errors.Is(err, impl.ErrRetentionUnder) {
		t.Fatalf("over return error = %v, want ErrRetentionUnder", err)
	}
	if err := ledger.Rollback("entry-a", "bucket-z", 10); !errors.Is(err, impl.ErrBucketNotFound) {
		t.Fatalf("unknown bucket error = %v, want ErrBucketNotFound", err)
	}
	if err := ledger.Rollback("entry-missing", "bucket-a", 10); !errors.Is(err, impl.ErrEntryNotFound) {
		t.Fatalf("unknown entry error = %v, want ErrEntryNotFound", err)
	}
}

func TestPurgeReleasesEntryAndBuckets(t *testing.T) {
	ledger := newTestLedger()
	openEntry(t, ledger, "entry-a", 1, 1000)
	attachBucket(t, ledger, "entry-a", "bucket-a", 600)
	attachBucket(t, ledger, "entry-a", "bucket-b", 400)
	commitRetention(t, ledger, "entry-a", "bucket-a", 300)
	commitRetention(t, ledger, "entry-a", "bucket-b", 200)
	if _, err := ledger.Retire("entry-a"); !errors.Is(err, impl.ErrRetentionBusy) {
		t.Fatalf("purge with retained bytes error = %v, want ErrRetentionBusy", err)
	}
	if err := ledger.Rollback("entry-a", "bucket-a", 300); err != nil {
		t.Fatalf("Rollback failed: %v", err)
	}
	if err := ledger.Rollback("entry-a", "bucket-b", 200); err != nil {
		t.Fatalf("Rollback failed: %v", err)
	}
	if got := ledger.Outstanding("entry-a"); got != 0 {
		t.Fatalf("Outstanding() = %d, want 0 after the returns", got)
	}
	report, err := ledger.Retire("entry-a")
	if err != nil {
		t.Fatalf("Retire failed: %v", err)
	}
	if report.Entry != "entry-a" || report.Generation != 1 || report.Bytes != 1000 || report.Buckets != 2 {
		t.Fatalf("purge report = %+v, want the whole two bucket entry", report)
	}
	if !ledger.Purged("entry-a") {
		t.Fatalf("Purged() = false, want true")
	}
	if _, ok := ledger.Entry("entry-a"); ok {
		t.Fatalf("Entry() still reports the purged entry")
	}
	if got := len(ledger.EntryIDs()); got != 0 {
		t.Fatalf("len(EntryIDs()) = %d, want 0", got)
	}
	if log := ledger.PurgeLog(); len(log) != 1 || log[0] != "entry-a" {
		t.Fatalf("PurgeLog() = %+v, want [entry-a]", log)
	}
	if stats := ledger.Stats(); stats.Entries != 0 || stats.Purged != 1 || stats.Retained != 0 || stats.Reserved != 0 {
		t.Fatalf("stats = %+v, want the entry fully released", stats)
	}
	if _, err := ledger.Retire("entry-a"); !errors.Is(err, impl.ErrEntryPurged) {
		t.Fatalf("repeated purge error = %v, want ErrEntryPurged", err)
	}
}

// Rejections.

func TestOpenRejectsDuplicateAndInvalid(t *testing.T) {
	ledger := newTestLedger()
	openEntry(t, ledger, "entry-a", 1, 512)
	if _, err := ledger.Open("entry-a", 1, 512); !errors.Is(err, impl.ErrEntryExists) {
		t.Fatalf("duplicate entry error = %v, want ErrEntryExists", err)
	}
	if _, err := ledger.Open("entry-b", 0, 512); !errors.Is(err, impl.ErrInvalidArgument) {
		t.Fatalf("zero generation error = %v, want ErrInvalidArgument", err)
	}
	if _, err := ledger.Open("entry-b", 1, 0); !errors.Is(err, impl.ErrInvalidArgument) {
		t.Fatalf("zero bytes error = %v, want ErrInvalidArgument", err)
	}
	if _, err := ledger.Open("entry-b", 1, -1); !errors.Is(err, impl.ErrInvalidArgument) {
		t.Fatalf("negative bytes error = %v, want ErrInvalidArgument", err)
	}
	if _, err := ledger.Open("", 1, 512); !errors.Is(err, impl.ErrInvalidArgument) {
		t.Fatalf("empty identifier error = %v, want ErrInvalidArgument", err)
	}
	if _, ok := ledger.Entry("entry-b"); ok {
		t.Fatalf("Entry() reports an entry whose registration was rejected")
	}
}

func TestAttachRejectsDuplicateZeroQuotaAndPurged(t *testing.T) {
	ledger := newTestLedger()
	openEntry(t, ledger, "entry-a", 1, 512)
	attachBucket(t, ledger, "entry-a", "bucket-a", 128)
	if _, err := ledger.Attach("entry-a", "bucket-a", 128); !errors.Is(err, impl.ErrBucketExists) {
		t.Fatalf("duplicate bucket error = %v, want ErrBucketExists", err)
	}
	if _, err := ledger.Attach("entry-a", "bucket-b", 0); !errors.Is(err, impl.ErrInvalidArgument) {
		t.Fatalf("zero quota error = %v, want ErrInvalidArgument", err)
	}
	if _, err := ledger.Attach("entry-missing", "bucket-b", 8); !errors.Is(err, impl.ErrEntryNotFound) {
		t.Fatalf("unknown entry error = %v, want ErrEntryNotFound", err)
	}
	openEntry(t, ledger, "entry-b", 1, 128)
	if _, err := ledger.Retire("entry-b"); err != nil {
		t.Fatalf("Retire failed: %v", err)
	}
	if _, err := ledger.Attach("entry-b", "bucket-a", 8); !errors.Is(err, impl.ErrEntryPurged) {
		t.Fatalf("purged entry error = %v, want ErrEntryPurged", err)
	}
	if got := len(ledger.Buckets("entry-a")); got != 1 {
		t.Fatalf("len(Buckets()) = %d, want the rejected attaches to leave one bucket", got)
	}
}

func TestCommitRejectsUnknownBucketAndOverrun(t *testing.T) {
	ledger := newTestLedger()
	openEntry(t, ledger, "entry-a", 1, 500)
	attachBucket(t, ledger, "entry-a", "bucket-a", 300)
	attachBucket(t, ledger, "entry-a", "bucket-b", 300)
	if _, err := ledger.Commit("entry-missing", "bucket-a", 10); !errors.Is(err, impl.ErrEntryNotFound) {
		t.Fatalf("unknown entry error = %v, want ErrEntryNotFound", err)
	}
	if _, err := ledger.Commit("entry-a", "bucket-z", 10); !errors.Is(err, impl.ErrBucketNotFound) {
		t.Fatalf("unknown bucket error = %v, want ErrBucketNotFound", err)
	}
	if _, err := ledger.Commit("entry-a", "bucket-a", 0); !errors.Is(err, impl.ErrInvalidArgument) {
		t.Fatalf("zero bytes error = %v, want ErrInvalidArgument", err)
	}
	if _, err := ledger.Commit("entry-a", "bucket-a", 400); !errors.Is(err, impl.ErrBucketQuotaCap) {
		t.Fatalf("bucket quota error = %v, want ErrBucketQuotaCap", err)
	}
	commitRetention(t, ledger, "entry-a", "bucket-a", 300)
	if _, err := ledger.Commit("entry-a", "bucket-b", 300); !errors.Is(err, impl.ErrRetentionOverrun) {
		t.Fatalf("entry size overrun error = %v, want ErrRetentionOverrun", err)
	}
	if got := ledger.Retained("entry-a"); got != 300 {
		t.Fatalf("Retained() = %d, want the rejected commits to leave 300", got)
	}
}

func TestPurgeRejectsUnknownBusyAndRepeated(t *testing.T) {
	ledger := newTestLedger()
	if _, err := ledger.Retire("entry-missing"); !errors.Is(err, impl.ErrEntryNotFound) {
		t.Fatalf("unknown entry error = %v, want ErrEntryNotFound", err)
	}
	openEntry(t, ledger, "entry-a", 1, 512)
	attachBucket(t, ledger, "entry-a", "bucket-a", 256)
	commitRetention(t, ledger, "entry-a", "bucket-a", 64)
	if _, err := ledger.Retire("entry-a"); !errors.Is(err, impl.ErrRetentionBusy) {
		t.Fatalf("busy entry error = %v, want ErrRetentionBusy", err)
	}
	openEntry(t, ledger, "entry-b", 1, 128)
	if _, err := ledger.Retire("entry-b"); err != nil {
		t.Fatalf("Retire failed: %v", err)
	}
	if _, err := ledger.Retire("entry-b"); !errors.Is(err, impl.ErrEntryPurged) {
		t.Fatalf("repeated purge error = %v, want ErrEntryPurged", err)
	}
	if got := len(ledger.PurgeLog()); got != 1 {
		t.Fatalf("len(PurgeLog()) = %d, want 1", got)
	}
}

// Quotas.

func TestEntryQuotaRejectsExtraEntry(t *testing.T) {
	limits := testTrashLimits()
	limits.MaxEntries = 2
	ledger := impl.NewTrashRetentionLedger(limits)
	openEntry(t, ledger, "entry-a", 1, 128)
	openEntry(t, ledger, "entry-b", 1, 128)
	if _, err := ledger.Open("entry-c", 1, 128); !errors.Is(err, impl.ErrEntryCap) {
		t.Fatalf("entry over capacity error = %v, want ErrEntryCap", err)
	}
	if got := len(ledger.EntryIDs()); got != 2 {
		t.Fatalf("len(EntryIDs()) = %d, want 2", got)
	}
}

func TestBucketQuotaRejectsExtraBucket(t *testing.T) {
	limits := testTrashLimits()
	limits.MaxBucketsPerItem = 2
	ledger := impl.NewTrashRetentionLedger(limits)
	openEntry(t, ledger, "entry-a", 1, 1024)
	attachBucket(t, ledger, "entry-a", "bucket-a", 128)
	attachBucket(t, ledger, "entry-a", "bucket-b", 128)
	if _, err := ledger.Attach("entry-a", "bucket-c", 128); !errors.Is(err, impl.ErrBucketCap) {
		t.Fatalf("bucket over capacity error = %v, want ErrBucketCap", err)
	}
	if got := len(ledger.Buckets("entry-a")); got != 2 {
		t.Fatalf("len(Buckets()) = %d, want 2", got)
	}
}

func TestRetentionPoolRejectsExtraReservation(t *testing.T) {
	limits := testTrashLimits()
	limits.MaxRetainedBytes = 1000
	ledger := impl.NewTrashRetentionLedger(limits)
	openEntry(t, ledger, "entry-a", 1, 4096)
	attachBucket(t, ledger, "entry-a", "bucket-a", 600)
	if _, err := ledger.Attach("entry-a", "bucket-b", 600); !errors.Is(err, impl.ErrRetentionPoolCap) {
		t.Fatalf("pool over capacity error = %v, want ErrRetentionPoolCap", err)
	}
	if stats := ledger.Stats(); stats.Reserved != 600 {
		t.Fatalf("stats = %+v, want 600 bytes reserved", stats)
	}
	attachBucket(t, ledger, "entry-a", "bucket-b", 400)
	if stats := ledger.Stats(); stats.Reserved != 1000 {
		t.Fatalf("stats = %+v, want the pool filled to 1000 bytes", stats)
	}
}

func TestEntryBytesQuotaRejectsOversize(t *testing.T) {
	limits := testTrashLimits()
	limits.MaxEntryBytes = 512
	ledger := impl.NewTrashRetentionLedger(limits)
	if _, err := ledger.Open("entry-a", 1, 1024); !errors.Is(err, impl.ErrEntryTooLarge) {
		t.Fatalf("entry size over capacity error = %v, want ErrEntryTooLarge", err)
	}
	openEntry(t, ledger, "entry-a", 1, 512)
	attachBucket(t, ledger, "entry-a", "bucket-a", 512)
	if _, err := ledger.Commit("entry-a", "bucket-a", 513); !errors.Is(err, impl.ErrBucketQuotaCap) {
		t.Fatalf("commit beyond the reserved quota error = %v, want ErrBucketQuotaCap", err)
	}
	if got := ledger.Retained("entry-a"); got != 0 {
		t.Fatalf("Retained() = %d, want the rejected commit to retain nothing", got)
	}
}
