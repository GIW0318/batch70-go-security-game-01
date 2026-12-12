package task

import (
	"errors"
	"sync"
	"testing"

	impl "gsb/batch70-go-security-federation-assertion-ledger"
)

func testLimits() impl.FederationLimits {
	return impl.FederationLimits{
		MaxIssuers:             5,
		MaxAssertionsPerIssuer: 4,
		MaxBytesPerIssuer:      1000,
		MaxOutstandingChain:    4,
		MaxTombstones:          6,
	}
}

func newTestLedger() *impl.FederationAssertionLedger {
	return impl.NewFederationAssertionLedger(testLimits())
}

func openIssuer(t *testing.T, ledger *impl.FederationAssertionLedger, issuer string, generation uint64, capacity int) impl.IssuerView {
	t.Helper()
	view, err := ledger.Open(issuer, generation, capacity)
	if err != nil {
		t.Fatalf("Open(%q, %d, %d) failed: %v", issuer, generation, capacity, err)
	}
	return view
}

func attachAssertion(t *testing.T, ledger *impl.FederationAssertionLedger, issuer, assertionID, subject, audience string, size int) impl.AssertionView {
	t.Helper()
	assertion, err := ledger.Attach(issuer, assertionID, subject, audience, size)
	if err != nil {
		t.Fatalf("Attach(%q, %q, %q, %q, %d) failed: %v", issuer, assertionID, subject, audience, size, err)
	}
	return assertion
}

func commitChain(t *testing.T, ledger *impl.FederationAssertionLedger, issuer string, generation uint64, chain uint64, assertionID string) impl.ChainView {
	t.Helper()
	committed, err := ledger.Commit(issuer, generation, chain, assertionID)
	if err != nil {
		t.Fatalf("Commit(%q, %d, %d, %q) failed: %v", issuer, generation, chain, assertionID, err)
	}
	return committed
}

// Construction and limits.

func TestNewLedgerStartsEmptyAndOpensIssuer(t *testing.T) {
	ledger := newTestLedger()
	if got := len(ledger.IssuerIDs()); got != 0 {
		t.Fatalf("len(IssuerIDs()) = %d, want 0", got)
	}
	if got := ledger.Limits(); got != testLimits() {
		t.Fatalf("Limits() = %+v, want %+v", got, testLimits())
	}
	view := openIssuer(t, ledger, "idp-acme", 1, 500)
	if view.ID != "idp-acme" || view.Generation != 1 || view.Capacity != 500 || view.Used != 0 || view.Assertions != 0 || view.Chains != 0 || view.Retired {
		t.Fatalf("issuer view = %+v, want generation 1 with a capacity of 500", view)
	}
	if got := ledger.Remaining("idp-acme"); got != 500 {
		t.Fatalf("Remaining() = %d, want 500", got)
	}
	if stats := ledger.Stats(); stats.Issuers != 1 || stats.Assertions != 0 || stats.Bytes != 0 || stats.Signed != 0 {
		t.Fatalf("stats = %+v, want one issuer without assertions", stats)
	}
}

