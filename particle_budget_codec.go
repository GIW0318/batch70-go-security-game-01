package task

// ExportLedger writes the whole ledger into one opaque snapshot.
func (l *ParticleBudgetLedger) ExportLedger() (LedgerSnapshot, error) {
	return LedgerSnapshot{}, errNotImplemented
}

// LoadLedger replaces the whole ledger with one exported snapshot.
func (l *ParticleBudgetLedger) LoadLedger(snapshot LedgerSnapshot) error {
	return errNotImplemented
}

// CachedBytes reports the bytes held by the current ledger state.
func (l *ParticleBudgetLedger) CachedBytes() int64 {
	return 0
}

// Outstanding reports the number of unsettled batches of one emitter.
func (l *ParticleBudgetLedger) Outstanding(emitterID string) int {
	return 0
}

// EncodedSize reports the byte length of the last exported snapshot.
func (l *ParticleBudgetLedger) EncodedSize() int {
	return 0
}
