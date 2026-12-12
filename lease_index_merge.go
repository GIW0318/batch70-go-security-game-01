package task

import (
	"errors"
	"sync"
)

// errNotImplemented marks every operation whose behaviour still has to be
// supplied.
var errNotImplemented = errors.New("not implemented")

// Errors reported by the lease index.
var (
	ErrInvalidArgument   = errors.New("invalid argument")
	ErrLeaseNotFound     = errors.New("lease not found")
	ErrLeaseExists       = errors.New("lease already registered")
	ErrLeaseRetired      = errors.New("lease is retired")
	ErrLeaseCap          = errors.New("lease capacity exhausted")
	ErrSegmentNotFound   = errors.New("segment not found")
	ErrDuplicateSegment  = errors.New("segment already attached")
	ErrSegmentOrder      = errors.New("segment overlaps or precedes the previous one")
	ErrSegmentCap        = errors.New("segment capacity exhausted")
	ErrPendingCap        = errors.New("pending segment capacity exhausted")
	ErrNoPendingSegments = errors.New("lease has no pending segments")
	ErrLimitTooSmall     = errors.New("limits below current usage")
	ErrKeyNotFound       = errors.New("key not covered by any lease")
	ErrBadLedger         = errors.New("malformed ledger")
)

// Lease states kept by the index.
const (
	LeaseOpen    = "open"
	LeaseMerged  = "merged"
	LeaseRetired = "retired"
)

// LeaseLimits bounds one lease index.
type LeaseLimits struct {
	MaxLeases   int
	MaxSegments int
	MaxPending  int
	MaxFanIn    int
}

// Lease is the externally visible state of one registered lease.
type Lease struct {
	ID         string
	Tenant     string
	Generation uint64
	Pending    int
	Segments   int
	State      string
}

// Segment is the externally visible state of one attached range.
type Segment struct {
	ID      string
	LeaseID string
	Start   int64
	End     int64
	Merged  bool
}

// MergeStats counts the activity of one lease index.
type MergeStats struct {
	Leases     int
	Opened     int
	Merges     int
	RolledBack int
	Retired    int
	Queries    int
	Compares   int
	Rejections int
	Segments   int
	Merged     int
	Tombstones int
}

// LeaseIndex keeps leases, ordered segments and the merged index under one set
// of limits.
type LeaseIndex struct {
	limits LeaseLimits
	mu     sync.Mutex
	seq    uint64
	leases map[string]*leaseEntry
	segs   map[string]*segmentEntry
	tombs  map[string]struct{}
	stats  MergeStats
}

// NewLeaseIndex builds an empty index with the given bounds.
func NewLeaseIndex(limits LeaseLimits) *LeaseIndex {
	return &LeaseIndex{
		limits: limits,
		leases: make(map[string]*leaseEntry),
		segs:   make(map[string]*segmentEntry),
		tombs:  make(map[string]struct{}),
	}
}

// ApplyLimits replaces the bounds of the index.
func (x *LeaseIndex) ApplyLimits(limits LeaseLimits) error {
	return errNotImplemented
}

// Open registers a lease that can receive ordered segments.
func (x *LeaseIndex) Open(leaseID, tenant string, ttlSeconds int64) (Lease, error) {
	return Lease{}, errNotImplemented
}

// Attach appends one ordered segment to an open lease.
func (x *LeaseIndex) Attach(leaseID, segmentID string, start, end int64) (Segment, error) {
	return Segment{}, errNotImplemented
}

// Commit merges the pending segments of a lease into a new generation.
func (x *LeaseIndex) Commit(leaseID string) (Lease, error) {
	return Lease{}, errNotImplemented
}

// Rollback discards the pending segments of a lease.
func (x *LeaseIndex) Rollback(leaseID string) (Lease, error) {
	return Lease{}, errNotImplemented
}

// Retire tombstones a lease and drops its coverage from the index.
func (x *LeaseIndex) Retire(leaseID string) (Lease, error) {
	return Lease{}, errNotImplemented
}

// ExportLedger writes the leases, segments and counters as an opaque ledger.
func (x *LeaseIndex) ExportLedger() ([]byte, error) {
	return nil, errNotImplemented
}

// LoadLedger replaces the whole index with an exported one.
func (x *LeaseIndex) LoadLedger(data []byte) error {
	return errNotImplemented
}

// Limits returns the bounds the index was built with.
func (x *LeaseIndex) Limits() (LeaseLimits, error) {
	return LeaseLimits{}, errNotImplemented
}
