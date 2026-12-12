// Package task keeps the membership index of one identity directory.
package task

import (
	"errors"
	"sync"
)

// errNotImplemented marks behaviour that still has to be supplied.
var errNotImplemented = errors.New("not implemented")

// Errors reported by the group membership index.
var (
	ErrInvalidArgument = errors.New("invalid argument")
	ErrGroupExists     = errors.New("group generation already registered")
	ErrGroupNotFound   = errors.New("group not found")
	ErrGroupRetired    = errors.New("group retired")
	ErrGroupCap        = errors.New("group capacity exhausted")
	ErrGroupBusy       = errors.New("group still holds merged batches")
	ErrStaleGeneration = errors.New("stale generation")
	ErrMemberExists    = errors.New("group member already registered")
	ErrMemberNotFound  = errors.New("group member not found")
	ErrMemberMerged    = errors.New("group member already merged")
	ErrMemberCap       = errors.New("member capacity exhausted")
	ErrWeightExhausted = errors.New("member weight quota exhausted")
	ErrBatchExists     = errors.New("membership batch already merged")
	ErrBatchNotFound   = errors.New("membership batch not found")
	ErrBatchCap        = errors.New("outstanding batch capacity exhausted")
	ErrTombstoneCap    = errors.New("tombstone capacity exhausted")
	ErrBadSnapshot     = errors.New("malformed membership snapshot")
)

// MembershipLimits bounds one group membership index.
type MembershipLimits struct {
	MaxGroups           int
	MaxMembersPerGroup  int
	MaxWeightPerGroup   int
	MaxOutstandingBatch int
	MaxTombstones       int
}

// GroupView is the public view of one security group generation.
type GroupView struct {
	ID         string
	Generation uint64
	Capacity   int
	Used       int
	Members    int
	Batches    int
	Retired    bool
}

// MemberView is the public view of one registered group member.
type MemberView struct {
	Group      string
	Principal  string
	Source     string
	Weight     int
	Generation uint64
	Merged     bool
}

// MergeBatchView is the public view of one merged membership batch.
type MergeBatchView struct {
	Group      string
	Batch      uint64
	Principal  string
	Weight     int
	Generation uint64
}

// GroupTombstone records one retired security group.
type GroupTombstone struct {
	ID         string
	Generation uint64
	Members    int
	Weight     int
	Batches    int
}

// GroupStats counts the activity of one group membership index.
type GroupStats struct {
	Groups     int
	Retired    int
	Members    int
	Weight     int
	Merged     int
	RolledBack int
	Rejected   int
	Tombstones int
	Compares   int64
}

// GroupSnapshot is an opaque export of a whole group membership index.
type GroupSnapshot struct {
	payload []byte
}

// GroupMembershipIndex tracks security groups, their members and merge
// batches.
type GroupMembershipIndex struct {
	limits     MembershipLimits
	mu         sync.Mutex
	seq        uint64
	groups     map[string]*groupEntry
	tombstones []GroupTombstone
	encoded    int
	stats      GroupStats
}

// groupEntry is the private record of one security group generation.
type groupEntry struct {
	view    GroupView
	members map[string]MemberView
	batches map[uint64]MergeBatchView
}

// NewGroupMembershipIndex builds an empty index with the given bounds.
func NewGroupMembershipIndex(limits MembershipLimits) *GroupMembershipIndex {
	return &GroupMembershipIndex{
		limits: limits,
		groups: make(map[string]*groupEntry),
	}
}

// ApplyLimits replaces the bounds of the index and reports them.
func (x *GroupMembershipIndex) ApplyLimits(limits MembershipLimits) (MembershipLimits, error) {
	return MembershipLimits{}, errNotImplemented
}

// Limits returns the bounds the index runs with.
func (x *GroupMembershipIndex) Limits() MembershipLimits {
	return MembershipLimits{}
}

// Open registers one security group generation or switches to a newer one.
func (x *GroupMembershipIndex) Open(group string, generation uint64, capacity int) (GroupView, error) {
	return GroupView{}, errNotImplemented
}

// Attach registers one group member and consumes its weight quota.
func (x *GroupMembershipIndex) Attach(group, principal, source string, weight int) (MemberView, error) {
	return MemberView{}, errNotImplemented
}

// Commit merges one group member into a membership batch.
func (x *GroupMembershipIndex) Commit(group string, generation uint64, batch uint64, principal string) (MergeBatchView, error) {
	return MergeBatchView{}, errNotImplemented
}

// Rollback discards one merged batch and returns its member to the group.
func (x *GroupMembershipIndex) Rollback(group string, batch uint64) error {
	return errNotImplemented
}

// Group returns the public view of one security group generation.
func (x *GroupMembershipIndex) Group(group string) (GroupView, bool) {
	return GroupView{}, false
}

// GroupIDs lists the identifiers of active security groups.
func (x *GroupMembershipIndex) GroupIDs() []string {
	return nil
}

// Member returns one registered member of a security group.
func (x *GroupMembershipIndex) Member(group, principal string) (MemberView, bool) {
	return MemberView{}, false
}

// Members lists the registered members of one security group.
func (x *GroupMembershipIndex) Members(group string) []MemberView {
	return nil
}

// LookupSource lists the active groups carrying one directory source.
func (x *GroupMembershipIndex) LookupSource(source string) []string {
	return nil
}

// MergedCount reports the number of merged members of one security group.
func (x *GroupMembershipIndex) MergedCount(group string) int {
	return 0
}

// Stats reports the counters of the index.
func (x *GroupMembershipIndex) Stats() GroupStats {
	return GroupStats{}
}
