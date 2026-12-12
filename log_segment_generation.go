package task

// Generation reports the current generation of one log stream.
func (x *LogSegmentIndex) Generation(stream string) uint64 {
	return 0
}

// Retire marks one log stream as retired and writes its tombstone.
func (x *LogSegmentIndex) Retire(stream string) error {
	return errNotImplemented
}

// Retired reports whether one log stream has been tombstoned.
func (x *LogSegmentIndex) Retired(stream string) bool {
	return false
}

// Tombstones lists the retired log streams in retirement order.
func (x *LogSegmentIndex) Tombstones() []SegmentTombstone {
	return nil
}

// Tombstone returns the tombstone record of one retired log stream.
func (x *LogSegmentIndex) Tombstone(stream string) (SegmentTombstone, bool) {
	return SegmentTombstone{}, false
}

// PruneTombstones keeps the newest tombstone records and reports how many
// older records were discarded.
func (x *LogSegmentIndex) PruneTombstones(keep int) int {
	return 0
}
