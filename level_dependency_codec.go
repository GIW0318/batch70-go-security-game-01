package task

// ExportLedger writes the whole ledger into one opaque snapshot.
func (l *LevelDependencyLedger) ExportLedger() (LedgerSnapshot, error) {
	return LedgerSnapshot{}, errNotImplemented
}

// LoadLedger replaces the whole ledger with one exported snapshot.
func (l *LevelDependencyLedger) LoadLedger(snapshot LedgerSnapshot) error {
	return errNotImplemented
}

// Outstanding reports the number of committed batches of one level.
func (l *LevelDependencyLedger) Outstanding(levelID string) int {
	return 0
}
