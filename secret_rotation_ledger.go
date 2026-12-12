package task

import (
	"encoding/json"
	"errors"
	"sync"
)

// errNotImplemented marks every operation whose behaviour still has to be
// supplied.
var errNotImplemented = errors.New("not implemented")

// Errors reported by the secret rotation ledger.
var (
	ErrInvalidArgument    = errors.New("invalid argument")
	ErrSecretExists       = errors.New("secret already exists")
	ErrSecretNotFound     = errors.New("secret not found")
	ErrSecretRetired      = errors.New("secret is retired")
	ErrSecretCap          = errors.New("secret capacity exhausted")
	ErrGenerationNotFound = errors.New("generation not found")
	ErrGenerationCurrent  = errors.New("generation is the current one")
	ErrGenerationRetired  = errors.New("generation is retired")
	ErrGenerationCap      = errors.New("generation capacity exhausted")
	ErrPendingVersion     = errors.New("secret has an uncommitted version")
	ErrPendingRewraps     = errors.New("generation still has pending rewraps")
	ErrRewrapQueueCap     = errors.New("rewrap queue capacity exhausted")
	ErrVersionExists      = errors.New("version already exists")
	ErrVersionNotFound    = errors.New("version not found")
	ErrVersionCommitted   = errors.New("version is already committed")
	ErrVersionCap         = errors.New("version capacity exhausted")
	ErrByteQuota          = errors.New("secret byte quota exhausted")
	ErrBadSnapshot        = errors.New("malformed snapshot")
)

// Secret, generation, version and rewrap states kept by the ledger.
const (
	SecretActive   = "active"
	SecretRetired  = "retired"
	GenerationOpen = "open"
	GenerationDone = "rewrapped"
	GenerationGone = "retired"
	VersionPending = "pending"
	VersionLive    = "committed"
	VersionUndone  = "rolled-back"
	RewrapOpen     = "open"
	RewrapDone     = "done"
)

// RotationLimits bounds one secret rotation ledger.
type RotationLimits struct {
	MaxSecrets              int
	MaxVersionsPerSecret    int
	MaxGenerationsPerSecret int
	MaxRewrapQueue          int
	MaxComparisons          int
	MaxBytesPerSecret       int64
}

// Secret is the public view of one registered secret.
type Secret struct {
	ID             string
	State          string
	Generation     uint64
	Versions       int
	Pending        int
	PendingRewraps int
	Bytes          int64
}

// Generation is the public view of one generation row.
type Generation struct {
	SecretID       string
	Number         uint64
	State          string
	Versions       int
	PendingRewraps int
}

// VersionRef is the public view of one wrapped version reference.
type VersionRef struct {
	ID         string
	SecretID   string
	Generation uint64
	Bytes      int64
	State      string
}

// RewrapJob is the public view of one queued rewrap.
type RewrapJob struct {
	ID             string
	SecretID       string
	FromGeneration uint64
	ToGeneration   uint64
	Versions       int
	State          string
}

// RotationStats counts the activity of one ledger.
type RotationStats struct {
	Secrets         int
	Generations     int
	Versions        int
	PendingVersions int
	Tombstones      int
	RewrapsPending  int
	Bytes           int64
	Rejected        int
	Comparisons     int
}

// SecretRotationLedger tracks secrets, their generations and the version
// references that both structures share.
type SecretRotationLedger struct {
	cfg         RotationLimits
	mu          sync.Mutex
	seq         uint64
	secrets     map[string]*secretEntry
	versions    map[string]*VersionRef
	generations generationTable
	rewraps     rewrapQueue
	stats       RotationStats
	revision    uint64
}

// NewSecretRotationLedger builds an empty ledger with the given bounds.
func NewSecretRotationLedger(cfg RotationLimits) *SecretRotationLedger {
	return &SecretRotationLedger{
		cfg:         cfg,
		secrets:     make(map[string]*secretEntry),
		versions:    make(map[string]*VersionRef),
		generations: newGenerationTable(),
		rewraps:     newRewrapQueue(),
	}
}

// Limits returns the bounds the ledger was built with.
func (l *SecretRotationLedger) Limits() RotationLimits {
	return l.cfg
}

// ApplyLimits replaces the bounds of the ledger.
func (l *SecretRotationLedger) ApplyLimits(cfg RotationLimits) error {
	return errNotImplemented
}

