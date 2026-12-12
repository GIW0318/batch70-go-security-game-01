package task

// ExportLedger writes the whole ledger into one opaque snapshot.
func (l *ColdArchiveLedger) ExportLedger() (ArchiveSnapshot, error) {
	return ArchiveSnapshot{}, errNotImplemented
}

// LoadLedger replaces the whole ledger with one exported snapshot.
func (l *ColdArchiveLedger) LoadLedger(snapshot ArchiveSnapshot) error {
	return errNotImplemented
}

// CachedBytes reports the bytes held by the current ledger state.
func (l *ColdArchiveLedger) CachedBytes() int64 {
	return 0
}

// EncodedSize reports the byte length of the last exported snapshot.
func (l *ColdArchiveLedger) EncodedSize() int {
	return 0
}

// Outstanding reports the number of sealed batches of one archive.
func (l *ColdArchiveLedger) Outstanding(archiveID string) int {
	return 0
}
