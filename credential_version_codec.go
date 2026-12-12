package task

// ExportLedger writes the whole ledger into one opaque snapshot.
func (l *CredentialVersionLedger) ExportLedger() (CredentialSnapshot, error) {
	return CredentialSnapshot{}, errNotImplemented
}

// LoadLedger replaces the whole ledger with one exported snapshot.
func (l *CredentialVersionLedger) LoadLedger(snapshot CredentialSnapshot) error {
	return errNotImplemented
}

// CachedBytes reports the bytes held by the current ledger state.
func (l *CredentialVersionLedger) CachedBytes() int64 {
	return 0
}

// EncodedSize reports the byte length of the last exported snapshot.
func (l *CredentialVersionLedger) EncodedSize() int {
	return 0
}
