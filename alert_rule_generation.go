package task

// Generation reports the current generation of one alert rule.
func (l *AlertRuleLedger) Generation(rule string) uint64 {
	return 0
}

// Retire marks one alert rule as retired and writes its tombstone.
func (l *AlertRuleLedger) Retire(rule string) error {
	return errNotImplemented
}

// Retired reports whether one alert rule has been retired.
func (l *AlertRuleLedger) Retired(rule string) bool {
	return false
}

// Tombstones lists the retired alert rules in retirement order.
func (l *AlertRuleLedger) Tombstones() []RuleTombstone {
	return nil
}

// Tombstone returns the tombstone record of one retired alert rule.
func (l *AlertRuleLedger) Tombstone(rule string) (RuleTombstone, bool) {
	return RuleTombstone{}, false
}

// PruneTombstones keeps the newest tombstone records and reports how many
// older records were discarded.
func (l *AlertRuleLedger) PruneTombstones(keep int) int {
	return 0
}

// ExportLedger writes the whole ledger into one opaque snapshot.
func (l *AlertRuleLedger) ExportLedger() (RuleSnapshot, error) {
	return RuleSnapshot{}, errNotImplemented
}

// LoadLedger replaces the whole ledger with one exported snapshot.
func (l *AlertRuleLedger) LoadLedger(snapshot RuleSnapshot) error {
	return errNotImplemented
}
