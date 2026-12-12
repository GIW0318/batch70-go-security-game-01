package task

import (
	"errors"
	"testing"

	impl "gsb/batch70-go-security-intel-feed-quota"
)

// Generation, tombstone, export and load.

func TestOpenNextGenerationClearsEntries(t *testing.T) {
	book := newTestBook()
	openFeed(t, book, "feed-a", 1, 50)
	attachEntry(t, book, "feed-a", "cve-2025-1001", 5)
	attachEntry(t, book, "feed-a", "cve-2025-1002", 6)
	sealDebit(t, book, "feed-a", "cve-2025-1001", 1)
	if got := book.Remaining("feed-a"); got != 45 {
		t.Fatalf("Remaining() = %d, want 45", got)
	}
	next := openFeed(t, book, "feed-a", 2, 80)
	if next.Generation != 2 || next.Quota != 80 || next.Used != 0 || next.Entries != 0 || next.Batches != 0 {
		t.Fatalf("feed view = %+v, want generation 2 with a clean quota of 80", next)
	}
	if got := book.Remaining("feed-a"); got != 80 {
		t.Fatalf("Remaining() after the switch = %d, want 80", got)
	}
	if entries := book.Entries("feed-a"); len(entries) != 0 {
		t.Fatalf("Entries() = %+v, want the old entries to be dropped", entries)
	}
	if got := book.Outstanding("feed-a"); got != 0 {
		t.Fatalf("Outstanding() after the switch = %d, want 0", got)
	}
	attachEntry(t, book, "feed-a", "cve-2025-2001", 4)
	sealDebit(t, book, "feed-a", "cve-2025-2001", 3)
	if got := book.Remaining("feed-a"); got != 76 {
		t.Fatalf("Remaining() = %d, want 76", got)
	}
}

func TestRetireWritesTombstoneAndPrune(t *testing.T) {
	book := newTestBook()
	openFeed(t, book, "feed-a", 1, 20)
	attachEntry(t, book, "feed-a", "cve-2025-1001", 2)
	sealDebit(t, book, "feed-a", "cve-2025-1001", 1)
	if err := book.Retire("feed-a"); !errors.Is(err, impl.ErrQuotaBusy) {
		t.Fatalf("retire with sealed debits error = %v, want ErrQuotaBusy", err)
	}
	if err := book.Rollback("feed-a", 1); err != nil {
		t.Fatalf("Rollback failed: %v", err)
	}
	if err := book.Retire("feed-a"); err != nil {
		t.Fatalf("Retire failed: %v", err)
	}
	if !book.Retired("feed-a") {
		t.Fatalf("Retired() = false, want true")
	}
	if view, ok := book.Feed("feed-a"); !ok || !view.Retired {
		t.Fatalf("Feed() = %+v/%v, want a retired feed", view, ok)
	}
	tombstone, ok := book.Tombstone("feed-a")
	if !ok || tombstone.ID != "feed-a" || tombstone.Generation != 1 || tombstone.Entries != 1 || tombstone.Used != 0 || tombstone.Batches != 0 {
		t.Fatalf("Tombstone() = %+v/%v, want a clean tombstone with one entry", tombstone, ok)
	}
	if got := len(book.Tombstones()); got != 1 {
		t.Fatalf("len(Tombstones()) = %d, want 1", got)
	}
	if _, err := book.Commit("feed-a", "cve-2025-1001", 2); !errors.Is(err, impl.ErrFeedRetired) {
		t.Fatalf("commit after retire error = %v, want ErrFeedRetired", err)
	}
	for _, id := range []string{"feed-b", "feed-c"} {
		openFeed(t, book, id, 1, 20)
		if err := book.Retire(id); err != nil {
			t.Fatalf("Retire(%q) failed: %v", id, err)
		}
	}
	if got := len(book.Tombstones()); got != 3 {
		t.Fatalf("len(Tombstones()) = %d, want 3", got)
	}
	if got := book.PruneTombstones(2); got != 1 {
		t.Fatalf("PruneTombstones(2) = %d, want 1", got)
	}
	if got := len(book.Tombstones()); got != 2 {
		t.Fatalf("len(Tombstones()) = %d, want 2", got)
	}
	if _, ok := book.Tombstone("feed-a"); ok {
		t.Fatalf("Tombstone() still reports the pruned feed")
	}
	if got := book.PruneTombstones(0); got != 2 {
		t.Fatalf("PruneTombstones(0) = %d, want 2", got)
	}
	if got := len(book.Tombstones()); got != 0 {
		t.Fatalf("len(Tombstones()) = %d, want 0", got)
	}
}

