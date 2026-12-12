package task

// Generation reports the current generation of one finding.
func (x *FindingDedupIndex) Generation(findingID string) uint64 {
	return 0
}

// Retire marks one finding as retired and writes its tombstone.
func (x *FindingDedupIndex) Retire(findingID string) error {
	return errNotImplemented
}

// Retired reports whether one finding has been tombstoned.
func (x *FindingDedupIndex) Retired(findingID string) bool {
	return false
}

// Tombstones lists the retired finding identifiers in retirement order.
func (x *FindingDedupIndex) Tombstones() []FindingTombstone {
	return nil
}

// Tombstone returns the tombstone record of one retired finding.
func (x *FindingDedupIndex) Tombstone(findingID string) (FindingTombstone, bool) {
	return FindingTombstone{}, false
}

// PruneTombstones keeps the newest tombstone records and reports how many
// older records were discarded.
func (x *FindingDedupIndex) PruneTombstones(keep int) int {
	return 0
}
