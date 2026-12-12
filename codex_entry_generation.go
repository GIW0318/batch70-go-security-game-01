package task

// Retire marks one codex entry as retired and writes its tombstone.
func (x *CodexEntryIndex) Retire(entryID string) error {
	return errNotImplemented
}

// Retired reports whether one codex entry has been retired.
func (x *CodexEntryIndex) Retired(entryID string) bool {
	return false
}

// Generation reports the current generation of one codex entry.
func (x *CodexEntryIndex) Generation(entryID string) uint64 {
	return 0
}

// Tombstones lists the retired codex entry identifiers in retirement order.
func (x *CodexEntryIndex) Tombstones() []string {
	return nil
}

// Tombstone returns the tombstone record of one retired codex entry.
func (x *CodexEntryIndex) Tombstone(entryID string) (CodexTombstone, bool) {
	return CodexTombstone{}, false
}

// PruneTombstones keeps the newest tombstone records and reports how many
// older records were discarded.
func (x *CodexEntryIndex) PruneTombstones(keep int) int {
	return 0
}

// TombstoneBytes reports the resident bytes held by the tombstone records.
func (x *CodexEntryIndex) TombstoneBytes() int64 {
	return 0
}
