package task

import (
	"errors"
	"fmt"
	"sync"
	"testing"

	impl "gsb/batch70-go-security-token-family-revoke"
)

// 拒绝：复用消费令牌、非法父令牌与重复吊销。

func TestCommitRejectsReusedToken(t *testing.T) {
	l := newTestFamilyLedger(t)
	openTestFamily(t, l, "fam-1", "client-a")
	attachTestToken(t, l, "fam-1", "tok-1", "")
	commitTestReplacement(t, l, "fam-1", "tok-1", "tok-2")
	if _, err := l.Commit("fam-1", "tok-1", "tok-3"); !errors.Is(err, impl.ErrTokenReused) {
		t.Fatalf("reused token error = %v, want ErrTokenReused", err)
	}
	if !l.Revoked("fam-1") {
		t.Fatal("family was not revoked after token reuse")
	}
	if got := l.RevokeReason("fam-1"); got == "" {
		t.Fatal("revoke reason is empty after token reuse")
	}
	for _, tokenID := range []string{"tok-1", "tok-2"} {
		if tok, ok := l.Token("fam-1", tokenID); !ok || tok.State != impl.TokenRevoked {
			t.Fatalf("%s = %+v/%v, want revoked", tokenID, tok, ok)
		}
	}
	if tombstones := l.Tombstones(); len(tombstones) != 2 {
		t.Fatalf("tombstones = %+v, want two", tombstones)
	}
	if stats := l.Stats(); stats.ReuseDetections != 1 || stats.RevokedTokens != 2 {
		t.Fatalf("stats = %+v, want one reuse detection and two revoked tokens", stats)
	}
}

func TestAttachRejectsInvalidParents(t *testing.T) {
	l := newTestFamilyLedger(t)
	openTestFamily(t, l, "fam-1", "client-a")
	if _, err := l.Attach("fam-1", "tok-1", "missing"); !errors.Is(err, impl.ErrTokenNotFound) {
		t.Fatalf("missing parent error = %v, want ErrTokenNotFound", err)
	}
	attachTestToken(t, l, "fam-1", "tok-1", "")
	if _, err := l.Attach("fam-1", "tok-1", ""); !errors.Is(err, impl.ErrTokenExists) {
		t.Fatalf("duplicate token error = %v, want ErrTokenExists", err)
	}
	if _, err := l.Retire("fam-1", "client logout"); err != nil {
		t.Fatalf("Retire failed: %v", err)
	}
	if _, err := l.Attach("fam-1", "tok-2", ""); !errors.Is(err, impl.ErrFamilyRevoked) {
		t.Fatalf("revoked family attach error = %v, want ErrFamilyRevoked", err)
	}
}

func TestRevokeTokenRejectsRevokedToken(t *testing.T) {
	l := newTestFamilyLedger(t)
	openTestFamily(t, l, "fam-1", "client-a")
	attachTestToken(t, l, "fam-1", "tok-1", "")
	attachTestToken(t, l, "fam-1", "tok-2", "tok-1")
	if count, err := l.RevokeToken("fam-1", "tok-2", "stolen"); err != nil || count != 1 {
		t.Fatalf("RevokeToken = %d/%v, want one revoked token", count, err)
	}
	if _, err := l.RevokeToken("fam-1", "tok-2", "stolen"); !errors.Is(err, impl.ErrTokenRevoked) {
		t.Fatalf("second revoke error = %v, want ErrTokenRevoked", err)
	}
	if _, err := l.RevokeToken("fam-1", "tok-9", "stolen"); !errors.Is(err, impl.ErrTokenNotFound) {
		t.Fatalf("unknown token error = %v, want ErrTokenNotFound", err)
	}
	if tokens := l.Tokens("fam-1"); len(tokens) != 2 {
		t.Fatalf("tokens = %+v, want two", tokens)
	}
	if revoked := l.RevokedTokens("fam-1"); len(revoked) != 1 || revoked[0].ID != "tok-2" {
		t.Fatalf("revoked tokens = %+v, want tok-2", revoked)
	}
}

// 配额：家族、令牌、派生深度与墓碑。

func TestOpenEnforcesFamilyQuota(t *testing.T) {
	limits := testFamilyLimits()
	limits.MaxFamilies = 2
	l := impl.NewTokenFamilyLedger(limits)
	openTestFamily(t, l, "fam-1", "client-a")
	openTestFamily(t, l, "fam-2", "client-a")
	if _, err := l.Open("fam-3", "client-a"); !errors.Is(err, impl.ErrFamilyQuota) {
		t.Fatalf("family quota error = %v, want ErrFamilyQuota", err)
	}
	if stats := l.Stats(); stats.Families != 2 {
		t.Fatalf("stats = %+v, want two families", stats)
	}
}

