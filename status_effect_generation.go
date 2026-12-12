package task

// Generation reports the current generation of one effect.
func (l *StatusEffectLedger) Generation(effectID string) uint64 {
	return 0
}

// Retire expires one effect that holds no committed stack batch.
func (l *StatusEffectLedger) Retire(effectID string) error {
	return errNotImplemented
}

// Retired reports whether one effect has been expired and tombstoned.
func (l *StatusEffectLedger) Retired(effectID string) bool {
	return false
}

// Tombstones lists the expired effect identifiers in retirement order.
func (l *StatusEffectLedger) Tombstones() []string {
	return nil
}

// Tombstone returns the tombstone record of one expired effect.
func (l *StatusEffectLedger) Tombstone(effectID string) (StatusTombstone, bool) {
	return StatusTombstone{}, false
}
