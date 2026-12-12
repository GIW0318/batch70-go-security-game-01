package task

// Retire marks one container as retired and writes its tombstone.
func (b *InventorySlotBook) Retire(containerID string) error {
	return errNotImplemented
}

// Retired reports whether one container has been tombstoned.
func (b *InventorySlotBook) Retired(containerID string) bool {
	return false
}

// Tombstones lists the retired container identifiers in retirement order.
func (b *InventorySlotBook) Tombstones() []string {
	return nil
}

// Tombstone returns the tombstone record of one retired container.
func (b *InventorySlotBook) Tombstone(containerID string) (SlotTombstone, bool) {
	return SlotTombstone{}, false
}

// PruneTombstones keeps the newest tombstone records and reports how many
// older records were discarded.
func (b *InventorySlotBook) PruneTombstones(keep int) int {
	return 0
}

// ExportLedger writes the whole book into one opaque snapshot.
func (b *InventorySlotBook) ExportLedger() (SlotSnapshot, error) {
	return SlotSnapshot{}, errNotImplemented
}

// LoadLedger replaces the whole book with one exported snapshot.
func (b *InventorySlotBook) LoadLedger(snapshot SlotSnapshot) error {
	return errNotImplemented
}
