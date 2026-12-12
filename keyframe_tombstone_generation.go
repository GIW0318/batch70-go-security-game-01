package task

// Open registers a stream generation and reports its view.
func (l *KeyframeTombstoneLedger) Open(streamID string, generation uint64, capacity int) (StreamView, error) {
	return StreamView{}, errNotImplemented
}

// Generation reports the current generation of one stream.
func (l *KeyframeTombstoneLedger) Generation(streamID string) uint64 {
	return 0
}

// Retire discards one keyframe, releases its bytes and writes a tombstone.
func (l *KeyframeTombstoneLedger) Retire(streamID string, frame uint64) error {
	return errNotImplemented
}

// Retired reports whether one keyframe has been tombstoned.
func (l *KeyframeTombstoneLedger) Retired(streamID string, frame uint64) bool {
	return false
}

// Tombstones lists the discarded keyframe identifiers in retirement order.
func (l *KeyframeTombstoneLedger) Tombstones() []string {
	return nil
}

// Tombstone returns the tombstone record of one discarded keyframe.
func (l *KeyframeTombstoneLedger) Tombstone(streamID string, frame uint64) (KeyframeTombstone, bool) {
	return KeyframeTombstone{}, false
}

// PruneTombstones keeps the newest tombstone records and reports how many
// older records were discarded.
func (l *KeyframeTombstoneLedger) PruneTombstones(keep int) int {
	return 0
}

// ExportLedger writes the whole ledger into one opaque snapshot.
func (l *KeyframeTombstoneLedger) ExportLedger() (KeyframeSnapshot, error) {
	return KeyframeSnapshot{}, errNotImplemented
}

// LoadLedger replaces the whole ledger with one exported snapshot.
func (l *KeyframeTombstoneLedger) LoadLedger(snapshot KeyframeSnapshot) error {
	return errNotImplemented
}

// CachedBytes reports the bytes held by the current ledger state.
func (l *KeyframeTombstoneLedger) CachedBytes() int64 {
	return 0
}

// EncodedSize reports the byte length of the last exported snapshot.
func (l *KeyframeTombstoneLedger) EncodedSize() int {
	return 0
}
