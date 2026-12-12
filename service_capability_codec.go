package task

// ExportLedger writes the whole ledger into one opaque snapshot.
func (l *ServiceCapabilityLedger) ExportLedger() (ServiceSnapshot, error) {
	return ServiceSnapshot{}, errNotImplemented
}

// LoadLedger replaces the whole ledger with one exported snapshot.
func (l *ServiceCapabilityLedger) LoadLedger(snapshot ServiceSnapshot) error {
	return errNotImplemented
}

// CachedBytes reports the bytes held by the current ledger state.
func (l *ServiceCapabilityLedger) CachedBytes() int64 {
	return 0
}

// EncodedSize reports the byte length of the last exported snapshot.
func (l *ServiceCapabilityLedger) EncodedSize() int {
	return 0
}
