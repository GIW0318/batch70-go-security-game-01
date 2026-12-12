package task

// Generation reports the current generation of one federation issuer.
func (l *FederationAssertionLedger) Generation(issuer string) uint64 {
	return 0
}

// Retire marks one issuer as retired and writes its tombstone.
func (l *FederationAssertionLedger) Retire(issuer string) error {
	return errNotImplemented
}

// Retired reports whether one issuer has been tombstoned.
func (l *FederationAssertionLedger) Retired(issuer string) bool {
	return false
}

// Tombstone returns the tombstone record of one retired issuer.
func (l *FederationAssertionLedger) Tombstone(issuer string) (AssertionTombstone, bool) {
	return AssertionTombstone{}, false
}

// Tombstones lists the retired issuers in retirement order.
func (l *FederationAssertionLedger) Tombstones() []AssertionTombstone {
	return nil
}

// PruneTombstones keeps the newest tombstone records and reports how many
// older records were discarded.
func (l *FederationAssertionLedger) PruneTombstones(keep int) int {
	return 0
}
