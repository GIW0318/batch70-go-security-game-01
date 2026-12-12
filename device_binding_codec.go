package task

// ExportLedger writes the whole book into one opaque snapshot.
func (b *DeviceBindingBook) ExportLedger() (BindingSnapshot, error) {
	return BindingSnapshot{}, errNotImplemented
}

// LoadLedger replaces the whole book with one exported snapshot.
func (b *DeviceBindingBook) LoadLedger(snapshot BindingSnapshot) error {
	return errNotImplemented
}

// CachedBytes reports the bytes held by the current book state.
func (b *DeviceBindingBook) CachedBytes() int64 {
	return 0
}

// EncodedSize reports the byte length of the last exported snapshot.
func (b *DeviceBindingBook) EncodedSize() int {
	return 0
}
