// Package task keeps the keyframe tombstone ledger of a clip pipeline.
package task

import (
	"errors"
	"sync"
)

// errNotImplemented marks behaviour that still has to be supplied.
var errNotImplemented = errors.New("not implemented")

// Errors reported by the keyframe tombstone ledger.
var (
	ErrInvalidArgument   = errors.New("invalid argument")
	ErrStreamExists      = errors.New("stream generation already registered")
	ErrStreamNotFound    = errors.New("stream not found")
	ErrStreamCap         = errors.New("stream capacity exhausted")
	ErrStaleGeneration   = errors.New("stale generation")
	ErrKeyframeExists    = errors.New("keyframe already registered")
	ErrKeyframeSealed    = errors.New("keyframe already sealed")
	ErrKeyframeNotSealed = errors.New("keyframe is not sealed")
	ErrKeyframeNotFound  = errors.New("keyframe not found")
	ErrKeyframeRetired   = errors.New("keyframe retired")
	ErrKeyframeCap       = errors.New("keyframe capacity exhausted")
	ErrFrameTooLarge     = errors.New("keyframe size exceeds the limit")
	ErrInsufficientBytes = errors.New("stream byte capacity exhausted")
	ErrTombstoneCap      = errors.New("tombstone capacity exhausted")
	ErrBadSnapshot       = errors.New("malformed keyframe snapshot")
)

// KeyframeLimits bounds one keyframe tombstone ledger.
type KeyframeLimits struct {
	MaxStreams            int
	MaxKeyframesPerStream int
	MaxBytesPerStream     int
	MaxKeyframeBytes      int
	MaxTombstones         int
}

// StreamView is the public view of one stream generation.
type StreamView struct {
	ID         string
	Generation uint64
	Capacity   int
	Spent      int
	Keyframes  int
	Sealed     int
}

// KeyframeView is the public view of one registered keyframe.
type KeyframeView struct {
	Stream     string
	Frame      uint64
	Bytes      int
	Generation uint64
	Sealed     bool
}

// KeyframeTombstone records one discarded keyframe.
type KeyframeTombstone struct {
	Stream     string
	Frame      uint64
	Generation uint64
	Bytes      int
}

// KeyframeStats counts the activity of one keyframe tombstone ledger.
type KeyframeStats struct {
	Streams    int
	Keyframes  int
	Sealed     int
	RolledBack int
	Retired    int
	Tombstones int
	Spent      int
	Rejected   int
	Compares   int64
}

// KeyframeSnapshot is an opaque export of a whole keyframe ledger.
type KeyframeSnapshot struct {
	payload []byte
}

// KeyframeTombstoneLedger tracks stream keyframes, sealed bytes and tombstones.
type KeyframeTombstoneLedger struct {
	limits   KeyframeLimits
	mu       sync.Mutex
	seq      uint64
	streams  map[string]*streamEntry
	tombs    []KeyframeTombstone
	tombSeen map[string]struct{}
	encoded  int
	stats    KeyframeStats
}

// streamEntry is the private record of one stream generation.
type streamEntry struct {
	view   StreamView
	frames map[uint64]*keyframeEntry
}

// keyframeEntry is the private record of one registered keyframe.
type keyframeEntry struct {
	view KeyframeView
}

// NewKeyframeTombstoneLedger builds an empty ledger with the given bounds.
func NewKeyframeTombstoneLedger(limits KeyframeLimits) *KeyframeTombstoneLedger {
	return &KeyframeTombstoneLedger{
		limits:   limits,
		streams:  make(map[string]*streamEntry),
		tombSeen: make(map[string]struct{}),
	}
}

// ApplyLimits replaces the bounds of the ledger and reports them.
func (l *KeyframeTombstoneLedger) ApplyLimits(limits KeyframeLimits) (KeyframeLimits, error) {
	return KeyframeLimits{}, errNotImplemented
}

// Limits returns the bounds the ledger runs with.
func (l *KeyframeTombstoneLedger) Limits() KeyframeLimits {
	return KeyframeLimits{}
}

// Attach registers one keyframe on a stream generation.
func (l *KeyframeTombstoneLedger) Attach(streamID string, frame uint64, bytes int) (KeyframeView, error) {
	return KeyframeView{}, errNotImplemented
}

// Commit seals one keyframe and charges its bytes to the stream.
func (l *KeyframeTombstoneLedger) Commit(streamID string, frame uint64) (KeyframeView, error) {
	return KeyframeView{}, errNotImplemented
}

// Rollback unseals one keyframe and returns its bytes.
func (l *KeyframeTombstoneLedger) Rollback(streamID string, frame uint64) error {
	return errNotImplemented
}

// Keyframe returns the public view of one registered keyframe.
func (l *KeyframeTombstoneLedger) Keyframe(streamID string, frame uint64) (KeyframeView, bool) {
	return KeyframeView{}, false
}

// Keyframes lists the registered keyframes of one stream generation.
func (l *KeyframeTombstoneLedger) Keyframes(streamID string) []KeyframeView {
	return nil
}

// Spent reports the bytes held by sealed keyframes of one stream.
func (l *KeyframeTombstoneLedger) Spent(streamID string) int {
	return 0
}

// Remaining reports the bytes still available to one stream.
func (l *KeyframeTombstoneLedger) Remaining(streamID string) int {
	return 0
}

// Outstanding reports the number of sealed keyframes of one stream.
func (l *KeyframeTombstoneLedger) Outstanding(streamID string) int {
	return 0
}

// Pending reports the number of registered but unsealed keyframes of one stream.
func (l *KeyframeTombstoneLedger) Pending(streamID string) int {
	return 0
}

// Stream returns the public view of one stream generation.
func (l *KeyframeTombstoneLedger) Stream(streamID string) (StreamView, bool) {
	return StreamView{}, false
}

// StreamIDs lists the identifiers of registered streams.
func (l *KeyframeTombstoneLedger) StreamIDs() []string {
	return nil
}

// Stats reports the counters of the ledger.
func (l *KeyframeTombstoneLedger) Stats() KeyframeStats {
	return KeyframeStats{}
}
