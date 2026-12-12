// Package task keeps the snapshot generations of gameplay entities.
package task

import (
	"encoding/json"
	"errors"
	"sync"
)

// errNotImplemented marks behaviour that still has to be supplied.
var errNotImplemented = errors.New("not implemented")

// Errors reported by the entity snapshot book.
var (
	ErrInvalidArgument   = errors.New("invalid argument")
	ErrEntityExists      = errors.New("entity snapshot already registered")
	ErrEntityNotFound    = errors.New("entity not found")
	ErrEntityRetired     = errors.New("entity retired")
	ErrEntityCap         = errors.New("entity capacity exhausted")
	ErrStaleGeneration   = errors.New("stale generation")
	ErrSectionExists     = errors.New("snapshot section already attached")
	ErrSectionNotFound   = errors.New("snapshot section not found")
	ErrSectionCap        = errors.New("snapshot section capacity exhausted")
	ErrStaleVersion      = errors.New("stale snapshot version")
	ErrVersionStepTooBig = errors.New("snapshot version step exceeds the limit")
	ErrStepNotFound      = errors.New("version step record not found")
	ErrTombstoneCap      = errors.New("tombstone capacity exhausted")
	ErrBadSnapshot       = errors.New("malformed book snapshot")
)

// snapshotFormatVersion is the version written into exported snapshots.
const snapshotFormatVersion = 1

// SnapshotLimits bounds one entity snapshot book.
type SnapshotLimits struct {
	MaxEntities          int
	MaxSectionsPerEntity int
	MaxVersionStep       uint64
	MaxSectionWeight     int
	MaxTombstones        int
}

// EntityView is the public view of one entity snapshot generation.
type EntityView struct {
	ID         string
	Generation uint64
	Version    uint64
	Sections   int
	Weight     int
	Retired    bool
}

// SectionView is one snapshot section attached to an entity generation.
type SectionView struct {
	Entity     string
	Section    string
	Weight     int
	Generation uint64
}

// StepView records one snapshot version increment.
type StepView struct {
	Entity     string
	From       uint64
	To         uint64
	Sections   int
	Weight     int
	Generation uint64
}

// TombstoneView records one superseded or retired entity snapshot generation.
type TombstoneView struct {
	ID         string
	Generation uint64
	Version    uint64
	Sections   int
	Weight     int
}

// BookStats counts the activity of one entity snapshot book.
type BookStats struct {
	Entities   int
	Retired    int
	Sections   int
	Steps      int
	RolledBack int
	Rejected   int
	Tombstones int
	Compares   int64
}

// BookSnapshot is an opaque export of a whole entity snapshot book.
type BookSnapshot struct {
	payload []byte
}

// tombstoneKey addresses one superseded or retired entity generation.
type tombstoneKey struct {
	id         string
	generation uint64
}

// generationTable keeps the stamp and tombstone of every entity generation.
// It is the second half of the book and shares the same entity quota and
// registration order as the entity table.
type generationTable struct {
	stamps    map[string]uint64
	tombstone map[tombstoneKey]TombstoneView
	retireSeq []TombstoneView
}

// newGenerationTable builds an empty generation table.
func newGenerationTable() generationTable {
	return generationTable{
		stamps:    make(map[string]uint64),
		tombstone: make(map[tombstoneKey]TombstoneView),
	}
}

// stamp reports the current generation of one entity.
func (g *generationTable) stamp(id string) uint64 {
	return g.stamps[id]
}

// reset replaces the generation stamp of one entity.
func (g *generationTable) reset(id string, generation uint64) {
	g.stamps[id] = generation
}

// record writes the tombstone of one superseded generation.
func (g *generationTable) record(view TombstoneView) {
	key := tombstoneKey{id: view.ID, generation: view.Generation}
	if _, ok := g.tombstone[key]; ok {
		return
	}
	g.tombstone[key] = view
	g.retireSeq = append(g.retireSeq, view)
}

// retired reports whether one entity holds a tombstone.
func (g *generationTable) retired(id string) bool {
	for _, view := range g.retireSeq {
		if view.ID == id {
			return true
		}
	}
	return false
}

// tombstoneOf returns the tombstone of one entity generation.
func (g *generationTable) tombstoneOf(id string, generation uint64) (TombstoneView, bool) {
	view, ok := g.tombstone[tombstoneKey{id: id, generation: generation}]
	return view, ok
}

// records copies the tombstones in write order.
func (g *generationTable) records() []TombstoneView {
	out := make([]TombstoneView, len(g.retireSeq))
	copy(out, g.retireSeq)
	return out
}

// prune keeps the newest tombstones and reports how many older records were
// dropped.
func (g *generationTable) prune(keep int) int {
	if keep < 0 {
		keep = 0
	}
	if keep >= len(g.retireSeq) {
		return 0
	}
	drop := len(g.retireSeq) - keep
	for _, view := range g.retireSeq[:drop] {
		delete(g.tombstone, tombstoneKey{id: view.ID, generation: view.Generation})
	}
	g.retireSeq = append([]TombstoneView(nil), g.retireSeq[drop:]...)
	return drop
}

// EntitySnapshotBook tracks entity snapshot generations, attached sections and
// the tombstones of superseded generations.
type EntitySnapshotBook struct {
	limits   SnapshotLimits
	mu       sync.Mutex
	seq      uint64
	entities map[string]*entityEntry
	order    []string
	gens     generationTable
	stats    BookStats
	encoded  int
}

// entityEntry is the private record of one entity snapshot generation.
type entityEntry struct {
	view     EntityView
	sections map[string]SectionView
	steps    map[uint64]StepView
}

