// Package task keeps the broadcast tombstone ledger used by match servers.
package task

import (
	"errors"
	"sync"
)

// errNotImplemented marks every operation whose behaviour still has to be
// supplied.
var errNotImplemented = errors.New("not implemented")

// Errors reported by the broadcast tombstone ledger.
var (
	ErrInvalidArgument   = errors.New("invalid argument")
	ErrBroadcastExists   = errors.New("broadcast already registered")
	ErrBroadcastNotFound = errors.New("broadcast not found")
	ErrBroadcastRetired  = errors.New("broadcast retired")
	ErrBroadcastCap      = errors.New("broadcast capacity exhausted")
	ErrTargetExists      = errors.New("target node already attached")
	ErrTargetNotFound    = errors.New("target node not found")
	ErrTargetCap         = errors.New("target node capacity exhausted")
	ErrReclaimExists     = errors.New("reclaim batch already marked")
	ErrReclaimNotFound   = errors.New("reclaim batch not found")
	ErrReclaimCap        = errors.New("outstanding reclaim capacity exhausted")
	ErrReclaimTooLarge   = errors.New("reclaim batch exceeds the limit")
	ErrReplicasExhausted = errors.New("broadcast replicas exhausted")
	ErrBroadcastBusy     = errors.New("broadcast still holds reclaimed replicas")
	ErrTombstoneCap      = errors.New("tombstone capacity exhausted")
	ErrBadSnapshot       = errors.New("malformed broadcast snapshot")
)

// BroadcastLimits bounds one broadcast tombstone ledger.
type BroadcastLimits struct {
	MaxBroadcasts          int
	MaxTargetsPerBroadcast int
	MaxPayloadPerBroadcast int
	MaxReclaimBatch        int
	MaxOutstandingReclaim  int
	MaxTombstones          int
}

// BroadcastView is the public view of one registered broadcast.
type BroadcastView struct {
	ID         string
	Channel    string
	Payload    int
	Reclaimed  int
	Targets    int
	Generation uint64
	Retired    bool
}

// TargetView is the public view of one target node attached to a broadcast.
type TargetView struct {
	Broadcast  string
	Node       string
	Weight     int
	Generation uint64
}

// ReclaimView is the public view of one marked reclaim batch.
type ReclaimView struct {
	Broadcast  string
	Batch      uint64
	Replicas   int
	Generation uint64
}

// BroadcastTombstone records one retired broadcast.
type BroadcastTombstone struct {
	ID         string
	Generation uint64
	Reclaims   int
	Reclaimed  int
}

// BroadcastStats counts the activity of one broadcast tombstone ledger.
type BroadcastStats struct {
	Broadcasts int
	Retired    int
	Targets    int
	Reclaimed  int
	Commits    int
	Rollbacks  int
	Rejected   int
	Tombstones int
	Compares   int64
}

// BroadcastSnapshot is an opaque export of a whole broadcast ledger.
type BroadcastSnapshot struct {
	payload []byte
}

// BroadcastTombstoneLedger tracks broadcasts, their target nodes and reclaim
// marks.
type BroadcastTombstoneLedger struct {
	limits     BroadcastLimits
	mu         sync.Mutex
	seq        uint64
	broadcasts map[string]*broadcastEntry
	tombstones *tombstoneTable
	encoded    int
	stats      BroadcastStats
}

// broadcastEntry is the private record of one registered broadcast.
type broadcastEntry struct {
	view      BroadcastView
	targets   map[string]TargetView
	reclaims  map[uint64]ReclaimView
	lastBatch uint64
}

// NewBroadcastTombstoneLedger builds an empty ledger with the given bounds.
func NewBroadcastTombstoneLedger(limits BroadcastLimits) *BroadcastTombstoneLedger {
	return &BroadcastTombstoneLedger{
		limits:     limits,
		broadcasts: make(map[string]*broadcastEntry),
	}
}

// ApplyLimits replaces the bounds of the ledger and reports them.
func (l *BroadcastTombstoneLedger) ApplyLimits(limits BroadcastLimits) (BroadcastLimits, error) {
	return BroadcastLimits{}, errNotImplemented
}

// Limits returns the bounds the ledger runs with.
func (l *BroadcastTombstoneLedger) Limits() BroadcastLimits {
	return BroadcastLimits{}
}

// Open registers one broadcast with its payload size in replicas.
func (l *BroadcastTombstoneLedger) Open(broadcastID, channel string, payload int) (BroadcastView, error) {
	return BroadcastView{}, errNotImplemented
}

// Attach registers one target node on a broadcast.
func (l *BroadcastTombstoneLedger) Attach(broadcastID, node string, weight int) (TargetView, error) {
	return TargetView{}, errNotImplemented
}

// Commit marks one reclaim batch and subtracts its replicas.
func (l *BroadcastTombstoneLedger) Commit(broadcastID string, batch uint64, replicas int) (ReclaimView, error) {
	return ReclaimView{}, errNotImplemented
}

// Rollback removes one reclaim mark and returns its replicas.
func (l *BroadcastTombstoneLedger) Rollback(broadcastID string, batch uint64) error {
	return errNotImplemented
}

// Broadcast returns the public view of one registered broadcast.
func (l *BroadcastTombstoneLedger) Broadcast(broadcastID string) (BroadcastView, bool) {
	return BroadcastView{}, false
}

// BroadcastIDs lists the identifiers of active broadcasts.
func (l *BroadcastTombstoneLedger) BroadcastIDs() []string {
	return nil
}

// Reclaim returns one reclaim mark of a broadcast.
func (l *BroadcastTombstoneLedger) Reclaim(broadcastID string, batch uint64) (ReclaimView, bool) {
	return ReclaimView{}, false
}

// Reclaims lists the reclaim marks of one broadcast.
func (l *BroadcastTombstoneLedger) Reclaims(broadcastID string) []ReclaimView {
	return nil
}

// Reclaimed reports the replicas currently marked as reclaimed on a broadcast.
func (l *BroadcastTombstoneLedger) Reclaimed(broadcastID string) int {
	return 0
}

// Generation reports the current generation of one broadcast.
func (l *BroadcastTombstoneLedger) Generation(broadcastID string) uint64 {
	return 0
}

// Stats reports the counters of the ledger.
func (l *BroadcastTombstoneLedger) Stats() BroadcastStats {
	return BroadcastStats{}
}