func TestApplyLimitsReplacesAndRejectsInvalid(t *testing.T) {
	ledger := newTestLedger()
	limits := impl.FederationLimits{
		MaxIssuers:             2,
		MaxAssertionsPerIssuer: 2,
		MaxBytesPerIssuer:      60,
		MaxOutstandingChain:    2,
		MaxTombstones:          2,
	}
	applied, err := ledger.ApplyLimits(limits)
	if err != nil {
		t.Fatalf("ApplyLimits failed: %v", err)
	}
	if applied != limits {
		t.Fatalf("applied limits = %+v, want %+v", applied, limits)
	}
	if got := ledger.Limits(); got != limits {
		t.Fatalf("Limits() = %+v, want %+v", got, limits)
	}
	cases := []impl.FederationLimits{
		{MaxIssuers: 0, MaxAssertionsPerIssuer: 2, MaxBytesPerIssuer: 60, MaxOutstandingChain: 2, MaxTombstones: 2},
		{MaxIssuers: 2, MaxAssertionsPerIssuer: 0, MaxBytesPerIssuer: 60, MaxOutstandingChain: 2, MaxTombstones: 2},
		{MaxIssuers: 2, MaxAssertionsPerIssuer: 2, MaxBytesPerIssuer: 0, MaxOutstandingChain: 2, MaxTombstones: 2},
		{MaxIssuers: 2, MaxAssertionsPerIssuer: 2, MaxBytesPerIssuer: 60, MaxOutstandingChain: 0, MaxTombstones: 2},
		{MaxIssuers: 2, MaxAssertionsPerIssuer: 2, MaxBytesPerIssuer: 60, MaxOutstandingChain: 2, MaxTombstones: 0},
	}
	for i, invalid := range cases {
		if _, err := ledger.ApplyLimits(invalid); !errors.Is(err, impl.ErrInvalidArgument) {
			t.Fatalf("case %d: ApplyLimits error = %v, want ErrInvalidArgument", i, err)
		}
	}
	if got := ledger.Limits(); got != limits {
		t.Fatalf("Limits() = %+v, want the accepted bounds", got)
	}
}

// Main lifecycle.

func TestOpenRegistersIssuerGeneration(t *testing.T) {
	ledger := newTestLedger()
	view := openIssuer(t, ledger, "idp-acme", 2, 300)
	if view.ID != "idp-acme" || view.Generation != 2 || view.Capacity != 300 || view.Used != 0 || view.Assertions != 0 || view.Chains != 0 || view.Retired {
		t.Fatalf("issuer view = %+v, want generation 2 with a capacity of 300", view)
	}
	if stored, ok := ledger.Issuer("idp-acme"); !ok || stored.Capacity != 300 || stored.Generation != 2 {
		t.Fatalf("Issuer() = %+v/%v, want the registered issuer", stored, ok)
	}
	if got := ledger.Generation("idp-acme"); got != 2 {
		t.Fatalf("Generation() = %d, want 2", got)
	}
	if ids := ledger.IssuerIDs(); len(ids) != 1 || ids[0] != "idp-acme" {
		t.Fatalf("IssuerIDs() = %+v, want [idp-acme]", ids)
	}
	if stats := ledger.Stats(); stats.Issuers != 1 || stats.Assertions != 0 {
		t.Fatalf("stats = %+v, want one issuer without assertions", stats)
	}
}

func TestAttachRegistersAssertion(t *testing.T) {
	ledger := newTestLedger()
	openIssuer(t, ledger, "idp-acme", 1, 200)
	assertion := attachAssertion(t, ledger, "idp-acme", "assert-1", "alice", "sp-sales", 40)
	if assertion.Issuer != "idp-acme" || assertion.ID != "assert-1" || assertion.Subject != "alice" || assertion.Audience != "sp-sales" || assertion.Bytes != 40 || assertion.Generation != 1 || assertion.Signed {
		t.Fatalf("assertion = %+v, want a pending forty byte assertion", assertion)
	}
	if stored, ok := ledger.Assertion("idp-acme", "assert-1"); !ok || stored.Bytes != 40 || stored.Signed {
		t.Fatalf("Assertion() = %+v/%v, want the registered assertion", stored, ok)
	}
	if assertions := ledger.Assertions("idp-acme"); len(assertions) != 1 || assertions[0].ID != "assert-1" {
		t.Fatalf("Assertions() = %+v, want one assertion", assertions)
	}
	if got := ledger.Remaining("idp-acme"); got != 160 {
		t.Fatalf("Remaining() = %d, want 160", got)
	}
	if stats := ledger.Stats(); stats.Assertions != 1 || stats.Bytes != 40 {
		t.Fatalf("stats = %+v, want one assertion holding forty bytes", stats)
	}
}

