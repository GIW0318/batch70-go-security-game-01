package task

import (
	"errors"
	"sync"
)

// errNotImplemented marks every operation whose behaviour still has to be
// supplied.
var errNotImplemented = errors.New("not implemented")

// Errors reported by the chunk ledger.
var (
	ErrInvalidArgument = errors.New("invalid argument")
	ErrChunkNotFound   = errors.New("chunk not found")
	ErrDuplicateChunk  = errors.New("chunk already registered")
	ErrOwnerExists     = errors.New("owner already attached")
	ErrChunkRetired    = errors.New("chunk is retired")
	ErrChunkCap        = errors.New("chunk capacity exhausted")
	ErrOwnerCap        = errors.New("owner capacity exhausted")
	ErrPhysicalBudget  = errors.New("physical byte budget exhausted")
	ErrBatchExists     = errors.New("batch already committed")
	ErrBatchNotFound   = errors.New("batch not found")
	ErrBatchState      = errors.New("batch is not committed")
	ErrLimitTooSmall   = errors.New("limits below current usage")
	ErrBadLedger       = errors.New("malformed ledger")
)

// Chunk states kept by the ledger.
const (
	ChunkOpen      = "open"
	ChunkCommitted = "committed"
	ChunkRetired   = "retired"
	ChunkReclaimed = "reclaimed"
)

// Batch states kept by the ledger.
const (
	BatchCommitted  = "committed"
	BatchRolledBack = "rolled_back"
)

// Limits bounds one dedup ledger.
type Limits struct {
	MaxChunks       int
	MaxBatchChunks  int
	MaxOwners       int
	PhysicalBytes   int64
	TargetChunkSize int64
}

// Chunk is the externally visible state of one registered block.
type Chunk struct {
	ID           string
	Fingerprint  string
	Generation   uint64
	LogicalBytes int64
	RefCount     int
	State        string
}

// Batch is the externally visible state of one committed reference set.
type Batch struct {
	ID     string
	Chunks int
	State  string
}

// Stats counts the activity of one ledger.
type Stats struct {
	Chunks        int
	Open          int
	Committed     int
	Retired       int
	Reclaimed     int
	Duplicates    int
	Batches       int
	RolledBack    int
	Refs          int
	LogicalBytes  int64
	PhysicalBytes int64
	Rejections    int
}

// ChunkDedupLedger keeps blocks, fingerprints and references under one quota.
type ChunkDedupLedger struct {
	limits  Limits
	mu      sync.Mutex
	seq     uint64
	chunks  map[string]*chunkEntry
	batches map[string]*batchEntry
	stats   Stats
}

// NewChunkDedupLedger builds an empty ledger with the given bounds.
func NewChunkDedupLedger(limits Limits) *ChunkDedupLedger {
	return &ChunkDedupLedger{
		limits:  limits,
		chunks:  make(map[string]*chunkEntry),
		batches: make(map[string]*batchEntry),
	}
}

// ApplyLimits replaces the bounds of the ledger.
func (l *ChunkDedupLedger) ApplyLimits(limits Limits) error {
	return errNotImplemented
}

// Open registers a block and merges its fingerprint into the extent table.
func (l *ChunkDedupLedger) Open(chunkID, fingerprint string, logicalBytes int64) (Chunk, error) {
	return Chunk{}, errNotImplemented
}

// Attach adds one owner reference to a registered block.
func (l *ChunkDedupLedger) Attach(chunkID, owner string) (Chunk, error) {
	return Chunk{}, errNotImplemented
}

// Commit records a batch and its references to the named blocks.
func (l *ChunkDedupLedger) Commit(batchID string, chunkIDs []string) (Batch, error) {
	return Batch{}, errNotImplemented
}

// Rollback drops a committed batch and the references it added.
func (l *ChunkDedupLedger) Rollback(batchID string) (Batch, error) {
	return Batch{}, errNotImplemented
}

// Retire tombstones a block and reclaims it once no reference remains.
func (l *ChunkDedupLedger) Retire(chunkID string) (Chunk, error) {
	return Chunk{}, errNotImplemented
}

// ExportLedger writes the blocks, references and counters as an opaque ledger.
func (l *ChunkDedupLedger) ExportLedger() ([]byte, error) {
	return nil, errNotImplemented
}

// LoadLedger replaces the whole ledger with an exported one.
func (l *ChunkDedupLedger) LoadLedger(data []byte) error {
	return errNotImplemented
}

// Limits returns the bounds the ledger was built with.
func (l *ChunkDedupLedger) Limits() (Limits, error) {
	return Limits{}, errNotImplemented
}

// Stats reports the counters of the ledger.
func (l *ChunkDedupLedger) Stats() (Stats, error) {
	return Stats{}, errNotImplemented
}

// Generation reports the highest extent generation handed out.
func (l *ChunkDedupLedger) Generation() (uint64, error) {
	return 0, errNotImplemented
}

// LogicalBytes reports the sum of the logical sizes of live blocks.
func (l *ChunkDedupLedger) LogicalBytes() (int64, error) {
	return 0, errNotImplemented
}

// PhysicalBytes reports the bytes charged by distinct fingerprints.
func (l *ChunkDedupLedger) PhysicalBytes() (int64, error) {
	return 0, errNotImplemented
}

// DedupRatio reports logical bytes divided by physical bytes.
func (l *ChunkDedupLedger) DedupRatio() (float64, error) {
	return 0, errNotImplemented
}
