// Package task keeps the dependency budget ledger of level loading.
package task

import (
	"errors"
	"sync"
)

// errNotImplemented marks every operation whose behaviour still has to be
// supplied.
var errNotImplemented = errors.New("not implemented")

// Errors reported by the level dependency ledger.
var (
	ErrInvalidArgument    = errors.New("invalid argument")
	ErrLevelExists        = errors.New("level already exists")
	ErrLevelNotFound      = errors.New("level not found")
	ErrLevelRetired       = errors.New("level retired")
	ErrLevelCap           = errors.New("level capacity exhausted")
	ErrStaleGeneration    = errors.New("stale generation")
	ErrDependencyExists   = errors.New("dependency already attached")
	ErrDependencyNotFound = errors.New("dependency not found")
	ErrDependencyCap      = errors.New("dependency capacity exhausted")
	ErrBudgetExhausted    = errors.New("dependency budget exhausted")
	ErrBatchExists        = errors.New("batch already committed")
	ErrBatchNotFound      = errors.New("batch not found")
	ErrBatchCap           = errors.New("outstanding batch capacity exhausted")
	ErrBatchTooLarge      = errors.New("batch units exceed the limit")
	ErrBudgetBusy         = errors.New("level still holds committed batches")
	ErrTombstoneCap       = errors.New("tombstone capacity exhausted")
	ErrBadSnapshot        = errors.New("malformed ledger snapshot")
)

// DependencyLimits bounds one level dependency ledger.
type DependencyLimits struct {
	MaxLevels         int
	MaxDependencies   int
	MaxBudgetPerLevel int
	MaxBatchUnits     int
	MaxOutstanding    int
	MaxTombstones     int
}

// LevelView is the public view of one level generation.
type LevelView struct {
	ID         string
	Generation uint64
	Budget     int
	Borrowed   int
	Deps       int
	Retired    bool
}

// DependencyView is the public view of one dependency attached to a level.
type DependencyView struct {
	Level      string
	Name       string
	Weight     int
	Generation uint64
}

// BatchView is the public view of one committed dependency batch.
type BatchView struct {
	Level      string
	Dependency string
	Batch      uint64
	Units      int
	Cost       int
	Generation uint64
}

// TombstoneView records one retired level.
type TombstoneView struct {
	ID         string
	Generation uint64
	Batches    int
	Borrowed   int
}

// DependencyStats counts the activity of one level dependency ledger.
type DependencyStats struct {
	Levels     int
	Retired    int
	Deps       int
	Borrowed   int
	Committed  int
	RolledBack int
	Rejected   int
	Tombstones int
	Compares   int64
}

// LedgerSnapshot is an opaque export of a whole dependency ledger.
type LedgerSnapshot struct {
	payload []byte
}

// LevelDependencyLedger tracks level budgets, their dependencies and the
// batches committed against those budgets.
type LevelDependencyLedger struct {
	limits     DependencyLimits
	mu         sync.Mutex
	levels     map[string]*levelEntry
	tombstones []TombstoneView
	encoded    int
	stats      DependencyStats
}

// levelEntry keeps the private material of one level generation.
type levelEntry struct {
	view      LevelView
	deps      map[string]DependencyView
	depsOrder []string
	batches   map[uint64]BatchView
	committed int
}

// NewLevelDependencyLedger builds an empty ledger with the given bounds.
func NewLevelDependencyLedger(limits DependencyLimits) *LevelDependencyLedger {
	return &LevelDependencyLedger{
		limits: limits,
		levels: make(map[string]*levelEntry),
	}
}

// ApplyLimits replaces the bounds of the ledger and reports them.
func (l *LevelDependencyLedger) ApplyLimits(limits DependencyLimits) (DependencyLimits, error) {
	return DependencyLimits{}, errNotImplemented
}

// Limits returns the bounds the ledger runs with.
func (l *LevelDependencyLedger) Limits() DependencyLimits {
	return DependencyLimits{}
}

// Attach registers one dependency with a cost weight on a level.
func (l *LevelDependencyLedger) Attach(levelID, dependency string, weight int) (DependencyView, error) {
	return DependencyView{}, errNotImplemented
}

// Commit deducts one dependency batch from the level budget.
func (l *LevelDependencyLedger) Commit(levelID, dependency string, batch uint64, units int) (BatchView, error) {
	return BatchView{}, errNotImplemented
}

// Rollback removes one committed batch and returns its budget.
func (l *LevelDependencyLedger) Rollback(levelID string, batch uint64) error {
	return errNotImplemented
}

// Level returns the public view of one level generation.
func (l *LevelDependencyLedger) Level(levelID string) (LevelView, bool) {
	return LevelView{}, false
}

// LevelIDs lists the identifiers of active levels.
func (l *LevelDependencyLedger) LevelIDs() []string {
	return nil
}

// Dependencies lists the dependencies of one level in attach order.
func (l *LevelDependencyLedger) Dependencies(levelID string) []DependencyView {
	return nil
}

// Dependency returns one dependency of a level.
func (l *LevelDependencyLedger) Dependency(levelID, dependency string) (DependencyView, bool) {
	return DependencyView{}, false
}

// Borrowed reports the budget currently held by committed batches.
func (l *LevelDependencyLedger) Borrowed(levelID string) int {
	return 0
}

// Remaining reports the budget still available to one level.
func (l *LevelDependencyLedger) Remaining(levelID string) int {
	return 0
}

// Batch returns one committed batch of a level.
func (l *LevelDependencyLedger) Batch(levelID string, batch uint64) (BatchView, bool) {
	return BatchView{}, false
}

// Stats reports the counters of the ledger.
func (l *LevelDependencyLedger) Stats() DependencyStats {
	return DependencyStats{}
}
