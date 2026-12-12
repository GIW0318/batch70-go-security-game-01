package task

// ExportLedger writes the whole index into one opaque snapshot.
func (x *MaterialVariantIndex) ExportLedger() (LedgerSnapshot, error) {
	return LedgerSnapshot{}, errNotImplemented
}

// LoadLedger replaces the whole index with one exported snapshot.
func (x *MaterialVariantIndex) LoadLedger(snapshot LedgerSnapshot) error {
	return errNotImplemented
}

// CachedBytes reports the bytes held by the current index state.
func (x *MaterialVariantIndex) CachedBytes() int64 {
	return 0
}