func TestCommitSealsChainAndRollbackReleases(t *testing.T) {
	ledger := newTestLedger()
	openIssuer(t, ledger, "idp-acme", 1, 300)
	attachAssertion(t, ledger, "idp-acme", "assert-1", "alice", "sp-sales", 40)
	committed := commitChain(t, ledger, "idp-acme", 1, 9, "assert-1")
	if committed.Issuer != "idp-acme" || committed.Chain != 9 || committed.Assertion != "assert-1" || committed.Bytes != 40 || committed.Generation != 1 {
		t.Fatalf("chain = %+v, want chain 9 sealing assert-1", committed)
	}
	if got := ledger.Outstanding("idp-acme"); got != 1 {
		t.Fatalf("Outstanding() = %d, want 1", got)
	}
	if assertion, ok := ledger.Assertion("idp-acme", "assert-1"); !ok || !assertion.Signed {
		t.Fatalf("Assertion() = %+v/%v, want a signed assertion", assertion, ok)
	}
	if stored, ok := ledger.Chain("idp-acme", 9); !ok || stored.Bytes != 40 {
		t.Fatalf("Chain() = %+v/%v, want the committed chain", stored, ok)
	}
	if err := ledger.Rollback("idp-acme", 9); err != nil {
		t.Fatalf("Rollback failed: %v", err)
	}
	if assertion, ok := ledger.Assertion("idp-acme", "assert-1"); !ok || assertion.Signed {
		t.Fatalf("Assertion() after rollback = %+v/%v, want a pending assertion", assertion, ok)
	}
	if got := ledger.Outstanding("idp-acme"); got != 0 {
		t.Fatalf("Outstanding() after rollback = %d, want 0", got)
	}
	if chains := ledger.Chains("idp-acme"); len(chains) != 0 {
		t.Fatalf("Chains() after rollback = %+v, want none", chains)
	}
	if err := ledger.Rollback("idp-acme", 10); !errors.Is(err, impl.ErrChainNotFound) {
		t.Fatalf("unknown chain rollback error = %v, want ErrChainNotFound", err)
	}
	if stats := ledger.Stats(); stats.RolledBack != 1 || stats.Signed != 0 || stats.Bytes != 40 {
		t.Fatalf("stats = %+v, want one rollback with the assertion still holding forty bytes", stats)
	}
}

// Rejections.

func TestOpenRejectsStaleAndDuplicateGeneration(t *testing.T) {
	ledger := newTestLedger()
	openIssuer(t, ledger, "idp-acme", 1, 100)
	if _, err := ledger.Open("idp-acme", 1, 100); !errors.Is(err, impl.ErrIssuerExists) {
		t.Fatalf("duplicate generation error = %v, want ErrIssuerExists", err)
	}
	if _, err := ledger.Open("idp-acme", 0, 100); !errors.Is(err, impl.ErrInvalidArgument) {
		t.Fatalf("zero generation error = %v, want ErrInvalidArgument", err)
	}
	next := openIssuer(t, ledger, "idp-acme", 2, 120)
	if next.Generation != 2 || next.Capacity != 120 {
		t.Fatalf("next generation = %+v, want generation 2 with a capacity of 120", next)
	}
	if _, err := ledger.Open("idp-acme", 1, 100); !errors.Is(err, impl.ErrStaleGeneration) {
		t.Fatalf("stale generation error = %v, want ErrStaleGeneration", err)
	}
}

