package task

// Generation reports the current generation of one entity.
func (l *SceneEntityLedger) Generation(entityID string) uint64 {
	return 0
}

// Retire tombstones one entity that holds no committed batch.
func (l *SceneEntityLedger) Retire(entityID string) error {
	return errNotImplemented
}

// Retired reports whether one entity has been tombstoned.
func (l *SceneEntityLedger) Retired(entityID string) bool {
	return false
}

// Tombstones lists the retired entity identifiers in retirement order.
func (l *SceneEntityLedger) Tombstones() []string {
	return nil
}

// Tombstone returns the tombstone record of one retired entity.
func (l *SceneEntityLedger) Tombstone(entityID string) (TombstoneView, bool) {
	return TombstoneView{}, false
}

// PruneTombstones keeps the newest tombstone records and reports how many
// older records were discarded.
func (l *SceneEntityLedger) PruneTombstones(keep int) int {
	return 0
}
