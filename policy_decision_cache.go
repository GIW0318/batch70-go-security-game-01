package task

import (
	"encoding/json"
	"errors"
	"sync"
)

// errNotImplemented marks every operation whose behaviour still has to be
// supplied.
var errNotImplemented = errors.New("not implemented")

// Errors reported by the policy decision ledger.
var (
	ErrInvalidArgument     = errors.New("invalid argument")
	ErrPolicyExists        = errors.New("policy already exists")
	ErrPolicyNotFound      = errors.New("policy not found")
	ErrPolicyRetired       = errors.New("policy is retired")
	ErrPolicyUncommitted   = errors.New("policy has no committed rules")
	ErrPolicyCap           = errors.New("policy capacity exhausted")
	ErrGenerationNotFound  = errors.New("generation not found")
	ErrGenerationCommitted = errors.New("generation is already committed")
	ErrGenerationActive    = errors.New("generation is still active")
	ErrGenerationCurrent   = errors.New("generation is the current one")
	ErrGenerationRetired   = errors.New("generation is retired")
	ErrDecisionExists      = errors.New("decision already exists")
	ErrDecisionNotFound    = errors.New("decision not found")
	ErrDecisionPending     = errors.New("policy has pending decisions")
	ErrDecisionCommitted   = errors.New("decision is already committed")
	ErrEntryCap            = errors.New("decision cache capacity exhausted")
	ErrCompareBudget       = errors.New("comparison budget exhausted")
	ErrByteQuota           = errors.New("policy byte quota exhausted")
	ErrBadSnapshot         = errors.New("malformed snapshot")
)

// Policy, generation and decision states kept by the ledger.
const (
	PolicyActive    = "active"
	PolicyRetired   = "retired"
	GenerationOpen  = "open"
	GenerationLive  = "committed"
	GenerationStale = "invalidated"
	GenerationGone  = "retired"
	DecisionPending = "pending"
	DecisionCached  = "cached"
	DecisionUndone  = "rolled-back"
)

// DecisionLimits bounds one policy decision ledger.
type DecisionLimits struct {
	MaxPolicies         int
	MaxRulesPerPolicy   int
	MaxEntriesPerPolicy int
	MaxCompares         int
	MaxBytesPerPolicy   int64
}

// Policy is the public view of one registered policy.
type Policy struct {
	ID         string
	State      string
	Generation uint64
	Rules      int
	Entries    int
	Pending    int
	Bytes      int64
}

// Generation is the public view of one policy generation row.
type Generation struct {
	PolicyID string
	Number   uint64
	State    string
	Rules    int
	Entries  int
}

// Decision is the public view of one cached decision.
type Decision struct {
	PolicyID   string
	Key        string
	Verdict    string
	Generation uint64
	State      string
	Compares   int
	Bytes      int64
}

// DecisionStats counts the activity of one ledger.
type DecisionStats struct {
	Policies    int
	Entries     int
	Pending     int
	Invalidated int
	Tombstones  int
	Rejected    int
	Compares    int
	Bytes       int64
}

// PolicyDecisionLedger tracks policies, their generations and the decision
// cache that both structures share.
type PolicyDecisionLedger struct {
	cfg         DecisionLimits
	mu          sync.Mutex
	seq         uint64
	policies    map[string]*policyEntry
	decisions   map[string]map[string]*Decision
	generations generationBook
	stats       DecisionStats
	revision    uint64
}

// NewPolicyDecisionLedger builds an empty ledger with the given bounds.
func NewPolicyDecisionLedger(cfg DecisionLimits) *PolicyDecisionLedger {
	return &PolicyDecisionLedger{
		cfg:         cfg,
		policies:    make(map[string]*policyEntry),
		decisions:   make(map[string]map[string]*Decision),
		generations: newGenerationBook(),
	}
}

// Limits returns the bounds the ledger was built with.
func (l *PolicyDecisionLedger) Limits() DecisionLimits {
	return l.cfg
}

// ApplyLimits replaces the bounds of the ledger.
func (l *PolicyDecisionLedger) ApplyLimits(cfg DecisionLimits) error {
	return errNotImplemented
}

// OpenPolicy registers one empty policy at its first generation.
func (l *PolicyDecisionLedger) OpenPolicy(id string) (Policy, error) {
	return Policy{}, errNotImplemented
}

