package task

import "encoding/json"

// chunkEntry is one block and the references that are not part of its public view.
type chunkEntry struct {
	chunk         Chunk
	owners        []string
	batchRefs     []string
	fingerprintOK bool
}

// batchEntry is one committed reference set.
type batchEntry struct {
	batch    Batch
	chunkIDs []string
}

// fingerprintExtent is the physical extent shared by one fingerprint.
type fingerprintExtent struct {
	fingerprint  string
	generation   uint64
	logicalBytes int64
	handles      int
}

// Chunk returns the public view of one block, including reclaimed ones.
func (l *ChunkDedupLedger) Chunk(chunkID string) (Chunk, error) {
	return Chunk{}, errNotImplemented
}

// Chunks returns every live block ordered by identity.
func (l *ChunkDedupLedger) Chunks() ([]Chunk, error) {
	return nil, errNotImplemented
}

// Batch returns the public view of one committed batch.
func (l *ChunkDedupLedger) Batch(batchID string) (Batch, error) {
	return Batch{}, errNotImplemented
}

// Refs returns the sorted owners attached to one block.
func (l *ChunkDedupLedger) Refs(chunkID string) ([]string, error) {
	return nil, errNotImplemented
}

// RefCount reports the owners plus batch references held on one block.
func (l *ChunkDedupLedger) RefCount(chunkID string) (int, error) {
	return 0, errNotImplemented
}

// GenerationOf reports the extent generation one block points at.
func (l *ChunkDedupLedger) GenerationOf(chunkID string) (uint64, error) {
	return 0, errNotImplemented
}

// ReclaimQueue returns the retired blocks that still hold references.
func (l *ChunkDedupLedger) ReclaimQueue() ([]string, error) {
	return nil, errNotImplemented
}

// chunkLedgerSnapshot is the serialized form written by ExportLedger.
type chunkLedgerSnapshot struct {
	Limits   Limits
	Seq      uint64
	Chunks   []Chunk
	Owners   map[string][]string
	Batches  map[string][]string
	Extents  []fingerprintExtent
	Stats    Stats
	Reclaims []string
}

// marshalChunkLedger encodes an opaque ledger image.
func marshalChunkLedger(snap chunkLedgerSnapshot) ([]byte, error) {
	return json.Marshal(snap)
}

// validChunkLimits reports whether the bounds are usable.
func validChunkLimits(limits Limits) bool {
	return limits.MaxChunks > 0 && limits.MaxBatchChunks > 0 &&
		limits.MaxOwners > 0 && limits.PhysicalBytes > 0 && limits.TargetChunkSize > 0
}
