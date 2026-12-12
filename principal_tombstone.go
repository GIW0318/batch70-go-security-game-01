package task

// Generation reports the current generation of one principal.
func (l *PrincipalLedger) Generation(principal string) uint64 {
	return 0
}

// Retire marks one principal as retired and writes its tombstone.
func (l *PrincipalLedger) Retire(principal string) error {
	return errNotImplemented
}

// Retired reports whether one principal has been tombstoned.
func (l *PrincipalLedger) Retired(principal string) bool {
	return false
}

// Tombstones lists the retired principal identifiers in retirement order.
func (l *PrincipalLedger) Tombstones() []string {
	return nil
}

// Tombstone returns the tombstone record of one retired principal.
func (l *PrincipalLedger) Tombstone(principal string) (PrincipalTombstone, bool) {
	return PrincipalTombstone{}, false
}

// PruneTombstones keeps the newest tombstone records and reports how many
// older records were discarded.
func (l *PrincipalLedger) PruneTombstones(keep int) int {
	return 0
}
