package task

// Generation reports the current generation of one address block.
func (l *ReputationLedger) Generation(block string) uint64 {
	return 0
}

// Retire marks one address block as retired and writes its tombstone.
func (l *ReputationLedger) Retire(block string) error {
	return errNotImplemented
}

// Retired reports whether one address block has been retired.
func (l *ReputationLedger) Retired(block string) bool {
	return false
}

// Tombstones lists the retired address blocks in retirement order.
func (l *ReputationLedger) Tombstones() []BlockTombstone {
	return nil
}

// PruneTombstones keeps the newest tombstone records and reports how many
// older records were discarded.
func (l *ReputationLedger) PruneTombstones(keep int) int {
	return 0
}

// Outstanding reports the number of committed debits of one address block.
func (l *ReputationLedger) Outstanding(block string) int {
	return 0
}

// Remaining reports the score quota still available to one address block.
func (l *ReputationLedger) Remaining(block string) int {
	return 0
}
