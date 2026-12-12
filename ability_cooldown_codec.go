package task

// ExportLedger writes the whole ledger into one opaque snapshot.
func (l *AbilityCooldownLedger) ExportLedger() (CooldownSnapshot, error) {
	return CooldownSnapshot{}, errNotImplemented
}

// LoadLedger replaces the whole ledger with one exported snapshot.
func (l *AbilityCooldownLedger) LoadLedger(snapshot CooldownSnapshot) error {
	return errNotImplemented
}

// CachedBytes reports the bytes held by the current ledger state.
func (l *AbilityCooldownLedger) CachedBytes() int64 {
	return 0
}

// Outstanding reports the number of sealed batches of one ability.
func (l *AbilityCooldownLedger) Outstanding(abilityID string) int {
	return 0
}

// EncodedSize reports the byte length of the last exported snapshot.
func (l *AbilityCooldownLedger) EncodedSize() int {
	return 0
}
