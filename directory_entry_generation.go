package task

// Open registers one directory generation and reports its view.
func (x *DirectoryEntryIndex) Open(directoryID string, generation uint64, capacity int) (DirectoryView, error) {
	return DirectoryView{}, errNotImplemented
}

// Generation reports the current generation of one directory.
func (x *DirectoryEntryIndex) Generation(directoryID string) uint64 {
	return 0
}

// Retire marks one directory as retired and writes its tombstone.
func (x *DirectoryEntryIndex) Retire(directoryID string) error {
	return errNotImplemented
}

// Retired reports whether one directory has been tombstoned.
func (x *DirectoryEntryIndex) Retired(directoryID string) bool {
	return false
}

// Tombstones lists the retired directory identifiers in retirement order.
func (x *DirectoryEntryIndex) Tombstones() []string {
	return nil
}

// Tombstone returns the tombstone record of one retired directory.
func (x *DirectoryEntryIndex) Tombstone(directoryID string) (DirectoryTombstone, bool) {
	return DirectoryTombstone{}, false
}

// PruneTombstones keeps the newest tombstone records and reports how many
// older records were discarded.
func (x *DirectoryEntryIndex) PruneTombstones(keep int) int {
	return 0
}
