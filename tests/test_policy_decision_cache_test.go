package task

import (
	"errors"
	"fmt"
	"sync"
	"testing"

	impl "gsb/batch70-go-security-policy-decision-cache"
)

func testDecisionLimits() impl.DecisionLimits {
	return impl.DecisionLimits{
		MaxPolicies:         8,
		MaxRulesPerPolicy:   8,
		MaxEntriesPerPolicy: 8,
		MaxCompares:         12,
		MaxBytesPerPolicy:   4096,
	}
}

func openTestPolicy(t *testing.T, l *impl.PolicyDecisionLedger, id string) impl.Policy {
	t.Helper()
	policy, err := l.OpenPolicy(id)
	if err != nil {
		t.Fatalf("OpenPolicy(%q) failed: %v", id, err)
	}
	return policy
}

func commitTestPolicy(t *testing.T, l *impl.PolicyDecisionLedger, id string, rules int) impl.Policy {
	t.Helper()
	policy, err := l.CommitPolicy(id, rules)
	if err != nil {
		t.Fatalf("CommitPolicy(%q, %d) failed: %v", id, rules, err)
	}
	return policy
}

func cacheTestDecision(t *testing.T, l *impl.PolicyDecisionLedger, policyID, key, verdict string) impl.Decision {
	t.Helper()
	if _, err := l.AttachDecision(policyID, key); err != nil {
		t.Fatalf("AttachDecision(%q) failed: %v", key, err)
	}
	decision, err := l.CommitDecision(policyID, key, verdict)
	if err != nil {
		t.Fatalf("CommitDecision(%q) failed: %v", key, err)
	}
	return decision
}

func TestNewLedgerStartsEmpty(t *testing.T) {
	l := impl.NewPolicyDecisionLedger(testDecisionLimits())
	if got := l.Limits(); got != testDecisionLimits() {
		t.Fatalf("Limits() = %+v, want the construction bounds", got)
	}
	if count := l.EntryCount(); count != 0 {
		t.Fatalf("EntryCount = %d, want 0", count)
	}
	policy := openTestPolicy(t, l, "policy-1")
	if policy.ID != "policy-1" || policy.State != impl.PolicyActive ||
		policy.Generation != 1 || policy.Rules != 0 || policy.Entries != 0 ||
		policy.Pending != 0 || policy.Bytes != 0 {
		t.Fatalf("policy = %+v, want an empty active policy at generation 1", policy)
	}
	if view, ok := l.PolicyView("policy-1"); !ok || view.Generation != 1 {
		t.Fatalf("PolicyView = %+v/%v, want the registered policy", view, ok)
	}
	if gen, ok := l.GenerationView("policy-1", 1); !ok || gen.State != impl.GenerationOpen || gen.Rules != 0 {
		t.Fatalf("GenerationView = %+v/%v, want the open first generation", gen, ok)
	}
	if stats := l.Stats(); stats.Policies != 1 || stats.Entries != 0 {
		t.Fatalf("stats = %+v, want one policy and no entries", stats)
	}
}

func TestApplyLimitsReplacesBounds(t *testing.T) {
	l := impl.NewPolicyDecisionLedger(testDecisionLimits())
	cfg := testDecisionLimits()
	cfg.MaxPolicies = 5
	cfg.MaxBytesPerPolicy = 8192
	if err := l.ApplyLimits(cfg); err != nil {
		t.Fatalf("ApplyLimits failed: %v", err)
	}
	if got := l.Limits(); got != cfg {
		t.Fatalf("Limits() = %+v, want %+v", got, cfg)
	}
	for i := 0; i < 3; i++ {
		openTestPolicy(t, l, fmt.Sprintf("policy-%d", i))
	}
	if count := l.PolicyCount(); count != 3 {
		t.Fatalf("PolicyCount = %d, want 3", count)
	}
}

