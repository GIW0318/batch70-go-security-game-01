// Package task keeps the subscription quota book of one middleware gateway.
package task

import (
	"errors"
	"sync"
)

// errNotImplemented marks behaviour that still has to be supplied.
var errNotImplemented = errors.New("not implemented")

// Errors reported by the subscription quota book.
var (
	ErrInvalidArgument    = errors.New("invalid argument")
	ErrSubjectExists      = errors.New("subject generation already registered")
	ErrSubjectNotFound    = errors.New("subject not found")
	ErrSubjectRetired     = errors.New("subject retired")
	ErrSubjectCap         = errors.New("subject capacity exhausted")
	ErrStaleGeneration    = errors.New("stale generation")
	ErrSubscriptionExists = errors.New("subscription already attached")
	ErrSubscriptionMiss   = errors.New("subscription not found")
	ErrSubscriptionCap    = errors.New("subscription capacity exhausted")
	ErrQuotaExhausted     = errors.New("subscription quota exhausted")
	ErrBatchExists        = errors.New("dispatch batch already committed")
	ErrBatchNotFound      = errors.New("dispatch batch not found")
	ErrBatchCap           = errors.New("outstanding batch capacity exhausted")
	ErrBatchTooLarge      = errors.New("dispatch batch size exceeds the limit")
	ErrQuotaBusy          = errors.New("subject still holds committed batches")
	ErrTombstoneCap       = errors.New("tombstone capacity exhausted")
	ErrBadSnapshot        = errors.New("malformed subscription snapshot")
)

// SubscriptionLimits bounds one subscription quota book.
type SubscriptionLimits struct {
	MaxSubjects                int
	MaxSubscriptionsPerSubject int
	MaxQuotaPerSubject         int
	MaxBatchSize               int
	MaxOutstandingBatch        int
	MaxTombstones              int
}

// SubjectView is the public view of one subscriber generation.
type SubjectView struct {
	ID            string
	Generation    uint64
	Quota         int
	Used          int
	Subscriptions int
	Retired       bool
}

// SubscriptionView is the public view of one subscription attached to a
// subscriber.
type SubscriptionView struct {
	Subject      string
	Subscription string
	Units        int
	Generation   uint64
}

// DispatchView is the public view of one committed dispatch batch.
type DispatchView struct {
	Subject      string
	Subscription string
	Batch        uint64
	Count        int
	Cost         int
	Generation   uint64
}

// SubscriptionTombstone records one retired subscriber.
type SubscriptionTombstone struct {
	ID         string
	Generation uint64
	Dispatches int
	Used       int
}

// SubscriptionStats counts the activity of one subscription quota book.
type SubscriptionStats struct {
	Subjects      int
	Retired       int
	Subscriptions int
	Used          int
	Committed     int
	RolledBack    int
	Rejected      int
	Tombstones    int
	Compares      int64
}

// SubscriptionSnapshot is an opaque export of a whole subscription quota book.
type SubscriptionSnapshot struct {
	payload []byte
}

// SubscriptionQuotaBook tracks subscriber quotas, subscriptions and dispatch
// batches.
type SubscriptionQuotaBook struct {
	limits     SubscriptionLimits
	mu         sync.Mutex
	seq        uint64
	subjects   map[string]*subjectEntry
	tombstones []SubscriptionTombstone
	encoded    int
	stats      SubscriptionStats
}

// subjectEntry is the private record of one subscriber generation.
type subjectEntry struct {
	view          SubjectView
	subscriptions map[string]SubscriptionView
	batches       map[uint64]DispatchView
}

// NewSubscriptionQuotaBook builds an empty book with the given bounds.
func NewSubscriptionQuotaBook(limits SubscriptionLimits) *SubscriptionQuotaBook {
	return &SubscriptionQuotaBook{
		limits:   limits,
		subjects: make(map[string]*subjectEntry),
	}
}

// ApplyLimits replaces the bounds of the book and reports them.
func (b *SubscriptionQuotaBook) ApplyLimits(limits SubscriptionLimits) (SubscriptionLimits, error) {
	return SubscriptionLimits{}, errNotImplemented
}

// Limits returns the bounds the book runs with.
func (b *SubscriptionQuotaBook) Limits() SubscriptionLimits {
	return SubscriptionLimits{}
}

// Attach registers one subscription on a subscriber and consumes its units.
func (b *SubscriptionQuotaBook) Attach(subjectID, subscription string, units int) (SubscriptionView, error) {
	return SubscriptionView{}, errNotImplemented
}

// Commit seals one dispatch batch and subtracts its quota cost.
func (b *SubscriptionQuotaBook) Commit(subjectID, subscription string, batch uint64, count int) (DispatchView, error) {
	return DispatchView{}, errNotImplemented
}

// Rollback removes one committed dispatch batch and returns its quota.
func (b *SubscriptionQuotaBook) Rollback(subjectID string, batch uint64) error {
	return errNotImplemented
}

// Subject returns the public view of one subscriber generation.
func (b *SubscriptionQuotaBook) Subject(subjectID string) (SubjectView, bool) {
	return SubjectView{}, false
}

// SubjectIDs lists the identifiers of active subscribers.
func (b *SubscriptionQuotaBook) SubjectIDs() []string {
	return nil
}

// Subscriptions lists the subscriptions attached to one subscriber.
func (b *SubscriptionQuotaBook) Subscriptions(subjectID string) []SubscriptionView {
	return nil
}

// Subscription returns one subscription attached to a subscriber.
func (b *SubscriptionQuotaBook) Subscription(subjectID, subscription string) (SubscriptionView, bool) {
	return SubscriptionView{}, false
}

// SubscriptionUnits reports the quota units of one subscription.
func (b *SubscriptionQuotaBook) SubscriptionUnits(subjectID, subscription string) int {
	return 0
}

// Used reports the quota currently held by committed dispatch batches.
func (b *SubscriptionQuotaBook) Used(subjectID string) int {
	return 0
}

// Remaining reports the quota still available to one subscriber.
func (b *SubscriptionQuotaBook) Remaining(subjectID string) int {
	return 0
}

// Dispatch returns one committed dispatch batch of a subscriber.
func (b *SubscriptionQuotaBook) Dispatch(subjectID string, batch uint64) (DispatchView, bool) {
	return DispatchView{}, false
}

// Dispatches lists the committed dispatch batches of one subscriber
// generation.
func (b *SubscriptionQuotaBook) Dispatches(subjectID string) []DispatchView {
	return nil
}

// Stats reports the counters of the book.
func (b *SubscriptionQuotaBook) Stats() SubscriptionStats {
	return SubscriptionStats{}
}
