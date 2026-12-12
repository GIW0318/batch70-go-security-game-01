package task

// ExportLedger writes the whole ledger into one opaque snapshot.
func (l *TrashRetentionLedger) ExportLedger() (TrashSnapshot, error) {
	return TrashSnapshot{}, errNotImplemented
}

// LoadLedger replaces the whole ledger with one exported snapshot.
func (l *TrashRetentionLedger) LoadLedger(snapshot TrashSnapshot) error {
	return errNotImplemented
}

// EncodedSize reports the byte length of the last exported snapshot.
func (l *TrashRetentionLedger) EncodedSize() int {
	return 0
}
