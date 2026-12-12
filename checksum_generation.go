package task

// Rebuild moves one block to a new generation and drops the index material of
// the generation it leaves behind.
func (x *ChecksumIndex) Rebuild(blockID string, generation uint64, size int64) (BlockView, error) {
	return BlockView{}, errNotImplemented
}

// Retire marks one block as retired and writes its tombstone.
func (x *ChecksumIndex) Retire(blockID string) error {
	return errNotImplemented
}

// Retired reports whether one block has been tombstoned.
func (x *ChecksumIndex) Retired(blockID string) bool {
	return false
}

// Tombstones lists the retired block identifiers in retirement order.
func (x *ChecksumIndex) Tombstones() []string {
	return nil
}

// Tombstone returns the tombstone record of one retired block.
func (x *ChecksumIndex) Tombstone(blockID string) (IndexTombstone, bool) {
	return IndexTombstone{}, false
}

// PruneTombstones keeps the newest tombstone records and reports how many
// older records were discarded.
func (x *ChecksumIndex) PruneTombstones(keep int) int {
	return 0
}

// Outstanding reports the merged digest entries held by one block.
func (x *ChecksumIndex) Outstanding(blockID string) int {
	return 0
}
