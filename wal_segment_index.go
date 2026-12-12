// Package task keeps the segment index of one write-ahead log.
package task

import (
	"errors"
	"sync"
)

// errNotImplemented marks behaviour that still has to be supplied.
var errNotImplemented = errors.New("not implemented")

// Errors reported by the segment index.
var (
	ErrInvalidArgument = errors.New("invalid argument")
	ErrSegmentExists   = errors.New("segment generation already registered")
	ErrSegmentNotFound = errors.New("segment not found")
	ErrSegmentRetired  = errors.New("segment retired")
	ErrSegmentCap      = errors.New("segment capacity exhausted")
	ErrSegmentBusy     = errors.New("segment still holds uncommitted records")
	ErrStaleGeneration = errors.New("stale generation")
	ErrRecordExists    = errors.New("record key already appended")
	ErrRecordCap       = errors.New("record capacity exhausted")
	ErrRecordTooLarge  = errors.New("record exceeds the size limit")
	ErrSegmentFull     = errors.New("segment space exhausted")
	ErrInvalidOffset   = errors.New("offset out of range")
	ErrTombstoneCap    = errors.New("tombstone capacity exhausted")
	ErrBadSnapshot     = errors.New("malformed segment snapshot")
)

// SegmentLimits bounds one write-ahead log segment index.
type SegmentLimits struct {
	MaxSegments          int
	MaxRecordsPerSegment int
	MaxRecordBytes       int64
	MaxSegmentBytes      int64
	MaxTombstones        int
}

// SegmentView is the public view of one log segment generation.
type SegmentView struct {
	ID         string
	Generation uint64
	Base       int64
	Capacity   int64
	Tail       int64
	Durable    int64
	Records    int
	Retired    bool
}

// RecordView is the public view of one appended record.
type RecordView struct {
	Segment    string
	Key        string
	Offset     int64
	Bytes      int64
	Generation uint64
}

// SegmentTombstone records one retired log segment.
type SegmentTombstone struct {
	ID         string
	Generation uint64
	Base       int64
	Records    int
	Tail       int64
	Durable    int64
}

// SegmentStats counts the activity of one segment index.
type SegmentStats struct {
	Segments   int
	Retired    int
	Records    int
	Bytes      int64
	Appended   int
	Committed  int
	RolledBack int
	Rejected   int
	Tombstones int
	Lookups    int64
	Compares   int64
}

// SegmentSnapshot is an opaque export of a whole segment index.
type SegmentSnapshot struct {
	payload []byte
}

// WALSegmentIndex tracks log segments, their records and merged offsets.
type WALSegmentIndex struct {
	limits     SegmentLimits
	mu         sync.Mutex
	seq        uint64
	nextBase   int64
	segments   map[string]*segmentEntry
	tombstones []SegmentTombstone
	encoded    int
	stats      SegmentStats
}

// segmentEntry is the private record of one log segment generation.
type segmentEntry struct {
	view    SegmentView
	records map[string]RecordView
}

// NewWALSegmentIndex builds an empty index with the given bounds.
func NewWALSegmentIndex(limits SegmentLimits) *WALSegmentIndex {
	return &WALSegmentIndex{
		limits:   limits,
		segments: make(map[string]*segmentEntry),
	}
}

// ApplyLimits replaces the bounds of the index and reports them.
func (x *WALSegmentIndex) ApplyLimits(limits SegmentLimits) (SegmentLimits, error) {
	return SegmentLimits{}, errNotImplemented
}

// Limits returns the bounds the index runs with.
func (x *WALSegmentIndex) Limits() SegmentLimits {
	return SegmentLimits{}
}

// Open registers one log segment generation and reports its view.
func (x *WALSegmentIndex) Open(segmentID string, generation uint64, capacity int64) (SegmentView, error) {
	return SegmentView{}, errNotImplemented
}

// Attach appends one record at the tail of a segment.
func (x *WALSegmentIndex) Attach(segmentID, key string, bytes int64) (RecordView, error) {
	return RecordView{}, errNotImplemented
}

// Commit merges the durable offset of one segment forward.
func (x *WALSegmentIndex) Commit(segmentID string, offset int64) (SegmentView, error) {
	return SegmentView{}, errNotImplemented
}

// Rollback drops the records at or beyond one offset and pulls the tail back.
func (x *WALSegmentIndex) Rollback(segmentID string, offset int64) error {
	return errNotImplemented
}

// Segment returns the public view of one segment generation.
func (x *WALSegmentIndex) Segment(segmentID string) (SegmentView, bool) {
	return SegmentView{}, false
}

// SegmentIDs lists the identifiers of active segments.
func (x *WALSegmentIndex) SegmentIDs() []string {
	return nil
}

// Records lists the appended records of one segment generation.
func (x *WALSegmentIndex) Records(segmentID string) []RecordView {
	return nil
}

// Tail reports the current tail offset of one segment.
func (x *WALSegmentIndex) Tail(segmentID string) int64 {
	return 0
}

// Durable reports the current durable offset of one segment.
func (x *WALSegmentIndex) Durable(segmentID string) int64 {
	return 0
}

// Lookup returns the segment whose span covers one offset.
func (x *WALSegmentIndex) Lookup(offset int64) (SegmentView, bool) {
	return SegmentView{}, false
}

// Stats reports the counters of the index.
func (x *WALSegmentIndex) Stats() SegmentStats {
	return SegmentStats{}
}