func TestRejectInvalidLimitsAndInput(t *testing.T) {
	l := impl.NewPolicyDecisionLedger(testDecisionLimits())
	bad := testDecisionLimits()
	bad.MaxPolicies = 0
	if err := l.ApplyLimits(bad); !errors.Is(err, impl.ErrInvalidArgument) {
		t.Fatalf("zero policy limit error = %v, want ErrInvalidArgument", err)
	}
	bad = testDecisionLimits()
	bad.MaxCompares = 0
	if err := l.ApplyLimits(bad); !errors.Is(err, impl.ErrInvalidArgument) {
		t.Fatalf("zero comparison budget error = %v, want ErrInvalidArgument", err)
	}
	if _, err := l.OpenPolicy(""); !errors.Is(err, impl.ErrInvalidArgument) {
		t.Fatalf("empty policy id error = %v, want ErrInvalidArgument", err)
	}
	openTestPolicy(t, l, "policy-1")
	if _, err := l.CommitPolicy("policy-1", 0); !errors.Is(err, impl.ErrInvalidArgument) {
		t.Fatalf("zero rule count error = %v, want ErrInvalidArgument", err)
	}
	if _, err := l.CommitPolicy("policy-1", 9); !errors.Is(err, impl.ErrInvalidArgument) {
		t.Fatalf("rule count over cap error = %v, want ErrInvalidArgument", err)
	}
	commitTestPolicy(t, l, "policy-1", 4)
	if _, err := l.AttachDecision("policy-1", ""); !errors.Is(err, impl.ErrInvalidArgument) {
		t.Fatalf("empty decision key error = %v, want ErrInvalidArgument", err)
	}
	if _, err := l.CommitDecision("policy-1", "missing", "allow"); !errors.Is(err, impl.ErrDecisionNotFound) {
		t.Fatalf("unknown decision error = %v, want ErrDecisionNotFound", err)
	}
	if _, err := l.AttachDecision("policy-1", "res-1"); err != nil {
		t.Fatalf("AttachDecision failed: %v", err)
	}
	if _, err := l.CommitDecision("policy-1", "res-1", "maybe"); !errors.Is(err, impl.ErrInvalidArgument) {
		t.Fatalf("unknown verdict error = %v, want ErrInvalidArgument", err)
	}
	if got := l.Limits(); got != testDecisionLimits() {
		t.Fatalf("Limits() = %+v, want the original bounds", got)
	}
}

func TestOpenPolicyStartsFirstGeneration(t *testing.T) {
	l := impl.NewPolicyDecisionLedger(testDecisionLimits())
	policy := openTestPolicy(t, l, "policy-1")
	if policy.ID != "policy-1" || policy.State != impl.PolicyActive || policy.Generation != 1 || policy.Rules != 0 {
		t.Fatalf("policy = %+v, want an active policy at generation 1 without rules", policy)
	}
	gen, ok := l.GenerationView("policy-1", 1)
	if !ok || gen.PolicyID != "policy-1" || gen.Number != 1 || gen.State != impl.GenerationOpen {
		t.Fatalf("GenerationView = %+v/%v, want the open first generation", gen, ok)
	}
	committed := commitTestPolicy(t, l, "policy-1", 4)
	if committed.Rules != 4 || committed.Generation != 1 {
		t.Fatalf("policy = %+v, want four rules at generation 1", committed)
	}
	gen, ok = l.GenerationView("policy-1", 1)
	if !ok || gen.State != impl.GenerationLive || gen.Rules != 4 {
		t.Fatalf("GenerationView = %+v/%v, want the committed generation with four rules", gen, ok)
	}
	if stats := l.Stats(); stats.Policies != 1 || stats.Entries != 0 {
		t.Fatalf("stats = %+v, want one policy and no cached decisions", stats)
	}
}