func TestAttachEnforcesTokenAndDepthLimits(t *testing.T) {
	depthLimits := testFamilyLimits()
	depthLimits.MaxDepth = 1
	depthLedger := impl.NewTokenFamilyLedger(depthLimits)
	openTestFamily(t, depthLedger, "fam-1", "client-a")
	attachTestToken(t, depthLedger, "fam-1", "tok-1", "")
	attachTestToken(t, depthLedger, "fam-1", "tok-2", "tok-1")
	if _, err := depthLedger.Attach("fam-1", "tok-3", "tok-2"); !errors.Is(err, impl.ErrDepthExceeded) {
		t.Fatalf("depth error = %v, want ErrDepthExceeded", err)
	}
	quotaLimits := testFamilyLimits()
	quotaLimits.MaxTokensPerFamily = 2
	quotaLedger := impl.NewTokenFamilyLedger(quotaLimits)
	openTestFamily(t, quotaLedger, "fam-1", "client-a")
	attachTestToken(t, quotaLedger, "fam-1", "tok-1", "")
	attachTestToken(t, quotaLedger, "fam-1", "tok-2", "tok-1")
	if _, err := quotaLedger.Attach("fam-1", "tok-3", "tok-1"); !errors.Is(err, impl.ErrTokenQuota) {
		t.Fatalf("token quota error = %v, want ErrTokenQuota", err)
	}
	if stats := quotaLedger.Stats(); stats.Tokens != 2 {
		t.Fatalf("stats = %+v, want two tokens", stats)
	}
}

func TestRetireEnforcesTombstoneQuota(t *testing.T) {
	limits := testFamilyLimits()
	limits.MaxTombstones = 1
	l := impl.NewTokenFamilyLedger(limits)
	openTestFamily(t, l, "fam-1", "client-a")
	attachTestToken(t, l, "fam-1", "tok-1", "")
	if _, err := l.Retire("fam-1", "client logout"); err != nil {
		t.Fatalf("Retire fam-1 failed: %v", err)
	}
	openTestFamily(t, l, "fam-2", "client-b")
	attachTestToken(t, l, "fam-2", "tok-2", "")
	if _, err := l.Retire("fam-2", "client logout"); !errors.Is(err, impl.ErrTombstoneQuota) {
		t.Fatalf("tombstone quota error = %v, want ErrTombstoneQuota", err)
	}
	if l.Revoked("fam-2") {
		t.Fatal("fam-2 was revoked despite the rejected retire")
	}
	if fam, ok := l.Family("fam-2"); !ok || fam.State != impl.FamilyActive {
		t.Fatalf("family = %+v/%v, want fam-2 still active", fam, ok)
	}
	removed, err := l.CompactTombstones(0)
	if err != nil || removed != 1 {
		t.Fatalf("CompactTombstones = %d/%v, want one tombstone removed", removed, err)
	}
	if _, err := l.Retire("fam-2", "client logout"); err != nil {
		t.Fatalf("Retire after compaction failed: %v", err)
	}
	if !l.Revoked("fam-2") {
		t.Fatal("fam-2 was not revoked after compaction")
	}
	if tombstones := l.Tombstones(); len(tombstones) != 1 || tombstones[0].TokenID != "tok-2" {
		t.Fatalf("tombstones = %+v, want tok-2 only", tombstones)
	}
	if _, ok := l.Tombstone("tok-1"); ok {
		t.Fatal("tok-1 tombstone survived compaction")
	}
}

// 导出：整账导出与装回、坏账拒绝。

func TestExportLedgerRoundTrips(t *testing.T) {
	l := newTestFamilyLedger(t)
	openTestFamily(t, l, "fam-1", "client-a")
	attachTestToken(t, l, "fam-1", "tok-1", "")
	attachTestToken(t, l, "fam-1", "tok-2", "tok-1")
	commitTestReplacement(t, l, "fam-1", "tok-1", "tok-3")
	if _, err := l.RevokeToken("fam-1", "tok-3", "stolen"); err != nil {
		t.Fatalf("RevokeToken failed: %v", err)
	}
	openTestFamily(t, l, "fam-2", "client-b")
	attachTestToken(t, l, "fam-2", "tok-4", "")
	if _, err := l.Retire("fam-2", "client logout"); err != nil {
		t.Fatalf("Retire failed: %v", err)
	}
	generationOne := l.Generation("fam-1")
	generationTwo := l.Generation("fam-2")
	data, err := l.ExportLedger()
	if err != nil {
		t.Fatalf("ExportLedger failed: %v", err)
	}
	restored := impl.NewTokenFamilyLedger(testFamilyLimits())
	if err := restored.LoadLedger(data); err != nil {
		t.Fatalf("LoadLedger failed: %v", err)
	}
	if families := restored.Families(); len(families) != 2 {
		t.Fatalf("families = %+v, want two", families)
	}
	if fam, ok := restored.Family("fam-2"); !ok || fam.State != impl.FamilyRevoked || fam.Reason != "client logout" {
		t.Fatalf("fam-2 = %+v/%v, want a revoked family with its reason", fam, ok)
	}
	if tok, ok := restored.Token("fam-1", "tok-1"); !ok || tok.State != impl.TokenConsumed {
		t.Fatalf("tok-1 = %+v/%v, want consumed", tok, ok)
	}
	if tok, ok := restored.Token("fam-1", "tok-2"); !ok || tok.State != impl.TokenActive {
		t.Fatalf("tok-2 = %+v/%v, want active", tok, ok)
	}
	if tok, ok := restored.Token("fam-1", "tok-3"); !ok || tok.State != impl.TokenRevoked {
		t.Fatalf("tok-3 = %+v/%v, want revoked", tok, ok)
	}
	if tok, ok := restored.Token("fam-2", "tok-4"); !ok || tok.State != impl.TokenRevoked {
		t.Fatalf("tok-4 = %+v/%v, want revoked", tok, ok)
	}
	if tombstones := restored.Tombstones(); len(tombstones) != 2 {
		t.Fatalf("tombstones = %+v, want two", tombstones)
	}
	if got := restored.Generation("fam-1"); got != generationOne {
		t.Fatalf("fam-1 generation = %d, want %d", got, generationOne)
	}
	if got := restored.Generation("fam-2"); got != generationTwo {
		t.Fatalf("fam-2 generation = %d, want %d", got, generationTwo)
	}
	if stats := restored.Stats(); stats.Families != 2 || stats.Tokens != 4 ||
		stats.ActiveTokens != 1 || stats.ConsumedTokens != 1 || stats.RevokedTokens != 2 ||
		stats.RevokedFamilies != 1 {
		t.Fatalf("stats = %+v, want the exported counters", stats)
	}
	continued, err := restored.Attach("fam-1", "tok-5", "tok-2")
	if err != nil {
		t.Fatalf("Attach after load failed: %v", err)
	}
	if continued.Depth != 2 || continued.State != impl.TokenActive {
		t.Fatalf("continued = %+v, want an active token at depth two", continued)
	}
}

