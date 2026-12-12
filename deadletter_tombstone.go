// Package task keeps the dead letter book of one message broker.
package task

import (
	"errors"
	"sync"
)

// errNotImplemented marks behaviour that still has to be supplied.
var errNotImplemented = errors.New("not implemented")

// Errors reported by the dead letter book.
var (
	ErrInvalidArgument = errors.New("invalid argument")
	ErrQueueCap        = errors.New("dead letter queue capacity exhausted")
	ErrQueueExists     = errors.New("queue generation already registered")
	ErrQueueNotFound   = errors.New("queue not found")
	ErrQueueRetired    = errors.New("queue retired")
	ErrQueueBusy       = errors.New("queue still holds sealed batches")
	ErrStaleGeneration = errors.New("stale generation")
	ErrLetterExists    = errors.New("dead letter already registered")
	ErrLetterNotFound  = errors.New("dead letter not found")
	ErrLetterCommitted = errors.New("dead letter already sealed")
	ErrLetterCap       = errors.New("dead letter capacity exhausted")
	ErrQuotaExhausted  = errors.New("dead letter byte quota exhausted")
	ErrBatchExists     = errors.New("dead letter batch already sealed")
	ErrBatchNotFound   = errors.New("dead letter batch not found")
	ErrBatchCap        = errors.New("outstanding batch capacity exhausted")
	ErrTombstoneCap    = errors.New("tombstone capacity exhausted")
	ErrBadSnapshot     = errors.New("malformed dead letter snapshot")
)

// DeadLetterLimits bounds one dead letter book.
type DeadLetterLimits struct {
	MaxQueues           int
	MaxLettersPerQueue  int
	MaxBytesPerQueue    int
	MaxOutstandingBatch int
	MaxTombstones       int
}

// QueueView is the public view of one dead letter queue generation.
type QueueView struct {
	ID         string
	Generation uint64
	Capacity   int
	Used       int
	Letters    int
	Batches    int
	Retired    bool
}

// LetterView is the public view of one registered dead letter.
type LetterView struct {
	Queue      string
	Message    string
	Reason     string
	Size       int
	Generation uint64
	Committed  bool
}

// BatchView is the public view of one sealed dead letter batch.
type BatchView struct {
	Queue      string
	Batch      uint64
	Message    string
	Size       int
	Generation uint64
}

// LetterTombstone records one retired dead letter queue.
type LetterTombstone struct {
	Queue      string
	Generation uint64
	Letters    int
	Bytes      int
	Batches    int
}

// LetterStats counts the activity of one dead letter book.
type LetterStats struct {
	Queues     int
	Retired    int
	Letters    int
	Bytes      int
	Batches    int
	RolledBack int
	Rejected   int
	Tombstones int
	Compares   int64
}

// DeadLetterSnapshot is an opaque export of a whole dead letter book.
type DeadLetterSnapshot struct {
	payload []byte
}

// DeadLetterBook tracks dead letter queues, letters and compaction tombstones.
type DeadLetterBook struct {
	limits     DeadLetterLimits
	mu         sync.Mutex
	seq        uint64
	queues     map[string]*queueEntry
	tombstones []LetterTombstone
	encoded    int
	stats      LetterStats
}

// queueEntry is the private record of one dead letter queue generation.
type queueEntry struct {
	view    QueueView
	letters map[string]LetterView
	batches map[uint64]BatchView
}

// NewDeadLetterBook builds an empty book with the given bounds.
func NewDeadLetterBook(limits DeadLetterLimits) *DeadLetterBook {
	return &DeadLetterBook{
		limits: limits,
		queues: make(map[string]*queueEntry),
	}
}

// ApplyLimits replaces the bounds of the book and reports them.
func (b *DeadLetterBook) ApplyLimits(limits DeadLetterLimits) (DeadLetterLimits, error) {
	return DeadLetterLimits{}, errNotImplemented
}

// Limits returns the bounds the book runs with.
func (b *DeadLetterBook) Limits() DeadLetterLimits {
	return DeadLetterLimits{}
}

// Open registers one dead letter queue generation or switches to a newer one.
func (b *DeadLetterBook) Open(queue string, generation uint64, capacity int) (QueueView, error) {
	return QueueView{}, errNotImplemented
}

// Attach registers one dead letter and consumes its byte quota.
func (b *DeadLetterBook) Attach(queue, message, reason string, size int) (LetterView, error) {
	return LetterView{}, errNotImplemented
}

// Commit seals one dead letter into a batch and marks it as committed.
func (b *DeadLetterBook) Commit(queue string, generation uint64, batch uint64, message string) (BatchView, error) {
	return BatchView{}, errNotImplemented
}

// Rollback discards one sealed batch and returns its letter to the queue.
func (b *DeadLetterBook) Rollback(queue string, batch uint64) error {
	return errNotImplemented
}

// Queue returns the public view of one dead letter queue generation.
func (b *DeadLetterBook) Queue(queue string) (QueueView, bool) {
	return QueueView{}, false
}

// QueueIDs lists the identifiers of active dead letter queues.
func (b *DeadLetterBook) QueueIDs() []string {
	return nil
}

// Letter returns one registered dead letter of a queue.
func (b *DeadLetterBook) Letter(queue, message string) (LetterView, bool) {
	return LetterView{}, false
}

// Letters lists the registered dead letters of one queue.
func (b *DeadLetterBook) Letters(queue string) []LetterView {
	return nil
}

// Stats reports the counters of the book.
func (b *DeadLetterBook) Stats() LetterStats {
	return LetterStats{}
}

// ExportLedger writes the whole book into one opaque snapshot.
func (b *DeadLetterBook) ExportLedger() (DeadLetterSnapshot, error) {
	return DeadLetterSnapshot{}, errNotImplemented
}

// LoadLedger replaces the whole book with one exported snapshot.
func (b *DeadLetterBook) LoadLedger(snapshot DeadLetterSnapshot) error {
	return errNotImplemented
}

// CachedBytes reports the bytes held by the current book state.
func (b *DeadLetterBook) CachedBytes() int64 {
	return 0
}

// EncodedSize reports the byte length of the last exported snapshot.
func (b *DeadLetterBook) EncodedSize() int {
	return 0
}
