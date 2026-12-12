package task

// ExportLedger writes the whole index into one opaque snapshot.
func (i *LootTombstoneIndex) ExportLedger() (LootSnapshot, error) {
	return LootSnapshot{}, errNotImplemented
}

// LoadLedger replaces the whole index with one exported snapshot.
func (i *LootTombstoneIndex) LoadLedger(snapshot LootSnapshot) error {
	return errNotImplemented
}

// CachedBytes reports the bytes held by the current index state.
func (i *LootTombstoneIndex) CachedBytes() int64 {
	return 0
}

// EncodedSize reports the byte length of the last exported snapshot.
func (i *LootTombstoneIndex) EncodedSize() int {
	return 0
}

// Outstanding reports the number of pickup marks of one drop.
func (i *LootTombstoneIndex) Outstanding(dropID string) int {
	return 0
}
