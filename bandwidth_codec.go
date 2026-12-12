package task

// ExportLedger writes the whole book into one opaque snapshot.
func (b *BandwidthQuotaBook) ExportLedger() (ChannelSnapshot, error) {
	return ChannelSnapshot{}, errNotImplemented
}

// LoadLedger replaces the whole book with one exported snapshot.
func (b *BandwidthQuotaBook) LoadLedger(snapshot ChannelSnapshot) error {
	return errNotImplemented
}

// CachedBytes reports the bytes held by the current book state.
func (b *BandwidthQuotaBook) CachedBytes() int64 {
	return 0
}

// EncodedSize reports the byte length of the last exported snapshot.
func (b *BandwidthQuotaBook) EncodedSize() int {
	return 0
}
