// Package task keeps the checksum index of one block store.
package task

import (
	"errors"
	"sync"
)

// errNotImplemented marks behaviour that still has to be supplied.
var errNotImplemented = errors.New("not implemented")

// Errors reported by the checksum index.
var (
	ErrInvalidArgument = errors.New("invalid argument")
	ErrBlockExists     = errors.New("block already registered")
	ErrBlockNotFound   = errors.New("block not found")
	ErrBlockRetired    = errors.New("block retired")
	ErrBlockCap        = errors.New("block capacity exhausted")
	ErrStaleGeneration = errors.New("stale generation")
	ErrSegmentExists   = errors.New("segment already attached")
	ErrSegmentCap      = errors.New("segment capacity exhausted")
	ErrSegmentTooLarge = errors.New("segment size exceeds the block limit")
	ErrDigestExists    = errors.New("digest already committed")
	ErrDigestNotFound  = errors.New("digest not found")
	ErrDigestCap       = errors.New("digest entry capacity exhausted")
	ErrDigestRefCap    = errors.New("digest reference capacity exhausted")
	ErrIndexBusy       = errors.New("block still holds segments or digests")
	ErrTombstoneCap    = errors.New("tombstone capacity exhausted")
	ErrBadSnapshot     = errors.New("malformed checksum snapshot")
)

// IndexLimits bounds one checksum index.
type IndexLimits struct {
	MaxBlocks           int
	MaxSegmentsPerBlock int
	MaxBlockBytes       int64
	MaxDigestEntries    int
	MaxRefsPerDigest    int
	MaxScanWidth        int
	MaxTombstones       int
}

// BlockView is the public view of one block generation.
type BlockView struct {
	ID         string
	Generation uint64
	Size       int64
	Segments   int
	Digests    int
	Retired    bool
}

// SegmentView is the public view of one segment attached to a block.
type SegmentView struct {
	Block      string
	Segment    string
	Bytes      int64
	Generation uint64
}

// ChecksumView is the public view of one merged digest entry.
type ChecksumView struct {
	Digest  string
	Blocks  int
	Samples int
}

// IndexTombstone records one retired block.
type IndexTombstone struct {
	ID         string
	Generation uint64
	Segments   int
	Digests    int
	Bytes      int64
}

// IndexStats counts the activity of one checksum index.
type IndexStats struct {
	Blocks     int
	Retired    int
	Segments   int
	Digests    int
	Merged     int
	Rebuilt    int
	Rejected   int
	Tombstones int
	Bytes      int64
	Compares   int64
}

// IndexSnapshot is an opaque export of a whole checksum index.
type IndexSnapshot struct {
	payload []byte
}

// ChecksumIndex tracks blocks, their segments and merged digests.
type ChecksumIndex struct {
	limits     IndexLimits
	mu         sync.Mutex
	seq        uint64
	blocks     map[string]*blockEntry
	digests    map[string]*digestEntry
	tombstones []IndexTombstone
	encoded    int
	stats      IndexStats
}

// blockEntry is the private record of one block generation.
type blockEntry struct {
	view     BlockView
	segments map[string]SegmentView
	digests  map[string]int
}

// digestEntry is the private record of one merged digest.
type digestEntry struct {
	blocks  map[string]int
	samples int
}

// NewChecksumIndex builds an empty index with the given bounds.
func NewChecksumIndex(limits IndexLimits) *ChecksumIndex {
	return &ChecksumIndex{
		limits:  limits,
		blocks:  make(map[string]*blockEntry),
		digests: make(map[string]*digestEntry),
	}
}

// ApplyLimits replaces the bounds of the index and reports them.
func (x *ChecksumIndex) ApplyLimits(limits IndexLimits) (IndexLimits, error) {
	return IndexLimits{}, errNotImplemented
}

// Limits returns the bounds the index runs with.
func (x *ChecksumIndex) Limits() IndexLimits {
	return IndexLimits{}
}

// Open registers one block generation.
func (x *ChecksumIndex) Open(blockID string, generation uint64, size int64) (BlockView, error) {
	return BlockView{}, errNotImplemented
}

// Generation reports the current generation of one block.
func (x *ChecksumIndex) Generation(blockID string) uint64 {
	return 0
}

// Attach registers one segment of a block.
func (x *ChecksumIndex) Attach(blockID, segment string, bytes int64) (SegmentView, error) {
	return SegmentView{}, errNotImplemented
}

// Commit merges one computed digest into the index.
func (x *ChecksumIndex) Commit(blockID, digest string, samples int) (ChecksumView, error) {
	return ChecksumView{}, errNotImplemented
}

// Rollback drops one digest association and its merged reference.
func (x *ChecksumIndex) Rollback(blockID, digest string) error {
	return errNotImplemented
}

// Block returns the public view of one block generation.
func (x *ChecksumIndex) Block(blockID string) (BlockView, bool) {
	return BlockView{}, false
}

// BlockIDs lists the identifiers of active blocks.
func (x *ChecksumIndex) BlockIDs() []string {
	return nil
}

// Segments lists the segments attached to one block.
func (x *ChecksumIndex) Segments(blockID string) []SegmentView {
	return nil
}

// Checksum returns one merged digest entry.
func (x *ChecksumIndex) Checksum(digest string) (ChecksumView, bool) {
	return ChecksumView{}, false
}

// Stats reports the counters of the index.
func (x *ChecksumIndex) Stats() IndexStats {
	return IndexStats{}
}
