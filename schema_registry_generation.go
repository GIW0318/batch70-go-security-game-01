// Package task keeps the schema registry index of one middleware registry.
package task

import (
	"errors"
	"sync"
)

// errNotImplemented marks behaviour that still has to be supplied.
var errNotImplemented = errors.New("not implemented")

// Errors reported by the schema registry index.
var (
	ErrInvalidArgument = errors.New("invalid argument")
	ErrSubjectExists   = errors.New("subject generation already registered")
	ErrSubjectNotFound = errors.New("subject not found")
	ErrSubjectRetired  = errors.New("subject retired")
	ErrSubjectCap      = errors.New("subject capacity exhausted")
	ErrStaleGeneration = errors.New("stale generation")
	ErrSchemaExists    = errors.New("schema already registered")
	ErrSchemaNotFound  = errors.New("schema not found")
	ErrSchemaCap       = errors.New("schema capacity exhausted")
	ErrByteBudget      = errors.New("schema byte budget exhausted")
	ErrBatchExists     = errors.New("revision batch already committed")
	ErrBatchNotFound   = errors.New("revision batch not found")
	ErrBatchCap        = errors.New("outstanding batch capacity exhausted")
	ErrBatchTooLarge   = errors.New("revision batch size exceeds the limit")
	ErrRegistryBusy    = errors.New("subject still holds committed batches")
	ErrTombstoneCap    = errors.New("tombstone capacity exhausted")
	ErrBadSnapshot     = errors.New("malformed schema snapshot")
)

// RegistryLimits bounds one schema registry index.
type RegistryLimits struct {
	MaxSubjects          int
	MaxSchemasPerSubject int
	MaxBytesPerSubject   int
	MaxBatchSize         int
	MaxOutstandingBatch  int
	MaxTombstones        int
}

// SubjectView is the public view of one schema subject generation.
type SubjectView struct {
	ID         string
	Generation uint64
	Version    uint64
	Budget     int
	Used       int
	Schemas    int
	Retired    bool
}

// SchemaView is the public view of one registered schema.
type SchemaView struct {
	Subject    string
	Schema     string
	Size       int
	Generation uint64
}

// RevisionView is the public view of one committed revision batch.
type RevisionView struct {
	Subject    string
	Schema     string
	Batch      uint64
	Revisions  uint64
	Cost       int
	Version    uint64
	Generation uint64
}

// SchemaTombstone records one retired schema subject.
type SchemaTombstone struct {
	ID         string
	Generation uint64
	Version    uint64
	Schemas    int
	Used       int
}

// RegistryStats counts the activity of one schema registry index.
type RegistryStats struct {
	Subjects   int
	Retired    int
	Schemas    int
	Used       int
	Version    uint64
	Committed  int
	RolledBack int
	Rejected   int
	Tombstones int
	Compares   int64
}

// SchemaSnapshot is an opaque export of a whole schema registry index.
type SchemaSnapshot struct {
	payload []byte
}

// SchemaRegistryIndex tracks schema subjects, schema bytes and revisions.
type SchemaRegistryIndex struct {
	limits     RegistryLimits
	mu         sync.Mutex
	seq        uint64
	subjects   map[string]*schemaSubject
	tombstones []SchemaTombstone
	encoded    int
	stats      RegistryStats
}

// schemaSubject is the private record of one schema subject generation.
type schemaSubject struct {
	view      SubjectView
	schemas   map[string]SchemaView
	revisions map[uint64]RevisionView
}

// NewSchemaRegistryIndex builds an empty index with the given bounds.
func NewSchemaRegistryIndex(limits RegistryLimits) *SchemaRegistryIndex {
	return &SchemaRegistryIndex{
		limits:   limits,
		subjects: make(map[string]*schemaSubject),
	}
}

// ApplyLimits replaces the bounds of the index and reports them.
func (r *SchemaRegistryIndex) ApplyLimits(limits RegistryLimits) (RegistryLimits, error) {
	return RegistryLimits{}, errNotImplemented
}

