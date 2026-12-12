package task

// ExportLedger writes the whole ledger into one opaque snapshot.
func (l *LoudnessMeterLedger) ExportLedger() (LoudnessSnapshot, error) {
	return LoudnessSnapshot{}, errNotImplemented
}

// LoadLedger replaces the whole ledger with one exported snapshot.
func (l *LoudnessMeterLedger) LoadLedger(snapshot LoudnessSnapshot) error {
	return errNotImplemented
}

// CachedBytes reports the bytes held by the current ledger state.
func (l *LoudnessMeterLedger) CachedBytes() int64 {
	return 0
}

// EncodedSize reports the byte length of the last exported snapshot.
func (l *LoudnessMeterLedger) EncodedSize() int {
	return 0
}