func TestExportLoadRoundTripRestoresBook(t *testing.T) {
	book := newTestBook()
	openFeed(t, book, "feed-a", 1, 60)
	attachEntry(t, book, "feed-a", "cve-2025-1001", 2)
	sealDebit(t, book, "feed-a", "cve-2025-1001", 5)
	openFeed(t, book, "feed-b", 1, 30)
	attachEntry(t, book, "feed-b", "cve-2025-2001", 1)
	sealDebit(t, book, "feed-b", "cve-2025-2001", 6)
	if err := book.Rollback("feed-b", 6); err != nil {
		t.Fatalf("Rollback failed: %v", err)
	}
	if err := book.Retire("feed-b"); err != nil {
		t.Fatalf("Retire failed: %v", err)
	}
	snapshot, err := book.ExportLedger()
	if err != nil {
		t.Fatalf("ExportLedger failed: %v", err)
	}
	if got := book.CachedBytes(); got <= 0 {
		t.Fatalf("CachedBytes() = %d, want a positive byte count", got)
	}
	restored := impl.NewIntelFeedBook(testFeedLimits())
	if err := restored.LoadLedger(snapshot); err != nil {
		t.Fatalf("LoadLedger failed: %v", err)
	}
	if got := restored.Limits(); got != testFeedLimits() {
		t.Fatalf("restored Limits() = %+v, want %+v", got, testFeedLimits())
	}
	if got := restored.Generation("feed-a"); got != 1 {
		t.Fatalf("restored Generation() = %d, want 1", got)
	}
	if got := restored.Remaining("feed-a"); got != 58 {
		t.Fatalf("restored Remaining() = %d, want 58", got)
	}
	if entry, ok := restored.Entry("feed-a", "cve-2025-1001"); !ok || entry.Cost != 2 || !entry.Debited {
		t.Fatalf("restored Entry() = %+v/%v, want a debited entry with cost 2", entry, ok)
	}
	if tombstones := restored.Tombstones(); len(tombstones) != 1 || tombstones[0].ID != "feed-b" {
		t.Fatalf("restored Tombstones() = %+v, want [feed-b]", tombstones)
	}
	if stats := restored.Stats(); stats.Used != 2 || stats.Tombstones != 1 {
		t.Fatalf("restored stats = %+v, want two used and one tombstone", stats)
	}
	attachEntry(t, restored, "feed-a", "cve-2025-1002", 3)
	sealDebit(t, restored, "feed-a", "cve-2025-1002", 7)
	if got := restored.Remaining("feed-a"); got != 55 {
		t.Fatalf("Remaining() after restore and commit = %d, want 55", got)
	}
}

func TestLoadRejectsMalformedAndKeepsState(t *testing.T) {
	book := newTestBook()
	openFeed(t, book, "feed-a", 1, 100)
	attachEntry(t, book, "feed-a", "cve-2025-1001", 2)
	sealDebit(t, book, "feed-a", "cve-2025-1001", 1)
	if err := book.LoadLedger(impl.FeedSnapshot{}); !errors.Is(err, impl.ErrBadSnapshot) {
		t.Fatalf("empty snapshot error = %v, want ErrBadSnapshot", err)
	}
	if got := book.Remaining("feed-a"); got != 98 {
		t.Fatalf("Remaining() after rejected load = %d, want 98", got)
	}
	if entry, ok := book.Entry("feed-a", "cve-2025-1001"); !ok || !entry.Debited {
		t.Fatalf("Entry() = %+v/%v, want the debited entry to survive", entry, ok)
	}
	if got := len(book.FeedIDs()); got != 1 {
		t.Fatalf("len(FeedIDs()) after rejected load = %d, want 1", got)
	}
}

func TestRetireReleasesCapacityAndTombstoneQuota(t *testing.T) {
	limits := testFeedLimits()
	limits.MaxFeeds = 2
	limits.MaxTombstones = 1
	book := impl.NewIntelFeedBook(limits)
	openFeed(t, book, "feed-a", 1, 20)
	openFeed(t, book, "feed-b", 1, 20)
	if err := book.Retire("feed-a"); err != nil {
		t.Fatalf("Retire failed: %v", err)
	}
	if got := len(book.FeedIDs()); got != 1 {
		t.Fatalf("len(FeedIDs()) after retire = %d, want 1", got)
	}
	openFeed(t, book, "feed-c", 1, 20)
	if err := book.Retire("feed-b"); !errors.Is(err, impl.ErrTombstoneCap) {
		t.Fatalf("tombstone over capacity error = %v, want ErrTombstoneCap", err)
	}
	if book.Retired("feed-b") {
		t.Fatalf("Retired() = true after a rejected retire")
	}
	if got := book.PruneTombstones(0); got != 1 {
		t.Fatalf("PruneTombstones(0) = %d, want 1", got)
	}
	if err := book.Retire("feed-b"); err != nil {
		t.Fatalf("Retire after pruning failed: %v", err)
	}
}

func TestCommitRejectsExhaustedQuota(t *testing.T) {
	book := newTestBook()
	openFeed(t, book, "feed-a", 1, 10)
	attachEntry(t, book, "feed-a", "cve-2025-1001", 4)
	sealDebit(t, book, "feed-a", "cve-2025-1001", 1)
	if got := book.Remaining("feed-a"); got != 6 {
		t.Fatalf("Remaining() = %d, want 6", got)
	}
	attachEntry(t, book, "feed-a", "cve-2025-1002", 7)
	if _, err := book.Commit("feed-a", "cve-2025-1002", 2); !errors.Is(err, impl.ErrQuotaExhausted) {
		t.Fatalf("exhausted quota error = %v, want ErrQuotaExhausted", err)
	}
	if entry, ok := book.Entry("feed-a", "cve-2025-1002"); !ok || entry.Debited {
		t.Fatalf("Entry() = %+v/%v, want the rejected entry to stay pending", entry, ok)
	}
	if got := book.Remaining("feed-a"); got != 6 {
		t.Fatalf("Remaining() after rejection = %d, want 6", got)
	}
	if stats := book.Stats(); stats.Sealed != 1 || stats.Rejected == 0 {
		t.Fatalf("stats = %+v, want one seal and recorded rejections", stats)
	}
}