// Limits returns the bounds the index runs with.
func (r *SchemaRegistryIndex) Limits() RegistryLimits {
	return RegistryLimits{}
}

// Open registers one schema subject generation or switches to a newer one.
func (r *SchemaRegistryIndex) Open(subjectID string, generation uint64, budget int) (SubjectView, error) {
	return SubjectView{}, errNotImplemented
}

// Attach registers one schema on a subject and reserves its bytes.
func (r *SchemaRegistryIndex) Attach(subjectID, schema string, size int) (SchemaView, error) {
	return SchemaView{}, errNotImplemented
}

// Commit seals one revision batch and advances the subject version.
func (r *SchemaRegistryIndex) Commit(subjectID, schema string, batch uint64, revisions uint64) (RevisionView, error) {
	return RevisionView{}, errNotImplemented
}

// Rollback removes one committed revision batch and rewinds the version.
func (r *SchemaRegistryIndex) Rollback(subjectID string, batch uint64) error {
	return errNotImplemented
}

// Retire marks one subject as retired and writes its tombstone.
func (r *SchemaRegistryIndex) Retire(subjectID string) error {
	return errNotImplemented
}

// Subject returns the public view of one schema subject generation.
func (r *SchemaRegistryIndex) Subject(subjectID string) (SubjectView, bool) {
	return SubjectView{}, false
}

// SubjectIDs lists the identifiers of active schema subjects.
func (r *SchemaRegistryIndex) SubjectIDs() []string {
	return nil
}

// Schemas lists the schemas registered on one subject.
func (r *SchemaRegistryIndex) Schemas(subjectID string) []SchemaView {
	return nil
}

// Schema returns one schema registered on a subject.
func (r *SchemaRegistryIndex) Schema(subjectID, schema string) (SchemaView, bool) {
	return SchemaView{}, false
}

// Used reports the bytes currently held by reservations and committed
// batches.
func (r *SchemaRegistryIndex) Used(subjectID string) int {
	return 0
}

// Remaining reports the bytes still available to one subject.
func (r *SchemaRegistryIndex) Remaining(subjectID string) int {
	return 0
}

// Version reports the current version of one schema subject.
func (r *SchemaRegistryIndex) Version(subjectID string) uint64 {
	return 0
}

// Revision returns one committed revision batch of a subject.
func (r *SchemaRegistryIndex) Revision(subjectID string, batch uint64) (RevisionView, bool) {
	return RevisionView{}, false
}

// Revisions lists the committed revision batches of one subject generation.
func (r *SchemaRegistryIndex) Revisions(subjectID string) []RevisionView {
	return nil
}

// Stats reports the counters of the index.
func (r *SchemaRegistryIndex) Stats() RegistryStats {
	return RegistryStats{}
}

// Generation reports the current generation of one schema subject.
func (r *SchemaRegistryIndex) Generation(subjectID string) uint64 {
	return 0
}

// Retired reports whether one subject has been tombstoned.
func (r *SchemaRegistryIndex) Retired(subjectID string) bool {
	return false
}

// Tombstones lists the retired subject identifiers in retirement order.
func (r *SchemaRegistryIndex) Tombstones() []string {
	return nil
}

// Tombstone returns the tombstone record of one retired subject.
func (r *SchemaRegistryIndex) Tombstone(subjectID string) (SchemaTombstone, bool) {
	return SchemaTombstone{}, false
}

// PruneTombstones keeps the newest tombstone records and reports how many
// older records were discarded.
func (r *SchemaRegistryIndex) PruneTombstones(keep int) int {
	return 0
}

// ExportLedger writes the whole index into one opaque snapshot.
func (r *SchemaRegistryIndex) ExportLedger() (SchemaSnapshot, error) {
	return SchemaSnapshot{}, errNotImplemented
}

// LoadLedger replaces the whole index with one exported snapshot.
func (r *SchemaRegistryIndex) LoadLedger(snapshot SchemaSnapshot) error {
	return errNotImplemented
}
