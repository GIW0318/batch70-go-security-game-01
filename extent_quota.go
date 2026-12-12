// Package task keeps the extent allocation quota book of one storage pool.
package task

import (
	"errors"
	"sync"
)

// errNotImplemented marks behaviour that still has to be supplied.
var errNotImplemented = errors.New("not implemented")

// Errors reported by the extent quota book.
var (
	ErrInvalidArgument = errors.New("invalid argument")
	ErrVolumeExists    = errors.New("volume already registered")
	ErrVolumeNotFound  = errors.New("volume not found")
	ErrVolumeRetired   = errors.New("volume retired")
	ErrVolumeCap       = errors.New("volume capacity exhausted")
	ErrStaleGeneration = errors.New("stale generation")
	ErrExtentExists    = errors.New("extent already registered")
	ErrExtentNotFound  = errors.New("extent not found")
	ErrExtentCommitted = errors.New("extent already placed")
	ErrExtentTooLarge  = errors.New("extent length exceeds the limit")
	ErrExtentCap       = errors.New("extent count or volume bytes exhausted")
	ErrQuotaExhausted  = errors.New("volume byte quota exhausted")
	ErrSpanOverlap     = errors.New("extent span overlaps a placed extent")
	ErrVolumeBusy      = errors.New("volume still holds extents")
	ErrTombstoneCap    = errors.New("tombstone capacity exhausted")
	ErrBadSnapshot     = errors.New("malformed quota snapshot")
)

// QuotaLimits bounds one extent allocation quota book.
type QuotaLimits struct {
	MaxVolumes          int
	MaxExtentsPerVolume int
	MaxBytesPerVolume   int
	MaxRequestLength    int
	MaxTombstones       int
}

// VolumeView is the public view of one volume.
type VolumeView struct {
	ID         string
	Generation uint64
	Capacity   int
	Used       int
	Extents    int
	Retired    bool
}

// ExtentView is the public view of one extent request.
type ExtentView struct {
	Volume     string
	Extent     string
	Start      int
	Length     int
	Generation uint64
	Committed  bool
}

// VolumeTombstone records one retired volume.
type VolumeTombstone struct {
	ID         string
	Generation uint64
	Extents    int
	Bytes      int
}

// BookStats counts the activity of one extent quota book.
type BookStats struct {
	Volumes    int
	Extents    int
	Live       int
	Bytes      int
	RolledBack int
	Rejected   int
	Tombstones int
	Compares   int64
}

// BookSnapshot is an opaque export of a whole extent quota book.
type BookSnapshot struct {
	payload []byte
}

// ExtentQuotaBook tracks volumes, their extent tables and the live span index.
type ExtentQuotaBook struct {
	limits     QuotaLimits
	mu         sync.Mutex
	seq        uint64
	volumes    map[string]*volumeEntry
	spans      map[string][]ExtentView
	tombstones []VolumeTombstone
	encoded    int
	stats      BookStats
}

// volumeEntry is the private record of one volume generation.
type volumeEntry struct {
	view    VolumeView
	extents map[string]ExtentView
}

// NewExtentQuotaBook builds an empty book with the given bounds.
func NewExtentQuotaBook(limits QuotaLimits) *ExtentQuotaBook {
	return &ExtentQuotaBook{
		limits:  limits,
		volumes: make(map[string]*volumeEntry),
		spans:   make(map[string][]ExtentView),
	}
}

// ApplyLimits replaces the bounds of the book and reports them.
func (b *ExtentQuotaBook) ApplyLimits(limits QuotaLimits) (QuotaLimits, error) {
	return QuotaLimits{}, errNotImplemented
}

// Limits returns the bounds the book runs with.
func (b *ExtentQuotaBook) Limits() QuotaLimits {
	return QuotaLimits{}
}

// Open registers one volume generation or re-provisions an empty volume.
func (b *ExtentQuotaBook) Open(volumeID string, generation uint64, capacity int) (VolumeView, error) {
	return VolumeView{}, errNotImplemented
}

// Volume returns the public view of one volume.
func (b *ExtentQuotaBook) Volume(volumeID string) (VolumeView, bool) {
	return VolumeView{}, false
}

// VolumeIDs lists the identifiers of active volumes.
func (b *ExtentQuotaBook) VolumeIDs() []string {
	return nil
}

// Remaining reports the byte quota still available to one volume.
func (b *ExtentQuotaBook) Remaining(volumeID string) int {
	return 0
}

// Stats reports the counters of the book.
func (b *ExtentQuotaBook) Stats() BookStats {
	return BookStats{}
}
