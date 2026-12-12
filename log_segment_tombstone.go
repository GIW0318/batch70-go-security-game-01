// Package task keeps the log segment index of one log service.
package task

import (
	"errors"
	"sync"
)

// errNotImplemented marks behaviour that still has to be supplied.
var errNotImplemented = errors.New("not implemented")

// Errors reported by the log segment index.
var (
	ErrInvalidArgument = errors.New("invalid argument")
	ErrStreamExists    = errors.New("stream generation already registered")
	ErrStreamNotFound  = errors.New("stream not found")
	ErrStreamRetired   = errors.New("stream retired")
	ErrStreamCap       = errors.New("stream capacity exhausted")
	ErrStreamBusy      = errors.New("stream still holds sealed compactions")
	ErrStaleGeneration = errors.New("stale generation")
	ErrSegmentExists   = errors.New("log segment already registered")
	ErrSegmentNotFound = errors.New("log segment not found")
	ErrSegmentCap      = errors.New("log segment capacity exhausted")
	ErrByteQuota       = errors.New("log segment byte quota exhausted")
	ErrBatchExists     = errors.New("compaction batch already sealed")
	ErrBatchNotFound   = errors.New("compaction batch not found")
	ErrBatchCap        = errors.New("outstanding compaction capacity exhausted")
	ErrTombstoneCap    = errors.New("tombstone capacity exhausted")
	ErrBadSnapshot     = errors.New("malformed log segment snapshot")
)

// LogSegmentLimits bounds one log segment index.
type LogSegmentLimits struct {
	MaxStreams           int
	MaxSegmentsPerStream int
	MaxBytesPerStream    int
	MaxOutstandingBatch  int
	MaxTombstones        int
}

// StreamView is the public view of one log stream generation.
type StreamView struct {
	ID         string
	Generation uint64
	Capacity   int
	Used       int
	Segments   int
	Batches    int
	Retired    bool
}

// SegmentView is the public view of one registered log segment.
type SegmentView struct {
	Stream     string
	Segment    string
	Size       int
	Generation uint64
	Compacted  bool
}

// SegmentTombstone records one retired log stream.
type SegmentTombstone struct {
	Stream     string
	Generation uint64
	Segments   int
	Bytes      int
	Batches    int
}

// SegmentStats counts the activity of one log segment index.
type SegmentStats struct {
	Streams    int
	Retired    int
	Segments   int
	Bytes      int
	Sealed     int
	RolledBack int
	Rejected   int
	Tombstones int
	Compares   int64
}

// SegmentSnapshot is an opaque export of a whole log segment index.
type SegmentSnapshot struct {
	payload []byte
}

// LogSegmentIndex tracks log stream byte capacity, registered segments and
// sealed compaction batches.
type LogSegmentIndex struct {
	limits     LogSegmentLimits
	mu         sync.Mutex
	streams    map[string]*streamEntry
	tombstones []SegmentTombstone
	encoded    int
	stats      SegmentStats
}

// streamEntry is the private record of one log stream generation.
type streamEntry struct {
	view     StreamView
	segments map[string]SegmentView
	batches  map[string]SegmentView
	sealed   int
}

// NewLogSegmentIndex builds an empty index with the given bounds.
func NewLogSegmentIndex(limits LogSegmentLimits) *LogSegmentIndex {
	return &LogSegmentIndex{
		limits:  limits,
		streams: make(map[string]*streamEntry),
	}
}

// ApplyLimits replaces the bounds of the index and reports them.
func (x *LogSegmentIndex) ApplyLimits(limits LogSegmentLimits) (LogSegmentLimits, error) {
	return LogSegmentLimits{}, errNotImplemented
}

// Limits returns the bounds the index runs with.
func (x *LogSegmentIndex) Limits() LogSegmentLimits {
	return LogSegmentLimits{}
}

// Open registers one log stream generation.
func (x *LogSegmentIndex) Open(stream string, generation uint64, capacity int) (StreamView, error) {
	return StreamView{}, errNotImplemented
}

// Attach registers one log segment and reserves its bytes.
func (x *LogSegmentIndex) Attach(stream, segment string, size int) (SegmentView, error) {
	return SegmentView{}, errNotImplemented
}

// Commit seals one compaction batch over a registered log segment.
func (x *LogSegmentIndex) Commit(stream string, generation uint64, segment string) (SegmentView, error) {
	return SegmentView{}, errNotImplemented
}

// Rollback reopens the compaction batch of one log segment.
func (x *LogSegmentIndex) Rollback(stream, segment string) error {
	return errNotImplemented
}

// Stream returns the public view of one log stream generation.
func (x *LogSegmentIndex) Stream(stream string) (StreamView, bool) {
	return StreamView{}, false
}

// StreamIDs lists the identifiers of active log streams.
func (x *LogSegmentIndex) StreamIDs() []string {
	return nil
}

// Segment returns one registered log segment of a stream.
func (x *LogSegmentIndex) Segment(stream, segment string) (SegmentView, bool) {
	return SegmentView{}, false
}

// Segments lists the registered log segments of one stream.
func (x *LogSegmentIndex) Segments(stream string) []SegmentView {
	return nil
}

// Stats reports the counters of the index.
func (x *LogSegmentIndex) Stats() SegmentStats {
	return SegmentStats{}
}

// ExportLedger writes the whole index into one opaque snapshot.
func (x *LogSegmentIndex) ExportLedger() (SegmentSnapshot, error) {
	return SegmentSnapshot{}, errNotImplemented
}

// LoadLedger replaces the whole index with one exported snapshot.
func (x *LogSegmentIndex) LoadLedger(snapshot SegmentSnapshot) error {
	return errNotImplemented
}
