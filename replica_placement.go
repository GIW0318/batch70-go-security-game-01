// Package task keeps the placement book of replicated storage objects.
package task

import (
	"errors"
	"sync"
)

// errNotImplemented marks behaviour that still has to be supplied.
var errNotImplemented = errors.New("not implemented")

// Errors reported by the replica placement book.
var (
	ErrInvalidArgument   = errors.New("invalid argument")
	ErrReplicaExists     = errors.New("replica already registered")
	ErrReplicaNotFound   = errors.New("replica not found")
	ErrReplicaRetired    = errors.New("replica retired")
	ErrReplicaCap        = errors.New("replica capacity exhausted")
	ErrPlacementExists   = errors.New("placement already attached")
	ErrPlacementNotFound = errors.New("placement not found")
	ErrPlacementCap      = errors.New("placement capacity exhausted")
	ErrMoveExists        = errors.New("move already committed")
	ErrMoveNotFound      = errors.New("move not found")
	ErrMoveState         = errors.New("move already rolled back")
	ErrMoveCap           = errors.New("pending move capacity exhausted")
	ErrMovesPending      = errors.New("replica still holds pending moves")
	ErrTombstoneCap      = errors.New("tombstone capacity exhausted")
	ErrBadSnapshot       = errors.New("malformed placement snapshot")
)

// PlacementLimits bounds one replica placement book.
type PlacementLimits struct {
	MaxReplicas             int
	MaxPlacementsPerReplica int
	MaxReplicaBytes         int64
	MaxPendingMoves         int
	MaxTombstones           int
}

// ReplicaView is the public view of one registered replica.
type ReplicaView struct {
	ID         string
	Generation uint64
	Bytes      int64
	Placements int
	Moves      int
	Retired    bool
}

// PlacementView is the public view of one placement of a replica.
type PlacementView struct {
	Replica    string
	Node       string
	Weight     int
	Generation uint64
}

// MoveView is the public view of one committed migration.
type MoveView struct {
	Move       uint64
	Replica    string
	From       string
	To         string
	Weight     int
	Generation uint64
	RolledBack bool
}

// ReplicaTombstone records one retired replica.
type ReplicaTombstone struct {
	ID         string
	Generation uint64
	Placements int
	Moves      int
	Bytes      int64
}

// PlacementStats counts the activity of one placement book.
type PlacementStats struct {
	Replicas   int
	Retired    int
	Placements int
	Moves      int
	RolledBack int
	Rejected   int
	Tombstones int
	Compares   int64
}

// PlacementSnapshot is an opaque export of a whole placement book.
type PlacementSnapshot struct {
	payload []byte
}

// ReplicaPlacementBook tracks replicas, their placements and migrations.
type ReplicaPlacementBook struct {
	limits     PlacementLimits
	mu         sync.Mutex
	seq        uint64
	replicas   map[string]*replicaEntry
	moves      map[uint64]*MoveView
	tombstones []ReplicaTombstone
	encoded    int
	stats      PlacementStats
}

// replicaEntry is the private record of one registered replica.
type replicaEntry struct {
	view       ReplicaView
	placements map[string]PlacementView
	pending    int
}

// NewReplicaPlacementBook builds an empty book with the given bounds.
func NewReplicaPlacementBook(limits PlacementLimits) *ReplicaPlacementBook {
	return &ReplicaPlacementBook{
		limits:   limits,
		replicas: make(map[string]*replicaEntry),
		moves:    make(map[uint64]*MoveView),
	}
}

// ApplyLimits replaces the bounds of the book and reports them.
func (b *ReplicaPlacementBook) ApplyLimits(limits PlacementLimits) (PlacementLimits, error) {
	return PlacementLimits{}, errNotImplemented
}

// Limits returns the bounds the book runs with.
func (b *ReplicaPlacementBook) Limits() PlacementLimits {
	return PlacementLimits{}
}

// Open registers one replica generation.
func (b *ReplicaPlacementBook) Open(replicaID string, generation uint64, bytes int64) (ReplicaView, error) {
	return ReplicaView{}, errNotImplemented
}

