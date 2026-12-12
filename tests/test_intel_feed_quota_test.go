package task

import (
	"errors"
	"fmt"
	"sync"
	"testing"

	impl "gsb/batch70-go-security-intel-feed-quota"
)

func testFeedLimits() impl.FeedLimits {
	return impl.FeedLimits{
		MaxFeeds:            8,
		MaxEntriesPerFeed:   4,
		MaxQuotaPerFeed:     1000,
		MaxBatchCost:        64,
		MaxOutstandingBatch: 16,
		MaxTombstones:       8,
	}
}

func newTestBook() *impl.IntelFeedBook {
	return impl.NewIntelFeedBook(testFeedLimits())
}

func openFeed(t *testing.T, book *impl.IntelFeedBook, id string, generation uint64, quota int) impl.FeedView {
	t.Helper()
	view, err := book.Open(id, generation, quota)
	if err != nil {
		t.Fatalf("Open(%q, %d, %d) failed: %v", id, generation, quota, err)
	}
	return view
}

func attachEntry(t *testing.T, book *impl.IntelFeedBook, id, entry string, cost int) impl.EntryView {
	t.Helper()
	view, err := book.Attach(id, entry, cost)
	if err != nil {
		t.Fatalf("Attach(%q, %q, %d) failed: %v", id, entry, cost, err)
	}
	return view
}

func sealDebit(t *testing.T, book *impl.IntelFeedBook, id, entry string, batch uint64) impl.DebitView {
	t.Helper()
	sealed, err := book.Commit(id, entry, batch)
	if err != nil {
		t.Fatalf("Commit(%q, %q, %d) failed: %v", id, entry, batch, err)
	}
	return sealed
}

// Construction and limits.

func TestNewBookStartsEmptyAndOpensFeed(t *testing.T) {
	book := newTestBook()
	if got := len(book.FeedIDs()); got != 0 {
		t.Fatalf("len(FeedIDs()) = %d, want 0", got)
	}
	if got := book.Remaining("feed-a"); got != 0 {
		t.Fatalf("Remaining() = %d, want 0", got)
	}
	view := openFeed(t, book, "feed-a", 1, 40)
	if view.ID != "feed-a" || view.Generation != 1 || view.Quota != 40 || view.Used != 0 || view.Entries != 0 || view.Batches != 0 || view.Retired {
		t.Fatalf("feed view = %+v, want generation 1 with a quota of 40", view)
	}
	if got := book.Generation("feed-a"); got != 1 {
		t.Fatalf("Generation() = %d, want 1", got)
	}
	if got := book.Remaining("feed-a"); got != 40 {
		t.Fatalf("Remaining() = %d, want 40", got)
	}
	if stats := book.Stats(); stats.Feeds != 1 || stats.Used != 0 || stats.Sealed != 0 {
		t.Fatalf("stats = %+v, want one feed without debits", stats)
	}
}

