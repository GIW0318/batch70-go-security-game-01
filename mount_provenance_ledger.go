package task

// Source returns one provenance source attached to a mount generation.
func (i *MountProvenanceIndex) Source(mount, source string) (SourceView, bool) {
	return SourceView{}, false
}

// Sources lists the provenance sources of one mount generation.
func (i *MountProvenanceIndex) Sources(mount string) []SourceView {
	return nil
}

// Version reports the current provenance version of one mount.
func (i *MountProvenanceIndex) Version(mount string) uint64 {
	return 0
}

// Generation reports the current generation of one mount point.
func (i *MountProvenanceIndex) Generation(mount string) uint64 {
	return 0
}

// Transition returns one sealed provenance transition of a mount generation.
func (i *MountProvenanceIndex) Transition(mount string, transition uint64) (ProvenanceView, bool) {
	return ProvenanceView{}, false
}

// Outstanding reports the number of pending transitions of one mount.
func (i *MountProvenanceIndex) Outstanding(mount string) int {
	return 0
}

// Retired reports whether one mount point has been unmounted.
func (i *MountProvenanceIndex) Retired(mount string) bool {
	return false
}

// Tombstone returns the tombstone record of one unmounted mount point.
func (i *MountProvenanceIndex) Tombstone(mount string) (MountTombstone, bool) {
	return MountTombstone{}, false
}

// Tombstones lists the unmounted mount identifiers in unmount order.
func (i *MountProvenanceIndex) Tombstones() []string {
	return nil
}

// PruneTombstones keeps the newest tombstone records and reports how many
// older records were discarded.
func (i *MountProvenanceIndex) PruneTombstones(keep int) int {
	return 0
}

// Remaining reports the byte capacity still available to one mount.
func (i *MountProvenanceIndex) Remaining(mount string) int {
	return 0
}

// CachedBytes reports the bytes held by the current index state.
func (i *MountProvenanceIndex) CachedBytes() int64 {
	return 0
}
