package task

// Open registers one track generation or advances an active track.
func (l *SubtitleTrackLedger) Open(trackID string, generation uint64, capacity int) (TrackView, error) {
	return TrackView{}, errNotImplemented
}

// Retire marks one track as retired and writes its tombstone.
func (l *SubtitleTrackLedger) Retire(trackID string) error {
	return errNotImplemented
}

// Retired reports whether one track has been tombstoned.
func (l *SubtitleTrackLedger) Retired(trackID string) bool {
	return false
}

// Tombstones lists the retired track identifiers in retirement order.
func (l *SubtitleTrackLedger) Tombstones() []string {
	return nil
}

// Tombstone returns the tombstone record of one retired track.
func (l *SubtitleTrackLedger) Tombstone(trackID string) (TrackTombstone, bool) {
	return TrackTombstone{}, false
}

// PruneTombstones keeps the newest tombstone records and reports how many
// older records were discarded.
func (l *SubtitleTrackLedger) PruneTombstones(keep int) int {
	return 0
}

// Outstanding reports the number of sealed shift batches of one track.
func (l *SubtitleTrackLedger) Outstanding(trackID string) int {
	return 0
}
