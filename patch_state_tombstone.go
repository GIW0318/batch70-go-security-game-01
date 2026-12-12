package task

// Version reports the current state version of one patch.
func (b *PatchStateBook) Version(patchID string) uint64 {
	return 0
}

// State returns one pushed state batch of a patch.
func (b *PatchStateBook) State(patchID string, batch uint64) (StateView, bool) {
	return StateView{}, false
}

// States lists the pushed state batches of one patch generation.
func (b *PatchStateBook) States(patchID string) []StateView {
	return nil
}

// Retire marks one patch as retired and writes its tombstone.
func (b *PatchStateBook) Retire(patchID string) error {
	return errNotImplemented
}

// Retired reports whether one patch has been tombstoned.
func (b *PatchStateBook) Retired(patchID string) bool {
	return false
}

// Tombstones lists the retired patches in retirement order.
func (b *PatchStateBook) Tombstones() []PatchTombstone {
	return nil
}

// Tombstone returns the tombstone record of one retired patch.
func (b *PatchStateBook) Tombstone(patchID string) (PatchTombstone, bool) {
	return PatchTombstone{}, false
}

// Outstanding reports the number of pushed states of one patch.
func (b *PatchStateBook) Outstanding(patchID string) int {
	return 0
}
