package task

import (
	"errors"
	"sync"
	"testing"

	impl "gsb/batch70-go-infra-trash-retention-quota"
)

// Export and load.

func TestExportLoadRoundTripRestoresLedger(t *testing.T) {
	ledger := newTestLedger()
	openEntry(t, ledger, "entry-a", 1, 2000)
	attachBucket(t, ledger, "entry-a", "bucket-a", 800)
	attachBucket(t, ledger, "entry-a", "bucket-b", 400)
	commitRetention(t, ledger, "entry-a", "bucket-a", 300)
	commitRetention(t, ledger, "entry-a", "bucket-b", 100)
	openEntry(t, ledger, "entry-b", 1, 500)
	if _, err := ledger.Retire("entry-b"); err != nil {
		t.Fatalf("Retire failed: %v", err)
	}
	openEntry(t, ledger, "entry-c", 1, 300)
	attachBucket(t, ledger, "entry-c", "bucket-c", 300)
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
	restored := impl.NewTrashRetentionLedger(testTrashLimits())
	if err := restored.LoadLedger(snapshot); err != nil {
		t.Fatalf("LoadLedger failed: %v", err)
	}
	if got := restored.Limits(); got != testTrashLimits() {
		t.Fatalf("restored Limits() = %+v, want %+v", got, testTrashLimits())
	}
	if got := restored.Generation("entry-a"); got != 1 {
		t.Fatalf("restored Generation() = %d, want 1", got)
	}
	if view, ok := restored.Entry("entry-a"); !ok || view.Buckets != 2 || view.Retained != 400 {
		t.Fatalf("restored Entry() = %+v/%v, want two buckets and 400 retained bytes", view, ok)
	}
	if stored, ok := restored.Bucket("entry-a", "bucket-a"); !ok || stored.Quota != 800 || stored.Used != 300 {
		t.Fatalf("restored Bucket() = %+v/%v, want 800 reserved and 300 used", stored, ok)
	}
	if got := restored.Retained("entry-a"); got != 400 {
		t.Fatalf("restored Retained() = %d, want 400", got)
	}
	if buckets := restored.Buckets("entry-a"); len(buckets) != 2 {
		t.Fatalf("restored Buckets() = %+v, want two buckets", buckets)
	}
	if !restored.Purged("entry-b") {
		t.Fatalf("restored Purged() = false, want true")
	}
	if log := restored.PurgeLog(); len(log) != 1 || log[0] != "entry-b" {
		t.Fatalf("restored PurgeLog() = %+v, want [entry-b]", log)
	}
	if _, ok := restored.Entry("entry-b"); ok {
		t.Fatalf("restored Entry() reports the purged entry")
	}
	if stats := restored.Stats(); stats.Entries != 2 || stats.Purged != 1 || stats.Buckets != 3 || stats.Retained != 400 || stats.Reserved != 1500 {
		t.Fatalf("restored stats = %+v, want two entries, three buckets and 1500 reserved bytes", stats)
	}
	commitRetention(t, restored, "entry-a", "bucket-a", 100)
	if got := restored.Retained("entry-a"); got != 500 {
		t.Fatalf("Retained() after restore and commit = %d, want 500", got)
	}
}

func TestLoadLedgerRejectsMalformedAndKeepsState(t *testing.T) {
	ledger := newTestLedger()
	openEntry(t, ledger, "entry-a", 1, 1000)
	attachBucket(t, ledger, "entry-a", "bucket-a", 512)
	commitRetention(t, ledger, "entry-a", "bucket-a", 250)
	if err := ledger.LoadLedger(impl.TrashSnapshot{}); !errors.Is(err, impl.ErrBadSnapshot) {
		t.Fatalf("empty snapshot error = %v, want ErrBadSnapshot", err)
	}
	if view, ok := ledger.Entry("entry-a"); !ok || view.Retained != 250 {
		t.Fatalf("Entry() after rejected load = %+v/%v, want the original entry", view, ok)
	}
	if stored, ok := ledger.Bucket("entry-a", "bucket-a"); !ok || stored.Used != 250 {
		t.Fatalf("Bucket() after rejected load = %+v/%v, want 250 used bytes", stored, ok)
	}
	if got := len(ledger.EntryIDs()); got != 1 {
		t.Fatalf("len(EntryIDs()) after rejected load = %d, want 1", got)
	}
}

// Concurrency.

func TestConcurrentCommitDifferentBuckets(t *testing.T) {
	limits := testTrashLimits()
	limits.MaxBucketsPerItem = 16
	ledger := impl.NewTrashRetentionLedger(limits)
	openEntry(t, ledger, "entry-a", 1, 100000)
	const workers = 8
	for i := 0; i < workers; i++ {
		attachBucket(t, ledger, "entry-a", bucketName(i), 1000)
	}
	var wg sync.WaitGroup
	errs := make([]error, workers)
	wg.Add(workers)
	for i := 0; i < workers; i++ {
		go func(i int) {
			defer wg.Done()
			_, errs[i] = ledger.Commit("entry-a", bucketName(i), 100)
		}(i)
	}
	wg.Wait()
	for i, err := range errs {
		if err != nil {
			t.Fatalf("bucket %d failed: %v", i, err)
		}
	}
	if got := ledger.Retained("entry-a"); got != workers*100 {
		t.Fatalf("Retained() = %d, want %d", got, workers*100)
	}
	if stats := ledger.Stats(); stats.Retained != workers*100 || stats.Buckets != workers {
		t.Fatalf("stats = %+v, want %d retained bytes over %d buckets", stats, workers*100, workers)
	}
	for i := 0; i < workers; i++ {
		if stored, ok := ledger.Bucket("entry-a", bucketName(i)); !ok || stored.Used != 100 {
			t.Fatalf("Bucket(%d) = %+v/%v, want 100 used bytes", i, stored, ok)
		}
	}
}

func TestConcurrentPurgeDifferentEntries(t *testing.T) {
	ledger := newTestLedger()
	const workers = 8
	for i := 0; i < workers; i++ {
		openEntry(t, ledger, entryName(i), 1, 64)
	}
	var wg sync.WaitGroup
	errs := make([]error, workers)
	wg.Add(workers)
	for i := 0; i < workers; i++ {
		go func(i int) {
			defer wg.Done()
			_, errs[i] = ledger.Retire(entryName(i))
		}(i)
	}
	wg.Wait()
	for i, err := range errs {
		if err != nil {
			t.Fatalf("entry %d failed: %v", i, err)
		}
	}
	if got := len(ledger.EntryIDs()); got != 0 {
		t.Fatalf("len(EntryIDs()) = %d, want 0", got)
	}
	if got := len(ledger.PurgeLog()); got != workers {
		t.Fatalf("len(PurgeLog()) = %d, want %d", got, workers)
	}
	for i := 0; i < workers; i++ {
		if !ledger.Purged(entryName(i)) {
			t.Fatalf("entry %d missing from the purge log", i)
		}
	}
	if stats := ledger.Stats(); stats.Purged != workers || stats.Entries != 0 || stats.PurgeCount != workers {
		t.Fatalf("stats = %+v, want %d purged entries", stats, workers)
	}
}

func bucketName(i int) string {
	return "bucket-" + string(rune('a'+i))
}

func entryName(i int) string {
	return "entry-" + string(rune('a'+i))
}
