package task

// ExportLedger writes the whole ledger into one opaque snapshot.
func (l *CodecSegmentLedger) ExportLedger() (SegmentSnapshot, error) {
	return SegmentSnapshot{}, errNotImplemented
}

// LoadLedger replaces the whole ledger with one exported snapshot.
func (l *CodecSegmentLedger) LoadLedger(snapshot SegmentSnapshot) error {
	return errNotImplemented
}
