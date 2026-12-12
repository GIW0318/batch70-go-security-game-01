package task

// Capability returns one capability attached to a service generation.
func (l *ServiceCapabilityLedger) Capability(service, capability string) (CapabilityView, bool) {
	return CapabilityView{}, false
}

// Capabilities lists the capabilities attached to one service generation.
func (l *ServiceCapabilityLedger) Capabilities(service string) []CapabilityView {
	return nil
}

// Grant returns one committed grant of a service generation.
func (l *ServiceCapabilityLedger) Grant(service string, grant uint64) (GrantView, bool) {
	return GrantView{}, false
}

// Grants lists the committed grants of one service generation.
func (l *ServiceCapabilityLedger) Grants(service string) []GrantView {
	return nil
}

// Granted reports the budget currently consumed by one service.
func (l *ServiceCapabilityLedger) Granted(service string) int {
	return 0
}

// Remaining reports the budget still available to one service.
func (l *ServiceCapabilityLedger) Remaining(service string) int {
	return 0
}

// Outstanding reports the number of committed grants of one service.
func (l *ServiceCapabilityLedger) Outstanding(service string) int {
	return 0
}

// Generation reports the current generation of one service.
func (l *ServiceCapabilityLedger) Generation(service string) uint64 {
	return 0
}

// Retired reports whether one service has been retired.
func (l *ServiceCapabilityLedger) Retired(service string) bool {
	return false
}

// Tombstone returns the tombstone record of one retired service.
func (l *ServiceCapabilityLedger) Tombstone(service string) (ServiceTombstone, bool) {
	return ServiceTombstone{}, false
}

// Tombstones lists the retired service identifiers in retirement order.
func (l *ServiceCapabilityLedger) Tombstones() []string {
	return nil
}

// PruneTombstones keeps the newest tombstone records and reports how many
// older records were discarded.
func (l *ServiceCapabilityLedger) PruneTombstones(keep int) int {
	return 0
}
