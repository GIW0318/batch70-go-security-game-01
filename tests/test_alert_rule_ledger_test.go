package task

import (
	"errors"
	"sync"
	"testing"

	impl "gsb/batch70-go-infra-alert-rule-ledger"
)

func testLimits() impl.RuleLimits {
	return impl.RuleLimits{
		MaxRules:             5,
		MaxThresholdsPerRule: 4,
		MaxCostPerRule:       1000,
		MaxOutstandingChange: 4,
		MaxTombstones:        6,
	}
}

func newTestLedger() *impl.AlertRuleLedger {
	return impl.NewAlertRuleLedger(testLimits())
}

func openRule(t *testing.T, ledger *impl.AlertRuleLedger, rule string, generation uint64, capacity int) impl.RuleView {
	t.Helper()
	view, err := ledger.Open(rule, generation, capacity)
	if err != nil {
		t.Fatalf("Open(%q, %d, %d) failed: %v", rule, generation, capacity, err)
	}
	return view
}

func attachThreshold(t *testing.T, ledger *impl.AlertRuleLedger, rule, threshold, expr string, cost int) impl.ThresholdView {
	t.Helper()
	view, err := ledger.Attach(rule, threshold, expr, cost)
	if err != nil {
		t.Fatalf("Attach(%q, %q, %q, %d) failed: %v", rule, threshold, expr, cost, err)
	}
	return view
}

func commitChange(t *testing.T, ledger *impl.AlertRuleLedger, rule string, generation uint64, change uint64, threshold string) impl.ChangeView {
	t.Helper()
	sealed, err := ledger.Commit(rule, generation, change, threshold)
	if err != nil {
		t.Fatalf("Commit(%q, %d, %d, %q) failed: %v", rule, generation, change, threshold, err)
	}
	return sealed
}

// Construction and limits.

func TestNewLedgerStartsEmptyAndOpensRule(t *testing.T) {
	ledger := newTestLedger()
	if got := len(ledger.RuleIDs()); got != 0 {
		t.Fatalf("len(RuleIDs()) = %d, want 0", got)
	}
	if got := ledger.Limits(); got != testLimits() {
		t.Fatalf("Limits() = %+v, want %+v", got, testLimits())
	}
	view := openRule(t, ledger, "api-availability", 1, 400)
	if view.ID != "api-availability" || view.Generation != 1 || view.Capacity != 400 || view.Used != 0 || view.Thresholds != 0 || view.Changes != 0 || view.Retired {
		t.Fatalf("rule view = %+v, want generation 1 with a budget of 400", view)
	}
	if got := ledger.Remaining("api-availability"); got != 400 {
		t.Fatalf("Remaining() = %d, want 400", got)
	}
	if stats := ledger.Stats(); stats.Rules != 1 || stats.Thresholds != 0 || stats.Cost != 0 || stats.Changes != 0 {
		t.Fatalf("stats = %+v, want one rule without thresholds", stats)
	}
}

