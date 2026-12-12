package task

// Attach registers one extent request and reserves its length.
func (b *ExtentQuotaBook) Attach(volumeID, extent string, length int) (ExtentView, error) {
	return ExtentView{}, errNotImplemented
}

// Commit places one registered extent at a start offset.
func (b *ExtentQuotaBook) Commit(volumeID, extent string, start int) (ExtentView, error) {
	return ExtentView{}, errNotImplemented
}

// Rollback discards one extent request and returns its length.
func (b *ExtentQuotaBook) Rollback(volumeID, extent string) error {
	return errNotImplemented
}

// Extent returns one extent request of a volume.
func (b *ExtentQuotaBook) Extent(volumeID, extent string) (ExtentView, bool) {
	return ExtentView{}, false
}

// Extents lists the extent requests of one volume.
func (b *ExtentQuotaBook) Extents(volumeID string) []ExtentView {
	return nil
}

// SpanAt returns the placed extent covering one offset.
func (b *ExtentQuotaBook) SpanAt(volumeID string, offset int) (ExtentView, bool) {
	return ExtentView{}, false
}

// Retire marks one empty volume as retired and writes its tombstone.
func (b *ExtentQuotaBook) Retire(volumeID string) error {
	return errNotImplemented
}

// Retired reports whether one volume has been tombstoned.
func (b *ExtentQuotaBook) Retired(volumeID string) bool {
	return false
}

// Tombstones lists the retired volume identifiers in retirement order.
func (b *ExtentQuotaBook) Tombstones() []string {
	return nil
}

// Tombstone returns the tombstone record of one retired volume.
func (b *ExtentQuotaBook) Tombstone(volumeID string) (VolumeTombstone, bool) {
	return VolumeTombstone{}, false
}

// PruneTombstones keeps the newest tombstone records and reports how many
// older records were discarded.
func (b *ExtentQuotaBook) PruneTombstones(keep int) int {
	return 0
}
