package task

// Open registers one neighbor table generation or advances an older one.
func (b *NeighborTableBook) Open(tableID string, generation uint64) (TableView, error) {
	return TableView{}, errNotImplemented
}

// Generation reports the current generation of one neighbor table.
func (b *NeighborTableBook) Generation(tableID string) uint64 {
	return 0
}

// Retire marks one neighbor table as retired and writes its tombstone.
func (b *NeighborTableBook) Retire(tableID string) error {
	return errNotImplemented
}

// Retired reports whether one neighbor table has been tombstoned.
func (b *NeighborTableBook) Retired(tableID string) bool {
	return false
}

// Tombstones lists the retired table identifiers in retirement order.
func (b *NeighborTableBook) Tombstones() []string {
	return nil
}

// Tombstone returns the newest tombstone record of one table.
func (b *NeighborTableBook) Tombstone(tableID string) (NeighborTombstone, bool) {
	return NeighborTombstone{}, false
}

// PruneTombstones keeps the newest tombstone records and reports how many
// older records were discarded.
func (b *NeighborTableBook) PruneTombstones(keep int) int {
	return 0
}
