package task

import "encoding/json"

// leaseEntry is one lease and the material that is not part of its public view.
type leaseEntry struct {
	lease   Lease
	merged  []span
	pending []string
}

// segmentEntry is one attached range.
type segmentEntry struct {
	segment Segment
}

// span is one merged interval on the index timeline.
type span struct {
	start int64
	end   int64
}

// Lease returns the public view of one live lease.
func (x *LeaseIndex) Lease(leaseID string) (Lease, error) {
	return Lease{}, errNotImplemented
}

// Leases returns every live lease ordered by identity.
func (x *LeaseIndex) Leases() ([]Lease, error) {
	return nil, errNotImplemented
}

// Segment returns the public view of one attached segment.
func (x *LeaseIndex) Segment(segmentID string) (Segment, error) {
	return Segment{}, errNotImplemented
}

// Segments returns the attached segments of one lease in start order.
func (x *LeaseIndex) Segments(leaseID string) ([]Segment, error) {
	return nil, errNotImplemented
}

// Tombstones returns the sorted identities of retired leases.
func (x *LeaseIndex) Tombstones() ([]string, error) {
	return nil, errNotImplemented
}

// LeaseCount reports how many leases are still live.
func (x *LeaseIndex) LeaseCount() (int, error) {
	return 0, errNotImplemented
}

// SegmentCount reports how many live segments the index holds.
func (x *LeaseIndex) SegmentCount() (int, error) {
	return 0, errNotImplemented
}

// MergedSegments reports how many intervals the merged index holds.
func (x *LeaseIndex) MergedSegments() (int, error) {
	return 0, errNotImplemented
}

// PendingSegments reports how many segments wait for a commit.
func (x *LeaseIndex) PendingSegments() (int, error) {
	return 0, errNotImplemented
}

// leaseIndexSnapshot is the serialized form written by ExportLedger.
type leaseIndexSnapshot struct {
	Limits     LeaseLimits
	Seq        uint64
	Generation uint64
	Leases     []Lease
	Segments   []Segment
	Pending    map[string][]string
	Merged     map[string][]span
	Tombstones []string
	Stats      MergeStats
}

// marshalLeaseIndex encodes an opaque ledger image.
func marshalLeaseIndex(snap leaseIndexSnapshot) ([]byte, error) {
	return json.Marshal(snap)
}

// validLeaseLimits reports whether the bounds are usable.
func validLeaseLimits(limits LeaseLimits) bool {
	return limits.MaxLeases > 0 && limits.MaxSegments > 0 &&
		limits.MaxPending > 0 && limits.MaxFanIn > 0
}
