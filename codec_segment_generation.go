package task

// Open registers one segment generation or advances an active segment.
func (l *CodecSegmentLedger) Open(segmentID string, generation uint64, capacity int) (SegmentView, error) {
	return SegmentView{}, errNotImplemented
}

// Attach registers one encoding pass on a segment generation.
func (l *CodecSegmentLedger) Attach(segmentID, pass string, weight int) (PassView, error) {
	return PassView{}, errNotImplemented
}

// Retire marks one segment as retired and writes its tombstone.
func (l *CodecSegmentLedger) Retire(segmentID string) error {
	return errNotImplemented
}

// Retired reports whether one segment has been tombstoned.
func (l *CodecSegmentLedger) Retired(segmentID string) bool {
	return false
}

// Tombstones lists the retired segment identifiers in retirement order.
func (l *CodecSegmentLedger) Tombstones() []string {
	return nil
}

// Tombstone returns the tombstone record of one retired segment.
func (l *CodecSegmentLedger) Tombstone(segmentID string) (SegmentTombstone, bool) {
	return SegmentTombstone{}, false
}

// PruneTombstones keeps the newest tombstone records and reports how many
// older records were discarded.
func (l *CodecSegmentLedger) PruneTombstones(keep int) int {
	return 0
}

// Outstanding reports the number of sealed rounds of one segment.
func (l *CodecSegmentLedger) Outstanding(segmentID string) int {
	return 0
}
