package task

// Open registers one channel generation or advances an older one.
func (b *BandwidthQuotaBook) Open(channelID string, generation uint64, pool int) (ChannelView, error) {
	return ChannelView{}, errNotImplemented
}

// Generation reports the current generation of one channel.
func (b *BandwidthQuotaBook) Generation(channelID string) uint64 {
	return 0
}

// Retire marks one channel as retired and writes its tombstone.
func (b *BandwidthQuotaBook) Retire(channelID string) error {
	return errNotImplemented
}

// Retired reports whether one channel has been tombstoned.
func (b *BandwidthQuotaBook) Retired(channelID string) bool {
	return false
}

// Tombstones lists the retired channel identifiers in retirement order.
func (b *BandwidthQuotaBook) Tombstones() []string {
	return nil
}

// Tombstone returns the newest tombstone record of one channel.
func (b *BandwidthQuotaBook) Tombstone(channelID string) (ChannelTombstone, bool) {
	return ChannelTombstone{}, false
}
