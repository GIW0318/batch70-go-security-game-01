package task

// ExportLedger writes the whole book into one opaque snapshot.
func (b *ExtentQuotaBook) ExportLedger() (BookSnapshot, error) {
	return BookSnapshot{}, errNotImplemented
}

// LoadLedger replaces the whole book with one exported snapshot.
func (b *ExtentQuotaBook) LoadLedger(snapshot BookSnapshot) error {
	return errNotImplemented
}

// CachedBytes reports the bytes held by the current book state.
func (b *ExtentQuotaBook) CachedBytes() int64 {
	return 0
}

// EncodedSize reports the byte length of the last exported snapshot.
func (b *ExtentQuotaBook) EncodedSize() int {
	return 0
}
