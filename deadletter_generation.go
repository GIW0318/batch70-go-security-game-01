package task

// Generation reports the current generation of one dead letter queue.
func (b *DeadLetterBook) Generation(queue string) uint64 {
	return 0
}

// Retire marks one dead letter queue as retired and writes its tombstone.
func (b *DeadLetterBook) Retire(queue string) error {
	return errNotImplemented
}

// Retired reports whether one dead letter queue has been retired.
func (b *DeadLetterBook) Retired(queue string) bool {
	return false
}

// Tombstones lists the retired dead letter queues in retirement order.
func (b *DeadLetterBook) Tombstones() []LetterTombstone {
	return nil
}

// Tombstone returns the tombstone record of one retired dead letter queue.
func (b *DeadLetterBook) Tombstone(queue string) (LetterTombstone, bool) {
	return LetterTombstone{}, false
}

// PruneTombstones keeps the newest tombstone records and reports how many
// older records were discarded.
func (b *DeadLetterBook) PruneTombstones(keep int) int {
	return 0
}
