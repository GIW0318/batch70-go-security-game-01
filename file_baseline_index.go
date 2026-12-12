// Package task keeps the file baseline index of one host checker.
package task

import (
	"errors"
	"sync"
)

// errNotImplemented marks behaviour that still has to be supplied.
var errNotImplemented = errors.New("not implemented")

// Errors reported by the file baseline index.
var (
	ErrInvalidArgument  = errors.New("invalid argument")
	ErrBaselineExists   = errors.New("baseline generation already registered")
	ErrBaselineNotFound = errors.New("baseline not found")
	ErrBaselineRetired  = errors.New("baseline retired")
	ErrBaselineCap      = errors.New("baseline capacity exhausted")
	ErrBaselineBusy     = errors.New("baseline still holds merged batches")
	ErrStaleGeneration  = errors.New("stale generation")
	ErrFileExists       = errors.New("baseline file already registered")
	ErrFileNotFound     = errors.New("baseline file not found")
	ErrFileMerged       = errors.New("baseline file already merged")
	ErrFileCap          = errors.New("file capacity exhausted")
	ErrDigestCap        = errors.New("digest capacity exhausted")
	ErrBatchExists      = errors.New("digest batch already merged")
	ErrBatchNotFound    = errors.New("digest batch not found")
	ErrBatchCap         = errors.New("outstanding batch capacity exhausted")
	ErrTombstoneCap     = errors.New("tombstone capacity exhausted")
	ErrBadSnapshot      = errors.New("malformed baseline snapshot")
)

// BaselineLimits bounds one file baseline index.
type BaselineLimits struct {
	MaxBaselines          int
	MaxFilesPerBaseline   int
	MaxDigestsPerBaseline int
	MaxOutstandingBatch   int
	MaxTombstones         int
}

// BaselineView is the public view of one file baseline generation.
type BaselineView struct {
	ID         string
	Generation uint64
	Capacity   int
	Files      int
	Digests    int
	Bytes      int
	Batches    int
	Retired    bool
}

// FileView is the public view of one registered baseline file.
type FileView struct {
	Baseline   string
	Path       string
	Digest     string
	Size       int
	Generation uint64
	Merged     bool
}

// DigestBatchView is the public view of one merged digest batch.
type DigestBatchView struct {
	Baseline   string
	Batch      uint64
	Path       string
	Digest     string
	Size       int
	Generation uint64
}

// BaselineTombstone records one retired file baseline.
type BaselineTombstone struct {
	ID         string
	Generation uint64
	Files      int
	Digests    int
	Bytes      int
	Batches    int
}

// BaselineStats counts the activity of one file baseline index.
type BaselineStats struct {
	Baselines  int
	Retired    int
	Files      int
	Digests    int
	Bytes      int
	Merged     int
	RolledBack int
	Rejected   int
	Tombstones int
	Compares   int64
}

// BaselineSnapshot is an opaque export of a whole file baseline index.
type BaselineSnapshot struct {
	payload []byte
}

// FileBaselineIndex tracks file baselines, their files and digest batches.
type FileBaselineIndex struct {
	limits     BaselineLimits
	mu         sync.Mutex
	seq        uint64
	baselines  map[string]*baselineEntry
	tombstones []BaselineTombstone
	encoded    int
	stats      BaselineStats
}

// baselineEntry is the private record of one file baseline generation.
type baselineEntry struct {
	view    BaselineView
	files   map[string]FileView
	batches map[uint64]DigestBatchView
}

// NewFileBaselineIndex builds an empty index with the given bounds.
func NewFileBaselineIndex(limits BaselineLimits) *FileBaselineIndex {
	return &FileBaselineIndex{
		limits:    limits,
		baselines: make(map[string]*baselineEntry),
	}
}

// ApplyLimits replaces the bounds of the index and reports them.
func (x *FileBaselineIndex) ApplyLimits(limits BaselineLimits) (BaselineLimits, error) {
	return BaselineLimits{}, errNotImplemented
}

// Limits returns the bounds the index runs with.
func (x *FileBaselineIndex) Limits() BaselineLimits {
	return BaselineLimits{}
}

// Open registers one file baseline generation or switches to a newer one.
func (x *FileBaselineIndex) Open(baseline string, generation uint64, capacity int) (BaselineView, error) {
	return BaselineView{}, errNotImplemented
}

// Attach registers one baseline file and consumes its digest quota.
func (x *FileBaselineIndex) Attach(baseline, path, digest string, size int) (FileView, error) {
	return FileView{}, errNotImplemented
}

// Commit merges one baseline file into a digest batch.
func (x *FileBaselineIndex) Commit(baseline string, generation uint64, batch uint64, path string) (DigestBatchView, error) {
	return DigestBatchView{}, errNotImplemented
}

// Rollback discards one merged batch and returns its file to the baseline.
func (x *FileBaselineIndex) Rollback(baseline string, batch uint64) error {
	return errNotImplemented
}

// Baseline returns the public view of one file baseline generation.
func (x *FileBaselineIndex) Baseline(baseline string) (BaselineView, bool) {
	return BaselineView{}, false
}

// BaselineIDs lists the identifiers of active file baselines.
func (x *FileBaselineIndex) BaselineIDs() []string {
	return nil
}

// File returns one registered file of a baseline.
func (x *FileBaselineIndex) File(baseline, path string) (FileView, bool) {
	return FileView{}, false
}

// Files lists the registered files of one baseline.
func (x *FileBaselineIndex) Files(baseline string) []FileView {
	return nil
}

// ByDigest lists the active baselines carrying one file digest.
func (x *FileBaselineIndex) ByDigest(digest string) []string {
	return nil
}

// MergedCount reports the number of merged files of one baseline.
func (x *FileBaselineIndex) MergedCount(baseline string) int {
	return 0
}

// Used reports the file slots held by one baseline.
func (x *FileBaselineIndex) Used(baseline string) int {
	return 0
}

// Remaining reports the file slots still available to one baseline.
func (x *FileBaselineIndex) Remaining(baseline string) int {
	return 0
}

// Stats reports the counters of the index.
func (x *FileBaselineIndex) Stats() BaselineStats {
	return BaselineStats{}
}
