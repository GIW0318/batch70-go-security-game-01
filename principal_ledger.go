// Package task keeps the principal ledger of one identity service.
package task

import (
	"errors"
	"sync"
)

// errNotImplemented marks behaviour that still has to be supplied.
var errNotImplemented = errors.New("not implemented")

// Errors reported by the principal ledger.
var (
	ErrInvalidArgument    = errors.New("invalid argument")
	ErrPrincipalExists    = errors.New("principal generation already registered")
	ErrPrincipalNotFound  = errors.New("principal not found")
	ErrPrincipalRetired   = errors.New("principal retired")
	ErrPrincipalCap       = errors.New("principal capacity exhausted")
	ErrPrincipalBusy      = errors.New("principal still holds sealed grants")
	ErrStaleGeneration    = errors.New("stale generation")
	ErrAttributeExists    = errors.New("attribute already attached")
	ErrAttributeNotFound  = errors.New("attribute not found")
	ErrAttributeCap       = errors.New("attribute capacity exhausted")
	ErrAttributeCommitted = errors.New("attribute already sealed")
	ErrQuotaExhausted     = errors.New("attribute quota exhausted")
	ErrBatchExists        = errors.New("grant batch already sealed")
	ErrBatchNotFound      = errors.New("grant batch not found")
	ErrBatchCap           = errors.New("outstanding grant capacity exhausted")
	ErrBatchTooLarge      = errors.New("grant batch size exceeds the limit")
	ErrTombstoneCap       = errors.New("tombstone capacity exhausted")
	ErrBadSnapshot        = errors.New("malformed principal snapshot")
)

// PrincipalLimits bounds one principal ledger.
type PrincipalLimits struct {
	MaxPrincipals             int
	MaxAttributesPerPrincipal int
	MaxCapacityPerPrincipal   int
	MaxBatchSize              int
	MaxOutstandingBatch       int
	MaxTombstones             int
}

// PrincipalView is the public view of one principal generation.
type PrincipalView struct {
	ID         string
	Generation uint64
	Capacity   int
	Used       int
	Attributes int
	Retired    bool
}

// AttributeView is the public view of one attribute attached to a principal.
type AttributeView struct {
	Principal  string
	Attribute  string
	Weight     int
	Generation uint64
}

// GrantView is the public view of one sealed attribute grant batch.
type GrantView struct {
	Principal  string
	Attribute  string
	Batch      uint64
	Count      int
	Cost       int
	Generation uint64
}

// PrincipalTombstone records one retired principal.
type PrincipalTombstone struct {
	ID         string
	Generation uint64
	Attributes int
	Used       int
	Batches    int
}

// PrincipalStats counts the activity of one principal ledger.
type PrincipalStats struct {
	Principals int
	Retired    int
	Attributes int
	Used       int
	Sealed     int
	RolledBack int
	Rejected   int
	Tombstones int
	Compares   int64
}

// PrincipalSnapshot is an opaque export of a whole principal ledger.
type PrincipalSnapshot struct {
	payload []byte
}

// PrincipalLedger tracks principal capacity, attribute weights and sealed
// grant batches.
type PrincipalLedger struct {
	limits     PrincipalLimits
	mu         sync.Mutex
	principals map[string]*principalEntry
	tombstones []PrincipalTombstone
	encoded    int
	stats      PrincipalStats
}

// principalEntry is the private record of one principal generation.
type principalEntry struct {
	view       PrincipalView
	attributes map[string]AttributeView
	grants     map[uint64]GrantView
	sealed     int
}

// NewPrincipalLedger builds an empty ledger with the given bounds.
func NewPrincipalLedger(limits PrincipalLimits) *PrincipalLedger {
	return &PrincipalLedger{
		limits:     limits,
		principals: make(map[string]*principalEntry),
	}
}

// ApplyLimits replaces the bounds of the ledger and reports them.
func (l *PrincipalLedger) ApplyLimits(limits PrincipalLimits) (PrincipalLimits, error) {
	return PrincipalLimits{}, errNotImplemented
}

// Limits returns the bounds the ledger runs with.
func (l *PrincipalLedger) Limits() PrincipalLimits {
	return PrincipalLimits{}
}

// Open registers one principal generation.
func (l *PrincipalLedger) Open(principal string, generation uint64, capacity int) (PrincipalView, error) {
	return PrincipalView{}, errNotImplemented
}

// Attach registers one attribute with a weight on a principal.
func (l *PrincipalLedger) Attach(principal, attribute string, weight int) (AttributeView, error) {
	return AttributeView{}, errNotImplemented
}

// Commit seals one grant batch and consumes its attribute quota.
func (l *PrincipalLedger) Commit(principal, attribute string, batch uint64, count int) (GrantView, error) {
	return GrantView{}, errNotImplemented
}

// Rollback removes one sealed grant batch and returns its quota.
func (l *PrincipalLedger) Rollback(principal string, batch uint64) error {
	return errNotImplemented
}

// Principal returns the public view of one principal generation.
func (l *PrincipalLedger) Principal(principal string) (PrincipalView, bool) {
	return PrincipalView{}, false
}

// PrincipalIDs lists the identifiers of active principals.
func (l *PrincipalLedger) PrincipalIDs() []string {
	return nil
}

// Attribute returns one attribute attached to a principal.
func (l *PrincipalLedger) Attribute(principal, attribute string) (AttributeView, bool) {
	return AttributeView{}, false
}

// Attributes lists the attributes attached to one principal.
func (l *PrincipalLedger) Attributes(principal string) []AttributeView {
	return nil
}

// Outstanding reports the number of sealed grant batches of one principal.
func (l *PrincipalLedger) Outstanding(principal string) int {
	return 0
}

// Stats reports the counters of the ledger.
func (l *PrincipalLedger) Stats() PrincipalStats {
	return PrincipalStats{}
}

// ExportLedger writes the whole ledger into one opaque snapshot.
func (l *PrincipalLedger) ExportLedger() (PrincipalSnapshot, error) {
	return PrincipalSnapshot{}, errNotImplemented
}

// LoadLedger replaces the whole ledger with one exported snapshot.
func (l *PrincipalLedger) LoadLedger(snapshot PrincipalSnapshot) error {
	return errNotImplemented
}

// CachedBytes reports the bytes held by the current ledger state.
func (l *PrincipalLedger) CachedBytes() int64 {
	return 0
}

// EncodedSize reports the byte length of the last exported snapshot.
func (l *PrincipalLedger) EncodedSize() int {
	return 0
}