func TestLoadLedgerRejectsMalformed(t *testing.T) {
	l := newTestFamilyLedger(t)
	openTestFamily(t, l, "fam-1", "client-a")
	attachTestToken(t, l, "fam-1", "tok-1", "")
	if _, err := l.Retire("fam-1", "client logout"); err != nil {
		t.Fatalf("Retire failed: %v", err)
	}
	generation := l.Generation("fam-1")
	data, err := l.ExportLedger()
	if err != nil {
		t.Fatalf("ExportLedger failed: %v", err)
	}
	if err := l.LoadLedger(nil); !errors.Is(err, impl.ErrBadLedger) {
		t.Fatalf("nil ledger error = %v, want ErrBadLedger", err)
	}
	if err := l.LoadLedger([]byte("{broken")); !errors.Is(err, impl.ErrBadLedger) {
		t.Fatalf("broken ledger error = %v, want ErrBadLedger", err)
	}
	if err := l.LoadLedger(data[:len(data)/2]); !errors.Is(err, impl.ErrBadLedger) {
		t.Fatalf("truncated ledger error = %v, want ErrBadLedger", err)
	}
	if families := l.Families(); len(families) != 1 || families[0].ID != "fam-1" {
		t.Fatalf("families = %+v, want fam-1 only", families)
	}
	if !l.Revoked("fam-1") {
		t.Fatal("fam-1 lost its revocation after rejected loads")
	}
	if tombstones := l.Tombstones(); len(tombstones) != 1 {
		t.Fatalf("tombstones = %+v, want one", tombstones)
	}
	if got := l.Generation("fam-1"); got != generation {
		t.Fatalf("generation = %d, want %d after rejected loads", got, generation)
	}
}

// 并发：不同家族并行退役。

func TestConcurrentDistinctFamiliesAreIsolated(t *testing.T) {
	limits := testFamilyLimits()
	limits.MaxFamilies = 16
	limits.MaxTombstones = 16
	l := impl.NewTokenFamilyLedger(limits)
	const workers = 8
	ids := make([]string, workers)
	for i := 0; i < workers; i++ {
		ids[i] = fmt.Sprintf("fam-%02d", i)
		openTestFamily(t, l, ids[i], "client-a")
		attachTestToken(t, l, ids[i], fmt.Sprintf("tok-%02d", i), "")
	}
	var wg sync.WaitGroup
	errs := make([]error, workers)
	wg.Add(workers)
	for i := 0; i < workers; i++ {
		go func(i int) {
			defer wg.Done()
			_, errs[i] = l.Retire(ids[i], "bulk cleanup")
		}(i)
	}
	wg.Wait()
	for i, err := range errs {
		if err != nil {
			t.Fatalf("%s retire failed: %v", ids[i], err)
		}
	}
	for _, id := range ids {
		if !l.Revoked(id) {
			t.Fatalf("%s is not revoked", id)
		}
	}
	if tombstones := l.Tombstones(); len(tombstones) != workers {
		t.Fatalf("tombstones = %d, want %d", len(tombstones), workers)
	}
	if stats := l.Stats(); stats.RevokedFamilies != workers || stats.ActiveFamilies != 0 {
		t.Fatalf("stats = %+v, want %d revoked families", stats, workers)
	}
}
