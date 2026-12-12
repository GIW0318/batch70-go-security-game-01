// Package task keeps the cold archive ledger of one storage tier.
package task

import (
	"errors"
	"sync"
)

// errNotImplemented marks behaviour that still has to be supplied.
var errNotImplemented = errors.New("not implemented")

// Errors reported by the cold archive ledger.
var (
	ErrInvalidArgument = errors.New("invalid argument")
	ErrArchiveExists   = errors.New("archive generation already registered")
	ErrArchiveNotFound = errors.New("archive not found")
	ErrArchiveRetired  = errors.New("archive retired")
	ErrArchiveCap      = errors.New("archive capacity exhausted")
	ErrStaleGeneration = errors.New("stale generation")
	ErrClassExists     = errors.New("batch class already attached")
	ErrClassNotFound   = errors.New("batch class not found")
	ErrClassCap        = errors.New("batch class capacity exhausted")
	ErrBatchExists     = errors.New("batch already sealed")
	ErrBatchNotFound   = errors.New("batch not found")
	ErrBatchCap        = errors.New("sealed batch capacity exhausted")
	ErrBatchBusy       = errors.New("archive still holds sealed batches")
	ErrBatchRecords    = errors.New("batch records exceed the limit")
	ErrTombstoneCap    = errors.New("tombstone capacity exhausted")
	ErrBadSnapshot     = errors.New("malformed cold archive snapshot")
)

// ArchiveLimits bounds one cold archive ledger.
type ArchiveLimits struct {
	MaxArchives          int
	MaxClassesPerArchive int
	MaxBatchesPerArchive int
	MaxBatchRecords      int
	MaxTombstones        int
}

// ArchiveView is the public view of one cold archive generation.
type ArchiveView struct {
	ID         string
	Generation uint64
	Capacity   int
	Sealed     int
	Records    int
	Version    uint64
	Retired    bool
}

// ClassView is the public view of one batch class attached to an archive.
type ClassView struct {
	Archive    string
	Class      string
	Weight     int
	Generation uint64
}

// BatchView is the public view of one sealed archive batch.
type BatchView struct {
	Archive    string
	Batch      uint64
	Class      string
	Records    int
	Mass       int
	Version    uint64
	Generation uint64
}

// ArchiveTombstone records one retired or superseded archive generation.
type ArchiveTombstone struct {
	ID         string
	Generation uint64
	Batches    int
	Records    int
	Version    uint64
	Retired    bool
}

// ArchiveStats counts the activity of one cold archive ledger.
type ArchiveStats struct {
	Archives   int
	Retired    int
	Classes    int
	Sealed     int
	Records    int
	Mass       int
	RolledBack int
	Rejected   int
	Tombstones int
	Compares   int64
}

// ArchiveSnapshot is an opaque export of a whole cold archive ledger.
type ArchiveSnapshot struct {
	payload []byte
}

// ColdArchiveLedger tracks archive generations, batch classes and sealed batches.
type ColdArchiveLedger struct {
	limits     ArchiveLimits
	mu         sync.Mutex
	seq        uint64
	archives   map[string]*archiveEntry
	tombstones []ArchiveTombstone
	encoded    int
	stats      ArchiveStats
}

// archiveEntry is the private record of one cold archive generation.
type archiveEntry struct {
	view    ArchiveView
	classes map[string]ClassView
	batches map[uint64]BatchView
}

// NewColdArchiveLedger builds an empty ledger with the given bounds.
func NewColdArchiveLedger(limits ArchiveLimits) *ColdArchiveLedger {
	return &ColdArchiveLedger{
		limits:   limits,
		archives: make(map[string]*archiveEntry),
	}
}

// ApplyLimits replaces the bounds of the ledger and reports them.
func (l *ColdArchiveLedger) ApplyLimits(limits ArchiveLimits) (ArchiveLimits, error) {
	return ArchiveLimits{}, errNotImplemented
}

// Limits returns the bounds the ledger runs with.
func (l *ColdArchiveLedger) Limits() ArchiveLimits {
	return ArchiveLimits{}
}

// Attach registers one batch class on an archive generation.
func (l *ColdArchiveLedger) Attach(archiveID, class string, weight int) (ClassView, error) {
	return ClassView{}, errNotImplemented
}

// Commit seals one archive batch and advances its batch version.
func (l *ColdArchiveLedger) Commit(archiveID, class string, batch uint64, records int) (BatchView, error) {
	return BatchView{}, errNotImplemented
}

// Rollback unseals one archive batch and returns its capacity.
func (l *ColdArchiveLedger) Rollback(archiveID string, batch uint64) error {
	return errNotImplemented
}

// Archive returns the public view of one archive generation.
func (l *ColdArchiveLedger) Archive(archiveID string) (ArchiveView, bool) {
	return ArchiveView{}, false
}

// ArchiveIDs lists the identifiers of active archives.
func (l *ColdArchiveLedger) ArchiveIDs() []string {
	return nil
}

// Classes lists the batch classes attached to one archive.
func (l *ColdArchiveLedger) Classes(archiveID string) []ClassView {
	return nil
}

// Class returns one batch class attached to an archive.
func (l *ColdArchiveLedger) Class(archiveID, class string) (ClassView, bool) {
	return ClassView{}, false
}

// Sealed reports the number of sealed batches held by one archive.
func (l *ColdArchiveLedger) Sealed(archiveID string) int {
	return 0
}

// Remaining reports the batch slots still available to one archive.
func (l *ColdArchiveLedger) Remaining(archiveID string) int {
	return 0
}

// Batch returns one sealed batch of an archive generation.
func (l *ColdArchiveLedger) Batch(archiveID string, batch uint64) (BatchView, bool) {
	return BatchView{}, false
}

// Batches lists the sealed batches of one archive generation.
func (l *ColdArchiveLedger) Batches(archiveID string) []BatchView {
	return nil
}

// Stats reports the counters of the ledger.
func (l *ColdArchiveLedger) Stats() ArchiveStats {
	return ArchiveStats{}
}
