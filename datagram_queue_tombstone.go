package task

// Retire marks one queue as retired and writes its tombstone.
func (b *DatagramQueueBook) Retire(queueID string) error {
	return errNotImplemented
}

// Retired reports whether one queue has been tombstoned.
func (b *DatagramQueueBook) Retired(queueID string) bool {
	return false
}

// Discards lists the discard records of one queue in discard order.
func (b *DatagramQueueBook) Discards(queueID string) []DiscardView {
	return nil
}

// Discard returns the discard record of one datagram batch.
func (b *DatagramQueueBook) Discard(queueID string, batch uint64) (DiscardView, bool) {
	return DiscardView{}, false
}

// Tombstones lists the retired queue identifiers in retirement order.
func (b *DatagramQueueBook) Tombstones() []string {
	return nil
}

// Tombstone returns the tombstone record of one retired queue.
func (b *DatagramQueueBook) Tombstone(queueID string) (QueueTombstone, bool) {
	return QueueTombstone{}, false
}

// PruneTombstones keeps the newest tombstone records and reports how many
// older records were discarded.
func (b *DatagramQueueBook) PruneTombstones(keep int) int {
	return 0
}