func TestAttachRejectsDuplicateAndBadInput(t *testing.T) {
	ledger := newTestLedger()
	openIssuer(t, ledger, "idp-acme", 1, 200)
	attachAssertion(t, ledger, "idp-acme", "assert-1", "alice", "sp-sales", 40)
	if _, err := ledger.Attach("idp-acme", "assert-1", "alice", "sp-audit", 10); !errors.Is(err, impl.ErrAssertionExists) {
		t.Fatalf("duplicate assertion error = %v, want ErrAssertionExists", err)
	}
	if _, err := ledger.Attach("idp-acme", "assert-2", "alice", "sp-sales", 0); !errors.Is(err, impl.ErrInvalidArgument) {
		t.Fatalf("zero size error = %v, want ErrInvalidArgument", err)
	}
	if _, err := ledger.Attach("idp-acme", "assert-2", "", "sp-sales", 10); !errors.Is(err, impl.ErrInvalidArgument) {
		t.Fatalf("empty subject error = %v, want ErrInvalidArgument", err)
	}
	if _, err := ledger.Attach("idp-acme", "assert-2", "alice", "", 10); !errors.Is(err, impl.ErrInvalidArgument) {
		t.Fatalf("empty audience error = %v, want ErrInvalidArgument", err)
	}
	if _, err := ledger.Attach("idp-acme", "", "alice", "sp-sales", 10); !errors.Is(err, impl.ErrInvalidArgument) {
		t.Fatalf("empty assertion error = %v, want ErrInvalidArgument", err)
	}
	if _, err := ledger.Attach("idp-missing", "assert-2", "alice", "sp-sales", 10); !errors.Is(err, impl.ErrIssuerNotFound) {
		t.Fatalf("unknown issuer error = %v, want ErrIssuerNotFound", err)
	}
	if got := len(ledger.Assertions("idp-acme")); got != 1 {
		t.Fatalf("len(Assertions()) after rejections = %d, want 1", got)
	}
}

func TestCommitRejectsDuplicateChainAndSignedAssertion(t *testing.T) {
	ledger := newTestLedger()
	openIssuer(t, ledger, "idp-acme", 1, 200)
	attachAssertion(t, ledger, "idp-acme", "assert-1", "alice", "sp-sales", 20)
	attachAssertion(t, ledger, "idp-acme", "assert-2", "bob", "sp-sales", 20)
	if _, err := ledger.Commit("idp-acme", 2, 1, "assert-1"); !errors.Is(err, impl.ErrStaleGeneration) {
		t.Fatalf("stale generation error = %v, want ErrStaleGeneration", err)
	}
	if _, err := ledger.Commit("idp-acme", 1, 1, "assert-9"); !errors.Is(err, impl.ErrAssertionNotFound) {
		t.Fatalf("unknown assertion error = %v, want ErrAssertionNotFound", err)
	}
	commitChain(t, ledger, "idp-acme", 1, 1, "assert-1")
	if _, err := ledger.Commit("idp-acme", 1, 1, "assert-2"); !errors.Is(err, impl.ErrChainExists) {
		t.Fatalf("duplicate chain error = %v, want ErrChainExists", err)
	}
	if _, err := ledger.Commit("idp-acme", 1, 2, "assert-1"); !errors.Is(err, impl.ErrAssertionSigned) {
		t.Fatalf("repeated assertion error = %v, want ErrAssertionSigned", err)
	}
	if got := ledger.Remaining("idp-acme"); got != 160 {
		t.Fatalf("Remaining() after rejections = %d, want 160", got)
	}
	if stats := ledger.Stats(); stats.Rejected == 0 || stats.Signed != 1 {
		t.Fatalf("stats = %+v, want one signed assertion and recorded rejections", stats)
	}
}

// Quotas.

func TestIssuerQuotaRejectsExtraIssuer(t *testing.T) {
	limits := testLimits()
	limits.MaxIssuers = 2
	ledger := impl.NewFederationAssertionLedger(limits)
	openIssuer(t, ledger, "idp-a", 1, 50)
	openIssuer(t, ledger, "idp-b", 1, 50)
	if _, err := ledger.Open("idp-c", 1, 50); !errors.Is(err, impl.ErrIssuerCap) {
		t.Fatalf("issuer over capacity error = %v, want ErrIssuerCap", err)
	}
	if err := ledger.Retire("idp-a"); err != nil {
		t.Fatalf("Retire failed: %v", err)
	}
	openIssuer(t, ledger, "idp-c", 1, 50)
	if got := len(ledger.IssuerIDs()); got != 2 {
		t.Fatalf("len(IssuerIDs()) = %d, want 2 active issuers", got)
	}
}

