package task

// Generation reports the current generation of one topic partition.
func (x *TopicPartitionIndex) Generation(topic string, partition int) uint64 {
	return 0
}

// Retire marks one topic partition as retired and writes its tombstone.
func (x *TopicPartitionIndex) Retire(topic string, partition int) error {
	return errNotImplemented
}

// Retired reports whether one topic partition has been retired.
func (x *TopicPartitionIndex) Retired(topic string, partition int) bool {
	return false
}

// Tombstones lists the retired topic partitions in retirement order.
func (x *TopicPartitionIndex) Tombstones() []PartitionTombstone {
	return nil
}

// PruneTombstones keeps the newest tombstone records and reports how many
// older records were discarded.
func (x *TopicPartitionIndex) PruneTombstones(keep int) int {
	return 0
}
