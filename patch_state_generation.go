// Package task keeps the patch state generations of one patch book.
package task

import (
	"errors"
	"sync"
)

// errNotImplemented marks behaviour that still has to be supplied.
var errNotImplemented = errors.New("not implemented")

// Errors reported by the patch state book.
var (
	ErrInvalidArgument = errors.New("invalid argument")
	ErrPatchExists     = errors.New("patch already registered")
	ErrPatchNotFound   = errors.New("patch not found")
	ErrPatchRetired    = errors.New("patch retired")
	ErrPatchCap        = errors.New("patch capacity exhausted")
	ErrStaleGeneration = errors.New("stale generation")
	ErrTargetExists    = errors.New("target already attached")
	ErrTargetMissing   = errors.New("target not found")
	ErrTargetCap       = errors.New("target capacity exhausted")
	ErrBatchExists     = errors.New("state batch already pushed")
	ErrBatchNotFound   = errors.New("state batch not found")
	ErrBatchCap        = errors.New("outstanding state capacity exhausted")
	ErrBatchTooLarge   = errors.New("state batch exceeds the target limit")
	ErrStateBusy       = errors.New("patch still holds pushed states")
	ErrTombstoneCap    = errors.New("tombstone capacity exhausted")
	ErrBadSnapshot     = errors.New("malformed patch snapshot")
)

// PatchLimits bounds one patch state book.
type PatchLimits struct {
	MaxPatches          int
	MaxTargetsPerPatch  int
	MaxBatchTargets     int
	MaxOutstandingBatch int
	MaxTombstones       int
}

// PatchView is the public view of one patch generation.
type PatchView struct {
	ID         string
	Generation uint64
	Targets    int
	Version    uint64
	Pushed     int
	Retired    bool
}

// TargetView is the public view of one host attached to a patch.
type TargetView struct {
	Patch      string
	Host       string
	Weight     int
	Generation uint64
}

// StateView is the public view of one pushed state batch.
type StateView struct {
	Patch      string
	Host       string
	Batch      uint64
	Version    uint64
	Generation uint64
}

// PatchTombstone records one retired patch.
type PatchTombstone struct {
	ID         string
	Generation uint64
	Version    uint64
	Targets    int
	States     int
}

// PatchStats counts the activity of one patch state book.
type PatchStats struct {
	Patches    int
	Retired    int
	Targets    int
	Pushed     int
	States     int
	RolledBack int
	Rejected   int
	Tombstones int
	Compares   int64
}

// PatchSnapshot is an opaque export of a whole patch state book.
type PatchSnapshot struct {
	payload []byte
}

// PatchStateBook tracks patches, target hosts and state versions.
type PatchStateBook struct {
	limits     PatchLimits
	mu         sync.Mutex
	seq        uint64
	patches    map[string]*patchEntry
	tombstones []PatchTombstone
	encoded    int
	stats      PatchStats
}

// patchEntry is the private record of one patch generation.
type patchEntry struct {
	view    PatchView
	targets map[string]TargetView
	states  map[uint64]StateView
}

// NewPatchStateBook builds an empty book with the given bounds.
func NewPatchStateBook(limits PatchLimits) *PatchStateBook {
	return &PatchStateBook{
		limits:  limits,
		patches: make(map[string]*patchEntry),
	}
}

// ApplyLimits replaces the bounds of the book and reports them.
func (b *PatchStateBook) ApplyLimits(limits PatchLimits) (PatchLimits, error) {
	return PatchLimits{}, errNotImplemented
}

// Limits returns the bounds the book runs with.
func (b *PatchStateBook) Limits() PatchLimits {
	return PatchLimits{}
}

// Open registers one patch generation and reports its view.
func (b *PatchStateBook) Open(patchID string, generation uint64, targets int) (PatchView, error) {
	return PatchView{}, errNotImplemented
}

// Attach registers one host under a patch.
func (b *PatchStateBook) Attach(patchID, host string, weight int) (TargetView, error) {
	return TargetView{}, errNotImplemented
}

// Commit pushes one state batch and advances the patch version.
func (b *PatchStateBook) Commit(patchID, host string, batch uint64) (StateView, error) {
	return StateView{}, errNotImplemented
}

// Rollback discards one state batch and returns the previous version.
func (b *PatchStateBook) Rollback(patchID string, batch uint64) error {
	return errNotImplemented
}

// Patch returns the public view of one patch generation.
func (b *PatchStateBook) Patch(patchID string) (PatchView, bool) {
	return PatchView{}, false
}

// PatchIDs lists the identifiers of active patches.
func (b *PatchStateBook) PatchIDs() []string {
	return nil
}

// Target returns one host attached to a patch.
func (b *PatchStateBook) Target(patchID, host string) (TargetView, bool) {
	return TargetView{}, false
}

// Targets lists the hosts attached to one patch generation.
func (b *PatchStateBook) Targets(patchID string) []TargetView {
	return nil
}

// Stats reports the counters of the book.
func (b *PatchStateBook) Stats() PatchStats {
	return PatchStats{}
}

// ExportLedger writes the whole book into one opaque snapshot.
func (b *PatchStateBook) ExportLedger() (PatchSnapshot, error) {
	return PatchSnapshot{}, errNotImplemented
}

// LoadLedger replaces the whole book with one exported snapshot.
func (b *PatchStateBook) LoadLedger(snapshot PatchSnapshot) error {
	return errNotImplemented
}
