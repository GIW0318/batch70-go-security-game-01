package task

// Retire marks one party as retired and writes its tombstone.
func (b *PartySeatBook) Retire(partyID string) error {
	return errNotImplemented
}

// Retired reports whether one party has been tombstoned.
func (b *PartySeatBook) Retired(partyID string) bool {
	return false
}

// Tombstones lists the retired party identifiers in retirement order.
func (b *PartySeatBook) Tombstones() []string {
	return nil
}

// Tombstone returns the tombstone record of one retired party.
func (b *PartySeatBook) Tombstone(partyID string) (SeatTombstone, bool) {
	return SeatTombstone{}, false
}
