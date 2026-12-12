package task

// Retire marks one drop as retired and writes its tombstone.
func (i *LootTombstoneIndex) Retire(dropID string) error {
	return errNotImplemented
}

// Retired reports whether one drop has been tombstoned.
func (i *LootTombstoneIndex) Retired(dropID string) bool {
	return false
}

// Tombstones lists the retired drop identifiers in retirement order.
func (i *LootTombstoneIndex) Tombstones() []string {
	return nil
}

// Tombstone returns the tombstone record of one retired drop.
func (i *LootTombstoneIndex) Tombstone(dropID string) (LootTombstone, bool) {
	return LootTombstone{}, false
}

// PruneTombstones compacts the tombstone table down to the newest records and
// reports how many older records were discarded.
func (i *LootTombstoneIndex) PruneTombstones(keep int) int {
	return 0
}

// TombstoneBytes reports the resident bytes held by the tombstone records.
func (i *LootTombstoneIndex) TombstoneBytes() int64 {
	return 0
}

// TombstoneCompares reports the key comparisons spent on tombstone lookups.
func (i *LootTombstoneIndex) TombstoneCompares() int64 {
	return 0
}
