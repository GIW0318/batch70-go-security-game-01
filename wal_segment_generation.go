package task

// Generation reports the current generation of one segment.
func (x *WALSegmentIndex) Generation(segmentID string) uint64 {
	return 0
}

// Retire closes one fully durable segment and writes its tombstone.
func (x *WALSegmentIndex) Retire(segmentID string) error {
	return errNotImplemented
}

// Tombstones lists the retired segments in retirement order.
func (x *WALSegmentIndex) Tombstones() []SegmentTombstone {
	return nil
}

// Tombstone returns the tombstone record of one retired segment.
func (x *WALSegmentIndex) Tombstone(segmentID string) (SegmentTombstone, bool) {
	return SegmentTombstone{}, false
}

// PruneTombstones keeps the newest tombstone records and reports how many
// older records were discarded.
func (x *WALSegmentIndex) PruneTombstones(keep int) int {
	return 0
}
