package task

// ExportIndex writes the whole index into one opaque snapshot.
func (x *WALSegmentIndex) ExportIndex() (SegmentSnapshot, error) {
	return SegmentSnapshot{}, errNotImplemented
}

// LoadIndex replaces the whole index with one exported snapshot.
func (x *WALSegmentIndex) LoadIndex(snapshot SegmentSnapshot) error {
	return errNotImplemented
}

// EncodedSize reports the byte length of the last exported snapshot.
func (x *WALSegmentIndex) EncodedSize() int {
	return 0
}
