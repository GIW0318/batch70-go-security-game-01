package task

import (
	"errors"
	"testing"

	impl "gsb/batch70-go-security-token-family-revoke"
)

func testFamilyLimits() impl.TokenFamilyLimits {
	return impl.TokenFamilyLimits{
		MaxFamilies:        16,
		MaxTokensPerFamily: 32,
		MaxTokens:          256,
		MaxDepth:           8,
		MaxTombstones:      16,
	}
}

func newTestFamilyLedger(t *testing.T) *impl.TokenFamilyLedger {
	t.Helper()
	return impl.NewTokenFamilyLedger(testFamilyLimits())
}

func openTestFamily(t *testing.T, l *impl.TokenFamilyLedger, familyID, clientID string) impl.Family {
	t.Helper()
	fam, err := l.Open(familyID, clientID)
	if err != nil {
		t.Fatalf("Open(%q) failed: %v", familyID, err)
	}
	return fam
}

func attachTestToken(t *testing.T, l *impl.TokenFamilyLedger, familyID, tokenID, parentID string) impl.Token {
	t.Helper()
	tok, err := l.Attach(familyID, tokenID, parentID)
	if err != nil {
		t.Fatalf("Attach(%q, %q) failed: %v", tokenID, parentID, err)
	}
	return tok
}

func commitTestReplacement(t *testing.T, l *impl.TokenFamilyLedger, familyID, tokenID, nextTokenID string) impl.Token {
	t.Helper()
	tok, err := l.Commit(familyID, tokenID, nextTokenID)
	if err != nil {
		t.Fatalf("Commit(%q, %q) failed: %v", tokenID, nextTokenID, err)
	}
	return tok
}

// 构造：配额、家族登记与根令牌签发。

func TestApplyLimitsReplacesFamilyBounds(t *testing.T) {
	l := newTestFamilyLedger(t)
	next := impl.TokenFamilyLimits{
		MaxFamilies:        2,
		MaxTokensPerFamily: 4,
		MaxTokens:          8,
		MaxDepth:           2,
		MaxTombstones:      4,
	}
	if err := l.ApplyLimits(next); err != nil {
		t.Fatalf("ApplyLimits failed: %v", err)
	}
	if got := l.Limits(); got != next {
		t.Fatalf("Limits() = %+v, want %+v", got, next)
	}
	openTestFamily(t, l, "fam-1", "client-a")
	openTestFamily(t, l, "fam-2", "client-a")
	if _, err := l.Open("fam-3", "client-a"); !errors.Is(err, impl.ErrFamilyQuota) {
		t.Fatalf("family quota error = %v, want ErrFamilyQuota", err)
	}
}

func TestOpenRegistersFamily(t *testing.T) {
	l := newTestFamilyLedger(t)
	fam, err := l.Open("fam-1", "client-a")
	if err != nil {
		t.Fatalf("Open failed: %v", err)
	}
	if fam.ID != "fam-1" || fam.ClientID != "client-a" || fam.State != impl.FamilyActive ||
		fam.Tokens != 0 || fam.Active != 0 || fam.Revoked != 0 || fam.Generation != 1 || fam.Reason != "" {
		t.Fatalf("family = %+v, want an empty active family at generation one", fam)
	}
	got, ok := l.Family("fam-1")
	if !ok || got.ID != "fam-1" || got.State != impl.FamilyActive {
		t.Fatalf("Family(fam-1) = %+v/%v, want the registered family", got, ok)
	}
	if families := l.Families(); len(families) != 1 || families[0].ID != "fam-1" {
		t.Fatalf("families = %+v, want fam-1", families)
	}
	if owned := l.FamiliesForClient("client-a"); len(owned) != 1 || owned[0] != "fam-1" {
		t.Fatalf("client families = %+v, want fam-1", owned)
	}
	if stats := l.Stats(); stats.Families != 1 || stats.ActiveFamilies != 1 || stats.Generation != 1 {
		t.Fatalf("stats = %+v, want one active family", stats)
	}
}