func TestCommitDecisionCachesVerdict(t *testing.T) {
	l := impl.NewPolicyDecisionLedger(testDecisionLimits())
	openTestPolicy(t, l, "policy-1")
	commitTestPolicy(t, l, "policy-1", 4)
	pending, err := l.AttachDecision("policy-1", "res-1")
	if err != nil {
		t.Fatalf("AttachDecision failed: %v", err)
	}
	if pending.PolicyID != "policy-1" || pending.Key != "res-1" || pending.Generation != 1 ||
		pending.State != impl.DecisionPending || pending.Compares != 4 || pending.Bytes != 5 {
		t.Fatalf("decision = %+v, want a pending generation 1 slot", pending)
	}
	policy, _ := l.PolicyView("policy-1")
	if policy.Pending != 1 || policy.Entries != 0 || policy.Bytes != 5 {
		t.Fatalf("policy = %+v, want one pending decision with five bytes", policy)
	}
	cached, err := l.CommitDecision("policy-1", "res-1", "allow")
	if err != nil {
		t.Fatalf("CommitDecision failed: %v", err)
	}
	if cached.State != impl.DecisionCached || cached.Verdict != "allow" || cached.Bytes != 10 {
		t.Fatalf("decision = %+v, want the cached verdict with ten bytes", cached)
	}
	policy, _ = l.PolicyView("policy-1")
	if policy.Pending != 0 || policy.Entries != 1 || policy.Bytes != 10 {
		t.Fatalf("policy = %+v, want one cached decision with ten bytes", policy)
	}
	view, ok := l.DecisionView("policy-1", "res-1")
	if !ok || view.Verdict != "allow" {
		t.Fatalf("DecisionView = %+v/%v, want the cached verdict", view, ok)
	}
	decisions, err := l.ListDecisions("policy-1")
	if err != nil || len(decisions) != 1 || decisions[0].Key != "res-1" {
		t.Fatalf("ListDecisions = %+v/%v, want the cached decision", decisions, err)
	}
	if count := l.EntryCount(); count != 1 {
		t.Fatalf("EntryCount = %d, want 1", count)
	}
	if stats := l.Stats(); stats.Entries != 1 || stats.Compares != 4 || stats.Bytes != 10 {
		t.Fatalf("stats = %+v, want one entry, four comparisons and ten bytes", stats)
	}
}

func TestRollbackDecisionReleasesPending(t *testing.T) {
	l := impl.NewPolicyDecisionLedger(testDecisionLimits())
	openTestPolicy(t, l, "policy-1")
	commitTestPolicy(t, l, "policy-1", 4)
	if _, err := l.AttachDecision("policy-1", "res-1"); err != nil {
		t.Fatalf("AttachDecision failed: %v", err)
	}
	rolled, err := l.RollbackDecision("policy-1", "res-1")
	if err != nil {
		t.Fatalf("RollbackDecision failed: %v", err)
	}
	if rolled.State != impl.DecisionUndone || rolled.Bytes != 5 {
		t.Fatalf("decision = %+v, want the rolled-back slot", rolled)
	}
	policy, _ := l.PolicyView("policy-1")
	if policy.Pending != 0 || policy.Entries != 0 || policy.Bytes != 0 {
		t.Fatalf("policy = %+v, want no pending decision and no bytes", policy)
	}
	if _, ok := l.DecisionView("policy-1", "res-1"); ok {
		t.Fatalf("DecisionView reported a rolled-back decision")
	}
	if count := l.EntryCount(); count != 0 {
		t.Fatalf("EntryCount = %d, want 0", count)
	}
	if stats := l.Stats(); stats.Pending != 0 || stats.Entries != 0 || stats.Bytes != 0 {
		t.Fatalf("stats = %+v, want no retained decision", stats)
	}
}

