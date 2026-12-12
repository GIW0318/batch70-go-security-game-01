package task

// Retire marks one pool as retired and writes its tombstone.
func (l *AddressPoolLedger) Retire(poolID string) error {
	return errNotImplemented
}

// Releases lists the release records of one pool in release order.
func (l *AddressPoolLedger) Releases(poolID string) []ReleaseView {
	return nil
}

// Release returns the release record of one address.
func (l *AddressPoolLedger) Release(poolID, address string) (ReleaseView, bool) {
	return ReleaseView{}, false
}

// Tombstones lists the retired pool identifiers in retirement order.
func (l *AddressPoolLedger) Tombstones() []string {
	return nil
}

// Tombstone returns the tombstone record of one retired pool.
func (l *AddressPoolLedger) Tombstone(poolID string) (PoolTombstone, bool) {
	return PoolTombstone{}, false
}

// PruneTombstones keeps the newest tombstone records and reports how many
// older records were discarded.
func (l *AddressPoolLedger) PruneTombstones(keep int) int {
	return 0
}
