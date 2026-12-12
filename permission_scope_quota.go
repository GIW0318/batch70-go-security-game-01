// Package task keeps the permission scope ledger of one authorization service.
package task

import (
	"errors"
	"sync"
)

// errNotImplemented marks behaviour that still has to be supplied.
var errNotImplemented = errors.New("not implemented")

// Errors reported by the permission scope ledger.
var (
	ErrInvalidArgument    = errors.New("invalid argument")
	ErrScopeExists        = errors.New("scope generation already registered")
	ErrScopeNotFound      = errors.New("scope not found")
	ErrScopeRetired       = errors.New("scope retired")
	ErrScopeCap           = errors.New("scope capacity exhausted")
	ErrStaleGeneration    = errors.New("stale generation")
	ErrPermissionExists   = errors.New("permission already attached")
	ErrPermissionNotFound = errors.New("permission not attached")
	ErrPermissionCap      = errors.New("permission capacity exhausted")
	ErrQuotaExhausted     = errors.New("grant quota exhausted")
	ErrGrantExists        = errors.New("grant batch already sealed")
	ErrGrantNotFound      = errors.New("grant batch not found")
	ErrBatchCap           = errors.New("outstanding grant batch capacity exhausted")
	ErrBatchTooLarge      = errors.New("grant batch size exceeds the limit")
	ErrScopeBusy          = errors.New("scope still holds sealed grant batches")
	ErrTombstoneCap       = errors.New("tombstone capacity exhausted")
	ErrBadSnapshot        = errors.New("malformed permission snapshot")
)

// ScopeLimits bounds one permission scope ledger.
type ScopeLimits struct {
	MaxScopes              int
	MaxPermissionsPerScope int
	MaxQuotaPerScope       int
	MaxBatchSize           int
	MaxOutstandingBatch    int
	MaxTombstones          int
}

// ScopeView is the public view of one permission scope generation.
type ScopeView struct {
	ID          string
	Generation  uint64
	Capacity    int
	Used        int
	Permissions int
	Retired     bool
}

// PermissionView is the public view of one attached permission.
type PermissionView struct {
	Scope      string
	Permission string
	Weight     int
	Generation uint64
}

// GrantView is the public view of one sealed grant batch.
type GrantView struct {
	Scope      string
	Permission string
	Batch      uint64
	Count      int
	Cost       int
	Generation uint64
}

// ScopeTombstone records one retired permission scope.
type ScopeTombstone struct {
	ID         string
	Generation uint64
	Grants     int
	Used       int
}

// ScopeStats counts the activity of one permission scope ledger.
type ScopeStats struct {
	Scopes      int
	Retired     int
	Permissions int
	Used        int
	Sealed      int
	RolledBack  int
	Rejected    int
	Tombstones  int
	Compares    int64
}

// ScopeSnapshot is an opaque export of a whole permission scope ledger.
type ScopeSnapshot struct {
	payload []byte
}

// PermissionScopeLedger tracks permission scopes, permissions and grant batches.
type PermissionScopeLedger struct {
	limits     ScopeLimits
	mu         sync.Mutex
	seq        uint64
	scopes     map[string]*scopeEntry
	tombstones []ScopeTombstone
	encoded    int
	stats      ScopeStats
}

// scopeEntry is the private record of one permission scope generation.
type scopeEntry struct {
	view        ScopeView
	permissions map[string]PermissionView
	grants      map[uint64]GrantView
	sealed      int
}

// NewPermissionScopeLedger builds an empty ledger with the given bounds.
func NewPermissionScopeLedger(limits ScopeLimits) *PermissionScopeLedger {
	return &PermissionScopeLedger{
		limits: limits,
		scopes: make(map[string]*scopeEntry),
	}
}

// ApplyLimits replaces the bounds of the ledger and reports them.
func (l *PermissionScopeLedger) ApplyLimits(limits ScopeLimits) (ScopeLimits, error) {
	return ScopeLimits{}, errNotImplemented
}

// Limits returns the bounds the ledger runs with.
func (l *PermissionScopeLedger) Limits() ScopeLimits {
	return ScopeLimits{}
}

// Open registers one permission scope generation or switches to a newer one.
func (l *PermissionScopeLedger) Open(scopeID string, generation uint64, quota int) (ScopeView, error) {
	return ScopeView{}, errNotImplemented
}

// Commit seals one grant batch and deducts its weight from the scope quota.
func (l *PermissionScopeLedger) Commit(scopeID, permission string, batch uint64, count int) (GrantView, error) {
	return GrantView{}, errNotImplemented
}

// Rollback removes one sealed grant batch and returns its quota.
func (l *PermissionScopeLedger) Rollback(scopeID string, batch uint64) error {
	return errNotImplemented
}

// Retire marks one permission scope as retired and writes its tombstone.
func (l *PermissionScopeLedger) Retire(scopeID string) error {
	return errNotImplemented
}

// Scope returns the public view of one permission scope generation.
func (l *PermissionScopeLedger) Scope(scopeID string) (ScopeView, bool) {
	return ScopeView{}, false
}

// ScopeIDs lists the identifiers of active permission scopes.
func (l *PermissionScopeLedger) ScopeIDs() []string {
	return nil
}

// Stats reports the counters of the ledger.
func (l *PermissionScopeLedger) Stats() ScopeStats {
	return ScopeStats{}
}
