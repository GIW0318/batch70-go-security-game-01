package task

// Generation reports the current generation of one playlist.
func (l *PlaylistLedger) Generation(playlistID string) uint64 {
	return 0
}

// Retire marks one playlist as retired and writes its tombstone.
func (l *PlaylistLedger) Retire(playlistID string) error {
	return errNotImplemented
}

// Retired reports whether one playlist has been tombstoned.
func (l *PlaylistLedger) Retired(playlistID string) bool {
	return false
}

// Tombstones lists the superseded and retired generations in record order.
func (l *PlaylistLedger) Tombstones() []PlaylistTombstone {
	return nil
}

// Tombstone returns the newest tombstone record of one playlist.
func (l *PlaylistLedger) Tombstone(playlistID string) (PlaylistTombstone, bool) {
	return PlaylistTombstone{}, false
}

// PruneTombstones keeps the newest tombstone records and reports how many
// older records were discarded.
func (l *PlaylistLedger) PruneTombstones(keep int) int {
	return 0
}