func TestAttachIssuesRootToken(t *testing.T) {
	l := newTestFamilyLedger(t)
	openTestFamily(t, l, "fam-1", "client-a")
	tok, err := l.Attach("fam-1", "tok-1", "")
	if err != nil {
		t.Fatalf("Attach failed: %v", err)
	}
	if tok.ID != "tok-1" || tok.FamilyID != "fam-1" || tok.ParentID != "" ||
		tok.State != impl.TokenActive || tok.Depth != 0 || tok.Generation == 0 {
		t.Fatalf("token = %+v, want an active root token", tok)
	}
	if tokens := l.Tokens("fam-1"); len(tokens) != 1 || tokens[0].ID != "tok-1" {
		t.Fatalf("tokens = %+v, want tok-1", tokens)
	}
	fam, ok := l.Family("fam-1")
	if !ok || fam.Tokens != 1 || fam.Active != 1 || fam.Revoked != 0 || fam.Generation <= 1 {
		t.Fatalf("family = %+v/%v, want one active token and a newer generation", fam, ok)
	}
	if stats := l.Stats(); stats.Tokens != 1 || stats.ActiveTokens != 1 {
		t.Fatalf("stats = %+v, want one active token", stats)
	}
}

// 主路径：派生、轮换、回滚、传播吊销与整族退役。

func TestAttachDerivesChildToken(t *testing.T) {
	l := newTestFamilyLedger(t)
	openTestFamily(t, l, "fam-1", "client-a")
	attachTestToken(t, l, "fam-1", "tok-1", "")
	generation := l.Generation("fam-1")
	child, err := l.Attach("fam-1", "tok-2", "tok-1")
	if err != nil {
		t.Fatalf("Attach child failed: %v", err)
	}
	if child.ID != "tok-2" || child.ParentID != "tok-1" || child.Depth != 1 || child.State != impl.TokenActive {
		t.Fatalf("child = %+v, want an active token at depth one", child)
	}
	if got := l.Depth("fam-1", "tok-2"); got != 1 {
		t.Fatalf("depth = %d, want 1", got)
	}
	if active := l.ActiveTokens("fam-1"); len(active) != 2 {
		t.Fatalf("active tokens = %+v, want two", active)
	}
	if got := l.Generation("fam-1"); got <= generation {
		t.Fatalf("generation = %d, want greater than %d", got, generation)
	}
	if fam, ok := l.Family("fam-1"); !ok || fam.Tokens != 2 || fam.Active != 2 {
		t.Fatalf("family = %+v/%v, want two active tokens", fam, ok)
	}
}

func TestCommitConsumesToken(t *testing.T) {
	l := newTestFamilyLedger(t)
	openTestFamily(t, l, "fam-1", "client-a")
	attachTestToken(t, l, "fam-1", "tok-1", "")
	generation := l.Generation("fam-1")
	next, err := l.Commit("fam-1", "tok-1", "tok-2")
	if err != nil {
		t.Fatalf("Commit failed: %v", err)
	}
	if next.ID != "tok-2" || next.ParentID != "tok-1" || next.Depth != 1 || next.State != impl.TokenActive {
		t.Fatalf("replacement = %+v, want an active child token", next)
	}
	old, ok := l.Token("fam-1", "tok-1")
	if !ok || old.State != impl.TokenConsumed {
		t.Fatalf("old token = %+v/%v, want consumed", old, ok)
	}
	if got := l.Generation("fam-1"); got <= generation {
		t.Fatalf("generation = %d, want greater than %d", got, generation)
	}
	if fam, ok := l.Family("fam-1"); !ok || fam.Tokens != 2 || fam.Active != 1 || fam.Revoked != 0 {
		t.Fatalf("family = %+v/%v, want one active and one consumed token", fam, ok)
	}
	if stats := l.Stats(); stats.ConsumedTokens != 1 || stats.ActiveTokens != 1 {
		t.Fatalf("stats = %+v, want one consumed and one active token", stats)
	}
}

func TestRollbackRestoresConsumedToken(t *testing.T) {
	l := newTestFamilyLedger(t)
	openTestFamily(t, l, "fam-1", "client-a")
	attachTestToken(t, l, "fam-1", "tok-1", "")
	commitTestReplacement(t, l, "fam-1", "tok-1", "tok-2")
	generation := l.Generation("fam-1")
	fam, err := l.Rollback("fam-1", "tok-1")
	if err != nil {
		t.Fatalf("Rollback failed: %v", err)
	}
	if fam.ID != "fam-1" || fam.Tokens != 1 || fam.Active != 1 || fam.Revoked != 0 ||
		fam.Generation <= generation {
		t.Fatalf("family = %+v, want the consumed token restored", fam)
	}
	old, ok := l.Token("fam-1", "tok-1")
	if !ok || old.State != impl.TokenActive {
		t.Fatalf("old token = %+v/%v, want active again", old, ok)
	}
	if _, ok := l.Token("fam-1", "tok-2"); ok {
		t.Fatal("replacement token survived the rollback")
	}
	if active := l.ActiveTokens("fam-1"); len(active) != 1 || active[0].ID != "tok-1" {
		t.Fatalf("active tokens = %+v, want tok-1", active)
	}
}

