// Package task keeps the material variant index used by the renderer.
package task

import (
	"errors"
	"sync"
)

// errNotImplemented marks every operation whose behaviour still has to be
// supplied.
var errNotImplemented = errors.New("not implemented")

// Errors reported by the material variant index.
var (
	ErrInvalidArgument  = errors.New("invalid argument")
	ErrMaterialExists   = errors.New("material already registered")
	ErrMaterialNotFound = errors.New("material not found")
	ErrMaterialRetired  = errors.New("material retired")
	ErrMaterialCap      = errors.New("material capacity exhausted")
	ErrStaleGeneration  = errors.New("stale generation")
	ErrVariantExists    = errors.New("variant already staged")
	ErrVariantNotFound  = errors.New("variant not found")
	ErrVariantCap       = errors.New("variant capacity exhausted")
	ErrVariantNotStaged = errors.New("variant is not staged")
	ErrSignatureExists  = errors.New("parameter signature already indexed")
	ErrParamCap         = errors.New("variant parameter capacity exhausted")
	ErrTombstoneCap     = errors.New("tombstone capacity exhausted")
	ErrStagedBusy       = errors.New("material still holds staged variants")
	ErrBadSnapshot      = errors.New("malformed index snapshot")
)

// VariantLimits bounds one material variant index.
type VariantLimits struct {
	MaxMaterials           int
	MaxVariantsPerMaterial int
	MaxParamsPerVariant    int
	MaxTombstones          int
}

// MaterialView is the public view of one material generation.
type MaterialView struct {
	ID         string
	Generation uint64
	Variants   int
	Retired    bool
}

// VariantView is the public view of one indexed variant.
type VariantView struct {
	Material   string
	ID         string
	Signature  string
	Params     int
	Generation uint64
}

// TombstoneView records one retired variant.
type TombstoneView struct {
	ID         string
	Material   string
	Generation uint64
	Params     int
}

// VariantStats counts the activity of one material variant index.
type VariantStats struct {
	Materials  int
	Retired    int
	Variants   int
	Staged     int
	Commits    int
	Rollbacks  int
	Rejected   int
	Tombstones int
	Compares   int64
}

// LedgerSnapshot is an opaque export of a whole variant index.
type LedgerSnapshot struct {
	payload []byte
}

// MaterialVariantIndex tracks materials, their staged and committed variants
// and the tombstones of retired variants.
type MaterialVariantIndex struct {
	limits     VariantLimits
	mu         sync.Mutex
	materials  map[string]*materialEntry
	order      []string
	tombstones []TombstoneView
	tombByID   map[string]TombstoneView
	encoded    int
	stats      VariantStats
}

// materialEntry keeps the private signature table of one material.
type materialEntry struct {
	view       MaterialView
	signatures *signatureTable
}

// NewMaterialVariantIndex builds an empty index with the given bounds.
func NewMaterialVariantIndex(limits VariantLimits) *MaterialVariantIndex {
	return &MaterialVariantIndex{
		limits:    limits,
		materials: make(map[string]*materialEntry),
		tombByID:  make(map[string]TombstoneView),
	}
}

// ApplyLimits replaces the bounds of the index and reports them.
func (x *MaterialVariantIndex) ApplyLimits(limits VariantLimits) (VariantLimits, error) {
	return VariantLimits{}, errNotImplemented
}

// Limits returns the bounds the index runs with.
func (x *MaterialVariantIndex) Limits() VariantLimits {
	return VariantLimits{}
}

// Open registers one material generation.
func (x *MaterialVariantIndex) Open(materialID string, generation uint64) (MaterialView, error) {
	return MaterialView{}, errNotImplemented
}

// Material returns the public view of one material.
func (x *MaterialVariantIndex) Material(materialID string) (MaterialView, bool) {
	return MaterialView{}, false
}

// Materials lists the identifiers of active materials.
func (x *MaterialVariantIndex) Materials() []string {
	return nil
}

// Attach stages one variant with its parameter set on a material.
func (x *MaterialVariantIndex) Attach(materialID, variantID string, params map[string]string) (VariantView, error) {
	return VariantView{}, errNotImplemented
}

// Commit folds one staged variant into the index and advances the material
// generation.
func (x *MaterialVariantIndex) Commit(materialID, variantID string) (VariantView, error) {
	return VariantView{}, errNotImplemented
}

// Rollback discards one staged variant without touching the index.
func (x *MaterialVariantIndex) Rollback(materialID, variantID string) error {
	return errNotImplemented
}

// Variant returns one committed variant of a material.
func (x *MaterialVariantIndex) Variant(materialID, variantID string) (VariantView, bool) {
	return VariantView{}, false
}

// Variants lists the committed variants of one material in commit order.
func (x *MaterialVariantIndex) Variants(materialID string) []VariantView {
	return nil
}

// Stats reports the counters of the index.
func (x *MaterialVariantIndex) Stats() VariantStats {
	return VariantStats{}
}
