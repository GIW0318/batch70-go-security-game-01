package task

import (
	"errors"
	"sync"
	"testing"

	impl "gsb/batch70-go-security-signature-rule-ledger"
)

func testLimits() impl.SignatureLimits {
	return impl.SignatureLimits{
		MaxRules:              5,
		MaxSignaturesPerRule:  4,
		MaxWeightPerRule:      1000,
		MaxOutstandingVersion: 4,
		MaxTombstones:         6,
	}
}

func newTestLedger() *impl.SignatureRuleLedger {
	return impl.NewSignatureRuleLedger(testLimits())
}

func openRule(t *testing.T, ledger *impl.SignatureRuleLedger, rule string, generation uint64, capacity int) impl.RuleView {
	t.Helper()
	view, err := ledger.Open(rule, generation, capacity)
	if err != nil {
		t.Fatalf("Open(%q, %d, %d) failed: %v", rule, generation, capacity, err)
	}
	return view
}

func attachSignature(t *testing.T, ledger *impl.SignatureRuleLedger, rule, signature, detection string, weight int) impl.SignatureView {
	t.Helper()
	view, err := ledger.Attach(rule, signature, detection, weight)
	if err != nil {
		t.Fatalf("Attach(%q, %q, %q, %d) failed: %v", rule, signature, detection, weight, err)
	}
	return view
}

func commitVersion(t *testing.T, ledger *impl.SignatureRuleLedger, rule string, generation, version uint64, signature string) impl.VersionView {
	t.Helper()
	view, err := ledger.Commit(rule, generation, version, signature)
	if err != nil {
		t.Fatalf("Commit(%q, %d, %d, %q) failed: %v", rule, generation, version, signature, err)
	}
	return view
}

// Construction and limits.

func TestNewLedgerStartsEmptyAndOpensRule(t *testing.T) {
	ledger := newTestLedger()
	if got := len(ledger.Rules()); got != 0 {
		t.Fatalf("len(Rules()) = %d, want 0", got)
	}
	if got := ledger.Limits(); got != testLimits() {
		t.Fatalf("Limits() = %+v, want %+v", got, testLimits())
	}
	view := openRule(t, ledger, "cve-2026-1010", 1, 200)
	if view.ID != "cve-2026-1010" || view.Generation != 1 || view.Capacity != 200 || view.Used != 0 || view.Signatures != 0 || view.Versions != 0 || view.Retired {
		t.Fatalf("rule view = %+v, want generation 1 with a capacity of 200", view)
	}
	if got := ledger.Generation("cve-2026-1010"); got != 1 {
		t.Fatalf("Generation() = %d, want 1", got)
	}
	if stats := ledger.Stats(); stats.Rules != 1 || stats.Signatures != 0 || stats.Weight != 0 || stats.Versions != 0 {
		t.Fatalf("stats = %+v, want one rule without signatures", stats)
	}
}

