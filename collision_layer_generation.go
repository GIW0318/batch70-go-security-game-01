package task

// Open registers one layer generation and reports its view.
func (l *CollisionLayerLedger) Open(layerID string, generation uint64, mask uint64) (LayerView, error) {
	return LayerView{}, errNotImplemented
}

// Generation reports the current generation of one layer.
func (l *CollisionLayerLedger) Generation(layerID string) uint64 {
	return 0
}

// Retire marks one layer as retired and writes its tombstone.
func (l *CollisionLayerLedger) Retire(layerID string) error {
	return errNotImplemented
}

// Retired reports whether one layer has been tombstoned.
func (l *CollisionLayerLedger) Retired(layerID string) bool {
	return false
}

// Tombstones lists the retired layer identifiers in retirement order.
func (l *CollisionLayerLedger) Tombstones() []string {
	return nil
}

// Tombstone returns the newest tombstone record of one retired layer.
func (l *CollisionLayerLedger) Tombstone(layerID string) (TombstoneView, bool) {
	return TombstoneView{}, false
}

// PruneTombstones keeps the newest tombstone records and reports how many
// older records were discarded.
func (l *CollisionLayerLedger) PruneTombstones(keep int) int {
	return 0
}
