package task

// ExportLedger writes the whole ledger into one opaque snapshot.
func (l *FirewallRuleLedger) ExportLedger() (RuleSnapshot, error) {
	return RuleSnapshot{}, errNotImplemented
}

// LoadLedger replaces the whole ledger with one exported snapshot.
func (l *FirewallRuleLedger) LoadLedger(snapshot RuleSnapshot) error {
	return errNotImplemented
}

// CachedBytes reports the bytes held by the current ledger state.
func (l *FirewallRuleLedger) CachedBytes() int64 {
	return 0
}
