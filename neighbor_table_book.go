// Package task keeps the neighbor table book of a routed network.
package task

import (
	"errors"
	"sync"
)

// errNotImplemented marks behaviour that still has to be supplied.
var errNotImplemented = errors.New("not implemented")

// Errors reported by the neighbor table book.
var (
	ErrInvalidArgument  = errors.New("invalid argument")
	ErrTableExists      = errors.New("table generation already registered")
	ErrTableNotFound    = errors.New("neighbor table not found")
	ErrTableRetired     = errors.New("neighbor table retired")
	ErrTableCap         = errors.New("neighbor table capacity exhausted")
	ErrTableBusy        = errors.New("neighbor table still holds live versions")
	ErrStaleGeneration  = errors.New("stale table generation")
	ErrNeighborExists   = errors.New("neighbor already attached")
	ErrNeighborNotFound = errors.New("neighbor not found")
	ErrNeighborCap      = errors.New("neighbor capacity exhausted")
	ErrStaleVersion     = errors.New("stale reachability version")
	ErrVersionZero      = errors.New("reachability version already zero")
	ErrVersionCap       = errors.New("reachability version exhausted")
	ErrLinkCost         = errors.New("link cost out of range")
	ErrTombstoneCap     = errors.New("tombstone capacity exhausted")
	ErrBadSnapshot      = errors.New("malformed neighbor snapshot")
)

// NeighborLimits bounds one neighbor table book.
type NeighborLimits struct {
	MaxTables            int
	MaxNeighborsPerTable int
	MaxLinkCost          int
	MaxVersion           uint64
	MaxTombstones        int
}

// TableView is the public view of one neighbor table generation.
type TableView struct {
	ID         string
	Generation uint64
	Neighbors  int
	Versions   uint64
	Retired    bool
}

// NeighborView is the public view of one neighbor of a table generation.
type NeighborView struct {
	Table      string
	Peer       string
	Generation uint64
	Cost       int
	Version    uint64
}

// NeighborTombstone records one retired table generation.
type NeighborTombstone struct {
	ID         string
	Generation uint64
	Neighbors  int
	Versions   uint64
}

// NeighborStats counts the activity of one neighbor table book.
type NeighborStats struct {
	Tables     int
	Retired    int
	Neighbors  int
	Versions   uint64
	RolledBack int
	Rejected   int
	Tombstones int
	Compares   int64
}

// NeighborSnapshot is an opaque export of a whole neighbor table book.
type NeighborSnapshot struct {
	payload []byte
}

// NeighborTableBook tracks tables, their neighbors and reachability versions.
type NeighborTableBook struct {
	limits     NeighborLimits
	mu         sync.Mutex
	seq        uint64
	tables     map[string]*tableEntry
	tombstones []NeighborTombstone
	encoded    int
	stats      NeighborStats
}

// tableEntry is the private record of one neighbor table generation.
type tableEntry struct {
	view      TableView
	neighbors map[string]NeighborView
}

// NewNeighborTableBook builds an empty book with the given bounds.
func NewNeighborTableBook(limits NeighborLimits) *NeighborTableBook {
	return &NeighborTableBook{
		limits: limits,
		tables: make(map[string]*tableEntry),
	}
}

// ApplyLimits replaces the bounds of the book and reports them.
func (b *NeighborTableBook) ApplyLimits(limits NeighborLimits) (NeighborLimits, error) {
	return NeighborLimits{}, errNotImplemented
}

// Limits returns the bounds the book runs with.
func (b *NeighborTableBook) Limits() NeighborLimits {
	return NeighborLimits{}
}

// Attach registers one neighbor on a table with its link cost.
func (b *NeighborTableBook) Attach(tableID, peer string, cost int) (NeighborView, error) {
	return NeighborView{}, errNotImplemented
}

// Commit advances the reachability version of one neighbor from the given
// version.
func (b *NeighborTableBook) Commit(tableID, peer string, fromVersion uint64) (NeighborView, error) {
	return NeighborView{}, errNotImplemented
}

// Rollback rewinds the newest reachability version of one neighbor.
func (b *NeighborTableBook) Rollback(tableID, peer string) error {
	return errNotImplemented
}

// Table returns the public view of one neighbor table generation.
func (b *NeighborTableBook) Table(tableID string) (TableView, bool) {
	return TableView{}, false
}

// TableIDs lists the identifiers of active neighbor tables.
func (b *NeighborTableBook) TableIDs() []string {
	return nil
}

// Neighbors lists the neighbors of one table generation.
func (b *NeighborTableBook) Neighbors(tableID string) []NeighborView {
	return nil
}

// Neighbor returns one neighbor of a table generation.
func (b *NeighborTableBook) Neighbor(tableID, peer string) (NeighborView, bool) {
	return NeighborView{}, false
}

// NeighborVersion reports the reachability version of one neighbor.
func (b *NeighborTableBook) NeighborVersion(tableID, peer string) uint64 {
	return 0
}

// TableCount reports the number of active neighbor tables.
func (b *NeighborTableBook) TableCount() int {
	return 0
}

// NeighborCount reports the number of neighbors of one table.
func (b *NeighborTableBook) NeighborCount(tableID string) int {
	return 0
}

// Stats reports the counters of the book.
func (b *NeighborTableBook) Stats() NeighborStats {
	return NeighborStats{}
}
