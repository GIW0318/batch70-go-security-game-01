package task

// ExportLedger writes the whole index into one opaque snapshot.
func (x *FindingDedupIndex) ExportLedger() (DedupSnapshot, error) {
	return DedupSnapshot{}, errNotImplemented
}

// LoadLedger replaces the whole index with one exported snapshot.
func (x *FindingDedupIndex) LoadLedger(snapshot DedupSnapshot) error {
	return errNotImplemented
}

// CachedBytes reports the bytes held by the current index state.
func (x *FindingDedupIndex) CachedBytes() int64 {
	return 0
}

// EncodedSize reports the byte length of the last exported snapshot.
func (x *FindingDedupIndex) EncodedSize() int {
	return 0
}
