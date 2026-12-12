// Package task keeps the volume ledger of one storage fleet.
package task

import (
	"errors"
	"sync"
)

// errNotImplemented marks behaviour that still has to be supplied.
var errNotImplemented = errors.New("not implemented")

// Errors reported by the volume ledger.
var (
	ErrInvalidArgument    = errors.New("invalid argument")
	ErrVolumeExists       = errors.New("volume generation already registered")
	ErrVolumeNotFound     = errors.New("volume not found")
	ErrVolumeReadOnly     = errors.New("volume is read only")
	ErrVolumeCap          = errors.New("volume capacity exhausted")
	ErrStaleGeneration    = errors.New("stale generation")
	ErrVolumeBusy         = errors.New("volume still holds allocations")
	ErrMountExists        = errors.New("mount already attached")
	ErrMountNotFound      = errors.New("mount not found")
	ErrMountCap           = errors.New("mount capacity exhausted")
	ErrAllocationExists   = errors.New("allocation already committed")
	ErrAllocationNotFound = errors.New("allocation not found")
	ErrAllocationCap      = errors.New("allocation capacity exhausted")
	ErrAllocationTooLarge = errors.New("allocation exceeds the size limit")
	ErrCapacityExhausted  = errors.New("volume byte capacity exhausted")
	ErrTombstoneCap       = errors.New("tombstone capacity exhausted")
	ErrBadSnapshot        = errors.New("malformed volume snapshot")
)

// VolumeLimits bounds one volume ledger.
type VolumeLimits struct {
	MaxVolumes              int
	MaxMountsPerVolume      int
	MaxAllocationsPerVolume int
	MaxAllocationBytes      int64
	MaxCapacityPerVolume    int64
	MaxTombstones           int
}

// VolumeView is the public view of one volume generation.
type VolumeView struct {
	ID          string
	Generation  uint64
	Capacity    int64
	Used        int64
	Mounts      int
	Allocations int
	ReadOnly    bool
}

// MountView is the public view of one mount attached to a volume.
type MountView struct {
	Volume     string
	Mount      string
	Kind       string
	Priority   int
	Generation uint64
}

// AllocationView is the public view of one committed byte allocation.
type AllocationView struct {
	Volume     string
	Key        string
	Bytes      int64
	Generation uint64
}

// VolumeTombstone records one volume frozen as read only.
type VolumeTombstone struct {
	ID          string
	Generation  uint64
	Capacity    int64
	Used        int64
	Mounts      int
	Allocations int
}

// VolumeStats counts the activity of one volume ledger.
type VolumeStats struct {
	Volumes     int
	ReadOnly    int
	Mounts      int
	Allocations int
	Used        int64
	Committed   int
	RolledBack  int
	Rejected    int
	Tombstones  int
	Compares    int64
}

// VolumeSnapshot is an opaque export of a whole volume ledger.
type VolumeSnapshot struct {
	payload []byte
}

// VolumeLedger tracks volumes, their mounts and committed allocations.
type VolumeLedger struct {
	limits     VolumeLimits
	mu         sync.Mutex
	seq        uint64
	volumes    map[string]*volumeEntry
	tombstones []VolumeTombstone
	encoded    int
	stats      VolumeStats
}

// volumeEntry is the private record of one volume generation.
type volumeEntry struct {
	view        VolumeView
	mounts      map[string]MountView
	allocations map[string]AllocationView
}

// NewVolumeLedger builds an empty ledger with the given bounds.
func NewVolumeLedger(limits VolumeLimits) *VolumeLedger {
	return &VolumeLedger{
		limits:  limits,
		volumes: make(map[string]*volumeEntry),
	}
}

// ApplyLimits replaces the bounds of the ledger and reports them.
func (l *VolumeLedger) ApplyLimits(limits VolumeLimits) (VolumeLimits, error) {
	return VolumeLimits{}, errNotImplemented
}

// Limits returns the bounds the ledger runs with.
func (l *VolumeLedger) Limits() VolumeLimits {
	return VolumeLimits{}
}

// Open registers one volume generation and reports its view.
func (l *VolumeLedger) Open(volumeID string, generation uint64, capacity int64) (VolumeView, error) {
	return VolumeView{}, errNotImplemented
}

// Attach registers one mount on a volume generation.
func (l *VolumeLedger) Attach(volumeID, mount, kind string, priority int) (MountView, error) {
	return MountView{}, errNotImplemented
}

// Commit reserves one byte allocation on a volume and charges its capacity.
func (l *VolumeLedger) Commit(volumeID, key string, bytes int64) (AllocationView, error) {
	return AllocationView{}, errNotImplemented
}

// Rollback discards one committed allocation and returns its bytes.
func (l *VolumeLedger) Rollback(volumeID, key string) error {
	return errNotImplemented
}

// Volume returns the public view of one volume generation.
func (l *VolumeLedger) Volume(volumeID string) (VolumeView, bool) {
	return VolumeView{}, false
}

// VolumeIDs lists the identifiers of active volumes.
func (l *VolumeLedger) VolumeIDs() []string {
	return nil
}

// Mounts lists the mounts attached to one volume.
func (l *VolumeLedger) Mounts(volumeID string) []MountView {
	return nil
}

// Mount returns one mount attached to a volume.
func (l *VolumeLedger) Mount(volumeID, mount string) (MountView, bool) {
	return MountView{}, false
}

// Used reports the bytes currently held by committed allocations.
func (l *VolumeLedger) Used(volumeID string) int64 {
	return 0
}

// Remaining reports the byte capacity still available to one volume.
func (l *VolumeLedger) Remaining(volumeID string) int64 {
	return 0
}

// Allocation returns one committed allocation of a volume.
func (l *VolumeLedger) Allocation(volumeID, key string) (AllocationView, bool) {
	return AllocationView{}, false
}

// Allocations lists the committed allocations of one volume generation.
func (l *VolumeLedger) Allocations(volumeID string) []AllocationView {
	return nil
}

// Stats reports the counters of the ledger.
func (l *VolumeLedger) Stats() VolumeStats {
	return VolumeStats{}
}

// ExportLedger writes the whole ledger into one opaque snapshot.
func (l *VolumeLedger) ExportLedger() (VolumeSnapshot, error) {
	return VolumeSnapshot{}, errNotImplemented
}

// LoadLedger replaces the whole ledger with one exported snapshot.
func (l *VolumeLedger) LoadLedger(snapshot VolumeSnapshot) error {
	return errNotImplemented
}

// CachedBytes reports the bytes held by the current ledger state.
func (l *VolumeLedger) CachedBytes() int64 {
	return 0
}

// EncodedSize reports the byte length of the last exported snapshot.
func (l *VolumeLedger) EncodedSize() int {
	return 0
}