func TestOpenGenerationInvalidatesCachedDecisions(t *testing.T) {
	l := impl.NewPolicyDecisionLedger(testDecisionLimits())
	openTestPolicy(t, l, "policy-1")
	commitTestPolicy(t, l, "policy-1", 4)
	cacheTestDecision(t, l, "policy-1", "res-1", "allow")
	gen, err := l.OpenGeneration("policy-1")
	if err != nil {
		t.Fatalf("OpenGeneration failed: %v", err)
	}
	if gen.Number != 2 || gen.State != impl.GenerationOpen || gen.Rules != 0 {
		t.Fatalf("generation = %+v, want the open second generation without rules", gen)
	}
	policy, _ := l.PolicyView("policy-1")
	if policy.Generation != 2 || policy.Rules != 0 || policy.Entries != 0 || policy.Bytes != 0 {
		t.Fatalf("policy = %+v, want generation 2 with an empty cache", policy)
	}
	if _, ok := l.DecisionView("policy-1", "res-1"); ok {
		t.Fatalf("DecisionView reported a decision from the invalidated generation")
	}
	old, ok := l.GenerationView("policy-1", 1)
	if !ok || old.State != impl.GenerationStale || old.Entries != 0 {
		t.Fatalf("old generation = %+v/%v, want the invalidated state", old, ok)
	}
	if stats := l.Stats(); stats.Invalidated != 1 || stats.Entries != 0 {
		t.Fatalf("stats = %+v, want one invalidated decision", stats)
	}
	retired, err := l.RetireGeneration("policy-1", 1)
	if err != nil {
		t.Fatalf("RetireGeneration failed: %v", err)
	}
	if retired.State != impl.GenerationGone {
		t.Fatalf("generation = %+v, want the retired tombstone", retired)
	}
	committed := commitTestPolicy(t, l, "policy-1", 6)
	if committed.Generation != 2 || committed.Rules != 6 {
		t.Fatalf("policy = %+v, want six rules at generation 2", committed)
	}
	if stats := l.Stats(); stats.Tombstones != 1 {
		t.Fatalf("stats = %+v, want one tombstone", stats)
	}
}

func TestRejectDuplicatePolicyAndDecision(t *testing.T) {
	l := impl.NewPolicyDecisionLedger(testDecisionLimits())
	openTestPolicy(t, l, "policy-1")
	if _, err := l.OpenPolicy("policy-1"); !errors.Is(err, impl.ErrPolicyExists) {
		t.Fatalf("duplicate policy error = %v, want ErrPolicyExists", err)
	}
	commitTestPolicy(t, l, "policy-1", 4)
	if _, err := l.AttachDecision("policy-1", "res-1"); err != nil {
		t.Fatalf("AttachDecision failed: %v", err)
	}
	if _, err := l.AttachDecision("policy-1", "res-1"); !errors.Is(err, impl.ErrDecisionExists) {
		t.Fatalf("duplicate pending decision error = %v, want ErrDecisionExists", err)
	}
	if _, err := l.CommitDecision("policy-1", "res-1", "allow"); err != nil {
		t.Fatalf("CommitDecision failed: %v", err)
	}
	if _, err := l.AttachDecision("policy-1", "res-1"); !errors.Is(err, impl.ErrDecisionExists) {
		t.Fatalf("duplicate cached decision error = %v, want ErrDecisionExists", err)
	}
	policy, _ := l.PolicyView("policy-1")
	if policy.Entries != 1 || policy.Pending != 0 {
		t.Fatalf("policy = %+v, want one cached decision and no pending slot", policy)
	}
	if stats := l.Stats(); stats.Rejected != 3 {
		t.Fatalf("stats = %+v, want three rejected operations", stats)
	}
}

