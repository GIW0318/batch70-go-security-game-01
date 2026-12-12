package task

// Generation reports the current generation of one intelligence feed.
func (b *IntelFeedBook) Generation(feedID string) uint64 {
	return 0
}

// Retire marks one feed as retired and writes its tombstone.
func (b *IntelFeedBook) Retire(feedID string) error {
	return errNotImplemented
}

// Retired reports whether one feed has been tombstoned.
func (b *IntelFeedBook) Retired(feedID string) bool {
	return false
}

// Tombstones lists the retired feed identifiers in retirement order.
func (b *IntelFeedBook) Tombstones() []FeedTombstone {
	return nil
}

// Tombstone returns the tombstone record of one retired feed.
func (b *IntelFeedBook) Tombstone(feedID string) (FeedTombstone, bool) {
	return FeedTombstone{}, false
}

// PruneTombstones keeps the newest tombstone records and reports how many
// older records were discarded.
func (b *IntelFeedBook) PruneTombstones(keep int) int {
	return 0
}

// ExportLedger writes the whole book into one opaque snapshot.
func (b *IntelFeedBook) ExportLedger() (FeedSnapshot, error) {
	return FeedSnapshot{}, errNotImplemented
}

// LoadLedger replaces the whole book with one exported snapshot.
func (b *IntelFeedBook) LoadLedger(snapshot FeedSnapshot) error {
	return errNotImplemented
}

// CachedBytes reports the bytes held by the current book state.
func (b *IntelFeedBook) CachedBytes() int64 {
	return 0
}
