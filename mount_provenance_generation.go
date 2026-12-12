// Package task keeps the provenance index for security mount points.
package task

import (
	"errors"
	"sync"
)

// errNotImplemented marks behaviour that still has to be supplied.
var errNotImplemented = errors.New("not implemented")

// Errors reported by the mount provenance index.
var (
	ErrInvalidArgument    = errors.New("invalid argument")
	ErrMountExists        = errors.New("mount generation already registered")
	ErrMountNotFound      = errors.New("mount not found")
	ErrMountRetired       = errors.New("mount retired")
	ErrMountBusy          = errors.New("mount still holds pending transitions")
	ErrMountCap           = errors.New("mount capacity exhausted")
	ErrStaleGeneration    = errors.New("stale generation")
	ErrSourceExists       = errors.New("provenance source already attached")
	ErrSourceCap          = errors.New("provenance source capacity exhausted")
	ErrBytesExhausted     = errors.New("mount byte capacity exhausted")
	ErrTransitionExists   = errors.New("provenance transition already sealed")
	ErrTransitionNotFound = errors.New("provenance transition not found")
	ErrTransitionCap      = errors.New("pending transition capacity exhausted")
	ErrTransitionOrder    = errors.New("transition is not the newest one")
	ErrStaleVersion       = errors.New("stale provenance version")
	ErrTombstoneCap       = errors.New("tombstone capacity exhausted")
	ErrBadSnapshot        = errors.New("malformed mount snapshot")
)

// MountLimits bounds one mount provenance index.
type MountLimits struct {
	MaxMounts            int
	MaxSourcesPerMount   int
	MaxBytesPerMount     int
	MaxPendingTransition int
	MaxTombstones        int
}

// MountView is the public view of one mount generation.
type MountView struct {
	ID         string
	Generation uint64
	Version    uint64
	Capacity   int
	Used       int
	Sources    int
	Pending    int
	Retired    bool
}

// SourceView is the public view of one provenance source.
type SourceView struct {
	Mount      string
	Source     string
	Digest     string
	Bytes      int
	Generation uint64
}

// ProvenanceView is the public view of one sealed provenance transition.
type ProvenanceView struct {
	Mount        string
	Transition   uint64
	Version      uint64
	PriorVersion uint64
	Sources      int
	Bytes        int
	Generation   uint64
}

// MountTombstone records one unmounted mount point.
type MountTombstone struct {
	Mount       string
	Generation  uint64
	Version     uint64
	Sources     int
	Bytes       int
	Transitions int
}

// MountStats counts the activity of one mount provenance index.
type MountStats struct {
	Mounts      int
	Retired     int
	Sources     int
	Bytes       int
	Transitions int
	RolledBack  int
	Rejected    int
	Tombstones  int
	Compares    int64
}

// MountSnapshot is an opaque export of a whole mount index.
type MountSnapshot struct {
	payload []byte
}

// MountProvenanceIndex tracks mount generations, sources and provenance versions.
type MountProvenanceIndex struct {
	limits     MountLimits
	mu         sync.Mutex
	seq        uint64
	mounts     map[string]*mountEntry
	tombstones []MountTombstone
	encoded    int
	stats      MountStats
}

// mountEntry is the private record of one mount generation.
type mountEntry struct {
	view        MountView
	sources     map[string]SourceView
	transitions map[uint64]ProvenanceView
	newest      uint64
}

// NewMountProvenanceIndex builds an empty index with the given bounds.
func NewMountProvenanceIndex(limits MountLimits) *MountProvenanceIndex {
	return &MountProvenanceIndex{
		limits: limits,
		mounts: make(map[string]*mountEntry),
	}
}

// ApplyLimits replaces the bounds of the index and reports them.
func (i *MountProvenanceIndex) ApplyLimits(limits MountLimits) (MountLimits, error) {
	return MountLimits{}, errNotImplemented
}

// Limits returns the bounds the index runs with.
func (i *MountProvenanceIndex) Limits() MountLimits {
	return MountLimits{}
}

// Open registers one mount generation or switches to a newer one.
func (i *MountProvenanceIndex) Open(mount string, generation uint64, version uint64, capacity int) (MountView, error) {
	return MountView{}, errNotImplemented
}

// Attach attaches one provenance source and consumes its byte capacity.
func (i *MountProvenanceIndex) Attach(mount, source, digest string, bytes int) (SourceView, error) {
	return SourceView{}, errNotImplemented
}

// Commit seals one provenance transition and advances the mount version.
func (i *MountProvenanceIndex) Commit(mount string, generation uint64, transition uint64, version uint64) (ProvenanceView, error) {
	return ProvenanceView{}, errNotImplemented
}

// Rollback removes the newest provenance transition and rewinds the version.
func (i *MountProvenanceIndex) Rollback(mount string, transition uint64) error {
	return errNotImplemented
}

// Retire unmounts one mount point and writes its tombstone.
func (i *MountProvenanceIndex) Retire(mount string) error {
	return errNotImplemented
}

// ExportLedger writes the whole index into one opaque snapshot.
func (i *MountProvenanceIndex) ExportLedger() (MountSnapshot, error) {
	return MountSnapshot{}, errNotImplemented
}

// LoadLedger replaces the whole index with one exported snapshot.
func (i *MountProvenanceIndex) LoadLedger(snapshot MountSnapshot) error {
	return errNotImplemented
}

// Mount returns the public view of one mount generation.
func (i *MountProvenanceIndex) Mount(mount string) (MountView, bool) {
	return MountView{}, false
}

// MountIDs lists the identifiers of active mount points.
func (i *MountProvenanceIndex) MountIDs() []string {
	return nil
}

// Stats reports the counters of the index.
func (i *MountProvenanceIndex) Stats() MountStats {
	return MountStats{}
}