func TestAssertionAndChainQuotaRejectsExtra(t *testing.T) {
	limits := testLimits()
	limits.MaxAssertionsPerIssuer = 2
	limits.MaxBytesPerIssuer = 25
	limits.MaxOutstandingChain = 1
	ledger := impl.NewFederationAssertionLedger(limits)
	openIssuer(t, ledger, "idp-acme", 1, 100)
	attachAssertion(t, ledger, "idp-acme", "assert-1", "alice", "sp-sales", 10)
	attachAssertion(t, ledger, "idp-acme", "assert-2", "bob", "sp-sales", 10)
	if _, err := ledger.Attach("idp-acme", "assert-3", "carol", "sp-sales", 5); !errors.Is(err, impl.ErrAssertionCap) {
		t.Fatalf("assertion over capacity error = %v, want ErrAssertionCap", err)
	}
	commitChain(t, ledger, "idp-acme", 1, 1, "assert-1")
	if _, err := ledger.Commit("idp-acme", 1, 2, "assert-2"); !errors.Is(err, impl.ErrChainCap) {
		t.Fatalf("chain over capacity error = %v, want ErrChainCap", err)
	}
	if err := ledger.Rollback("idp-acme", 1); err != nil {
		t.Fatalf("Rollback failed: %v", err)
	}
	commitChain(t, ledger, "idp-acme", 1, 2, "assert-2")
	openIssuer(t, ledger, "idp-audit", 1, 100)
	attachAssertion(t, ledger, "idp-audit", "assert-9", "dave", "sp-audit", 10)
	if _, err := ledger.Attach("idp-audit", "assert-10", "erin", "sp-audit", 20); !errors.Is(err, impl.ErrQuotaExhausted) {
		t.Fatalf("byte quota error = %v, want ErrQuotaExhausted", err)
	}
	if got := ledger.Outstanding("idp-acme"); got != 1 {
		t.Fatalf("Outstanding() = %d, want 1", got)
	}
}

// Export and load.

func TestExportLoadRoundTripRestoresLedger(t *testing.T) {
	ledger := newTestLedger()
	openIssuer(t, ledger, "idp-acme", 1, 300)
	attachAssertion(t, ledger, "idp-acme", "assert-1", "alice", "sp-sales", 40)
	commitChain(t, ledger, "idp-acme", 1, 1, "assert-1")
	openIssuer(t, ledger, "idp-billing", 1, 100)
	attachAssertion(t, ledger, "idp-billing", "assert-9", "dave", "sp-audit", 10)
	if err := ledger.Retire("idp-billing"); err != nil {
		t.Fatalf("Retire failed: %v", err)
	}
	snapshot, err := ledger.ExportLedger()
	if err != nil {
		t.Fatalf("ExportLedger failed: %v", err)
	}
	if got := ledger.EncodedSize(); got <= 0 {
		t.Fatalf("EncodedSize() = %d, want a positive byte count", got)
	}
	if got := ledger.CachedBytes(); got <= 0 {
		t.Fatalf("CachedBytes() = %d, want a positive byte count", got)
	}
	restored := impl.NewFederationAssertionLedger(testLimits())
	if err := restored.LoadLedger(snapshot); err != nil {
		t.Fatalf("LoadLedger failed: %v", err)
	}
	if got := restored.Limits(); got != testLimits() {
		t.Fatalf("restored Limits() = %+v, want %+v", got, testLimits())
	}
	view, ok := restored.Issuer("idp-acme")
	if !ok || view.Generation != 1 || view.Capacity != 300 || view.Used != 40 || view.Assertions != 1 || view.Chains != 1 {
		t.Fatalf("restored Issuer() = %+v/%v, want one signed assertion holding forty bytes", view, ok)
	}
	if assertion, ok := restored.Assertion("idp-acme", "assert-1"); !ok || !assertion.Signed || assertion.Bytes != 40 {
		t.Fatalf("restored Assertion() = %+v/%v, want the signed assertion", assertion, ok)
	}
	if chain, ok := restored.Chain("idp-acme", 1); !ok || chain.Assertion != "assert-1" || chain.Bytes != 40 {
		t.Fatalf("restored Chain() = %+v/%v, want the committed chain", chain, ok)
	}
	if got := restored.Outstanding("idp-acme"); got != 1 {
		t.Fatalf("restored Outstanding() = %d, want 1", got)
	}
	if got := restored.Remaining("idp-acme"); got != 260 {
		t.Fatalf("restored Remaining() = %d, want 260", got)
	}
	if tombstones := restored.Tombstones(); len(tombstones) != 1 || tombstones[0].Issuer != "idp-billing" || tombstones[0].Assertions != 1 || tombstones[0].Bytes != 10 {
		t.Fatalf("restored Tombstones() = %+v, want the retired issuer tombstone", tombstones)
	}
	if stats := restored.Stats(); stats.Issuers != 1 || stats.Retired != 1 || stats.Assertions != 1 || stats.Bytes != 40 || stats.Signed != 1 || stats.Tombstones != 1 {
		t.Fatalf("restored stats = %+v, want one active issuer and one tombstone", stats)
	}
	attachAssertion(t, restored, "idp-acme", "assert-2", "bob", "sp-sales", 20)
	commitChain(t, restored, "idp-acme", 1, 2, "assert-2")
	if got := restored.Outstanding("idp-acme"); got != 2 {
		t.Fatalf("Outstanding() after restore and commit = %d, want 2", got)
	}
}

