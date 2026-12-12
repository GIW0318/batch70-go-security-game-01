package task

// Generation reports the current generation of one account.
func (b *DeviceBindingBook) Generation(account string) uint64 {
	return 0
}

// Retire marks one account as retired and releases its bookkeeping.
func (b *DeviceBindingBook) Retire(account string) error {
	return errNotImplemented
}

// Retired reports whether one account has been retired.
func (b *DeviceBindingBook) Retired(account string) bool {
	return false
}

// Tombstone returns one unbind tombstone of an account by sequence.
func (b *DeviceBindingBook) Tombstone(account string, seq uint64) (UnbindTombstone, bool) {
	return UnbindTombstone{}, false
}

// Tombstones lists the unbind tombstones in release order.
func (b *DeviceBindingBook) Tombstones() []UnbindTombstone {
	return nil
}

// PruneTombstones keeps the newest tombstone records and reports how many
// older records were discarded.
func (b *DeviceBindingBook) PruneTombstones(keep int) int {
	return 0
}
