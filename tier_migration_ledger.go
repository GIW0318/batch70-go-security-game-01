// Package task keeps the tier migration ledger of one storage pool.
package task

import (
	"errors"
	"sync"
)

// errNotImplemented marks behaviour that still has to be supplied.
var errNotImplemented = errors.New("not implemented")

// Errors reported by the tier migration ledger.
var (
	ErrInvalidArgument   = errors.New("invalid argument")
	ErrTierExists        = errors.New("tier already registered")
	ErrTierNotFound      = errors.New("tier not found")
	ErrTierCap           = errors.New("tier capacity exhausted")
	ErrTierBusy          = errors.New("tier still holds objects")
	ErrStaleGeneration   = errors.New("stale generation")
	ErrObjectExists      = errors.New("object already registered")
	ErrObjectNotFound    = errors.New("object not found")
	ErrObjectRetired     = errors.New("object retired")
	ErrObjectCap         = errors.New("tier object capacity exhausted")
	ErrTierQuota         = errors.New("tier byte quota exhausted")
	ErrStaleMigration    = errors.New("stale migration sequence")
	ErrMigrationExists   = errors.New("migration sequence already recorded")
	ErrMigrationNotFound = errors.New("migration sequence not found")
	ErrMigrationRolled   = errors.New("migration already rolled back")
	ErrSameTier          = errors.New("object already resides in the target tier")
	ErrMoveCap           = errors.New("object migration capacity exhausted")
	ErrTombstoneCap      = errors.New("tombstone capacity exhausted")
	ErrBadSnapshot       = errors.New("malformed migration snapshot")
)

// MigrationLimits bounds one tier migration ledger.
type MigrationLimits struct {
	MaxTiers          int
	MaxObjectsPerTier int
	MaxBytesPerTier   int
	MaxMovesPerObject int
	MaxTombstones     int
}

// TierView is the public view of one storage tier.
type TierView struct {
	ID         string
	Generation uint64
	Capacity   int
	Bytes      int
	Objects    int
}

// ObjectView is the public view of one migrated object.
type ObjectView struct {
	ID      string
	Tier    string
	Bytes   int
	Moves   int
	Retired bool
}

// MigrationView is the public view of one committed migration.
type MigrationView struct {
	Object     string
	Seq        uint64
	From       string
	To         string
	Bytes      int
	Generation uint64
	Rolled     bool
}

// ObjectTombstone records one retired object.
type ObjectTombstone struct {
	ID    string
	Tier  string
	Bytes int
	Moves int
}

// LedgerStats counts the activity of one tier migration ledger.
type LedgerStats struct {
	Tiers      int
	Objects    int
	Moves      int
	Bytes      int
	RolledBack int
	Rejected   int
	Tombstones int
	Compares   int64
}

// LedgerSnapshot is an opaque export of a whole tier migration ledger.
type LedgerSnapshot struct {
	payload []byte
}

// TierMigrationLedger tracks tiers, resident objects and migration records.
type TierMigrationLedger struct {
	limits     MigrationLimits
	mu         sync.Mutex
	seq        uint64
	tiers      map[string]*tierEntry
	objects    map[string]*objectEntry
	tombstones []ObjectTombstone
	encoded    int
	stats      LedgerStats
}

// tierEntry is the private record of one storage tier.
type tierEntry struct {
	view    TierView
	objects map[string]struct{}
}

// objectEntry is the private record of one object and its migration trace.
type objectEntry struct {
	view       ObjectView
	migrations []MigrationView
}

// NewTierMigrationLedger builds an empty ledger with the given bounds.
func NewTierMigrationLedger(limits MigrationLimits) *TierMigrationLedger {
	return &TierMigrationLedger{
		limits:  limits,
		tiers:   make(map[string]*tierEntry),
		objects: make(map[string]*objectEntry),
	}
}

// ApplyLimits replaces the bounds of the ledger and reports them.
func (l *TierMigrationLedger) ApplyLimits(limits MigrationLimits) (MigrationLimits, error) {
	return MigrationLimits{}, errNotImplemented
}

// Limits returns the bounds the ledger runs with.
func (l *TierMigrationLedger) Limits() MigrationLimits {
	return MigrationLimits{}
}

// Open registers one tier generation or re-provisions an empty tier.
func (l *TierMigrationLedger) Open(tierID string, generation uint64, capacity int) (TierView, error) {
	return TierView{}, errNotImplemented
}

// Attach registers one object in its initial tier.
func (l *TierMigrationLedger) Attach(objectID, tierID string, bytes int) (ObjectView, error) {
	return ObjectView{}, errNotImplemented
}

// Commit records one migration of an object into the target tier.
func (l *TierMigrationLedger) Commit(objectID, tierID string, seq uint64) (MigrationView, error) {
	return MigrationView{}, errNotImplemented
}

// Rollback reverses the latest migration of one object.
func (l *TierMigrationLedger) Rollback(objectID string, seq uint64) error {
	return errNotImplemented
}

// Tier returns the public view of one tier.
func (l *TierMigrationLedger) Tier(tierID string) (TierView, bool) {
	return TierView{}, false
}

// TierIDs lists the identifiers of active tiers.
func (l *TierMigrationLedger) TierIDs() []string {
	return nil
}

// Object returns the public view of one object.
func (l *TierMigrationLedger) Object(objectID string) (ObjectView, bool) {
	return ObjectView{}, false
}

// ObjectIDs lists the identifiers of the objects resident in one tier.
func (l *TierMigrationLedger) ObjectIDs(tierID string) []string {
	return nil
}

// Remaining reports the byte quota still available to one tier.
func (l *TierMigrationLedger) Remaining(tierID string) int {
	return 0
}

// Migrations lists the migration records of one object in sequence order.
func (l *TierMigrationLedger) Migrations(objectID string) []MigrationView {
	return nil
}

// Migration returns one migration record of an object.
func (l *TierMigrationLedger) Migration(objectID string, seq uint64) (MigrationView, bool) {
	return MigrationView{}, false
}

// MigrationCount reports how many migration records one object carries.
func (l *TierMigrationLedger) MigrationCount(objectID string) int {
	return 0
}
