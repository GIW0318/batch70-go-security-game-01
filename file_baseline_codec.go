package task

// ExportLedger writes the whole index into one opaque snapshot.
func (x *FileBaselineIndex) ExportLedger() (BaselineSnapshot, error) {
	return BaselineSnapshot{}, errNotImplemented
}

// LoadLedger replaces the whole index with one exported snapshot.
func (x *FileBaselineIndex) LoadLedger(snapshot BaselineSnapshot) error {
	return errNotImplemented
}

// CachedBytes reports the bytes held by the current index state.
func (x *FileBaselineIndex) CachedBytes() int64 {
	return 0
}

// EncodedSize reports the byte length of the last exported snapshot.
func (x *FileBaselineIndex) EncodedSize() int {
	return 0
}

// IndexSize reports how many digest keys the index currently addresses.
func (x *FileBaselineIndex) IndexSize() int {
	return 0
}
