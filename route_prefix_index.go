// Package task keeps the route prefix index of one network control plane.
package task

import (
	"errors"
	"sync"
)

// errNotImplemented marks behaviour that still has to be supplied.
var errNotImplemented = errors.New("not implemented")

// Errors reported by the route prefix index.
var (
	ErrInvalidArgument = errors.New("invalid argument")
	ErrTableExists     = errors.New("route table generation already registered")
	ErrTableNotFound   = errors.New("route table not found")
	ErrTableRetired    = errors.New("route table retired")
	ErrTableCap        = errors.New("route table capacity exhausted")
	ErrStaleGeneration = errors.New("stale generation")
	ErrPrefixNotFound  = errors.New("prefix not attached")
	ErrPrefixCap       = errors.New("prefix capacity exhausted")
	ErrRouteExists     = errors.New("route already active")
	ErrRouteNotFound   = errors.New("active route not found")
	ErrRouteBusy       = errors.New("route table still holds active routes")
	ErrTombstoneCap    = errors.New("tombstone capacity exhausted")
	ErrBadSnapshot     = errors.New("malformed route prefix snapshot")
)

// RouteLimits bounds one route prefix index.
type RouteLimits struct {
	MaxTables           int
	MaxPrefixesPerTable int
	MaxCost             int
	MaxPrefixBytes      int
	MaxTombstones       int
}

// TableView is the public view of one route table generation.
type TableView struct {
	ID         string
	Generation uint64
	Capacity   int
	Prefixes   int
	Active     int
	Retired    bool
}

// PrefixView is the public view of one indexed route prefix.
type PrefixView struct {
	Table      string
	Prefix     string
	NextHop    string
	Cost       int
	Depth      int
	Generation uint64
	Active     bool
}

// RouteTombstone records one retired route table.
type RouteTombstone struct {
	ID         string
	Generation uint64
	Prefixes   int
	Active     int
}

// RouteStats counts the activity of one route prefix index.
type RouteStats struct {
	Tables     int
	Retired    int
	Prefixes   int
	Active     int
	RolledBack int
	Rejected   int
	Tombstones int
	Compares   int64
}

// RouteSnapshot is an opaque export of a whole route prefix index.
type RouteSnapshot struct {
	payload []byte
}

// RoutePrefixIndex tracks route table generations and their prefixes.
type RoutePrefixIndex struct {
	limits     RouteLimits
	mu         sync.Mutex
	tables     map[string]*tableEntry
	tombstones []RouteTombstone
	encoded    int
	stats      RouteStats
}

// tableEntry is the private record of one route table generation.
type tableEntry struct {
	view     TableView
	prefixes map[string]PrefixView
}

// NewRoutePrefixIndex builds an empty index with the given bounds.
func NewRoutePrefixIndex(limits RouteLimits) *RoutePrefixIndex {
	return &RoutePrefixIndex{
		limits: limits,
		tables: make(map[string]*tableEntry),
	}
}

// ApplyLimits replaces the bounds of the index and reports them.
func (x *RoutePrefixIndex) ApplyLimits(limits RouteLimits) (RouteLimits, error) {
	return RouteLimits{}, errNotImplemented
}

// Limits returns the bounds the index runs with.
func (x *RoutePrefixIndex) Limits() RouteLimits {
	return RouteLimits{}
}

// Open registers one route table generation or rebuilds an older one.
func (x *RoutePrefixIndex) Open(tableID string, generation uint64, capacity int) (TableView, error) {
	return TableView{}, errNotImplemented
}

// Attach merges one prefix and its next hop into a route table.
func (x *RoutePrefixIndex) Attach(tableID, prefix, nextHop string) (PrefixView, error) {
	return PrefixView{}, errNotImplemented
}

// Commit activates one attached prefix as a route and records its cost.
func (x *RoutePrefixIndex) Commit(tableID, prefix string, cost int) (PrefixView, error) {
	return PrefixView{}, errNotImplemented
}

// Rollback deactivates one active route and keeps the prefix attached.
func (x *RoutePrefixIndex) Rollback(tableID, prefix string) error {
	return errNotImplemented
}

// Lookup returns the longest active prefix matching one address.
func (x *RoutePrefixIndex) Lookup(tableID, address string) (PrefixView, bool) {
	return PrefixView{}, false
}

// Table returns the public view of one route table generation.
func (x *RoutePrefixIndex) Table(tableID string) (TableView, bool) {
	return TableView{}, false
}

// TableIDs lists the identifiers of active route tables.
func (x *RoutePrefixIndex) TableIDs() []string {
	return nil
}

// Prefix returns one indexed prefix of a route table.
func (x *RoutePrefixIndex) Prefix(tableID, prefix string) (PrefixView, bool) {
	return PrefixView{}, false
}

// Prefixes lists the indexed prefixes of one route table.
func (x *RoutePrefixIndex) Prefixes(tableID string) []PrefixView {
	return nil
}

// Remaining reports the prefix slots still available to one route table.
func (x *RoutePrefixIndex) Remaining(tableID string) int {
	return 0
}

// Generation reports the current generation of one route table.
func (x *RoutePrefixIndex) Generation(tableID string) uint64 {
	return 0
}

// Retire marks one route table as retired and writes its tombstone.
func (x *RoutePrefixIndex) Retire(tableID string) error {
	return errNotImplemented
}

// Retired reports whether one route table has been tombstoned.
func (x *RoutePrefixIndex) Retired(tableID string) bool {
	return false
}

// Tombstones lists the retired route table identifiers in retirement order.
func (x *RoutePrefixIndex) Tombstones() []string {
	return nil
}

// Tombstone returns the tombstone record of one retired route table.
func (x *RoutePrefixIndex) Tombstone(tableID string) (RouteTombstone, bool) {
	return RouteTombstone{}, false
}

// PruneTombstones keeps the newest tombstone records and reports how many
// older records were discarded.
func (x *RoutePrefixIndex) PruneTombstones(keep int) int {
	return 0
}

// Stats reports the counters of the index.
func (x *RoutePrefixIndex) Stats() RouteStats {
	return RouteStats{}
}

// ExportLedger writes the whole index into one opaque snapshot.
func (x *RoutePrefixIndex) ExportLedger() (RouteSnapshot, error) {
	return RouteSnapshot{}, errNotImplemented
}

// LoadLedger replaces the whole index with one exported snapshot.
func (x *RoutePrefixIndex) LoadLedger(snapshot RouteSnapshot) error {
	return errNotImplemented
}

// CachedBytes reports the bytes held by the current index state.
func (x *RoutePrefixIndex) CachedBytes() int64 {
	return 0
}