// PolicyView returns the public view of one policy.
func (l *PolicyDecisionLedger) PolicyView(id string) (Policy, bool) {
	return Policy{}, false
}

// CommitPolicy commits one rule set into the open generation of a policy.
func (l *PolicyDecisionLedger) CommitPolicy(policyID string, rules int) (Policy, error) {
	return Policy{}, errNotImplemented
}

// OpenGeneration opens the next generation of one policy and invalidates the
// decision cache of the previous one.
func (l *PolicyDecisionLedger) OpenGeneration(policyID string) (Generation, error) {
	return Generation{}, errNotImplemented
}

// GenerationView returns the public view of one policy generation.
func (l *PolicyDecisionLedger) GenerationView(policyID string, number uint64) (Generation, bool) {
	return Generation{}, false
}

// RetireGeneration tombstones one invalidated previous generation.
func (l *PolicyDecisionLedger) RetireGeneration(policyID string, number uint64) (Generation, error) {
	return Generation{}, errNotImplemented
}

// AttachDecision reserves one decision cache slot for a policy resource key.
func (l *PolicyDecisionLedger) AttachDecision(policyID, key string) (Decision, error) {
	return Decision{}, errNotImplemented
}

// CommitDecision publishes one pending decision with its verdict.
func (l *PolicyDecisionLedger) CommitDecision(policyID, key, verdict string) (Decision, error) {
	return Decision{}, errNotImplemented
}

// RollbackDecision drops one pending decision and releases its bytes.
func (l *PolicyDecisionLedger) RollbackDecision(policyID, key string) (Decision, error) {
	return Decision{}, errNotImplemented
}

// DecisionView returns the public view of one cached decision.
func (l *PolicyDecisionLedger) DecisionView(policyID, key string) (Decision, bool) {
	return Decision{}, false
}

// ListDecisions lists the cached decisions of one policy.
func (l *PolicyDecisionLedger) ListDecisions(policyID string) ([]Decision, error) {
	return nil, errNotImplemented
}

// PendingDecisions lists the uncommitted decisions of one policy.
func (l *PolicyDecisionLedger) PendingDecisions(policyID string) ([]Decision, error) {
	return nil, errNotImplemented
}

// RetirePolicy retires one policy after its cache is closed.
func (l *PolicyDecisionLedger) RetirePolicy(policyID string) (Policy, error) {
	return Policy{}, errNotImplemented
}

// PolicyCount reports how many policies are registered.
func (l *PolicyDecisionLedger) PolicyCount() int {
	return 0
}

// EntryCount reports how many decisions are cached.
func (l *PolicyDecisionLedger) EntryCount() int {
	return 0
}

// Revision reports how many changes the ledger has accepted.
func (l *PolicyDecisionLedger) Revision() uint64 {
	return 0
}

// Stats reports the counters of the ledger.
func (l *PolicyDecisionLedger) Stats() DecisionStats {
	return DecisionStats{}
}

// ExportLedger exports the policies, generations, tombstone marks and cached
// decisions.
func (l *PolicyDecisionLedger) ExportLedger() ([]byte, error) {
	return nil, errNotImplemented
}

// LoadLedger replaces the whole ledger state with a snapshot.
func (l *PolicyDecisionLedger) LoadLedger(data []byte) error {
	return errNotImplemented
}

// policySnapshot is the serialized form written by ExportLedger.
type policySnapshot struct {
	Limits      DecisionLimits
	Seq         uint64
	Revision    uint64
	Policies    []Policy
	Generations []Generation
	Tombstones  map[string]uint64
	Decisions   []Decision
	Stats       DecisionStats
}

// marshalPolicySnapshot encodes a snapshot.
func marshalPolicySnapshot(snap policySnapshot) ([]byte, error) {
	return json.Marshal(snap)
}

// validDecisionLimits reports whether the bounds are usable.
func validDecisionLimits(cfg DecisionLimits) bool {
	return cfg.MaxPolicies > 0 && cfg.MaxRulesPerPolicy > 0 &&
		cfg.MaxEntriesPerPolicy > 0 && cfg.MaxCompares > 0 &&
		cfg.MaxBytesPerPolicy > 0
}