func TestApplyLimitsReplacesAndRejectsInvalid(t *testing.T) {
	ledger := newTestLedger()
	limits := impl.RuleLimits{
		MaxRules:             2,
		MaxThresholdsPerRule: 2,
		MaxCostPerRule:       50,
		MaxOutstandingChange: 2,
		MaxTombstones:        2,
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
	cases := []impl.RuleLimits{
		{MaxRules: 0, MaxThresholdsPerRule: 2, MaxCostPerRule: 50, MaxOutstandingChange: 2, MaxTombstones: 2},
		{MaxRules: 2, MaxThresholdsPerRule: 0, MaxCostPerRule: 50, MaxOutstandingChange: 2, MaxTombstones: 2},
		{MaxRules: 2, MaxThresholdsPerRule: 2, MaxCostPerRule: 0, MaxOutstandingChange: 2, MaxTombstones: 2},
		{MaxRules: 2, MaxThresholdsPerRule: 2, MaxCostPerRule: 50, MaxOutstandingChange: 0, MaxTombstones: 2},
		{MaxRules: 2, MaxThresholdsPerRule: 2, MaxCostPerRule: 50, MaxOutstandingChange: 2, MaxTombstones: 0},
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
	view := openRule(t, ledger, "api-availability", 2, 350)
	if view.ID != "api-availability" || view.Generation != 2 || view.Capacity != 350 || view.Used != 0 || view.Thresholds != 0 || view.Changes != 0 || view.Retired {
		t.Fatalf("rule view = %+v, want generation 2 with a budget of 350", view)
	}
	if stored, ok := ledger.Rule("api-availability"); !ok || stored.Capacity != 350 || stored.Generation != 2 {
		t.Fatalf("Rule() = %+v/%v, want the registered rule", stored, ok)
	}
	if got := ledger.Generation("api-availability"); got != 2 {
		t.Fatalf("Generation() = %d, want 2", got)
	}
	if ids := ledger.RuleIDs(); len(ids) != 1 || ids[0] != "api-availability" {
		t.Fatalf("RuleIDs() = %+v, want [api-availability]", ids)
	}
	if stats := ledger.Stats(); stats.Rules != 1 || stats.Thresholds != 0 {
		t.Fatalf("stats = %+v, want one rule without thresholds", stats)
	}
}

func TestAttachRegistersThreshold(t *testing.T) {
	ledger := newTestLedger()
	openRule(t, ledger, "api-availability", 1, 400)
	view := attachThreshold(t, ledger, "api-availability", "error-rate", "rate(errors[5m]) > 0.05", 80)
	if view.Rule != "api-availability" || view.Threshold != "error-rate" || view.Expr != "rate(errors[5m]) > 0.05" || view.Cost != 80 || view.Generation != 1 || view.Committed {
		t.Fatalf("threshold = %+v, want a pending threshold costing eighty", view)
	}
	if stored, ok := ledger.Threshold("api-availability", "error-rate"); !ok || stored.Cost != 80 || stored.Committed {
		t.Fatalf("Threshold() = %+v/%v, want the registered threshold", stored, ok)
	}
	if got := ledger.Remaining("api-availability"); got != 320 {
		t.Fatalf("Remaining() = %d, want 320", got)
	}
	if stats := ledger.Stats(); stats.Thresholds != 1 || stats.Cost != 80 {
		t.Fatalf("stats = %+v, want one threshold costing eighty", stats)
	}
}

func TestCommitSealsChangeAndRollback(t *testing.T) {
	ledger := newTestLedger()
	openRule(t, ledger, "api-availability", 1, 400)
	attachThreshold(t, ledger, "api-availability", "error-rate", "rate(errors[5m]) > 0.05", 80)
	sealed := commitChange(t, ledger, "api-availability", 1, 11, "error-rate")
	if sealed.Rule != "api-availability" || sealed.Change != 11 || sealed.Threshold != "error-rate" || sealed.Cost != 80 || sealed.Generation != 1 {
		t.Fatalf("change = %+v, want change 11 sealing the error rate threshold", sealed)
	}
	if got := ledger.Outstanding("api-availability"); got != 1 {
		t.Fatalf("Outstanding() = %d, want 1", got)
	}
	if view, ok := ledger.Threshold("api-availability", "error-rate"); !ok || !view.Committed {
		t.Fatalf("Threshold() = %+v/%v, want a committed threshold", view, ok)
	}
	if err := ledger.Rollback("api-availability", 11); err != nil {
		t.Fatalf("Rollback failed: %v", err)
	}
	if view, ok := ledger.Threshold("api-availability", "error-rate"); !ok || view.Committed {
		t.Fatalf("Threshold() after rollback = %+v/%v, want a pending threshold", view, ok)
	}
	if got := ledger.Outstanding("api-availability"); got != 0 {
		t.Fatalf("Outstanding() after rollback = %d, want 0", got)
	}
	if err := ledger.Rollback("api-availability", 12); !errors.Is(err, impl.ErrChangeMissing) {
		t.Fatalf("unknown change rollback error = %v, want ErrChangeMissing", err)
	}
	if stats := ledger.Stats(); stats.RolledBack != 1 || stats.Changes != 0 || stats.Cost != 80 {
		t.Fatalf("stats = %+v, want one rollback with the threshold still costing eighty", stats)
	}
}

// Rejections.

func TestOpenRejectsStaleAndDuplicateGeneration(t *testing.T) {
	ledger := newTestLedger()
	openRule(t, ledger, "api-availability", 1, 200)
	if _, err := ledger.Open("api-availability", 1, 200); !errors.Is(err, impl.ErrRuleExists) {
		t.Fatalf("duplicate generation error = %v, want ErrRuleExists", err)
	}
	if _, err := ledger.Open("api-availability", 0, 200); !errors.Is(err, impl.ErrInvalidArgument) {
		t.Fatalf("zero generation error = %v, want ErrInvalidArgument", err)
	}
	next := openRule(t, ledger, "api-availability", 2, 220)
	if next.Generation != 2 || next.Capacity != 220 {
		t.Fatalf("next generation = %+v, want generation 2 with a budget of 220", next)
	}
	if _, err := ledger.Open("api-availability", 1, 200); !errors.Is(err, impl.ErrStaleGeneration) {
		t.Fatalf("stale generation error = %v, want ErrStaleGeneration", err)
	}
}

func TestAttachRejectsDuplicateAndZeroCost(t *testing.T) {
	ledger := newTestLedger()
	openRule(t, ledger, "api-availability", 1, 400)
	attachThreshold(t, ledger, "api-availability", "error-rate", "rate(errors[5m]) > 0.05", 80)
	if _, err := ledger.Attach("api-availability", "error-rate", "rate(errors[1m]) > 0.2", 20); !errors.Is(err, impl.ErrThresholdExists) {
		t.Fatalf("duplicate threshold error = %v, want ErrThresholdExists", err)
	}
	if _, err := ledger.Attach("api-availability", "latency", "p99 > 2", 0); !errors.Is(err, impl.ErrInvalidArgument) {
		t.Fatalf("zero cost error = %v, want ErrInvalidArgument", err)
	}
	if _, err := ledger.Attach("api-availability", "latency", "", 10); !errors.Is(err, impl.ErrInvalidArgument) {
		t.Fatalf("empty expression error = %v, want ErrInvalidArgument", err)
	}
	if _, err := ledger.Attach("api-availability", "", "p99 > 2", 10); !errors.Is(err, impl.ErrInvalidArgument) {
		t.Fatalf("empty threshold error = %v, want ErrInvalidArgument", err)
	}
	if _, err := ledger.Attach("payments-missing", "latency", "p99 > 2", 10); !errors.Is(err, impl.ErrRuleNotFound) {
		t.Fatalf("unknown rule error = %v, want ErrRuleNotFound", err)
	}
	if view, ok := ledger.Threshold("api-availability", "error-rate"); !ok || view.Committed {
		t.Fatalf("Threshold() after rejections = %+v/%v, want the pending threshold", view, ok)
	}
}

func TestCommitRejectsDuplicateChangeAndThreshold(t *testing.T) {
	ledger := newTestLedger()
	openRule(t, ledger, "api-availability", 1, 400)
	attachThreshold(t, ledger, "api-availability", "error-rate", "rate(errors[5m]) > 0.05", 60)
	attachThreshold(t, ledger, "api-availability", "latency", "p99 > 2", 60)
	if _, err := ledger.Commit("api-availability", 2, 1, "error-rate"); !errors.Is(err, impl.ErrStaleGeneration) {
		t.Fatalf("stale generation error = %v, want ErrStaleGeneration", err)
	}
	if _, err := ledger.Commit("api-availability", 1, 1, "saturation"); !errors.Is(err, impl.ErrThresholdMissing) {
		t.Fatalf("unknown threshold error = %v, want ErrThresholdMissing", err)
	}
	commitChange(t, ledger, "api-availability", 1, 1, "error-rate")
	if _, err := ledger.Commit("api-availability", 1, 1, "latency"); !errors.Is(err, impl.ErrChangeExists) {
		t.Fatalf("duplicate change error = %v, want ErrChangeExists", err)
	}
	if _, err := ledger.Commit("api-availability", 1, 2, "error-rate"); !errors.Is(err, impl.ErrThresholdChanged) {
		t.Fatalf("repeated threshold error = %v, want ErrThresholdChanged", err)
	}
	if got := ledger.Remaining("api-availability"); got != 280 {
		t.Fatalf("Remaining() after rejections = %d, want 280", got)
	}
	if stats := ledger.Stats(); stats.Rejected == 0 || stats.Changes != 1 {
		t.Fatalf("stats = %+v, want one change and recorded rejections", stats)
	}
}

// Quotas.

func TestRuleQuotaRejectsExtraRule(t *testing.T) {
	limits := testLimits()
	limits.MaxRules = 2
	ledger := impl.NewAlertRuleLedger(limits)
	openRule(t, ledger, "api-availability", 1, 80)
	openRule(t, ledger, "api-latency", 1, 80)
	if _, err := ledger.Open("api-errors", 1, 80); !errors.Is(err, impl.ErrRuleCap) {
		t.Fatalf("rule over capacity error = %v, want ErrRuleCap", err)
	}
	if err := ledger.Retire("api-availability"); err != nil {
		t.Fatalf("Retire failed: %v", err)
	}
	openRule(t, ledger, "api-errors", 1, 80)
	if got := len(ledger.RuleIDs()); got != 2 {
		t.Fatalf("len(RuleIDs()) = %d, want 2 active rules", got)
	}
}

func TestThresholdAndChangeQuotaRejectsExtra(t *testing.T) {
	limits := testLimits()
	limits.MaxThresholdsPerRule = 2
	limits.MaxCostPerRule = 30
	limits.MaxOutstandingChange = 1
	ledger := impl.NewAlertRuleLedger(limits)
	openRule(t, ledger, "api-availability", 1, 100)
	attachThreshold(t, ledger, "api-availability", "error-rate", "rate(errors[5m]) > 0.05", 10)
	attachThreshold(t, ledger, "api-availability", "latency", "p99 > 2", 10)
	if _, err := ledger.Attach("api-availability", "saturation", "cpu > 0.9", 5); !errors.Is(err, impl.ErrThresholdCap) {
		t.Fatalf("threshold over capacity error = %v, want ErrThresholdCap", err)
	}
	commitChange(t, ledger, "api-availability", 1, 1, "error-rate")
	if _, err := ledger.Commit("api-availability", 1, 2, "latency"); !errors.Is(err, impl.ErrChangeCap) {
		t.Fatalf("change over capacity error = %v, want ErrChangeCap", err)
	}
	if err := ledger.Rollback("api-availability", 1); err != nil {
		t.Fatalf("Rollback failed: %v", err)
	}
	commitChange(t, ledger, "api-availability", 1, 2, "latency")
	openRule(t, ledger, "api-latency", 1, 100)
	attachThreshold(t, ledger, "api-latency", "p99", "p99 > 1", 10)
	if _, err := ledger.Attach("api-latency", "p999", "p999 > 2", 25); !errors.Is(err, impl.ErrQuotaExhausted) {
		t.Fatalf("budget error = %v, want ErrQuotaExhausted", err)
	}
	if got := ledger.Outstanding("api-availability"); got != 1 {
		t.Fatalf("Outstanding() = %d, want 1", got)
	}
}

// Generation, retirement and export.

func TestOpenNextGenerationClearsThresholdsAndChanges(t *testing.T) {
	ledger := newTestLedger()
	openRule(t, ledger, "api-availability", 1, 250)
	attachThreshold(t, ledger, "api-availability", "error-rate", "rate(errors[5m]) > 0.05", 70)
	commitChange(t, ledger, "api-availability", 1, 1, "error-rate")
	next := openRule(t, ledger, "api-availability", 2, 120)
	if next.Generation != 2 || next.Capacity != 120 || next.Used != 0 || next.Thresholds != 0 || next.Changes != 0 {
		t.Fatalf("rule view = %+v, want a clean generation 2 with a budget of 120", next)
	}
	if _, ok := ledger.Threshold("api-availability", "error-rate"); ok {
		t.Fatalf("Threshold() still reports a threshold of the old generation")
	}
	if got := ledger.Outstanding("api-availability"); got != 0 {
		t.Fatalf("Outstanding() after the switch = %d, want 0", got)
	}
	if _, err := ledger.Commit("api-availability", 1, 2, "latency"); !errors.Is(err, impl.ErrStaleGeneration) {
		t.Fatalf("commit on the old generation error = %v, want ErrStaleGeneration", err)
	}
	attachThreshold(t, ledger, "api-availability", "latency", "p99 > 2", 20)
	commitChange(t, ledger, "api-availability", 2, 2, "latency")
	if got := ledger.Remaining("api-availability"); got != 100 {
		t.Fatalf("Remaining() = %d, want 100", got)
	}
	if stats := ledger.Stats(); stats.Thresholds != 1 || stats.Cost != 20 || stats.Changes != 1 {
		t.Fatalf("stats = %+v, want one threshold and one change", stats)
	}
}

func TestRetireWritesTombstoneAndPrune(t *testing.T) {
	ledger := newTestLedger()
	if err := ledger.Retire("api-missing"); !errors.Is(err, impl.ErrRuleNotFound) {
		t.Fatalf("unknown retire error = %v, want ErrRuleNotFound", err)
	}
	openRule(t, ledger, "api-availability", 1, 250)
	attachThreshold(t, ledger, "api-availability", "error-rate", "rate(errors[5m]) > 0.05", 50)
	commitChange(t, ledger, "api-availability", 1, 1, "error-rate")
	if err := ledger.Retire("api-availability"); !errors.Is(err, impl.ErrRuleBusy) {
		t.Fatalf("retire with a committed change error = %v, want ErrRuleBusy", err)
	}
	if err := ledger.Rollback("api-availability", 1); err != nil {
		t.Fatalf("Rollback failed: %v", err)
	}
	if err := ledger.Retire("api-availability"); err != nil {
		t.Fatalf("Retire failed: %v", err)
	}
	if !ledger.Retired("api-availability") {
		t.Fatalf("Retired() = false, want true")
	}
	if view, ok := ledger.Rule("api-availability"); !ok || !view.Retired || view.Used != 0 || view.Thresholds != 0 || view.Changes != 0 {
		t.Fatalf("Rule() = %+v/%v, want a clean retired rule", view, ok)
	}
	tombstone, ok := ledger.Tombstone("api-availability")
	if !ok || tombstone.Rule != "api-availability" || tombstone.Generation != 1 || tombstone.Thresholds != 1 || tombstone.Cost != 50 || tombstone.Changes != 1 {
		t.Fatalf("Tombstone() = %+v/%v, want one tombstone holding the purged threshold", tombstone, ok)
	}
	if _, err := ledger.Commit("api-availability", 1, 2, "latency"); !errors.Is(err, impl.ErrRuleRetired) {
		t.Fatalf("commit after retire error = %v, want ErrRuleRetired", err)
	}
	if _, err := ledger.Attach("api-availability", "latency", "p99 > 2", 10); !errors.Is(err, impl.ErrRuleRetired) {
		t.Fatalf("attach after retire error = %v, want ErrRuleRetired", err)
	}
	if err := ledger.Retire("api-availability"); !errors.Is(err, impl.ErrRuleRetired) {
		t.Fatalf("repeated retire error = %v, want ErrRuleRetired", err)
	}
	for _, rule := range []string{"api-latency", "api-errors"} {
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
	if got := ledger.PruneTombstones(0); got != 2 {
		t.Fatalf("PruneTombstones(0) = %d, want 2", got)
	}
	if _, ok := ledger.Tombstone("api-availability"); ok {
		t.Fatalf("Tombstone() still reports the pruned rule")
	}
}

func TestExportLoadRoundTripRestoresLedger(t *testing.T) {
	ledger := newTestLedger()
	openRule(t, ledger, "api-availability", 1, 300)
	attachThreshold(t, ledger, "api-availability", "error-rate", "rate(errors[5m]) > 0.05", 70)
	commitChange(t, ledger, "api-availability", 1, 1, "error-rate")
	openRule(t, ledger, "payments-latency", 1, 100)
	attachThreshold(t, ledger, "payments-latency", "p99", "p99 > 1", 15)
	if err := ledger.Retire("payments-latency"); err != nil {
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
	restored := impl.NewAlertRuleLedger(testLimits())
	if err := restored.LoadLedger(snapshot); err != nil {
		t.Fatalf("LoadLedger failed: %v", err)
	}
	if got := restored.Limits(); got != testLimits() {
		t.Fatalf("restored Limits() = %+v, want %+v", got, testLimits())
	}
	view, ok := restored.Rule("api-availability")
	if !ok || view.Generation != 1 || view.Capacity != 300 || view.Used != 70 || view.Thresholds != 1 || view.Changes != 1 {
		t.Fatalf("restored Rule() = %+v/%v, want one committed threshold costing seventy", view, ok)
	}
	if threshold, ok := restored.Threshold("api-availability", "error-rate"); !ok || !threshold.Committed || threshold.Cost != 70 {
		t.Fatalf("restored Threshold() = %+v/%v, want the committed threshold", threshold, ok)
	}
	if got := restored.Outstanding("api-availability"); got != 1 {
		t.Fatalf("restored Outstanding() = %d, want 1", got)
	}
	if got := restored.Remaining("api-availability"); got != 230 {
		t.Fatalf("restored Remaining() = %d, want 230", got)
	}
	if tombstones := restored.Tombstones(); len(tombstones) != 1 || tombstones[0].Rule != "payments-latency" || tombstones[0].Thresholds != 1 || tombstones[0].Cost != 15 {
		t.Fatalf("restored Tombstones() = %+v, want the retired rule tombstone", tombstones)
	}
	if stats := restored.Stats(); stats.Rules != 1 || stats.Retired != 1 || stats.Thresholds != 1 || stats.Cost != 70 || stats.Changes != 1 || stats.Tombstones != 1 {
		t.Fatalf("restored stats = %+v, want one active rule and one tombstone", stats)
	}
	attachThreshold(t, restored, "api-availability", "latency", "p99 > 2", 25)
	commitChange(t, restored, "api-availability", 1, 2, "latency")
	if got := restored.Outstanding("api-availability"); got != 2 {
		t.Fatalf("Outstanding() after restore and commit = %d, want 2", got)
	}
}

func TestLoadLedgerRejectsMalformedAndKeepsState(t *testing.T) {
	ledger := newTestLedger()
	openRule(t, ledger, "api-availability", 1, 200)
	attachThreshold(t, ledger, "api-availability", "error-rate", "rate(errors[5m]) > 0.05", 30)
	commitChange(t, ledger, "api-availability", 1, 1, "error-rate")
	if err := ledger.LoadLedger(impl.RuleSnapshot{}); !errors.Is(err, impl.ErrBadSnapshot) {
		t.Fatalf("empty snapshot error = %v, want ErrBadSnapshot", err)
	}
	if got := ledger.Remaining("api-availability"); got != 170 {
		t.Fatalf("Remaining() after rejected load = %d, want 170", got)
	}
	if view, ok := ledger.Threshold("api-availability", "error-rate"); !ok || !view.Committed {
		t.Fatalf("Threshold() after rejected load = %+v/%v, want the committed threshold", view, ok)
	}
	if got := ledger.Outstanding("api-availability"); got != 1 {
		t.Fatalf("Outstanding() after rejected load = %d, want 1", got)
	}
	if got := len(ledger.RuleIDs()); got != 1 {
		t.Fatalf("len(RuleIDs()) after rejected load = %d, want 1", got)
	}
}

// Concurrency.

func TestConcurrentCommitDifferentChanges(t *testing.T) {
	limits := testLimits()
	limits.MaxThresholdsPerRule = 8
	limits.MaxCostPerRule = 1000
	limits.MaxOutstandingChange = 8
	ledger := impl.NewAlertRuleLedger(limits)
	openRule(t, ledger, "api-availability", 1, 800)
	const workers = 8
	for i := 0; i < workers; i++ {
		attachThreshold(t, ledger, "api-availability", thresholdID(i), "p99 > 1", 10)
	}
	var wg sync.WaitGroup
	errs := make([]error, workers)
	wg.Add(workers)
	for i := 0; i < workers; i++ {
		go func(i int) {
			defer wg.Done()
			_, errs[i] = ledger.Commit("api-availability", 1, uint64(i+1), thresholdID(i))
		}(i)
	}
	wg.Wait()
	for i, err := range errs {
		if err != nil {
			t.Fatalf("change %d commit failed: %v", i+1, err)
		}
	}
	if got := ledger.Outstanding("api-availability"); got != workers {
		t.Fatalf("Outstanding() = %d, want %d", got, workers)
	}
	if got := ledger.Remaining("api-availability"); got != 800-workers*10 {
		t.Fatalf("Remaining() = %d, want %d", got, 800-workers*10)
	}
	if stats := ledger.Stats(); stats.Changes != workers || stats.Rejected != 0 {
		t.Fatalf("stats = %+v, want %d committed changes", stats, workers)
	}
}

func thresholdID(i int) string {
	return "threshold-" + string(rune('a'+i))
}
