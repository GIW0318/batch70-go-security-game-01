// Package task keeps the topic partition index of one message broker.
package task

import (
	"errors"
	"sync"
)

// errNotImplemented marks behaviour that still has to be supplied.
var errNotImplemented = errors.New("not implemented")

// Errors reported by the topic partition index.
var (
	ErrInvalidArgument   = errors.New("invalid argument")
	ErrTopicCap          = errors.New("topic capacity exhausted")
	ErrPartitionCap      = errors.New("partition capacity exhausted")
	ErrPartitionExists   = errors.New("partition generation already registered")
	ErrPartitionNotFound = errors.New("partition not found")
	ErrPartitionRetired  = errors.New("partition retired")
	ErrStaleGeneration   = errors.New("stale generation")
	ErrSpanExists        = errors.New("offset span already merged")
	ErrSpanCap           = errors.New("offset span capacity exhausted")
	ErrSpanTooWide       = errors.New("offset span exceeds the limit")
	ErrCommitExists      = errors.New("offset batch already committed")
	ErrCommitNotFound    = errors.New("offset batch not found")
	ErrBatchCap          = errors.New("outstanding batch capacity exhausted")
	ErrBatchTooWide      = errors.New("offset batch exceeds the limit")
	ErrOffsetExhausted   = errors.New("partition offset capacity exhausted")
	ErrPartitionBusy     = errors.New("partition still holds committed batches")
	ErrTombstoneCap      = errors.New("tombstone capacity exhausted")
	ErrBadSnapshot       = errors.New("malformed partition snapshot")
)

// PartitionLimits bounds one topic partition index.
type PartitionLimits struct {
	MaxTopics             int
	MaxPartitionsPerTopic int
	MaxSpansPerPartition  int
	MaxSpanWidth          int64
	MaxBatchWidth         int64
	MaxOutstandingBatch   int
	MaxTombstones         int
}

// PartitionView is the public view of one topic partition generation.
type PartitionView struct {
	Topic      string
	Partition  int
	Generation uint64
	Capacity   int64
	High       int64
	Spans      int
	Batches    int
	Retired    bool
}

// SpanView is one merged offset span of a partition generation.
type SpanView struct {
	Topic      string
	Partition  int
	Generation uint64
	Start      int64
	End        int64
}

// CommitView is one committed offset batch of a partition generation.
type CommitView struct {
	Topic      string
	Partition  int
	Generation uint64
	Batch      uint64
	Start      int64
	End        int64
}

// PartitionTombstone records one retired topic partition.
type PartitionTombstone struct {
	Topic      string
	Partition  int
	Generation uint64
	Spans      int
	High       int64
}

// PartitionStats counts the activity of one topic partition index.
type PartitionStats struct {
	Topics     int
	Partitions int
	Retired    int
	Spans      int
	Batches    int
	High       int64
	RolledBack int
	Rejected   int
	Tombstones int
	Compares   int64
}

// PartitionSnapshot is an opaque export of a whole topic partition index.
type PartitionSnapshot struct {
	payload []byte
}

// TopicPartitionIndex tracks topic partitions, their offset spans and batches.
type TopicPartitionIndex struct {
	limits     PartitionLimits
	mu         sync.Mutex
	seq        uint64
	topics     map[string]map[int]*partitionEntry
	tombstones []PartitionTombstone
	encoded    int
	stats      PartitionStats
}

// partitionEntry is the private record of one topic partition generation.
type partitionEntry struct {
	view    PartitionView
	spans   []SpanView
	batches map[uint64]CommitView
}

// NewTopicPartitionIndex builds an empty index with the given bounds.
func NewTopicPartitionIndex(limits PartitionLimits) *TopicPartitionIndex {
	return &TopicPartitionIndex{
		limits: limits,
		topics: make(map[string]map[int]*partitionEntry),
	}
}

// ApplyLimits replaces the bounds of the index and reports them.
func (x *TopicPartitionIndex) ApplyLimits(limits PartitionLimits) (PartitionLimits, error) {
	return PartitionLimits{}, errNotImplemented
}

// Limits returns the bounds the index runs with.
func (x *TopicPartitionIndex) Limits() PartitionLimits {
	return PartitionLimits{}
}

// Open registers one topic partition generation or switches to a newer one.
func (x *TopicPartitionIndex) Open(topic string, partition int, generation uint64, capacity int64) (PartitionView, error) {
	return PartitionView{}, errNotImplemented
}

// Attach merges one offset span into a topic partition generation.
func (x *TopicPartitionIndex) Attach(topic string, partition int, start, end int64) (SpanView, error) {
	return SpanView{}, errNotImplemented
}

// Commit records one offset batch and advances the partition high watermark.
func (x *TopicPartitionIndex) Commit(topic string, partition int, generation uint64, batch uint64, start, end int64) (CommitView, error) {
	return CommitView{}, errNotImplemented
}

// Rollback discards one committed offset batch and rebuilds the high watermark.
func (x *TopicPartitionIndex) Rollback(topic string, partition int, batch uint64) error {
	return errNotImplemented
}

// Partition returns the public view of one topic partition generation.
func (x *TopicPartitionIndex) Partition(topic string, partition int) (PartitionView, bool) {
	return PartitionView{}, false
}

// PartitionIDs lists the identifiers of active topic partitions.
func (x *TopicPartitionIndex) PartitionIDs() []string {
	return nil
}

// OffsetRanges lists the merged offset spans of one topic partition.
func (x *TopicPartitionIndex) OffsetRanges(topic string, partition int) []SpanView {
	return nil
}

// Remaining reports the offset capacity still available to one partition.
func (x *TopicPartitionIndex) Remaining(topic string, partition int) int64 {
	return 0
}

// Stats reports the counters of the index.
func (x *TopicPartitionIndex) Stats() PartitionStats {
	return PartitionStats{}
}

// ExportLedger writes the whole index into one opaque snapshot.
func (x *TopicPartitionIndex) ExportLedger() (PartitionSnapshot, error) {
	return PartitionSnapshot{}, errNotImplemented
}

// LoadLedger replaces the whole index with one exported snapshot.
func (x *TopicPartitionIndex) LoadLedger(snapshot PartitionSnapshot) error {
	return errNotImplemented
}

// CachedBytes reports the bytes held by the current index state.
func (x *TopicPartitionIndex) CachedBytes() int64 {
	return 0
}

// EncodedSize reports the byte length of the last exported snapshot.
func (x *TopicPartitionIndex) EncodedSize() int {
	return 0
}