func TestApplyLimitsReplacesAndRejectsInvalid(t *testing.T) {
	ledger := newTestLedger()
	limits := impl.SignatureLimits{
		MaxRules:              2,
		MaxSignaturesPerRule:  2,
		MaxWeightPerRule:      60,
		MaxOutstandingVersion: 2,
		MaxTombstones:         2,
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
	cases := []impl.SignatureLimits{
		{MaxRules: 0, MaxSignaturesPerRule: 2, MaxWeightPerRule: 60, MaxOutstandingVersion: 2, MaxTombstones: 2},
		{MaxRules: 2, MaxSignaturesPerRule: 0, MaxWeightPerRule: 60, MaxOutstandingVersion: 2, MaxTombstones: 2},
		{MaxRules: 2, MaxSignaturesPerRule: 2, MaxWeightPerRule: 0, MaxOutstandingVersion: 2, MaxTombstones: 2},
		{MaxRules: 2, MaxSignaturesPerRule: 2, MaxWeightPerRule: 60, MaxOutstandingVersion: 0, MaxTombstones: 2},
		{MaxRules: 2, MaxSignaturesPerRule: 2, MaxWeightPerRule: 60, MaxOutstandingVersion: 2, MaxTombstones: 0},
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

func TestOpenRegistersRuleGeneration(t *testing.T) {
	ledger := newTestLedger()
	view := openRule(t, ledger, "cve-2026-1010", 2, 300)
	if view.ID != "cve-2026-1010" || view.Generation != 2 || view.Capacity != 300 || view.Used != 0 || view.Signatures != 0 || view.Versions != 0 || view.Retired {
		t.Fatalf("rule view = %+v, want generation 2 with a capacity of 300", view)
	}
	if stored, ok := ledger.Rule("cve-2026-1010"); !ok || stored.Capacity != 300 || stored.Generation != 2 {
		t.Fatalf("Rule() = %+v/%v, want the registered rule", stored, ok)
	}
	if ids := ledger.Rules(); len(ids) != 1 || ids[0] != "cve-2026-1010" {
		t.Fatalf("Rules() = %+v, want [cve-2026-1010]", ids)
	}
	if got := ledger.Remaining("cve-2026-1010"); got != 300 {
		t.Fatalf("Remaining() = %d, want 300", got)
	}
}

func TestAttachRegistersSignature(t *testing.T) {
	ledger := newTestLedger()
	openRule(t, ledger, "cve-2026-1010", 1, 200)
	view := attachSignature(t, ledger, "cve-2026-1010", "sig:e8a1", "heap overflow", 40)
	if view.Rule != "cve-2026-1010" || view.Signature != "sig:e8a1" || view.Detection != "heap overflow" || view.Weight != 40 || view.Generation != 1 || view.Applied {
		t.Fatalf("signature = %+v, want a pending forty weight signature", view)
	}
	if rule, ok := ledger.Rule("cve-2026-1010"); !ok || rule.Signatures != 1 || rule.Used != 40 || rule.Capacity != 200 {
		t.Fatalf("Rule() = %+v/%v, want one signature holding forty weight", rule, ok)
	}
	if got := ledger.Remaining("cve-2026-1010"); got != 160 {
		t.Fatalf("Remaining() = %d, want 160", got)
	}
	if stats := ledger.Stats(); stats.Signatures != 1 || stats.Weight != 40 {
		t.Fatalf("stats = %+v, want one signature holding forty weight", stats)
	}
}

func TestCommitAdvancesVersionAndRollbackRestores(t *testing.T) {
	ledger := newTestLedger()
	openRule(t, ledger, "cve-2026-1010", 1, 300)
	attachSignature(t, ledger, "cve-2026-1010", "sig:e8a1", "heap overflow", 40)
	version := commitVersion(t, ledger, "cve-2026-1010", 1, 9, "sig:e8a1")
	if version.Rule != "cve-2026-1010" || version.Version != 9 || version.Signature != "sig:e8a1" || version.Weight != 40 || version.Generation != 1 {
		t.Fatalf("version = %+v, want version 9 carrying the signature", version)
	}
	if got := ledger.Outstanding("cve-2026-1010"); got != 1 {
		t.Fatalf("Outstanding() = %d, want 1", got)
	}
	if rule, ok := ledger.Rule("cve-2026-1010"); !ok || rule.Versions != 1 || rule.Used != 40 {
		t.Fatalf("Rule() = %+v/%v, want one advanced version", rule, ok)
	}
	if err := ledger.Rollback("cve-2026-1010", 9); err != nil {
		t.Fatalf("Rollback failed: %v", err)
	}
	if got := ledger.Outstanding("cve-2026-1010"); got != 0 {
		t.Fatalf("Outstanding() after rollback = %d, want 0", got)
	}
	if rule, ok := ledger.Rule("cve-2026-1010"); !ok || rule.Versions != 0 || rule.Used != 40 {
		t.Fatalf("Rule() after rollback = %+v/%v, want the signature still holding forty weight", rule, ok)
	}
	if err := ledger.Rollback("cve-2026-1010", 10); !errors.Is(err, impl.ErrVersionNotFound) {
		t.Fatalf("unknown version rollback error = %v, want ErrVersionNotFound", err)
	}
	if stats := ledger.Stats(); stats.RolledBack != 1 || stats.Versions != 0 || stats.Weight != 40 {
		t.Fatalf("stats = %+v, want one rollback with forty weight retained", stats)
	}
}

func TestRuleViewTracksTwoSignatures(t *testing.T) {
	ledger := newTestLedger()
	openRule(t, ledger, "cve-2026-1010", 1, 200)
	attachSignature(t, ledger, "cve-2026-1010", "sig:e8a1", "heap overflow", 20)
	attachSignature(t, ledger, "cve-2026-1010", "sig:f3b2", "use after free", 15)
	rule, ok := ledger.Rule("cve-2026-1010")
	if !ok || rule.Signatures != 2 || rule.Used != 35 || rule.Versions != 0 {
		t.Fatalf("Rule() = %+v/%v, want two pending signatures holding thirty five weight", rule, ok)
	}
	if got := ledger.Remaining("cve-2026-1010"); got != 165 {
		t.Fatalf("Remaining() = %d, want 165", got)
	}
	if stats := ledger.Stats(); stats.Rules != 1 || stats.Signatures != 2 || stats.Weight != 35 {
		t.Fatalf("stats = %+v, want two signatures and thirty five weight", stats)
	}
}

// Rejections.

func TestOpenRejectsStaleAndDuplicateGeneration(t *testing.T) {
	ledger := newTestLedger()
	openRule(t, ledger, "cve-2026-1010", 1, 100)
	if _, err := ledger.Open("cve-2026-1010", 1, 100); !errors.Is(err, impl.ErrRuleExists) {
		t.Fatalf("duplicate generation error = %v, want ErrRuleExists", err)
	}
	if _, err := ledger.Open("cve-2026-1010", 0, 100); !errors.Is(err, impl.ErrInvalidArgument) {
		t.Fatalf("zero generation error = %v, want ErrInvalidArgument", err)
	}
	next := openRule(t, ledger, "cve-2026-1010", 2, 120)
	if next.Generation != 2 || next.Capacity != 120 {
		t.Fatalf("next generation = %+v, want generation 2 with a capacity of 120", next)
	}
	if _, err := ledger.Open("cve-2026-1010", 1, 100); !errors.Is(err, impl.ErrStaleGeneration) {
		t.Fatalf("stale generation error = %v, want ErrStaleGeneration", err)
	}
}

func TestAttachRejectsDuplicateAndZeroWeight(t *testing.T) {
	ledger := newTestLedger()
	openRule(t, ledger, "cve-2026-1010", 1, 200)
	attachSignature(t, ledger, "cve-2026-1010", "sig:e8a1", "heap overflow", 40)
	if _, err := ledger.Attach("cve-2026-1010", "sig:e8a1", "type confusion", 10); !errors.Is(err, impl.ErrSignatureExists) {
		t.Fatalf("duplicate signature error = %v, want ErrSignatureExists", err)
	}
	if _, err := ledger.Attach("cve-2026-1010", "sig:f3b2", "use after free", 0); !errors.Is(err, impl.ErrInvalidArgument) {
		t.Fatalf("zero weight error = %v, want ErrInvalidArgument", err)
	}
	if _, err := ledger.Attach("cve-2026-1010", "sig:f3b2", "", 10); !errors.Is(err, impl.ErrInvalidArgument) {
		t.Fatalf("empty detection error = %v, want ErrInvalidArgument", err)
	}
	if _, err := ledger.Attach("cve-2026-1010", "", "use after free", 10); !errors.Is(err, impl.ErrInvalidArgument) {
		t.Fatalf("empty signature error = %v, want ErrInvalidArgument", err)
	}
	if _, err := ledger.Attach("cve-missing", "sig:f3b2", "use after free", 10); !errors.Is(err, impl.ErrRuleNotFound) {
		t.Fatalf("unknown rule error = %v, want ErrRuleNotFound", err)
	}
	if rule, ok := ledger.Rule("cve-2026-1010"); !ok || rule.Signatures != 1 {
		t.Fatalf("Rule() after rejections = %+v/%v, want one signature", rule, ok)
	}
}

func TestCommitRejectsDuplicateVersionAndAppliedSignature(t *testing.T) {
	ledger := newTestLedger()
	openRule(t, ledger, "cve-2026-1010", 1, 200)
	attachSignature(t, ledger, "cve-2026-1010", "sig:e8a1", "heap overflow", 20)
	attachSignature(t, ledger, "cve-2026-1010", "sig:f3b2", "use after free", 20)
	if _, err := ledger.Commit("cve-2026-1010", 2, 1, "sig:e8a1"); !errors.Is(err, impl.ErrStaleGeneration) {
		t.Fatalf("stale generation error = %v, want ErrStaleGeneration", err)
	}
	if _, err := ledger.Commit("cve-2026-1010", 1, 1, "sig:missing"); !errors.Is(err, impl.ErrSignatureMissing) {
		t.Fatalf("unknown signature error = %v, want ErrSignatureMissing", err)
	}
	commitVersion(t, ledger, "cve-2026-1010", 1, 1, "sig:e8a1")
	if _, err := ledger.Commit("cve-2026-1010", 1, 1, "sig:f3b2"); !errors.Is(err, impl.ErrVersionExists) {
		t.Fatalf("duplicate version error = %v, want ErrVersionExists", err)
	}
	if _, err := ledger.Commit("cve-2026-1010", 1, 2, "sig:e8a1"); !errors.Is(err, impl.ErrSignatureApplied) {
		t.Fatalf("repeated signature error = %v, want ErrSignatureApplied", err)
	}
	if got := ledger.Outstanding("cve-2026-1010"); got != 1 {
		t.Fatalf("Outstanding() after rejections = %d, want 1", got)
	}
	if stats := ledger.Stats(); stats.Rejected == 0 || stats.Versions != 1 {
		t.Fatalf("stats = %+v, want one version and recorded rejections", stats)
	}
}

// Quotas.

func TestRuleQuotaRejectsExtraRule(t *testing.T) {
	limits := testLimits()
	limits.MaxRules = 2
	ledger := impl.NewSignatureRuleLedger(limits)
	openRule(t, ledger, "cve-a", 1, 50)
	openRule(t, ledger, "cve-b", 1, 50)
	if _, err := ledger.Open("cve-c", 1, 50); !errors.Is(err, impl.ErrRuleCap) {
		t.Fatalf("rule over capacity error = %v, want ErrRuleCap", err)
	}
	if err := ledger.Retire("cve-a"); err != nil {
		t.Fatalf("Retire failed: %v", err)
	}
	openRule(t, ledger, "cve-c", 1, 50)
	if got := len(ledger.Rules()); got != 2 {
		t.Fatalf("len(Rules()) = %d, want 2 active rules", got)
	}
}

func TestSignatureAndWeightQuotaRejectsExtra(t *testing.T) {
	limits := testLimits()
	limits.MaxSignaturesPerRule = 2
	limits.MaxWeightPerRule = 25
	ledger := impl.NewSignatureRuleLedger(limits)
	openRule(t, ledger, "cve-2026-1010", 1, 100)
	attachSignature(t, ledger, "cve-2026-1010", "sig:e8a1", "heap overflow", 10)
	attachSignature(t, ledger, "cve-2026-1010", "sig:f3b2", "use after free", 10)
	if _, err := ledger.Attach("cve-2026-1010", "sig:a7c3", "type confusion", 5); !errors.Is(err, impl.ErrSignatureCap) {
		t.Fatalf("signature over capacity error = %v, want ErrSignatureCap", err)
	}
	openRule(t, ledger, "cve-2026-2020", 1, 100)
	attachSignature(t, ledger, "cve-2026-2020", "sig:b8d4", "integer wrap", 15)
	if _, err := ledger.Attach("cve-2026-2020", "sig:c9e5", "stack pivot", 11); !errors.Is(err, impl.ErrWeightExhausted) {
		t.Fatalf("weight quota error = %v, want ErrWeightExhausted", err)
	}
	if rule, ok := ledger.Rule("cve-2026-1010"); !ok || rule.Signatures != 2 {
		t.Fatalf("Rule() = %+v/%v, want two signatures", rule, ok)
	}
}

func TestOutstandingVersionQuotaRejectsExtra(t *testing.T) {
	limits := testLimits()
	limits.MaxOutstandingVersion = 1
	ledger := impl.NewSignatureRuleLedger(limits)
	openRule(t, ledger, "cve-2026-1010", 1, 100)
	attachSignature(t, ledger, "cve-2026-1010", "sig:e8a1", "heap overflow", 10)
	attachSignature(t, ledger, "cve-2026-1010", "sig:f3b2", "use after free", 10)
	commitVersion(t, ledger, "cve-2026-1010", 1, 1, "sig:e8a1")
	if _, err := ledger.Commit("cve-2026-1010", 1, 2, "sig:f3b2"); !errors.Is(err, impl.ErrVersionCap) {
		t.Fatalf("version over capacity error = %v, want ErrVersionCap", err)
	}
	if err := ledger.Rollback("cve-2026-1010", 1); err != nil {
		t.Fatalf("Rollback failed: %v", err)
	}
	commitVersion(t, ledger, "cve-2026-1010", 1, 2, "sig:f3b2")
	if got := ledger.Outstanding("cve-2026-1010"); got != 1 {
		t.Fatalf("Outstanding() = %d, want 1", got)
	}
}

// Generations and stop tombstones.

func TestOpenNextGenerationClearsSignaturesAndVersions(t *testing.T) {
	ledger := newTestLedger()
	openRule(t, ledger, "cve-2026-1010", 1, 200)
	attachSignature(t, ledger, "cve-2026-1010", "sig:e8a1", "heap overflow", 30)
	commitVersion(t, ledger, "cve-2026-1010", 1, 1, "sig:e8a1")
	next := openRule(t, ledger, "cve-2026-1010", 2, 120)
	if next.Generation != 2 || next.Capacity != 120 || next.Used != 0 || next.Signatures != 0 || next.Versions != 0 {
		t.Fatalf("rule view = %+v, want a clean generation 2 with a capacity of 120", next)
	}
	if got := ledger.Outstanding("cve-2026-1010"); got != 0 {
		t.Fatalf("Outstanding() after the switch = %d, want 0", got)
	}
	if _, err := ledger.Commit("cve-2026-1010", 1, 2, "sig:f3b2"); !errors.Is(err, impl.ErrStaleGeneration) {
		t.Fatalf("commit on the old generation error = %v, want ErrStaleGeneration", err)
	}
	attachSignature(t, ledger, "cve-2026-1010", "sig:f3b2", "use after free", 20)
	if got := ledger.Remaining("cve-2026-1010"); got != 100 {
		t.Fatalf("Remaining() = %d, want 100", got)
	}
}

func TestRetireWritesTombstoneAndPrunes(t *testing.T) {
	ledger := newTestLedger()
	if err := ledger.Retire("cve-missing"); !errors.Is(err, impl.ErrRuleNotFound) {
		t.Fatalf("unknown retire error = %v, want ErrRuleNotFound", err)
	}
	openRule(t, ledger, "cve-2026-1010", 1, 200)
	attachSignature(t, ledger, "cve-2026-1010", "sig:e8a1", "heap overflow", 30)
	commitVersion(t, ledger, "cve-2026-1010", 1, 1, "sig:e8a1")
	if err := ledger.Retire("cve-2026-1010"); !errors.Is(err, impl.ErrRuleBusy) {
		t.Fatalf("retire with an outstanding version error = %v, want ErrRuleBusy", err)
	}
	if err := ledger.Rollback("cve-2026-1010", 1); err != nil {
		t.Fatalf("Rollback failed: %v", err)
	}
	if err := ledger.Retire("cve-2026-1010"); err != nil {
		t.Fatalf("Retire failed: %v", err)
	}
	if !ledger.Retired("cve-2026-1010") {
		t.Fatalf("Retired() = false, want true")
	}
	if view, ok := ledger.Rule("cve-2026-1010"); !ok || !view.Retired || view.Used != 0 || view.Signatures != 0 || view.Versions != 0 {
		t.Fatalf("Rule() = %+v/%v, want a clean stopped rule", view, ok)
	}
	var tombstone impl.RuleTombstone
	found := false
	for _, record := range ledger.Tombstones() {
		if record.Rule == "cve-2026-1010" {
			tombstone, found = record, true
		}
	}
	if !found || tombstone.Generation != 1 || tombstone.Signatures != 1 || tombstone.Weight != 30 || tombstone.Versions != 1 {
		t.Fatalf("Tombstones() = %+v, want one tombstone holding the stopped signature", ledger.Tombstones())
	}
	if _, err := ledger.Attach("cve-2026-1010", "sig:f3b2", "use after free", 10); !errors.Is(err, impl.ErrRuleRetired) {
		t.Fatalf("attach after retire error = %v, want ErrRuleRetired", err)
	}
	if err := ledger.Retire("cve-2026-1010"); !errors.Is(err, impl.ErrRuleRetired) {
		t.Fatalf("repeated retire error = %v, want ErrRuleRetired", err)
	}
	for _, rule := range []string{"cve-b", "cve-c"} {
		openRule(t, ledger, rule, 1, 20)
		if err := ledger.Retire(rule); err != nil {
			t.Fatalf("Retire(%q) failed: %v", rule, err)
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
	for _, record := range ledger.Tombstones() {
		if record.Rule == "cve-2026-1010" {
			t.Fatalf("Tombstones() still reports the pruned rule")
		}
	}
}

// Export and load.

func TestExportLoadRoundTripRestoresLedger(t *testing.T) {
	ledger := newTestLedger()
	openRule(t, ledger, "cve-2026-1010", 1, 300)
	attachSignature(t, ledger, "cve-2026-1010", "sig:e8a1", "heap overflow", 40)
	commitVersion(t, ledger, "cve-2026-1010", 1, 1, "sig:e8a1")
	openRule(t, ledger, "cve-2026-2020", 1, 100)
	attachSignature(t, ledger, "cve-2026-2020", "sig:b8d4", "integer wrap", 10)
	if err := ledger.Retire("cve-2026-2020"); err != nil {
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
	restored := impl.NewSignatureRuleLedger(testLimits())
	if err := restored.LoadLedger(snapshot); err != nil {
		t.Fatalf("LoadLedger failed: %v", err)
	}
	if got := restored.Limits(); got != testLimits() {
		t.Fatalf("restored Limits() = %+v, want %+v", got, testLimits())
	}
	view, ok := restored.Rule("cve-2026-1010")
	if !ok || view.Generation != 1 || view.Capacity != 300 || view.Used != 40 || view.Signatures != 1 || view.Versions != 1 {
		t.Fatalf("restored Rule() = %+v/%v, want one advanced signature holding forty weight", view, ok)
	}
	if got := restored.Outstanding("cve-2026-1010"); got != 1 {
		t.Fatalf("restored Outstanding() = %d, want 1", got)
	}
	if got := restored.Remaining("cve-2026-1010"); got != 260 {
		t.Fatalf("restored Remaining() = %d, want 260", got)
	}
	if tombstones := restored.Tombstones(); len(tombstones) != 1 || tombstones[0].Rule != "cve-2026-2020" || tombstones[0].Signatures != 1 || tombstones[0].Weight != 10 {
		t.Fatalf("restored Tombstones() = %+v, want the stopped rule tombstone", tombstones)
	}
	if stats := restored.Stats(); stats.Rules != 1 || stats.Retired != 1 || stats.Signatures != 1 || stats.Weight != 40 || stats.Versions != 1 || stats.Tombstones != 1 {
		t.Fatalf("restored stats = %+v, want one active rule and one tombstone", stats)
	}
}

func TestLoadLedgerRejectsMalformedAndKeepsState(t *testing.T) {
	ledger := newTestLedger()
	openRule(t, ledger, "cve-2026-1010", 1, 100)
	attachSignature(t, ledger, "cve-2026-1010", "sig:e8a1", "heap overflow", 25)
	commitVersion(t, ledger, "cve-2026-1010", 1, 1, "sig:e8a1")
	if err := ledger.LoadLedger(impl.SignatureSnapshot{}); !errors.Is(err, impl.ErrBadSnapshot) {
		t.Fatalf("empty snapshot error = %v, want ErrBadSnapshot", err)
	}
	if got := ledger.Remaining("cve-2026-1010"); got != 75 {
		t.Fatalf("Remaining() after rejected load = %d, want 75", got)
	}
	if rule, ok := ledger.Rule("cve-2026-1010"); !ok || rule.Signatures != 1 || rule.Versions != 1 {
		t.Fatalf("Rule() after rejected load = %+v/%v, want the advanced signature", rule, ok)
	}
	if got := ledger.Outstanding("cve-2026-1010"); got != 1 {
		t.Fatalf("Outstanding() after rejected load = %d, want 1", got)
	}
	if got := len(ledger.Rules()); got != 1 {
		t.Fatalf("len(Rules()) after rejected load = %d, want 1", got)
	}
}

// Concurrency.

func TestConcurrentCommitDifferentSignatures(t *testing.T) {
	limits := testLimits()
	limits.MaxSignaturesPerRule = 8
	limits.MaxWeightPerRule = 1000
	limits.MaxOutstandingVersion = 8
	ledger := impl.NewSignatureRuleLedger(limits)
	openRule(t, ledger, "cve-2026-1010", 1, 800)
	const workers = 8
	for i := 0; i < workers; i++ {
		attachSignature(t, ledger, "cve-2026-1010", signatureID(i), "memory corruption", 10)
	}
	var wg sync.WaitGroup
	errs := make([]error, workers)
	wg.Add(workers)
	for i := 0; i < workers; i++ {
		go func(i int) {
			defer wg.Done()
			_, errs[i] = ledger.Commit("cve-2026-1010", 1, uint64(i+1), signatureID(i))
		}(i)
	}
	wg.Wait()
	for i, err := range errs {
		if err != nil {
			t.Fatalf("version %d commit failed: %v", i+1, err)
		}
	}
	if got := ledger.Outstanding("cve-2026-1010"); got != workers {
		t.Fatalf("Outstanding() = %d, want %d", got, workers)
	}
	if got := ledger.Remaining("cve-2026-1010"); got != 800-workers*10 {
		t.Fatalf("Remaining() = %d, want %d", got, 800-workers*10)
	}
	if stats := ledger.Stats(); stats.Versions != workers || stats.Rejected != 0 {
		t.Fatalf("stats = %+v, want %d committed versions", stats, workers)
	}
}

func signatureID(i int) string {
	return "sig:" + string(rune('a'+i))
}