func TestRevokeTokenPropagatesDescendants(t *testing.T) {
	l := newTestFamilyLedger(t)
	openTestFamily(t, l, "fam-1", "client-a")
	attachTestToken(t, l, "fam-1", "tok-1", "")
	attachTestToken(t, l, "fam-1", "tok-2", "tok-1")
	attachTestToken(t, l, "fam-1", "tok-3", "tok-2")
	generation := l.Generation("fam-1")
	count, err := l.RevokeToken("fam-1", "tok-2", "suspected theft")
	if err != nil {
		t.Fatalf("RevokeToken failed: %v", err)
	}
	if count != 2 {
		t.Fatalf("revoked count = %d, want 2", count)
	}
	if tok, ok := l.Token("fam-1", "tok-2"); !ok || tok.State != impl.TokenRevoked {
		t.Fatalf("tok-2 = %+v/%v, want revoked", tok, ok)
	}
	if tok, ok := l.Token("fam-1", "tok-3"); !ok || tok.State != impl.TokenRevoked {
		t.Fatalf("tok-3 = %+v/%v, want revoked", tok, ok)
	}
	if tok, ok := l.Token("fam-1", "tok-1"); !ok || tok.State != impl.TokenActive {
		t.Fatalf("tok-1 = %+v/%v, want still active", tok, ok)
	}
	if revoked := l.RevokedTokens("fam-1"); len(revoked) != 2 {
		t.Fatalf("revoked tokens = %+v, want two", revoked)
	}
	if active := l.ActiveTokens("fam-1"); len(active) != 1 || active[0].ID != "tok-1" {
		t.Fatalf("active tokens = %+v, want tok-1", active)
	}
	if tombstones := l.Tombstones(); len(tombstones) != 2 {
		t.Fatalf("tombstones = %+v, want two", tombstones)
	}
	if mark, ok := l.Tombstone("tok-3"); !ok || mark.FamilyID != "fam-1" || mark.Reason != "suspected theft" || mark.Generation == 0 {
		t.Fatalf("tok-3 tombstone = %+v/%v, want a recorded revocation", mark, ok)
	}
	if got := l.Generation("fam-1"); got <= generation {
		t.Fatalf("generation = %d, want greater than %d", got, generation)
	}
	if fam, ok := l.Family("fam-1"); !ok || fam.Tokens != 3 || fam.Active != 1 || fam.Revoked != 2 {
		t.Fatalf("family = %+v/%v, want one active and two revoked tokens", fam, ok)
	}
}

func TestRetireRevokesWholeFamily(t *testing.T) {
	l := newTestFamilyLedger(t)
	openTestFamily(t, l, "fam-1", "client-a")
	attachTestToken(t, l, "fam-1", "tok-1", "")
	attachTestToken(t, l, "fam-1", "tok-2", "tok-1")
	generation := l.Generation("fam-1")
	fam, err := l.Retire("fam-1", "client logout")
	if err != nil {
		t.Fatalf("Retire failed: %v", err)
	}
	if fam.ID != "fam-1" || fam.State != impl.FamilyRevoked || fam.Reason != "client logout" ||
		fam.Active != 0 || fam.Revoked != 2 || fam.Generation <= generation {
		t.Fatalf("family = %+v, want the whole family revoked", fam)
	}
	if !l.Revoked("fam-1") {
		t.Fatal("Revoked(fam-1) = false, want true")
	}
	if got := l.RevokeReason("fam-1"); got != "client logout" {
		t.Fatalf("revoke reason = %q, want client logout", got)
	}
	for _, tokenID := range []string{"tok-1", "tok-2"} {
		if tok, ok := l.Token("fam-1", tokenID); !ok || tok.State != impl.TokenRevoked {
			t.Fatalf("%s = %+v/%v, want revoked", tokenID, tok, ok)
		}
	}
	if tombstones := l.Tombstones(); len(tombstones) != 2 {
		t.Fatalf("tombstones = %+v, want two", tombstones)
	}
	if stats := l.Stats(); stats.RevokedFamilies != 1 || stats.ActiveFamilies != 0 {
		t.Fatalf("stats = %+v, want one revoked family", stats)
	}
}
