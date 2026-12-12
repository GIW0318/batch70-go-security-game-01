// Package task keeps the quota ledger of one intelligence feed book.
package task

import (
	"errors"
	"sync"
)

// errNotImplemented marks behaviour that still has to be supplied.
var errNotImplemented = errors.New("not implemented")

// Errors reported by the intelligence feed book.
var (
	ErrInvalidArgument = errors.New("invalid argument")
	ErrFeedExists      = errors.New("feed already registered")
	ErrFeedNotFound    = errors.New("feed not found")
	ErrFeedRetired     = errors.New("feed retired")
	ErrFeedCap         = errors.New("feed capacity exhausted")
	ErrStaleGeneration = errors.New("stale generation")
	ErrEntryExists     = errors.New("entry already attached")
	ErrEntryMissing    = errors.New("entry not found")
	ErrEntryCap        = errors.New("entry capacity exhausted")
	ErrEntryDebited    = errors.New("entry already debited")
	ErrQuotaExhausted  = errors.New("feed quota exhausted")
	ErrBatchExists     = errors.New("debit batch already sealed")
	ErrBatchNotFound   = errors.New("debit batch not found")
	ErrBatchCap        = errors.New("outstanding debit capacity exhausted")
	ErrBatchTooLarge   = errors.New("debit batch exceeds the cost limit")
	ErrQuotaBusy       = errors.New("feed still holds sealed debit batches")
	ErrTombstoneCap    = errors.New("tombstone capacity exhausted")
	ErrBadSnapshot     = errors.New("malformed feed snapshot")
)

// FeedLimits bounds one intelligence feed book.
type FeedLimits struct {
	MaxFeeds            int
	MaxEntriesPerFeed   int
	MaxQuotaPerFeed     int
	MaxBatchCost        int
	MaxOutstandingBatch int
	MaxTombstones       int
}

// FeedView is the public view of one intelligence feed generation.
type FeedView struct {
	ID         string
	Generation uint64
	Quota      int
	Used       int
	Entries    int
	Batches    int
	Retired    bool
}

// EntryView is the public view of one intelligence entry.
type EntryView struct {
	Feed       string
	Entry      string
	Cost       int
	Generation uint64
	Debited    bool
}

// DebitView is the public view of one sealed debit batch.
type DebitView struct {
	Feed       string
	Entry      string
	Batch      uint64
	Cost       int
	Generation uint64
}

// FeedTombstone records one retired intelligence feed.
type FeedTombstone struct {
	ID         string
	Generation uint64
	Entries    int
	Used       int
	Batches    int
}

// FeedStats counts the activity of one intelligence feed book.
type FeedStats struct {
	Feeds      int
	Retired    int
	Entries    int
	Used       int
	Sealed     int
	RolledBack int
	Rejected   int
	Tombstones int
	Compares   int64
}

// FeedSnapshot is an opaque export of a whole intelligence feed book.
type FeedSnapshot struct {
	payload []byte
}

// IntelFeedBook tracks intelligence feeds, entries and quota debits.
type IntelFeedBook struct {
	limits     FeedLimits
	mu         sync.Mutex
	seq        uint64
	feeds      map[string]*feedEntry
	tombstones []FeedTombstone
	encoded    int
	stats      FeedStats
}

// feedEntry is the private record of one intelligence feed generation.
type feedEntry struct {
	view    FeedView
	entries map[string]EntryView
	batches map[uint64]DebitView
}

// NewIntelFeedBook builds an empty book with the given bounds.
func NewIntelFeedBook(limits FeedLimits) *IntelFeedBook {
	return &IntelFeedBook{
		limits: limits,
		feeds:  make(map[string]*feedEntry),
	}
}

// ApplyLimits replaces the bounds of the book and reports them.
func (b *IntelFeedBook) ApplyLimits(limits FeedLimits) (FeedLimits, error) {
	return FeedLimits{}, errNotImplemented
}

// Limits returns the bounds the book runs with.
func (b *IntelFeedBook) Limits() FeedLimits {
	return FeedLimits{}
}

// Open registers one intelligence feed generation and reports its view.
func (b *IntelFeedBook) Open(feedID string, generation uint64, quota int) (FeedView, error) {
	return FeedView{}, errNotImplemented
}

// Attach registers one intelligence entry with its cost.
func (b *IntelFeedBook) Attach(feedID, entry string, cost int) (EntryView, error) {
	return EntryView{}, errNotImplemented
}

// Commit seals one debit batch and subtracts the entry cost from the quota.
func (b *IntelFeedBook) Commit(feedID, entry string, batch uint64) (DebitView, error) {
	return DebitView{}, errNotImplemented
}

// Rollback discards one sealed debit batch and returns its quota.
func (b *IntelFeedBook) Rollback(feedID string, batch uint64) error {
	return errNotImplemented
}

// Feed returns the public view of one intelligence feed generation.
func (b *IntelFeedBook) Feed(feedID string) (FeedView, bool) {
	return FeedView{}, false
}

// FeedIDs lists the identifiers of active feeds.
func (b *IntelFeedBook) FeedIDs() []string {
	return nil
}

// Entry returns one intelligence entry of a feed.
func (b *IntelFeedBook) Entry(feedID, entry string) (EntryView, bool) {
	return EntryView{}, false
}

// Entries lists the intelligence entries of one feed generation.
func (b *IntelFeedBook) Entries(feedID string) []EntryView {
	return nil
}

// Remaining reports the quota still available to one feed.
func (b *IntelFeedBook) Remaining(feedID string) int {
	return 0
}

// Stats reports the counters of the book.
func (b *IntelFeedBook) Stats() FeedStats {
	return FeedStats{}
}

// Outstanding reports the number of sealed debit batches of one feed.
func (b *IntelFeedBook) Outstanding(feedID string) int {
	return 0
}