func TestLoadLedgerRejectsMalformedAndKeepsState(t *testing.T) {
	ledger := newTestLedger()
	openIssuer(t, ledger, "idp-acme", 1, 100)
	attachAssertion(t, ledger, "idp-acme", "assert-1", "alice", "sp-sales", 25)
	commitChain(t, ledger, "idp-acme", 1, 1, "assert-1")
	if err := ledger.LoadLedger(impl.AssertionSnapshot{}); !errors.Is(err, impl.ErrBadSnapshot) {
		t.Fatalf("empty snapshot error = %v, want ErrBadSnapshot", err)
	}
	if got := ledger.Remaining("idp-acme"); got != 75 {
		t.Fatalf("Remaining() after rejected load = %d, want 75", got)
	}
	if assertion, ok := ledger.Assertion("idp-acme", "assert-1"); !ok || !assertion.Signed {
		t.Fatalf("Assertion() after rejected load = %+v/%v, want the signed assertion", assertion, ok)
	}
	if got := ledger.Outstanding("idp-acme"); got != 1 {
		t.Fatalf("Outstanding() after rejected load = %d, want 1", got)
	}
	if got := len(ledger.IssuerIDs()); got != 1 {
		t.Fatalf("len(IssuerIDs()) after rejected load = %d, want 1", got)
	}
}

// Generation, retirement and concurrency.

func TestOpenNextGenerationClearsAssertionsAndChains(t *testing.T) {
	ledger := newTestLedger()
	openIssuer(t, ledger, "idp-acme", 1, 200)
	attachAssertion(t, ledger, "idp-acme", "assert-1", "alice", "sp-sales", 30)
	commitChain(t, ledger, "idp-acme", 1, 1, "assert-1")
	next := openIssuer(t, ledger, "idp-acme", 2, 120)
	if next.Generation != 2 || next.Capacity != 120 || next.Used != 0 || next.Assertions != 0 || next.Chains != 0 {
		t.Fatalf("issuer view = %+v, want a clean generation 2 with a capacity of 120", next)
	}
	if _, ok := ledger.Assertion("idp-acme", "assert-1"); ok {
		t.Fatalf("Assertion() still reports an assertion of the old generation")
	}
	if got := ledger.Outstanding("idp-acme"); got != 0 {
		t.Fatalf("Outstanding() after the switch = %d, want 0", got)
	}
	if _, err := ledger.Commit("idp-acme", 1, 2, "assert-2"); !errors.Is(err, impl.ErrStaleGeneration) {
		t.Fatalf("commit on the old generation error = %v, want ErrStaleGeneration", err)
	}
	attachAssertion(t, ledger, "idp-acme", "assert-2", "bob", "sp-sales", 20)
	commitChain(t, ledger, "idp-acme", 2, 2, "assert-2")
	if got := ledger.Remaining("idp-acme"); got != 100 {
		t.Fatalf("Remaining() = %d, want 100", got)
	}
	if stats := ledger.Stats(); stats.Assertions != 1 || stats.Bytes != 20 || stats.Signed != 1 {
		t.Fatalf("stats = %+v, want one signed assertion holding twenty bytes", stats)
	}
}

