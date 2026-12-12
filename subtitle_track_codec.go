package task

// ExportLedger writes the whole ledger into one opaque snapshot.
func (l *SubtitleTrackLedger) ExportLedger() (TrackSnapshot, error) {
	return TrackSnapshot{}, errNotImplemented
}

// LoadLedger replaces the whole ledger with one exported snapshot.
func (l *SubtitleTrackLedger) LoadLedger(snapshot TrackSnapshot) error {
	return errNotImplemented
}
