package task

// Open registers one state generation and reports its view.
func (b *AnimationStateBook) Open(stateID string, generation uint64, clip string, frames int) (StateView, error) {
	return StateView{}, errNotImplemented
}

// Generation reports the current generation of one state.
func (b *AnimationStateBook) Generation(stateID string) uint64 {
	return 0
}

// Retire marks one state as retired and writes its tombstone.
func (b *AnimationStateBook) Retire(stateID string) error {
	return errNotImplemented
}

// Retired reports whether one state has been tombstoned.
func (b *AnimationStateBook) Retired(stateID string) bool {
	return false
}

// Tombstones lists the retired state identifiers in retirement order.
func (b *AnimationStateBook) Tombstones() []string {
	return nil
}

// Tombstone returns the newest tombstone record of one retired state.
func (b *AnimationStateBook) Tombstone(stateID string) (TombstoneView, bool) {
	return TombstoneView{}, false
}

// PruneTombstones keeps the newest tombstone records and reports how many
// older records were discarded.
func (b *AnimationStateBook) PruneTombstones(keep int) int {
	return 0
}