func TestApplyLimitsReplacesAndRejectsInvalid(t *testing.T) {
	book := newTestBook()
	limits := impl.FeedLimits{
		MaxFeeds:            3,
		MaxEntriesPerFeed:   2,
		MaxQuotaPerFeed:     50,
		MaxBatchCost:        8,
		MaxOutstandingBatch: 4,
		MaxTombstones:       2,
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
	cases := []impl.FeedLimits{
		{MaxFeeds: 0, MaxEntriesPerFeed: 2, MaxQuotaPerFeed: 50, MaxBatchCost: 8, MaxOutstandingBatch: 4, MaxTombstones: 2},
		{MaxFeeds: 3, MaxEntriesPerFeed: 0, MaxQuotaPerFeed: 50, MaxBatchCost: 8, MaxOutstandingBatch: 4, MaxTombstones: 2},
		{MaxFeeds: 3, MaxEntriesPerFeed: 2, MaxQuotaPerFeed: 0, MaxBatchCost: 8, MaxOutstandingBatch: 4, MaxTombstones: 2},
		{MaxFeeds: 3, MaxEntriesPerFeed: 2, MaxQuotaPerFeed: 50, MaxBatchCost: 0, MaxOutstandingBatch: 4, MaxTombstones: 2},
		{MaxFeeds: 3, MaxEntriesPerFeed: 2, MaxQuotaPerFeed: 50, MaxBatchCost: 8, MaxOutstandingBatch: 0, MaxTombstones: 2},
		{MaxFeeds: 3, MaxEntriesPerFeed: 2, MaxQuotaPerFeed: 50, MaxBatchCost: 8, MaxOutstandingBatch: 4, MaxTombstones: 0},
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

// Main lifecycle.

func TestAttachRegistersEntryCost(t *testing.T) {
	book := newTestBook()
	openFeed(t, book, "feed-a", 1, 60)
	view := attachEntry(t, book, "feed-a", "cve-2025-1001", 3)
	if view.Feed != "feed-a" || view.Entry != "cve-2025-1001" || view.Cost != 3 || view.Generation != 1 || view.Debited {
		t.Fatalf("entry = %+v, want cve-2025-1001 with cost 3", view)
	}
	if stored, ok := book.Entry("feed-a", "cve-2025-1001"); !ok || stored.Cost != 3 {
		t.Fatalf("Entry() = %+v/%v, want the attached entry", stored, ok)
	}
	if entries := book.Entries("feed-a"); len(entries) != 1 || entries[0].Entry != "cve-2025-1001" {
		t.Fatalf("Entries() = %+v, want one cve entry", entries)
	}
	if stored, ok := book.Feed("feed-a"); !ok || stored.Entries != 1 {
		t.Fatalf("Feed() = %+v/%v, want one entry", stored, ok)
	}
	if stats := book.Stats(); stats.Entries != 1 || stats.Used != 0 {
		t.Fatalf("stats = %+v, want one entry without debit", stats)
	}
}

func TestCommitDebitsFeedQuota(t *testing.T) {
	book := newTestBook()
	openFeed(t, book, "feed-a", 1, 100)
	attachEntry(t, book, "feed-a", "cve-2025-1001", 3)
	sealed := sealDebit(t, book, "feed-a", "cve-2025-1001", 7)
	if sealed.Feed != "feed-a" || sealed.Entry != "cve-2025-1001" || sealed.Batch != 7 || sealed.Cost != 3 || sealed.Generation != 1 {
		t.Fatalf("debit = %+v, want cost 3 in batch 7", sealed)
	}
	if got := book.Remaining("feed-a"); got != 97 {
		t.Fatalf("Remaining() = %d, want 97", got)
	}
	if got := book.Outstanding("feed-a"); got != 1 {
		t.Fatalf("Outstanding() = %d, want 1", got)
	}
	if stored, ok := book.Entry("feed-a", "cve-2025-1001"); !ok || !stored.Debited {
		t.Fatalf("Entry() = %+v/%v, want a debited entry", stored, ok)
	}
	if stored, ok := book.Feed("feed-a"); !ok || stored.Used != 3 || stored.Batches != 1 {
		t.Fatalf("Feed() = %+v/%v, want three used in one batch", stored, ok)
	}
	if stats := book.Stats(); stats.Sealed != 1 || stats.Used != 3 {
		t.Fatalf("stats = %+v, want one sealed debit of 3", stats)
	}
}

func TestRollbackReturnsQuota(t *testing.T) {
	book := newTestBook()
	openFeed(t, book, "feed-a", 1, 100)
	attachEntry(t, book, "feed-a", "cve-2025-1001", 2)
	sealDebit(t, book, "feed-a", "cve-2025-1001", 4)
	if err := book.Rollback("feed-a", 4); err != nil {
		t.Fatalf("Rollback failed: %v", err)
	}
	if got := book.Remaining("feed-a"); got != 100 {
		t.Fatalf("Remaining() = %d, want 100", got)
	}
	if got := book.Outstanding("feed-a"); got != 0 {
		t.Fatalf("Outstanding() = %d, want 0", got)
	}
	if stored, ok := book.Entry("feed-a", "cve-2025-1001"); !ok || stored.Debited {
		t.Fatalf("Entry() = %+v/%v, want the entry returned to pending", stored, ok)
	}
	if stats := book.Stats(); stats.RolledBack != 1 || stats.Sealed != 1 {
		t.Fatalf("stats = %+v, want one rollback after one seal", stats)
	}
}

// Rejections.

func TestOpenRejectsDuplicateAndStaleGeneration(t *testing.T) {
	book := newTestBook()
	openFeed(t, book, "feed-a", 1, 50)
	if _, err := book.Open("feed-a", 1, 50); !errors.Is(err, impl.ErrFeedExists) {
		t.Fatalf("duplicate generation error = %v, want ErrFeedExists", err)
	}
	if _, err := book.Open("feed-a", 0, 50); !errors.Is(err, impl.ErrInvalidArgument) {
		t.Fatalf("zero generation error = %v, want ErrInvalidArgument", err)
	}
	next := openFeed(t, book, "feed-a", 2, 60)
	if next.Generation != 2 {
		t.Fatalf("next generation = %d, want 2", next.Generation)
	}
	if _, err := book.Open("feed-a", 1, 50); !errors.Is(err, impl.ErrStaleGeneration) {
		t.Fatalf("stale generation error = %v, want ErrStaleGeneration", err)
	}
}

func TestAttachRejectsDuplicateAndZeroCost(t *testing.T) {
	book := newTestBook()
	openFeed(t, book, "feed-a", 1, 60)
	attachEntry(t, book, "feed-a", "cve-2025-1001", 2)
	if _, err := book.Attach("feed-a", "cve-2025-1001", 2); !errors.Is(err, impl.ErrEntryExists) {
		t.Fatalf("duplicate entry error = %v, want ErrEntryExists", err)
	}
	if _, err := book.Attach("feed-a", "cve-2025-1002", 0); !errors.Is(err, impl.ErrInvalidArgument) {
		t.Fatalf("zero cost error = %v, want ErrInvalidArgument", err)
	}
	if _, err := book.Attach("feed-missing", "cve-2025-1001", 1); !errors.Is(err, impl.ErrFeedNotFound) {
		t.Fatalf("unknown feed error = %v, want ErrFeedNotFound", err)
	}
	if entries := book.Entries("feed-a"); len(entries) != 1 {
		t.Fatalf("Entries() = %+v, want one entry", entries)
	}
}

func TestCommitRejectsDuplicateBatchAndMissingEntry(t *testing.T) {
	book := newTestBook()
	openFeed(t, book, "feed-a", 1, 60)
	attachEntry(t, book, "feed-a", "cve-2025-1001", 4)
	sealDebit(t, book, "feed-a", "cve-2025-1001", 1)
	if _, err := book.Commit("feed-a", "cve-2025-1001", 1); !errors.Is(err, impl.ErrBatchExists) {
		t.Fatalf("duplicate batch error = %v, want ErrBatchExists", err)
	}
	if _, err := book.Commit("feed-a", "cve-2025-1001", 2); !errors.Is(err, impl.ErrEntryDebited) {
		t.Fatalf("already debited entry error = %v, want ErrEntryDebited", err)
	}
	if _, err := book.Commit("feed-a", "cve-2025-9999", 2); !errors.Is(err, impl.ErrEntryMissing) {
		t.Fatalf("missing entry error = %v, want ErrEntryMissing", err)
	}
	if got := book.Remaining("feed-a"); got != 56 {
		t.Fatalf("Remaining() after rejections = %d, want 56", got)
	}
	if stats := book.Stats(); stats.Sealed != 1 || stats.Rejected == 0 {
		t.Fatalf("stats = %+v, want one seal and recorded rejections", stats)
	}
}

// Quotas.

func TestFeedQuotaRejectsExtraFeed(t *testing.T) {
	limits := testFeedLimits()
	limits.MaxFeeds = 2
	book := impl.NewIntelFeedBook(limits)
	openFeed(t, book, "feed-a", 1, 20)
	openFeed(t, book, "feed-b", 1, 20)
	if _, err := book.Open("feed-c", 1, 20); !errors.Is(err, impl.ErrFeedCap) {
		t.Fatalf("feed over capacity error = %v, want ErrFeedCap", err)
	}
	if got := len(book.FeedIDs()); got != 2 {
		t.Fatalf("len(FeedIDs()) = %d, want 2", got)
	}
}

// Concurrency.

func TestConcurrentCommitDifferentEntries(t *testing.T) {
	limits := testFeedLimits()
	limits.MaxEntriesPerFeed = 16
	book := impl.NewIntelFeedBook(limits)
	openFeed(t, book, "feed-a", 1, 1000)
	const workers = 8
	for i := 0; i < workers; i++ {
		attachEntry(t, book, "feed-a", fmt.Sprintf("cve-2025-%04d", i), 1)
	}
	var wg sync.WaitGroup
	errs := make([]error, workers)
	wg.Add(workers)
	for i := 0; i < workers; i++ {
		go func(i int) {
			defer wg.Done()
			_, errs[i] = book.Commit("feed-a", fmt.Sprintf("cve-2025-%04d", i), uint64(i+1))
		}(i)
	}
	wg.Wait()
	for i, err := range errs {
		if err != nil {
			t.Fatalf("entry %d failed: %v", i, err)
		}
	}
	if got := book.Remaining("feed-a"); got != 1000-workers {
		t.Fatalf("Remaining() = %d, want %d", got, 1000-workers)
	}
	if got := book.Outstanding("feed-a"); got != workers {
		t.Fatalf("Outstanding() = %d, want %d", got, workers)
	}
	if stats := book.Stats(); stats.Sealed != workers || stats.Used != workers {
		t.Fatalf("stats = %+v, want %d sealed debits", stats, workers)
	}
	for i := 0; i < workers; i++ {
		if entry, ok := book.Entry("feed-a", fmt.Sprintf("cve-2025-%04d", i)); !ok || !entry.Debited {
			t.Fatalf("entry %d = %+v/%v, want a debited entry", i, entry, ok)
		}
	}
}
