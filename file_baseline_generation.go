package task

// Generation reports the current generation of one file baseline.
func (x *FileBaselineIndex) Generation(baseline string) uint64 {
	return 0
}

// Retire marks one file baseline as retired and writes its tombstone.
func (x *FileBaselineIndex) Retire(baseline string) error {
	return errNotImplemented
}

// Retired reports whether one file baseline has been retired.
func (x *FileBaselineIndex) Retired(baseline string) bool {
	return false
}

// Tombstones lists the retired file baselines in retirement order.
func (x *FileBaselineIndex) Tombstones() []BaselineTombstone {
	return nil
}

// Tombstone returns the tombstone record of one retired file baseline.
func (x *FileBaselineIndex) Tombstone(baseline string) (BaselineTombstone, bool) {
	return BaselineTombstone{}, false
}

// PruneTombstones keeps the newest tombstone records and reports how many
// older records were discarded.
func (x *FileBaselineIndex) PruneTombstones(keep int) int {
	return 0
}

// TombstoneBytes reports the resident bytes held by the tombstone records.
func (x *FileBaselineIndex) TombstoneBytes() int64 {
	return 0
}
