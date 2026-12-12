package task

// ExportLedger writes the whole ledger into one opaque snapshot.
func (l *AchievementLedger) ExportLedger() (LedgerSnapshot, error) {
	return LedgerSnapshot{}, errNotImplemented
}

// LoadLedger replaces the whole ledger with one exported snapshot.
func (l *AchievementLedger) LoadLedger(snapshot LedgerSnapshot) error {
	return errNotImplemented
}

// CachedBytes reports the bytes held by the current ledger state.
func (l *AchievementLedger) CachedBytes() int64 {
	return 0
}

// EncodedSize reports the byte length of the last exported snapshot.
func (l *AchievementLedger) EncodedSize() int {
	return 0
}

// Outstanding reports the number of accumulated events of one progress record.
func (l *AchievementLedger) Outstanding(achievementID, playerID string) int {
	return 0
}
