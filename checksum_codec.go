package task

// ExportLedger writes the whole index into one opaque snapshot.
func (x *ChecksumIndex) ExportLedger() (IndexSnapshot, error) {
	return IndexSnapshot{}, errNotImplemented
}

// LoadLedger replaces the whole index with one exported snapshot.
func (x *ChecksumIndex) LoadLedger(snapshot IndexSnapshot) error {
	return errNotImplemented
}

// CachedBytes reports the bytes held by the current index state.
func (x *ChecksumIndex) CachedBytes() int64 {
	return 0
}

// EncodedSize reports the byte length of the last exported snapshot.
func (x *ChecksumIndex) EncodedSize() int {
	return 0
}
