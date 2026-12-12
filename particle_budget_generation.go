package task

// Open registers an emitter generation and reports its view.
func (l *ParticleBudgetLedger) Open(emitterID string, generation uint64, budget int) (EmitterView, error) {
	return EmitterView{}, errNotImplemented
}

// Generation reports the current generation of one emitter.
func (l *ParticleBudgetLedger) Generation(emitterID string) uint64 {
	return 0
}

// Retire marks one emitter as retired and writes its tombstone.
func (l *ParticleBudgetLedger) Retire(emitterID string) error {
	return errNotImplemented
}

// Retired reports whether one emitter has been tombstoned.
func (l *ParticleBudgetLedger) Retired(emitterID string) bool {
	return false
}

// Tombstones lists the retired emitter identifiers in retirement order.
func (l *ParticleBudgetLedger) Tombstones() []string {
	return nil
}

// Tombstone returns the tombstone record of one retired emitter.
func (l *ParticleBudgetLedger) Tombstone(emitterID string) (TombstoneView, bool) {
	return TombstoneView{}, false
}

// PruneTombstones keeps the newest tombstone records and reports how many
// older records were discarded.
func (l *ParticleBudgetLedger) PruneTombstones(keep int) int {
	return 0
}