func TestRetireWritesTombstoneAndPrune(t *testing.T) {
	ledger := newTestLedger()
	if err := ledger.Retire("idp-missing"); !errors.Is(err, impl.ErrIssuerNotFound) {
		t.Fatalf("unknown retire error = %v, want ErrIssuerNotFound", err)
	}
	openIssuer(t, ledger, "idp-acme", 1, 200)
	attachAssertion(t, ledger, "idp-acme", "assert-1", "alice", "sp-sales", 30)
	commitChain(t, ledger, "idp-acme", 1, 1, "assert-1")
	if err := ledger.Retire("idp-acme"); !errors.Is(err, impl.ErrIssuerBusy) {
		t.Fatalf("retire with a signing chain error = %v, want ErrIssuerBusy", err)
	}
	if err := ledger.Rollback("idp-acme", 1); err != nil {
		t.Fatalf("Rollback failed: %v", err)
	}
	if err := ledger.Retire("idp-acme"); err != nil {
		t.Fatalf("Retire failed: %v", err)
	}
	if !ledger.Retired("idp-acme") {
		t.Fatalf("Retired() = false, want true")
	}
	if view, ok := ledger.Issuer("idp-acme"); !ok || !view.Retired || view.Used != 0 || view.Assertions != 0 || view.Chains != 0 {
		t.Fatalf("Issuer() = %+v/%v, want a clean retired issuer", view, ok)
	}
	tombstone, ok := ledger.Tombstone("idp-acme")
	if !ok || tombstone.Issuer != "idp-acme" || tombstone.Generation != 1 || tombstone.Assertions != 1 || tombstone.Signed != 0 || tombstone.Bytes != 30 {
		t.Fatalf("Tombstone() = %+v/%v, want one tombstone holding the purged assertion", tombstone, ok)
	}
	if _, err := ledger.Commit("idp-acme", 1, 2, "assert-2"); !errors.Is(err, impl.ErrIssuerRetired) {
		t.Fatalf("commit after retire error = %v, want ErrIssuerRetired", err)
	}
	if _, err := ledger.Attach("idp-acme", "assert-2", "bob", "sp-sales", 10); !errors.Is(err, impl.ErrIssuerRetired) {
		t.Fatalf("attach after retire error = %v, want ErrIssuerRetired", err)
	}
	if err := ledger.Retire("idp-acme"); !errors.Is(err, impl.ErrIssuerRetired) {
		t.Fatalf("repeated retire error = %v, want ErrIssuerRetired", err)
	}
	for _, issuer := range []string{"idp-b", "idp-c"} {
		openIssuer(t, ledger, issuer, 1, 20)
		if err := ledger.Retire(issuer); err != nil {
			t.Fatalf("Retire(%q) failed: %v", issuer, err)
		}
	}
	if got := len(ledger.Tombstones()); got != 3 {
		t.Fatalf("len(Tombstones()) = %d, want 3", got)
	}
	if got := ledger.PruneTombstones(2); got != 1 {
		t.Fatalf("PruneTombstones(2) = %d, want 1", got)
	}
	if got := len(ledger.Tombstones()); got != 2 {
		t.Fatalf("len(Tombstones()) = %d, want 2", got)
	}
	if got := ledger.PruneTombstones(0); got != 2 {
		t.Fatalf("PruneTombstones(0) = %d, want 2", got)
	}
	if _, ok := ledger.Tombstone("idp-acme"); ok {
		t.Fatalf("Tombstone() still reports the pruned issuer")
	}
}