// Attach adds one placement of a replica on a node.
func (b *ReplicaPlacementBook) Attach(replicaID, node string, weight int) (PlacementView, error) {
	return PlacementView{}, errNotImplemented
}

// Commit records one migration and moves the placement to the target node.
func (b *ReplicaPlacementBook) Commit(move uint64, replicaID, from, to string, weight int) (MoveView, error) {
	return MoveView{}, errNotImplemented
}

// Rollback undoes one committed migration and restores the source placement.
func (b *ReplicaPlacementBook) Rollback(move uint64) error {
	return errNotImplemented
}

// Move returns one committed migration.
func (b *ReplicaPlacementBook) Move(move uint64) (MoveView, bool) {
	return MoveView{}, false
}

// Moves lists the committed migrations of one replica.
func (b *ReplicaPlacementBook) Moves(replicaID string) []MoveView {
	return nil
}

// Pending reports the committed migrations of one replica that were not rolled
// back.
func (b *ReplicaPlacementBook) Pending(replicaID string) int {
	return 0
}

// Retire marks one replica as retired and writes its tombstone.
func (b *ReplicaPlacementBook) Retire(replicaID string) error {
	return errNotImplemented
}

// Retired reports whether one replica has been tombstoned.
func (b *ReplicaPlacementBook) Retired(replicaID string) bool {
	return false
}

// Replica returns the public view of one registered replica.
func (b *ReplicaPlacementBook) Replica(replicaID string) (ReplicaView, bool) {
	return ReplicaView{}, false
}

// ReplicaIDs lists the identifiers of active replicas.
func (b *ReplicaPlacementBook) ReplicaIDs() []string {
	return nil
}

// Placement returns one placement of a replica.
func (b *ReplicaPlacementBook) Placement(replicaID, node string) (PlacementView, bool) {
	return PlacementView{}, false
}

// Placements lists the placements of one replica.
func (b *ReplicaPlacementBook) Placements(replicaID string) []PlacementView {
	return nil
}

// PlacementCount reports how many nodes hold one replica.
func (b *ReplicaPlacementBook) PlacementCount(replicaID string) int {
	return 0
}

// PlacementNodes lists the nodes holding one replica.
func (b *ReplicaPlacementBook) PlacementNodes(replicaID string) []string {
	return nil
}

// Generation reports the current generation of one replica.
func (b *ReplicaPlacementBook) Generation(replicaID string) uint64 {
	return 0
}

// Tombstones lists the retired replica identifiers in retirement order.
func (b *ReplicaPlacementBook) Tombstones() []string {
	return nil
}

// Tombstone returns the tombstone record of one retired replica.
func (b *ReplicaPlacementBook) Tombstone(replicaID string) (ReplicaTombstone, bool) {
	return ReplicaTombstone{}, false
}

// PruneTombstones keeps the newest tombstone records and reports how many
// older records were discarded.
func (b *ReplicaPlacementBook) PruneTombstones(keep int) int {
	return 0
}

// CompactTombstones keeps the newest tombstone records and reports the bytes
// that the discarded records used to hold.
func (b *ReplicaPlacementBook) CompactTombstones(keep int) int64 {
	return 0
}

// ExportLedger writes the whole book into one opaque snapshot.
func (b *ReplicaPlacementBook) ExportLedger() (PlacementSnapshot, error) {
	return PlacementSnapshot{}, errNotImplemented
}

// LoadLedger replaces the whole book with one exported snapshot.
func (b *ReplicaPlacementBook) LoadLedger(snapshot PlacementSnapshot) error {
	return errNotImplemented
}

// Stats reports the counters of the book.
func (b *ReplicaPlacementBook) Stats() PlacementStats {
	return PlacementStats{}
}

// CachedBytes reports the bytes held by the current book state.
func (b *ReplicaPlacementBook) CachedBytes() int64 {
	return 0
}

// EncodedSize reports the byte length of the last exported snapshot.
func (b *ReplicaPlacementBook) EncodedSize() int {
	return 0
}