// OpenSecret registers one empty secret at its first generation.
func (l *SecretRotationLedger) OpenSecret(id string) (Secret, error) {
	return Secret{}, errNotImplemented
}

// SecretView returns the public view of one secret.
func (l *SecretRotationLedger) SecretView(id string) (Secret, bool) {
	return Secret{}, false
}

// RetireSecret retires one secret after its generations are finished.
func (l *SecretRotationLedger) RetireSecret(id string) (Secret, error) {
	return Secret{}, errNotImplemented
}

// OpenGeneration opens the next generation of one secret and queues a rewrap.
func (l *SecretRotationLedger) OpenGeneration(secretID string) (Generation, error) {
	return Generation{}, errNotImplemented
}

// GenerationView returns the public view of one generation.
func (l *SecretRotationLedger) GenerationView(secretID string, number uint64) (Generation, bool) {
	return Generation{}, false
}

// CommitGeneration closes the rewrap of one previous generation.
func (l *SecretRotationLedger) CommitGeneration(secretID string, number uint64) (Generation, error) {
	return Generation{}, errNotImplemented
}

// RetireGeneration tombstones one closed previous generation.
func (l *SecretRotationLedger) RetireGeneration(secretID string, number uint64) (Generation, error) {
	return Generation{}, errNotImplemented
}

// AttachVersion attaches one wrapped version reference to the current
// generation of a secret.
func (l *SecretRotationLedger) AttachVersion(secretID, versionID string, wrappedBytes int64) (VersionRef, error) {
	return VersionRef{}, errNotImplemented
}

// CommitVersion publishes one attached version reference.
func (l *SecretRotationLedger) CommitVersion(versionID string) (VersionRef, error) {
	return VersionRef{}, errNotImplemented
}

// RollbackVersion drops one uncommitted version reference and releases its
// bytes.
func (l *SecretRotationLedger) RollbackVersion(versionID string) (VersionRef, error) {
	return VersionRef{}, errNotImplemented
}

// VersionView returns the public view of one committed version reference.
func (l *SecretRotationLedger) VersionView(versionID string) (VersionRef, bool) {
	return VersionRef{}, false
}

// ListVersions lists the committed version references of one secret.
func (l *SecretRotationLedger) ListVersions(secretID string) ([]VersionRef, error) {
	return nil, errNotImplemented
}

// PendingRewraps lists the queued rewraps of one secret.
func (l *SecretRotationLedger) PendingRewraps(secretID string) ([]RewrapJob, error) {
	return nil, errNotImplemented
}

// VersionCount reports how many committed version references are registered.
func (l *SecretRotationLedger) VersionCount() int {
	return 0
}

// Revision reports how many changes the ledger has accepted.
func (l *SecretRotationLedger) Revision() uint64 {
	return 0
}

// Stats reports the counters of the ledger.
func (l *SecretRotationLedger) Stats() RotationStats {
	return RotationStats{}
}

// ExportLedger exports the secrets, generations, tombstone marks, rewraps and
// version references.
func (l *SecretRotationLedger) ExportLedger() ([]byte, error) {
	return nil, errNotImplemented
}

// LoadLedger replaces the whole ledger state with a snapshot.
func (l *SecretRotationLedger) LoadLedger(data []byte) error {
	return errNotImplemented
}

// ledgerSnapshot is the serialized form written by ExportLedger.
type ledgerSnapshot struct {
	Limits      RotationLimits
	Seq         uint64
	Revision    uint64
	Secrets     []Secret
	Generations []Generation
	Tombstones  map[string]uint64
	Rewraps     []RewrapJob
	Versions    []VersionRef
	Stats       RotationStats
}

// marshalLedgerSnapshot encodes a snapshot.
func marshalLedgerSnapshot(snap ledgerSnapshot) ([]byte, error) {
	return json.Marshal(snap)
}

// validRotationLimits reports whether the bounds are usable.
func validRotationLimits(cfg RotationLimits) bool {
	return cfg.MaxSecrets > 0 && cfg.MaxVersionsPerSecret > 0 &&
		cfg.MaxGenerationsPerSecret > 0 && cfg.MaxRewrapQueue > 0 &&
		cfg.MaxComparisons > 0 && cfg.MaxBytesPerSecret > 0
}