func TestRejectRetiredPolicyAndUnknown(t *testing.T) {
	l := impl.NewPolicyDecisionLedger(testDecisionLimits())
	openTestPolicy(t, l, "policy-1")
	commitTestPolicy(t, l, "policy-1", 4)
	cacheTestDecision(t, l, "policy-1", "res-1", "allow")
	retired, err := l.RetirePolicy("policy-1")
	if err != nil {
		t.Fatalf("RetirePolicy failed: %v", err)
	}
	if retired.State != impl.PolicyRetired {
		t.Fatalf("policy = %+v, want the retired state", retired)
	}
	if _, err := l.RetirePolicy("policy-1"); !errors.Is(err, impl.ErrPolicyRetired) {
		t.Fatalf("second retire error = %v, want ErrPolicyRetired", err)
	}
	if _, err := l.AttachDecision("policy-1", "res-2"); !errors.Is(err, impl.ErrPolicyRetired) {
		t.Fatalf("attach to retired policy error = %v, want ErrPolicyRetired", err)
	}
	if _, err := l.OpenGeneration("policy-1"); !errors.Is(err, impl.ErrPolicyRetired) {
		t.Fatalf("advance of retired policy error = %v, want ErrPolicyRetired", err)
	}
	if view, ok := l.DecisionView("policy-1", "res-1"); !ok || view.State != impl.DecisionCached {
		t.Fatalf("decision = %+v/%v, want the cached verdict intact", view, ok)
	}
	if _, err := l.CommitPolicy("ghost", 4); !errors.Is(err, impl.ErrPolicyNotFound) {
		t.Fatalf("commit of unknown policy error = %v, want ErrPolicyNotFound", err)
	}
	if _, err := l.OpenGeneration("ghost"); !errors.Is(err, impl.ErrPolicyNotFound) {
		t.Fatalf("advance of unknown policy error = %v, want ErrPolicyNotFound", err)
	}
	if _, err := l.CommitDecision("ghost", "res-1", "allow"); !errors.Is(err, impl.ErrPolicyNotFound) {
		t.Fatalf("decision on unknown policy error = %v, want ErrPolicyNotFound", err)
	}
	if _, err := l.RetireGeneration("policy-1", 9); !errors.Is(err, impl.ErrGenerationNotFound) {
		t.Fatalf("retire of unknown generation error = %v, want ErrGenerationNotFound", err)
	}
}

func TestRejectUncommittedPolicyAndDoubleCommit(t *testing.T) {
	l := impl.NewPolicyDecisionLedger(testDecisionLimits())
	openTestPolicy(t, l, "policy-1")
	if _, err := l.AttachDecision("policy-1", "res-1"); !errors.Is(err, impl.ErrPolicyUncommitted) {
		t.Fatalf("attach before rules error = %v, want ErrPolicyUncommitted", err)
	}
	if _, err := l.OpenGeneration("policy-1"); !errors.Is(err, impl.ErrPolicyUncommitted) {
		t.Fatalf("advance before rules error = %v, want ErrPolicyUncommitted", err)
	}
	commitTestPolicy(t, l, "policy-1", 4)
	cacheTestDecision(t, l, "policy-1", "res-1", "allow")
	if _, err := l.CommitDecision("policy-1", "res-1", "deny"); !errors.Is(err, impl.ErrDecisionCommitted) {
		t.Fatalf("double commit error = %v, want ErrDecisionCommitted", err)
	}
	if _, err := l.RollbackDecision("policy-1", "res-1"); !errors.Is(err, impl.ErrDecisionCommitted) {
		t.Fatalf("rollback of cached decision error = %v, want ErrDecisionCommitted", err)
	}
	if _, err := l.AttachDecision("policy-1", "res-2"); err != nil {
		t.Fatalf("AttachDecision failed: %v", err)
	}
	if _, err := l.OpenGeneration("policy-1"); !errors.Is(err, impl.ErrDecisionPending) {
		t.Fatalf("advance with pending decision error = %v, want ErrDecisionPending", err)
	}
	if _, err := l.RollbackDecision("policy-1", "res-2"); err != nil {
		t.Fatalf("RollbackDecision failed: %v", err)
	}
	if gen, err := l.OpenGeneration("policy-1"); err != nil || gen.Number != 2 {
		t.Fatalf("OpenGeneration after rollback = %+v/%v, want generation 2", gen, err)
	}
}

