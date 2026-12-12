package task

// ExportLedger writes the whole ledger into one opaque snapshot.
func (l *BroadcastTombstoneLedger) ExportLedger() (BroadcastSnapshot, error) {
	return BroadcastSnapshot{}, errNotImplemented
}

// LoadLedger replaces the whole ledger with one exported snapshot.
func (l *BroadcastTombstoneLedger) LoadLedger(snapshot BroadcastSnapshot) error {
	return errNotImplemented
}

// CachedBytes reports the bytes held by the current ledger state.
func (l *BroadcastTombstoneLedger) CachedBytes() int64 {
	return 0
}

// EncodedSize reports the byte length of the last exported snapshot.
func (l *BroadcastTombstoneLedger) EncodedSize() int {
	return 0
}

// Outstanding reports the number of reclaim marks of one broadcast.
func (l *BroadcastTombstoneLedger) Outstanding(broadcastID string) int {
	return 0
}
