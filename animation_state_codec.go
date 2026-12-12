package task

// ExportLedger writes the whole book into one opaque snapshot.
func (b *AnimationStateBook) ExportLedger() (LedgerSnapshot, error) {
	return LedgerSnapshot{}, errNotImplemented
}

// LoadLedger replaces the whole book with one exported snapshot.
func (b *AnimationStateBook) LoadLedger(snapshot LedgerSnapshot) error {
	return errNotImplemented
}

// CachedBytes reports the bytes held by the current book state.
func (b *AnimationStateBook) CachedBytes() int64 {
	return 0
}

// EncodedSize reports the byte length of the last exported snapshot.
func (b *AnimationStateBook) EncodedSize() int {
	return 0
}