func TestPolicyCapAndEntryCapEnforced(t *testing.T) {
	policyCfg := testDecisionLimits()
	policyCfg.MaxPolicies = 2
	policyLedger := impl.NewPolicyDecisionLedger(policyCfg)
	openTestPolicy(t, policyLedger, "policy-0")
	openTestPolicy(t, policyLedger, "policy-1")
	if _, err := policyLedger.OpenPolicy("policy-2"); !errors.Is(err, impl.ErrPolicyCap) {
		t.Fatalf("policy over capacity error = %v, want ErrPolicyCap", err)
	}
	if count := policyLedger.PolicyCount(); count != 2 {
		t.Fatalf("PolicyCount = %d, want 2", count)
	}

	entryCfg := testDecisionLimits()
	entryCfg.MaxEntriesPerPolicy = 2
	entryLedger := impl.NewPolicyDecisionLedger(entryCfg)
	openTestPolicy(t, entryLedger, "policy-1")
	commitTestPolicy(t, entryLedger, "policy-1", 4)
	cacheTestDecision(t, entryLedger, "policy-1", "res-1", "allow")
	cacheTestDecision(t, entryLedger, "policy-1", "res-2", "deny")
	if _, err := entryLedger.AttachDecision("policy-1", "res-3"); !errors.Is(err, impl.ErrEntryCap) {
		t.Fatalf("entry over capacity error = %v, want ErrEntryCap", err)
	}
	policy, _ := entryLedger.PolicyView("policy-1")
	if policy.Entries != 2 {
		t.Fatalf("policy = %+v, want two cached decisions", policy)
	}
}

func TestCompareBudgetAndByteQuota(t *testing.T) {
	compareCfg := testDecisionLimits()
	compareCfg.MaxCompares = 4
	compareLedger := impl.NewPolicyDecisionLedger(compareCfg)
	openTestPolicy(t, compareLedger, "policy-1")
	commitTestPolicy(t, compareLedger, "policy-1", 8)
	if _, err := compareLedger.AttachDecision("policy-1", "res-1"); !errors.Is(err, impl.ErrCompareBudget) {
		t.Fatalf("comparison over budget error = %v, want ErrCompareBudget", err)
	}
	policy, _ := compareLedger.PolicyView("policy-1")
	if policy.Entries != 0 || policy.Pending != 0 {
		t.Fatalf("policy = %+v, want no decision after a rejected comparison", policy)
	}

	byteCfg := testDecisionLimits()
	byteCfg.MaxBytesPerPolicy = 12
	byteLedger := impl.NewPolicyDecisionLedger(byteCfg)
	openTestPolicy(t, byteLedger, "policy-1")
	commitTestPolicy(t, byteLedger, "policy-1", 2)
	cacheTestDecision(t, byteLedger, "policy-1", "abcd", "allow")
	if _, err := byteLedger.AttachDecision("policy-1", "efgh"); !errors.Is(err, impl.ErrByteQuota) {
		t.Fatalf("byte over quota error = %v, want ErrByteQuota", err)
	}
	policy, _ = byteLedger.PolicyView("policy-1")
	if policy.Bytes != 9 || policy.Entries != 1 {
		t.Fatalf("policy = %+v, want one cached decision with nine bytes", policy)
	}
}

