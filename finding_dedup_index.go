// Package task keeps the fingerprint dedup index for vulnerability findings.
package task

import (
	"errors"
	"sync"
)

// errNotImplemented marks behaviour that still has to be supplied.
var errNotImplemented = errors.New("not implemented")

// Errors reported by the finding dedup index.
var (
	ErrInvalidArgument   = errors.New("invalid argument")
	ErrFindingExists     = errors.New("finding already registered")
	ErrFindingNotFound   = errors.New("finding not found")
	ErrFindingRetired    = errors.New("finding retired")
	ErrFindingCap        = errors.New("finding capacity exhausted")
	ErrStaleGeneration   = errors.New("stale generation")
	ErrOccurrenceExists  = errors.New("occurrence already attached")
	ErrOccurrenceMissing = errors.New("occurrence not found")
	ErrOccurrenceDebited = errors.New("occurrence already merged")
	ErrOccurrenceCap     = errors.New("occurrence capacity exhausted")
	ErrWeightExhausted   = errors.New("fingerprint weight exhausted")
	ErrBatchExists       = errors.New("merge batch already sealed")
	ErrBatchNotFound     = errors.New("merge batch not found")
	ErrBatchCap          = errors.New("outstanding merge capacity exhausted")
	ErrBatchTooLarge     = errors.New("merge batch exceeds the weight limit")
	ErrMergeBusy         = errors.New("finding still holds sealed merges")
	ErrTombstoneCap      = errors.New("tombstone capacity exhausted")
	ErrBadSnapshot       = errors.New("malformed dedup snapshot")
)

// DedupLimits bounds one finding dedup index.
type DedupLimits struct {
	MaxFindings           int
	MaxOccurrencesPerItem int
	MaxWeightPerItem      int
	MaxBatchWeight        int
	MaxOutstandingBatch   int
	MaxTombstones         int
}

// FindingView is the public view of one registered finding generation.
type FindingView struct {
	ID          string
	Fingerprint string
	Generation  uint64
	Severity    int
	Occurrences int
	Merged      int
	Retired     bool
}

// OccurrenceView is the public view of one occurrence attached to a finding.
type OccurrenceView struct {
	Finding    string
	Occurrence string
	Weight     int
	Generation uint64
	Debited    bool
}

// MergeView is the public view of one sealed merge batch.
type MergeView struct {
	Finding     string
	Fingerprint string
	Batch       uint64
	Occurrences int
	Weight      int
	Generation  uint64
}

// FindingTombstone records one retired finding.
type FindingTombstone struct {
	ID          string
	Fingerprint string
	Generation  uint64
	Occurrences int
	Merged      int
}

// DedupStats counts the activity of one finding dedup index.
type DedupStats struct {
	Findings    int
	Retired     int
	Occurrences int
	Merged      int
	Sealed      int
	RolledBack  int
	Rejected    int
	Tombstones  int
	Compares    int64
}

// DedupSnapshot is an opaque export of a whole dedup index.
type DedupSnapshot struct {
	payload []byte
}

// FindingDedupIndex tracks findings, occurrences and fingerprint merges.
type FindingDedupIndex struct {
	limits     DedupLimits
	mu         sync.Mutex
	seq        uint64
	findings   map[string]*findingEntry
	tombstones []FindingTombstone
	encoded    int
	stats      DedupStats
}

// findingEntry is the private record of one finding generation.
type findingEntry struct {
	view        FindingView
	occurrences map[string]OccurrenceView
	batches     map[uint64]MergeView
	lastBatch   uint64
}

// NewFindingDedupIndex builds an empty index with the given bounds.
func NewFindingDedupIndex(limits DedupLimits) *FindingDedupIndex {
	return &FindingDedupIndex{
		limits:   limits,
		findings: make(map[string]*findingEntry),
	}
}

// ApplyLimits replaces the bounds of the index and reports them.
func (x *FindingDedupIndex) ApplyLimits(limits DedupLimits) (DedupLimits, error) {
	return DedupLimits{}, errNotImplemented
}

// Limits returns the bounds the index runs with.
func (x *FindingDedupIndex) Limits() DedupLimits {
	return DedupLimits{}
}

// Open registers one finding generation and reports its view.
func (x *FindingDedupIndex) Open(findingID, fingerprint string, generation uint64, severity int) (FindingView, error) {
	return FindingView{}, errNotImplemented
}

// Attach registers one occurrence under a finding.
func (x *FindingDedupIndex) Attach(findingID, occurrence string, weight int) (OccurrenceView, error) {
	return OccurrenceView{}, errNotImplemented
}

// Commit seals one occurrence into a merge batch and counts its weight.
func (x *FindingDedupIndex) Commit(findingID, occurrence string, batch uint64, weight int) (MergeView, error) {
	return MergeView{}, errNotImplemented
}

// Rollback discards one sealed merge batch and returns its weight.
func (x *FindingDedupIndex) Rollback(findingID string, batch uint64) error {
	return errNotImplemented
}

// Finding returns the public view of one finding generation.
func (x *FindingDedupIndex) Finding(findingID string) (FindingView, bool) {
	return FindingView{}, false
}

// FindingIDs lists the identifiers of active findings.
func (x *FindingDedupIndex) FindingIDs() []string {
	return nil
}

// Occurrence returns one occurrence attached to a finding.
func (x *FindingDedupIndex) Occurrence(findingID, occurrence string) (OccurrenceView, bool) {
	return OccurrenceView{}, false
}

// Occurrences lists the occurrences attached to one finding.
func (x *FindingDedupIndex) Occurrences(findingID string) []OccurrenceView {
	return nil
}

// Fingerprint reports the fingerprint cluster of one finding.
func (x *FindingDedupIndex) Fingerprint(findingID string) string {
	return ""
}

// Merged reports the weight currently counted for one fingerprint cluster.
func (x *FindingDedupIndex) Merged(fingerprint string) int {
	return 0
}

// Batch returns one sealed merge batch of a finding.
func (x *FindingDedupIndex) Batch(findingID string, batch uint64) (MergeView, bool) {
	return MergeView{}, false
}

// Stats reports the counters of the index.
func (x *FindingDedupIndex) Stats() DedupStats {
	return DedupStats{}
}
