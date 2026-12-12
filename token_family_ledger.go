package task

import (
	"errors"
	"sync"
)

// errNotImplemented marks every operation whose behaviour still has to be
// supplied.
var errNotImplemented = errors.New("not implemented")

// Errors reported by the token family ledger.
var (
	ErrInvalidArgument = errors.New("invalid argument")
	ErrInvalidLimits   = errors.New("invalid limits")
	ErrFamilyExists    = errors.New("token family already exists")
	ErrFamilyNotFound  = errors.New("token family not found")
	ErrFamilyRevoked   = errors.New("token family is revoked")
	ErrFamilyQuota     = errors.New("token family quota exhausted")
	ErrTokenExists     = errors.New("token already exists")
	ErrTokenNotFound   = errors.New("token not found")
	ErrTokenConsumed   = errors.New("token is already consumed")
	ErrTokenRevoked    = errors.New("token is revoked")
	ErrTokenReused     = errors.New("consumed token was presented again")
	ErrTokenQuota      = errors.New("token quota exhausted")
	ErrDepthExceeded   = errors.New("token derivation depth exceeded")
	ErrTombstoneQuota  = errors.New("tombstone quota exhausted")
	ErrNotRollbackable = errors.New("replacement cannot be rolled back")
	ErrBadLedger       = errors.New("malformed ledger")
)

// Family and token states kept by the ledger.
const (
	FamilyActive  = "active"
	FamilyRevoked = "revoked"

	TokenActive   = "active"
	TokenConsumed = "consumed"
	TokenRevoked  = "revoked"
)

// TokenFamilyLimits bounds one token family ledger.
type TokenFamilyLimits struct {
	MaxFamilies        int
	MaxTokensPerFamily int
	MaxTokens          int
	MaxDepth           int
	MaxTombstones      int
}

// Family is the externally visible state of one token family.
type Family struct {
	ID         string
	ClientID   string
	State      string
	Tokens     int
	Active     int
	Revoked    int
	Generation uint64
	Reason     string
}

// Token is the externally visible state of one token in a family.
type Token struct {
	ID         string
	FamilyID   string
	ParentID   string
	State      string
	Depth      int
	Generation uint64
}

// Tombstone records one revoked token.
type Tombstone struct {
	TokenID    string
	FamilyID   string
	Generation uint64
	Reason     string
}

// TokenFamilyStats counts the activity of one token family ledger.
type TokenFamilyStats struct {
	Families        int
	ActiveFamilies  int
	RevokedFamilies int
	Tokens          int
	ActiveTokens    int
	ConsumedTokens  int
	RevokedTokens   int
	ReuseDetections int
	Rejections      int
	Generation      uint64
}

// TokenFamilyLedger tracks families, their token derivation chains, revocation
// tombstones and one shared generation.
type TokenFamilyLedger struct {
	cfg         TokenFamilyLimits
	mu          sync.Mutex
	gen         uint64
	families    map[string]*familyEntry
	familyOrder []string
	tombstones  *generationTable
	stats       TokenFamilyStats
}

// familyEntry keeps the private token index of one family.
type familyEntry struct {
	view   Family
	tokens map[string]*tokenEntry
	order  []string
	reason string
}

// tokenEntry keeps the private replacement link of one token.
type tokenEntry struct {
	view        Token
	replacement string
}

// NewTokenFamilyLedger builds an empty ledger with the given bounds.
func NewTokenFamilyLedger(limits TokenFamilyLimits) *TokenFamilyLedger {
	return &TokenFamilyLedger{
		cfg:        limits,
		families:   make(map[string]*familyEntry),
		tombstones: newGenerationTable(),
	}
}

// ApplyLimits replaces the bounds of the ledger.
func (l *TokenFamilyLedger) ApplyLimits(limits TokenFamilyLimits) error {
	return errNotImplemented
}

// Limits returns the bounds the ledger was built with.
func (l *TokenFamilyLedger) Limits() TokenFamilyLimits {
	return TokenFamilyLimits{}
}

// Open registers one token family for a client.
func (l *TokenFamilyLedger) Open(familyID, clientID string) (Family, error) {
	return Family{}, errNotImplemented
}

// Family returns the public view of one family.
func (l *TokenFamilyLedger) Family(familyID string) (Family, bool) {
	return Family{}, false
}

// Families lists every family held by the ledger.
func (l *TokenFamilyLedger) Families() []Family {
	return nil
}

// Attach issues one token derived from parentID.
func (l *TokenFamilyLedger) Attach(familyID, tokenID, parentID string) (Token, error) {
	return Token{}, errNotImplemented
}

// Token returns one token of a family.
func (l *TokenFamilyLedger) Token(familyID, tokenID string) (Token, bool) {
	return Token{}, false
}

// Tokens lists every token of one family in issuance order.
func (l *TokenFamilyLedger) Tokens(familyID string) []Token {
	return nil
}

// Commit consumes one active token and issues its replacement.
func (l *TokenFamilyLedger) Commit(familyID, tokenID, nextTokenID string) (Token, error) {
	return Token{}, errNotImplemented
}

// Rollback undoes the consumption of tokenID.
func (l *TokenFamilyLedger) Rollback(familyID, tokenID string) (Family, error) {
	return Family{}, errNotImplemented
}

// Retire revokes one whole family and records its tombstones.
func (l *TokenFamilyLedger) Retire(familyID, reason string) (Family, error) {
	return Family{}, errNotImplemented
}

// RevokeToken revokes one token and every token derived from it.
func (l *TokenFamilyLedger) RevokeToken(familyID, tokenID, reason string) (int, error) {
	return 0, errNotImplemented
}

// Revoked reports whether one family has been revoked.
func (l *TokenFamilyLedger) Revoked(familyID string) bool {
	return false
}

// Tombstone returns the tombstone of one revoked token.
func (l *TokenFamilyLedger) Tombstone(tokenID string) (Tombstone, bool) {
	return Tombstone{}, false
}

// Tombstones lists every tombstone in revocation order.
func (l *TokenFamilyLedger) Tombstones() []Tombstone {
	return nil
}

// Generation reports the generation of one family.
func (l *TokenFamilyLedger) Generation(familyID string) uint64 {
	return 0
}

// Depth reports the derivation depth of one token.
func (l *TokenFamilyLedger) Depth(familyID, tokenID string) int {
	return 0
}

// ActiveTokens lists the active tokens of one family.
func (l *TokenFamilyLedger) ActiveTokens(familyID string) []Token {
	return nil
}

// RevokedTokens lists the revoked tokens of one family.
func (l *TokenFamilyLedger) RevokedTokens(familyID string) []Token {
	return nil
}

// Stats reports the counters of the ledger.
func (l *TokenFamilyLedger) Stats() TokenFamilyStats {
	return TokenFamilyStats{}
}

// FamiliesForClient lists the families registered for one client.
func (l *TokenFamilyLedger) FamiliesForClient(clientID string) []string {
	return nil
}

// RevokeReason reports why one family was revoked.
func (l *TokenFamilyLedger) RevokeReason(familyID string) string {
	return ""
}

// CompactTombstones drops the oldest tombstones beyond keep.
func (l *TokenFamilyLedger) CompactTombstones(keep int) (int, error) {
	return 0, errNotImplemented
}

// ExportLedger exports the families, tokens and tombstones.
func (l *TokenFamilyLedger) ExportLedger() ([]byte, error) {
	return nil, errNotImplemented
}

// LoadLedger replaces the whole ledger state with an exported ledger.
func (l *TokenFamilyLedger) LoadLedger(data []byte) error {
	return errNotImplemented
}
