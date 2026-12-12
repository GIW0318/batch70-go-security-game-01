package task

// Retire marks one bundle as retired and writes its tombstone.
func (b *AssetBundleBook) Retire(bundleID string) error {
	return errNotImplemented
}

// Retired reports whether one bundle has been retired.
func (b *AssetBundleBook) Retired(bundleID string) bool {
	return false
}

// Tombstones lists the retired bundle identifiers in retirement order.
func (b *AssetBundleBook) Tombstones() []string {
	return nil
}

// Tombstone returns the tombstone record of one retired bundle.
func (b *AssetBundleBook) Tombstone(bundleID string) (BundleTombstone, bool) {
	return BundleTombstone{}, false
}

// PruneTombstones keeps the newest tombstone records and reports how many
// older records were discarded.
func (b *AssetBundleBook) PruneTombstones(keep int) int {
	return 0
}
