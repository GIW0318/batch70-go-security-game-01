package task

// Open registers an ability generation and reports its view.
func (l *AbilityCooldownLedger) Open(abilityID string, generation uint64, capacity int) (AbilityView, error) {
	return AbilityView{}, errNotImplemented
}

// Generation reports the current generation of one ability.
func (l *AbilityCooldownLedger) Generation(abilityID string) uint64 {
	return 0
}

// Retire marks one ability as retired and writes its tombstone.
func (l *AbilityCooldownLedger) Retire(abilityID string) error {
	return errNotImplemented
}

// Retired reports whether one ability has been tombstoned.
func (l *AbilityCooldownLedger) Retired(abilityID string) bool {
	return false
}

// Tombstones lists the retired ability identifiers in retirement order.
func (l *AbilityCooldownLedger) Tombstones() []string {
	return nil
}

// Tombstone returns the tombstone record of one retired ability.
func (l *AbilityCooldownLedger) Tombstone(abilityID string) (CooldownTombstone, bool) {
	return CooldownTombstone{}, false
}

// PruneTombstones keeps the newest tombstone records and reports how many
// older records were discarded.
func (l *AbilityCooldownLedger) PruneTombstones(keep int) int {
	return 0
}
