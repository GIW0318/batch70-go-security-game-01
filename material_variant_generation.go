package task

// signatureTable keeps the staged and committed variants of one material
// together with the signature index and the tombstones of retired variants. It
// is the second half of the index and shares the same quota and generation as
// the material table.
type signatureTable struct {
	staged      map[string]VariantView
	committed   map[string]VariantView
	commitOrder []string
	bySignature map[string]string
}

// newSignatureTable builds an empty signature table.
func newSignatureTable() *signatureTable {
	return &signatureTable{
		staged:      make(map[string]VariantView),
		committed:   make(map[string]VariantView),
		bySignature: make(map[string]string),
	}
}

// stageVariant records one variant that waits for a commit.
func stageVariant(s *signatureTable, variant VariantView) {
	s.staged[variant.ID] = variant
}

// discardStaged drops one staged variant.
func discardStaged(s *signatureTable, variantID string) {
	delete(s.staged, variantID)
}

// stagedCount reports how many variants wait for a commit.
func stagedCount(s *signatureTable) int {
	return len(s.staged)
}

// signatureOwner reports which committed variant owns one signature.
func signatureOwner(s *signatureTable, signature string) (string, bool) {
	owner, ok := s.bySignature[signature]
	return owner, ok
}

// committedVariants copies the committed variants in commit order.
func committedVariants(s *signatureTable) []VariantView {
	out := make([]VariantView, 0, len(s.commitOrder))
	for _, id := range s.commitOrder {
		out = append(out, s.committed[id])
	}
	return out
}

// restampGeneration moves every committed variant onto a new material
// generation.
func restampGeneration(s *signatureTable, generation uint64) {
	for id, variant := range s.committed {
		variant.Generation = generation
		s.committed[id] = variant
	}
	s.staged = make(map[string]VariantView)
}

// Generation reports the current generation of one material.
func (x *MaterialVariantIndex) Generation(materialID string) uint64 {
	return 0
}

// Retire retires one material and writes a tombstone for every committed
// variant.
func (x *MaterialVariantIndex) Retire(materialID string) error {
	return errNotImplemented
}

// Retired reports whether one material has been retired.
func (x *MaterialVariantIndex) Retired(materialID string) bool {
	return false
}

// Tombstones lists the retired variant identifiers in retirement order.
func (x *MaterialVariantIndex) Tombstones() []string {
	return nil
}

// Tombstone returns the tombstone record of one retired variant.
func (x *MaterialVariantIndex) Tombstone(variantID string) (TombstoneView, bool) {
	return TombstoneView{}, false
}

// CompactTombstones keeps the newest tombstone records and reports how many
// older records were discarded.
func (x *MaterialVariantIndex) CompactTombstones(keep int) int {
	return 0
}
