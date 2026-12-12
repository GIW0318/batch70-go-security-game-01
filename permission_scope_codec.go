package task

// ExportLedger writes the whole ledger into one opaque snapshot.
func (l *PermissionScopeLedger) ExportLedger() (ScopeSnapshot, error) {
	return ScopeSnapshot{}, errNotImplemented
}

// LoadLedger replaces the whole ledger with one exported snapshot.
func (l *PermissionScopeLedger) LoadLedger(snapshot ScopeSnapshot) error {
	return errNotImplemented
}

// CachedBytes reports the bytes held by the current ledger state.
func (l *PermissionScopeLedger) CachedBytes() int64 {
	return 0
}

// EncodedSize reports the byte length of the last exported snapshot.
func (l *PermissionScopeLedger) EncodedSize() int {
	return 0
}
