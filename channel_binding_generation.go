package task

// Generation reports the current generation of one channel.
func (x *ChannelBindingIndex) Generation(channel string) uint64 {
	return 0
}

// Retire marks one channel as retired and writes its tombstone.
func (x *ChannelBindingIndex) Retire(channel string) error {
	return errNotImplemented
}

// Retired reports whether one channel has been retired.
func (x *ChannelBindingIndex) Retired(channel string) bool {
	return false
}

// Tombstones lists the retired channels in retirement order.
func (x *ChannelBindingIndex) Tombstones() []ChannelTombstone {
	return nil
}

// Tombstone returns the tombstone record of one retired channel.
func (x *ChannelBindingIndex) Tombstone(channel string) (ChannelTombstone, bool) {
	return ChannelTombstone{}, false
}

// PruneTombstones keeps the newest tombstone records and reports how many
// older records were discarded.
func (x *ChannelBindingIndex) PruneTombstones(keep int) int {
	return 0
}
