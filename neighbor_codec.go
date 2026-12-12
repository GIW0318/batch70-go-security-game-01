package task

// ExportLedger writes the whole book into one opaque snapshot.
func (b *NeighborTableBook) ExportLedger() (NeighborSnapshot, error) {
	return NeighborSnapshot{}, errNotImplemented
}

// LoadLedger replaces the whole book with one exported snapshot.
func (b *NeighborTableBook) LoadLedger(snapshot NeighborSnapshot) error {
	return errNotImplemented
}

// CachedBytes reports the bytes held by the current book state.
func (b *NeighborTableBook) CachedBytes() int64 {
	return 0
}

// EncodedSize reports the byte length of the last exported snapshot.
func (b *NeighborTableBook) EncodedSize() int {
	return 0
}
