package task

// Retire marks one rigid body as retired and writes its tombstone.
func (b *RigidbodyBook) Retire(bodyID string) error {
	return errNotImplemented
}

// Retired reports whether one rigid body has been retired.
func (b *RigidbodyBook) Retired(bodyID string) bool {
	return false
}

// ExportBook writes the whole book into one opaque snapshot.
func (b *RigidbodyBook) ExportBook() (BookSnapshot, error) {
	return BookSnapshot{}, errNotImplemented
}

// LoadBook replaces the whole book with one exported snapshot.
func (b *RigidbodyBook) LoadBook(snapshot BookSnapshot) error {
	return errNotImplemented
}

// CachedBytes reports the bytes held by the current book state.
func (b *RigidbodyBook) CachedBytes() int64 {
	return 0
}

// EncodedSize reports the byte length of the last exported snapshot.
func (b *RigidbodyBook) EncodedSize() int {
	return 0
}

// Tombstones lists the retired body identifiers in retirement order.
func (b *RigidbodyBook) Tombstones() []string {
	return nil
}

// Tombstone returns the tombstone record of one retired rigid body.
func (b *RigidbodyBook) Tombstone(bodyID string) (TombstoneView, bool) {
	return TombstoneView{}, false
}

// PruneTombstones keeps the newest tombstone records and reports how many
// older records were discarded.
func (b *RigidbodyBook) PruneTombstones(keep int) int {
	return 0
}
