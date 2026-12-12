package task

// Open registers one subscriber generation or switches to a newer one.
func (b *SubscriptionQuotaBook) Open(subjectID string, generation uint64, quota int) (SubjectView, error) {
	return SubjectView{}, errNotImplemented
}

// Generation reports the current generation of one subscriber.
func (b *SubscriptionQuotaBook) Generation(subjectID string) uint64 {
	return 0
}

// Retire marks one subscriber as retired and writes its tombstone.
func (b *SubscriptionQuotaBook) Retire(subjectID string) error {
	return errNotImplemented
}

// Retired reports whether one subscriber has been tombstoned.
func (b *SubscriptionQuotaBook) Retired(subjectID string) bool {
	return false
}

// Tombstones lists the retired subscriber identifiers in retirement order.
func (b *SubscriptionQuotaBook) Tombstones() []string {
	return nil
}

// Tombstone returns the tombstone record of one retired subscriber.
func (b *SubscriptionQuotaBook) Tombstone(subjectID string) (SubscriptionTombstone, bool) {
	return SubscriptionTombstone{}, false
}

// PruneTombstones keeps the newest tombstone records and reports how many
// older records were discarded.
func (b *SubscriptionQuotaBook) PruneTombstones(keep int) int {
	return 0
}

// ExportLedger writes the whole book into one opaque snapshot.
func (b *SubscriptionQuotaBook) ExportLedger() (SubscriptionSnapshot, error) {
	return SubscriptionSnapshot{}, errNotImplemented
}

// LoadLedger replaces the whole book with one exported snapshot.
func (b *SubscriptionQuotaBook) LoadLedger(snapshot SubscriptionSnapshot) error {
	return errNotImplemented
}

// CachedBytes reports the bytes held by the current book state.
func (b *SubscriptionQuotaBook) CachedBytes() int64 {
	return 0
}

// Outstanding reports the number of committed dispatch batches of one
// subscriber.
func (b *SubscriptionQuotaBook) Outstanding(subjectID string) int {
	return 0
}
