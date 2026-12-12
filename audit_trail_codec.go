package task

// ExportLedger writes the whole index into one opaque snapshot.
func (l *AuditTrailIndex) ExportLedger() (AuditSnapshot, error) {
	return AuditSnapshot{}, errNotImplemented
}

// LoadLedger replaces the whole index with one exported snapshot.
func (l *AuditTrailIndex) LoadLedger(snapshot AuditSnapshot) error {
	return errNotImplemented
}

// CachedBytes reports the bytes held by the current index state.
func (l *AuditTrailIndex) CachedBytes() int64 {
	return 0
}