func TestExportLoadPreservesGenerationsAndDecisions(t *testing.T) {
	l := impl.NewPolicyDecisionLedger(testDecisionLimits())
	openTestPolicy(t, l, "policy-1")
	commitTestPolicy(t, l, "policy-1", 4)
	cacheTestDecision(t, l, "policy-1", "res-1", "allow")
	cacheTestDecision(t, l, "policy-1", "res-2", "deny")
	if _, err := l.OpenGeneration("policy-1"); err != nil {
		t.Fatalf("OpenGeneration failed: %v", err)
	}
	commitTestPolicy(t, l, "policy-1", 6)
	cacheTestDecision(t, l, "policy-1", "res-3", "allow")
	openTestPolicy(t, l, "policy-2")
	commitTestPolicy(t, l, "policy-2", 2)
	cacheTestDecision(t, l, "policy-2", "k4", "deny")
	data, err := l.ExportLedger()
	if err != nil {
		t.Fatalf("ExportLedger failed: %v", err)
	}
	restored := impl.NewPolicyDecisionLedger(testDecisionLimits())
	if err := restored.LoadLedger(data); err != nil {
		t.Fatalf("LoadLedger failed: %v", err)
	}
	policy, ok := restored.PolicyView("policy-1")
	if !ok || policy.Generation != 2 || policy.Rules != 6 || policy.Entries != 1 || policy.Bytes != 10 {
		t.Fatalf("policy = %+v/%v, want the exported generation and cache", policy, ok)
	}
	if view, ok := restored.DecisionView("policy-1", "res-3"); !ok || view.Verdict != "allow" {
		t.Fatalf("decision = %+v/%v, want the exported cached verdict", view, ok)
	}
	if _, ok := restored.DecisionView("policy-1", "res-1"); ok {
		t.Fatalf("DecisionView reported a decision from the invalidated generation")
	}
	if view, ok := restored.GenerationView("policy-1", 1); !ok || view.State != impl.GenerationStale {
		t.Fatalf("generation = %+v/%v, want the invalidated first generation", view, ok)
	}
	if _, err := restored.RetireGeneration("policy-1", 1); err != nil {
		t.Fatalf("RetireGeneration after load failed: %v", err)
	}
	if stats := restored.Stats(); stats.Entries != 2 || stats.Invalidated != 2 || stats.Tombstones != 1 {
		t.Fatalf("stats = %+v, want two entries, two invalidations and one tombstone", stats)
	}
	if err := restored.LoadLedger([]byte("{bad")); !errors.Is(err, impl.ErrBadSnapshot) {
		t.Fatalf("bad export error = %v, want ErrBadSnapshot", err)
	}
	if policy, _ := restored.PolicyView("policy-1"); policy.Entries != 1 {
		t.Fatalf("policy after rejected load = %+v, want the loaded cache", policy)
	}
}

func TestLoadRejectsMalformedSnapshot(t *testing.T) {
	l := impl.NewPolicyDecisionLedger(testDecisionLimits())
	openTestPolicy(t, l, "policy-1")
	commitTestPolicy(t, l, "policy-1", 4)
	cacheTestDecision(t, l, "policy-1", "res-1", "allow")
	if err := l.LoadLedger([]byte("not-json")); !errors.Is(err, impl.ErrBadSnapshot) {
		t.Fatalf("malformed snapshot error = %v, want ErrBadSnapshot", err)
	}
	if policy, ok := l.PolicyView("policy-1"); !ok || policy.Entries != 1 {
		t.Fatalf("policy after rejected load = %+v/%v, want the original cache", policy, ok)
	}
	if count := l.EntryCount(); count != 1 {
		t.Fatalf("EntryCount = %d, want 1", count)
	}
}

func TestConcurrentDistinctKeys(t *testing.T) {
	l := impl.NewPolicyDecisionLedger(testDecisionLimits())
	openTestPolicy(t, l, "policy-1")
	commitTestPolicy(t, l, "policy-1", 4)
	const workers = 8
	var wg sync.WaitGroup
	errs := make([]error, workers)
	wg.Add(workers)
	for i := 0; i < workers; i++ {
		go func(i int) {
			defer wg.Done()
			key := fmt.Sprintf("res-%02d", i)
			verdict := "allow"
			if i%2 == 1 {
				verdict = "deny"
			}
			if _, err := l.AttachDecision("policy-1", key); err != nil {
				errs[i] = err
				return
			}
			_, errs[i] = l.CommitDecision("policy-1", key, verdict)
		}(i)
	}
	wg.Wait()
	for i, err := range errs {
		if err != nil {
			t.Fatalf("worker %d failed: %v", i, err)
		}
	}
	policy, _ := l.PolicyView("policy-1")
	if policy.Entries != workers || policy.Pending != 0 || policy.Bytes != 84 {
		t.Fatalf("policy = %+v, want %d cached decisions with 84 bytes", policy, workers)
	}
	if count := l.EntryCount(); count != workers {
		t.Fatalf("EntryCount = %d, want %d", count, workers)
	}
	if stats := l.Stats(); stats.Compares != workers*4 || stats.Entries != workers {
		t.Fatalf("stats = %+v, want %d comparisons and entries", stats, workers*4)
	}
}