// NewEntitySnapshotBook builds an empty book with the given bounds.
func NewEntitySnapshotBook(limits SnapshotLimits) *EntitySnapshotBook {
	return &EntitySnapshotBook{
		limits:   limits,
		entities: make(map[string]*entityEntry),
		gens:     newGenerationTable(),
	}
}

// ApplyLimits replaces the bounds of the book and reports them.
func (b *EntitySnapshotBook) ApplyLimits(limits SnapshotLimits) (SnapshotLimits, error) {
	return SnapshotLimits{}, errNotImplemented
}

// Limits returns the bounds the book runs with.
func (b *EntitySnapshotBook) Limits() SnapshotLimits {
	return SnapshotLimits{}
}

// Open registers one entity snapshot generation and replaces an older one.
func (b *EntitySnapshotBook) Open(entityID string, generation uint64) (EntityView, error) {
	return EntityView{}, errNotImplemented
}

// Attach binds one snapshot section with a weight to an entity generation.
func (b *EntitySnapshotBook) Attach(entityID, section string, weight int) (SectionView, error) {
	return SectionView{}, errNotImplemented
}

// Commit advances one entity snapshot to a newer version and records the step.
func (b *EntitySnapshotBook) Commit(entityID string, version uint64) (StepView, error) {
	return StepView{}, errNotImplemented
}

// Rollback reverts the version step that ended at the given version.
func (b *EntitySnapshotBook) Rollback(entityID string, version uint64) error {
	return errNotImplemented
}

// Entity returns the public view of one entity snapshot generation.
func (b *EntitySnapshotBook) Entity(entityID string) (EntityView, bool) {
	return EntityView{}, false
}

// EntityIDs lists the identifiers of active entities in registration order.
func (b *EntitySnapshotBook) EntityIDs() []string {
	return nil
}

// Sections lists the sections attached to one entity generation.
func (b *EntitySnapshotBook) Sections(entityID string) []SectionView {
	return nil
}

// Section returns one snapshot section of an entity generation.
func (b *EntitySnapshotBook) Section(entityID, section string) (SectionView, bool) {
	return SectionView{}, false
}

// SectionWeight reports the summed weight of the sections of one entity.
func (b *EntitySnapshotBook) SectionWeight(entityID string) int {
	return 0
}

// Version reports the current snapshot version of one entity.
func (b *EntitySnapshotBook) Version(entityID string) uint64 {
	return 0
}

// Generation reports the current generation of one entity.
func (b *EntitySnapshotBook) Generation(entityID string) uint64 {
	return 0
}

// Stats reports the counters of the book.
func (b *EntitySnapshotBook) Stats() BookStats {
	return BookStats{}
}

// Retire marks one entity as retired and writes its tombstone.
func (b *EntitySnapshotBook) Retire(entityID string) error {
	return errNotImplemented
}

// Retired reports whether one entity has been retired.
func (b *EntitySnapshotBook) Retired(entityID string) bool {
	return false
}

// Tombstones lists the superseded and retired generation tombstones in write
// order.
func (b *EntitySnapshotBook) Tombstones() []TombstoneView {
	return nil
}

// Tombstone returns the tombstone of one entity generation.
func (b *EntitySnapshotBook) Tombstone(entityID string, generation uint64) (TombstoneView, bool) {
	return TombstoneView{}, false
}

// PruneTombstones keeps the newest tombstone records and reports how many
// older records were discarded.
func (b *EntitySnapshotBook) PruneTombstones(keep int) int {
	return 0
}

// ExportLedger writes the whole book into one opaque snapshot.
func (b *EntitySnapshotBook) ExportLedger() (BookSnapshot, error) {
	return BookSnapshot{}, errNotImplemented
}

// LoadLedger replaces the whole book with one exported snapshot.
func (b *EntitySnapshotBook) LoadLedger(snapshot BookSnapshot) error {
	return errNotImplemented
}

// CachedBytes reports the bytes held by the current book state.
func (b *EntitySnapshotBook) CachedBytes() int64 {
	return 0
}

// EncodedSize reports the byte length of the last exported snapshot.
func (b *EntitySnapshotBook) EncodedSize() int {
	return 0
}

// Steps lists the version increment records of one entity in step order.
func (b *EntitySnapshotBook) Steps(entityID string) []StepView {
	return nil
}

// Step returns the version increment record that ended at one version.
func (b *EntitySnapshotBook) Step(entityID string, version uint64) (StepView, bool) {
	return StepView{}, false
}

// bookSnapshot is the serialized form written by ExportLedger.
type bookSnapshot struct {
	FormatVersion int
	Limits        SnapshotLimits
	Seq           uint64
	Entities      []EntityView
	Sections      map[string][]SectionView
	Steps         map[string][]StepView
	Stamps        map[string]uint64
	Order         []string
	Tombstones    []TombstoneView
	Stats         BookStats
}

// marshalBookSnapshot encodes a snapshot.
func marshalBookSnapshot(snap bookSnapshot) ([]byte, error) {
	return json.Marshal(snap)
}

// unmarshalBookSnapshot decodes and version-checks a snapshot.
func unmarshalBookSnapshot(data []byte) (bookSnapshot, error) {
	var snap bookSnapshot
	if err := json.Unmarshal(data, &snap); err != nil {
		return bookSnapshot{}, err
	}
	if snap.FormatVersion != snapshotFormatVersion {
		return bookSnapshot{}, ErrBadSnapshot
	}
	return snap, nil
}

// validSnapshotLimits reports whether the bounds are usable.
func validSnapshotLimits(limits SnapshotLimits) bool {
	return limits.MaxEntities > 0 && limits.MaxSectionsPerEntity > 0 &&
		limits.MaxVersionStep > 0 && limits.MaxSectionWeight > 0 &&
		limits.MaxTombstones > 0
}
