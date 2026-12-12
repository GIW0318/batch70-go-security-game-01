package task

// Open registers one firewall zone generation or switches to a newer one.
func (l *FirewallRuleLedger) Open(zoneID string, generation uint64, budget int) (ZoneView, error) {
	return ZoneView{}, errNotImplemented
}

// Generation reports the current generation of one firewall zone.
func (l *FirewallRuleLedger) Generation(zoneID string) uint64 {
	return 0
}

// Retire marks one firewall zone as retired and writes its tombstone.
func (l *FirewallRuleLedger) Retire(zoneID string) error {
	return errNotImplemented
}

// Retired reports whether one firewall zone has been tombstoned.
func (l *FirewallRuleLedger) Retired(zoneID string) bool {
	return false
}

// Tombstone returns the tombstone record of one retired firewall zone.
func (l *FirewallRuleLedger) Tombstone(zoneID string) (RuleTombstone, bool) {
	return RuleTombstone{}, false
}

// Tombstones lists the retired firewall zone identifiers in retirement order.
func (l *FirewallRuleLedger) Tombstones() []string {
	return nil
}

// PruneTombstones keeps the newest tombstone records and reports how many
// older records were discarded.
func (l *FirewallRuleLedger) PruneTombstones(keep int) int {
	return 0
}
