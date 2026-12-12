package task

// ExportLedger writes the whole ledger into one opaque snapshot.
func (l *PlaylistLedger) ExportLedger() (PlaylistSnapshot, error) {
	return PlaylistSnapshot{}, errNotImplemented
}

// LoadLedger replaces the whole ledger with one exported snapshot.
func (l *PlaylistLedger) LoadLedger(snapshot PlaylistSnapshot) error {
	return errNotImplemented
}

// CachedBytes reports the bytes held by the current ledger state.
func (l *PlaylistLedger) CachedBytes() int64 {
	return 0
}

// EncodedSize reports the byte length of the last exported snapshot.
func (l *PlaylistLedger) EncodedSize() int {
	return 0
}

// EntryCount reports the number of committed entries of one playlist.
func (l *PlaylistLedger) EntryCount(playlistID string) int {
	return 0
}