func TestConcurrentCommitDifferentChains(t *testing.T) {
	limits := testLimits()
	limits.MaxAssertionsPerIssuer = 8
	limits.MaxBytesPerIssuer = 1000
	limits.MaxOutstandingChain = 8
	ledger := impl.NewFederationAssertionLedger(limits)
	openIssuer(t, ledger, "idp-acme", 1, 800)
	const workers = 8
	for i := 0; i < workers; i++ {
		attachAssertion(t, ledger, "idp-acme", assertionID(i), "subject", "sp-sales", 10)
	}
	var wg sync.WaitGroup
	errs := make([]error, workers)
	wg.Add(workers)
	for i := 0; i < workers; i++ {
		go func(i int) {
			defer wg.Done()
			_, errs[i] = ledger.Commit("idp-acme", 1, uint64(i+1), assertionID(i))
		}(i)
	}
	wg.Wait()
	for i, err := range errs {
		if err != nil {
			t.Fatalf("chain %d commit failed: %v", i+1, err)
		}
	}
	if got := ledger.Outstanding("idp-acme"); got != workers {
		t.Fatalf("Outstanding() = %d, want %d", got, workers)
	}
	if got := ledger.Remaining("idp-acme"); got != 800-workers*10 {
		t.Fatalf("Remaining() = %d, want %d", got, 800-workers*10)
	}
	for i := 0; i < workers; i++ {
		if chain, ok := ledger.Chain("idp-acme", uint64(i+1)); !ok || chain.Assertion != assertionID(i) || chain.Bytes != 10 {
			t.Fatalf("chain %d = %+v/%v, want the committed assertion", i+1, chain, ok)
		}
	}
	if stats := ledger.Stats(); stats.Signed != workers || stats.Rejected != 0 {
		t.Fatalf("stats = %+v, want %d signed assertions", stats, workers)
	}
}

func TestConcurrentAttachDifferentAssertions(t *testing.T) {
	limits := testLimits()
	limits.MaxAssertionsPerIssuer = 8
	limits.MaxBytesPerIssuer = 1000
	ledger := impl.NewFederationAssertionLedger(limits)
	openIssuer(t, ledger, "idp-acme", 1, 800)
	const workers = 8
	var wg sync.WaitGroup
	errs := make([]error, workers)
	wg.Add(workers)
	for i := 0; i < workers; i++ {
		go func(i int) {
			defer wg.Done()
			_, errs[i] = ledger.Attach("idp-acme", assertionID(i), "subject", "sp-sales", 10)
		}(i)
	}
	wg.Wait()
	for i, err := range errs {
		if err != nil {
			t.Fatalf("assertion %d attach failed: %v", i, err)
		}
	}
	if got := len(ledger.Assertions("idp-acme")); got != workers {
		t.Fatalf("len(Assertions()) = %d, want %d", got, workers)
	}
	if got := ledger.Remaining("idp-acme"); got != 800-workers*10 {
		t.Fatalf("Remaining() = %d, want %d", got, 800-workers*10)
	}
	if stats := ledger.Stats(); stats.Assertions != workers || stats.Bytes != workers*10 {
		t.Fatalf("stats = %+v, want %d assertions holding %d bytes", stats, workers, workers*10)
	}
}

func TestSignedReportsChainMembership(t *testing.T) {
	ledger := newTestLedger()
	openIssuer(t, ledger, "idp-acme", 1, 100)
	attachAssertion(t, ledger, "idp-acme", "assert-1", "alice", "sp-sales", 10)
	if ledger.Signed("idp-acme", "assert-1") {
		t.Fatalf("Signed() = true before the chain commit")
	}
	commitChain(t, ledger, "idp-acme", 1, 1, "assert-1")
	if !ledger.Signed("idp-acme", "assert-1") {
		t.Fatalf("Signed() = false after the chain commit")
	}
	if ledger.Signed("idp-acme", "assert-9") {
		t.Fatalf("Signed() = true for an unknown assertion")
	}
	if err := ledger.Rollback("idp-acme", 1); err != nil {
		t.Fatalf("Rollback failed: %v", err)
	}
	if ledger.Signed("idp-acme", "assert-1") {
		t.Fatalf("Signed() = true after the rollback")
	}
}

func assertionID(i int) string {
	return "assert-" + string(rune('a'+i))
}
