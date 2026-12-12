// Package task keeps the deploy batch ledger of one release pipeline.
package task

import (
	"errors"
	"sync"
)

// errNotImplemented marks behaviour that still has to be supplied.
var errNotImplemented = errors.New("not implemented")

// Errors reported by the deploy batch ledger.
var (
	ErrInvalidArgument = errors.New("invalid argument")
	ErrBatchCap        = errors.New("deploy batch capacity exhausted")
	ErrBatchExists     = errors.New("batch generation already registered")
	ErrBatchNotFound   = errors.New("deploy batch not found")
	ErrBatchRetired    = errors.New("deploy batch retired")
	ErrBatchBusy       = errors.New("batch still holds unrolled pushes")
	ErrStaleGeneration = errors.New("stale generation")
	ErrVersionExists   = errors.New("version already recorded")
	ErrVersionMissing  = errors.New("version not found")
	ErrVersionPushed   = errors.New("version already pushed")
	ErrVersionCap      = errors.New("version capacity exhausted")
	ErrQuotaExhausted  = errors.New("host quota exhausted")
	ErrPushExists      = errors.New("push batch already sealed")
	ErrPushMissing     = errors.New("push batch not found")
	ErrPushCap         = errors.New("outstanding push capacity exhausted")
	ErrTombstoneCap    = errors.New("tombstone capacity exhausted")
	ErrBadSnapshot     = errors.New("malformed deploy batch snapshot")
)

// DeployLimits bounds one deploy batch ledger.
type DeployLimits struct {
	MaxBatches          int
	MaxVersionsPerBatch int
	MaxHostsPerBatch    int
	MaxOutstandingPush  int
	MaxTombstones       int
}

// BatchView is the public view of one deploy batch generation.
type BatchView struct {
	ID         string
	Generation uint64
	Capacity   int
	Used       int
	Versions   int
	Pushes     int
	Retired    bool
}

// VersionView is the public view of one recorded version.
type VersionView struct {
	Batch      string
	Version    string
	Channel    string
	Hosts      int
	Generation uint64
	Pushed     bool
}

// PushView is the public view of one sealed push batch.
type PushView struct {
	Batch      string
	Push       uint64
	Version    string
	Hosts      int
	Generation uint64
}

// BatchTombstone records one retired deploy batch.
type BatchTombstone struct {
	Batch      string
	Generation uint64
	Versions   int
	Hosts      int
	Pushes     int
}

// DeployStats counts the activity of one deploy batch ledger.
type DeployStats struct {
	Batches    int
	Retired    int
	Versions   int
	Hosts      int
	Pushes     int
	RolledBack int
	Rejected   int
	Tombstones int
	Compares   int64
}

// DeploySnapshot is an opaque export of a whole deploy batch ledger.
type DeploySnapshot struct {
	payload []byte
}

// DeployBatchLedger tracks deploy batch generations, versions and push batches.
type DeployBatchLedger struct {
	limits     DeployLimits
	mu         sync.Mutex
	seq        uint64
	batches    map[string]*batchEntry
	tombstones []BatchTombstone
	encoded    int
	stats      DeployStats
}

// batchEntry is the private record of one deploy batch generation.
type batchEntry struct {
	view     BatchView
	sealed   int
	versions map[string]VersionView
	pushes   map[uint64]PushView
}

// NewDeployBatchLedger builds an empty ledger with the given bounds.
func NewDeployBatchLedger(limits DeployLimits) *DeployBatchLedger {
	return &DeployBatchLedger{
		limits:  limits,
		batches: make(map[string]*batchEntry),
	}
}

// ApplyLimits replaces the bounds of the ledger and reports them.
func (l *DeployBatchLedger) ApplyLimits(limits DeployLimits) (DeployLimits, error) {
	return DeployLimits{}, errNotImplemented
}

// Limits returns the bounds the ledger runs with.
func (l *DeployBatchLedger) Limits() DeployLimits {
	return DeployLimits{}
}

// Open registers one deploy batch generation or advances it to a newer one.
func (l *DeployBatchLedger) Open(batch string, generation uint64, capacity int) (BatchView, error) {
	return BatchView{}, errNotImplemented
}

// Attach records one version and consumes its share of the host quota.
func (l *DeployBatchLedger) Attach(batch, version, channel string, hosts int) (VersionView, error) {
	return VersionView{}, errNotImplemented
}

// Commit seals one version into a push batch and marks it as pushed.
func (l *DeployBatchLedger) Commit(batch string, generation uint64, push uint64, version string) (PushView, error) {
	return PushView{}, errNotImplemented
}

// Rollback discards one sealed push batch and returns its version to the batch.
func (l *DeployBatchLedger) Rollback(batch string, push uint64) error {
	return errNotImplemented
}

// Batch returns the public view of one deploy batch generation.
func (l *DeployBatchLedger) Batch(batch string) (BatchView, bool) {
	return BatchView{}, false
}

// BatchIDs lists the identifiers of active deploy batches.
func (l *DeployBatchLedger) BatchIDs() []string {
	return nil
}

// Version returns one recorded version of a batch.
func (l *DeployBatchLedger) Version(batch, version string) (VersionView, bool) {
	return VersionView{}, false
}

// Versions lists the recorded versions of one batch.
func (l *DeployBatchLedger) Versions(batch string) []VersionView {
	return nil
}

// Stats reports the counters of the ledger.
func (l *DeployBatchLedger) Stats() DeployStats {
	return DeployStats{}
}

// CachedBytes reports the bytes held by the current ledger state.
func (l *DeployBatchLedger) CachedBytes() int64 {
	return 0
}

// EncodedSize reports the byte length of the last exported snapshot.
func (l *DeployBatchLedger) EncodedSize() int {
	return 0
}
