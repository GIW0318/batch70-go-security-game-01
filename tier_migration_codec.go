package task

// Retire marks one object as retired and writes its tombstone.
func (l *TierMigrationLedger) Retire(objectID string) error {
	return errNotImplemented
}

// Retired reports whether one object has been tombstoned.
func (l *TierMigrationLedger) Retired(objectID string) bool {
	return false
}

// Tombstones lists the retired object identifiers in retirement order.
func (l *TierMigrationLedger) Tombstones() []string {
	return nil
}

// Tombstone returns the tombstone record of one retired object.
func (l *TierMigrationLedger) Tombstone(objectID string) (ObjectTombstone, bool) {
	return ObjectTombstone{}, false
}

// PruneTombstones keeps the newest tombstone records and reports how many
// older records were discarded.
func (l *TierMigrationLedger) PruneTombstones(keep int) int {
	return 0
}

// Stats reports the counters of the ledger.
func (l *TierMigrationLedger) Stats() LedgerStats {
	return LedgerStats{}
}

// ExportLedger writes the whole ledger into one opaque snapshot.
func (l *TierMigrationLedger) ExportLedger() (LedgerSnapshot, error) {
	return LedgerSnapshot{}, errNotImplemented
}

// LoadLedger replaces the whole ledger with one exported snapshot.
func (l *TierMigrationLedger) LoadLedger(snapshot LedgerSnapshot) error {
	return errNotImplemented
}

// CachedBytes reports the bytes held by the current ledger state.
func (l *TierMigrationLedger) CachedBytes() int64 {
	return 0
}

// EncodedSize reports the byte length of the last exported snapshot.
func (l *TierMigrationLedger) EncodedSize() int {
	return 0
}
