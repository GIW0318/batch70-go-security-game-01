package task

import (
	"errors"
	"sync"
	"testing"

	impl "gsb/batch70-go-security-identity-merge-ledger"
)

func testLimits() impl.MergeLimits {
	return impl.MergeLimits{
		MaxIdentities:         5,
		MaxAliasesPerIdentity: 4,
		MaxMergesPerIdentity:  4,
		MaxTombstones:         6,
	}
}

func newTestLedger() *impl.IdentityMergeLedger {
	return impl.NewIdentityMergeLedger(testLimits())
}

func openIdentity(t *testing.T, ledger *impl.IdentityMergeLedger, identity string, generation uint64) impl.IdentityView {
	t.Helper()
	view, err := ledger.Open(identity, generation)
	if err != nil {
		t.Fatalf("Open(%q, %d) failed: %v", identity, generation, err)
	}
	return view
}

func attachAlias(t *testing.T, ledger *impl.IdentityMergeLedger, identity, alias string) impl.AliasView {
	t.Helper()
	attached, err := ledger.Attach(identity, alias)
	if err != nil {
		t.Fatalf("Attach(%q, %q) failed: %v", identity, alias, err)
	}
	return attached
}

func commitMerge(t *testing.T, ledger *impl.IdentityMergeLedger, target string, generation uint64, seq uint64, source string) impl.MergeView {
	t.Helper()
	merged, err := ledger.Commit(target, generation, seq, source)
	if err != nil {
		t.Fatalf("Commit(%q, %d, %d, %q) failed: %v", target, generation, seq, source, err)
	}
	return merged
}

// Construction and limits.

func TestNewLedgerStartsEmptyAndOpensIdentity(t *testing.T) {
	ledger := newTestLedger()
	if got := len(ledger.IdentityIDs()); got != 0 {
		t.Fatalf("len(IdentityIDs()) = %d, want 0", got)
	}
	if got := ledger.Limits(); got != testLimits() {
		t.Fatalf("Limits() = %+v, want %+v", got, testLimits())
	}
	view := openIdentity(t, ledger, "alice", 1)
	if view.ID != "alice" || view.Generation != 1 || view.Aliases != 0 || view.Merges != 0 || view.Retired {
		t.Fatalf("identity view = %+v, want generation 1 without aliases or merges", view)
	}
	if got := ledger.Generation("alice"); got != 1 {
		t.Fatalf("Generation() = %d, want 1", got)
	}
	if stats := ledger.Stats(); stats.Identities != 1 || stats.Aliases != 0 || stats.Merges != 0 {
		t.Fatalf("stats = %+v, want one identity without aliases or merges", stats)
	}
}

func TestApplyLimitsReplacesAndRejectsInvalid(t *testing.T) {
	ledger := newTestLedger()
	limits := impl.MergeLimits{
		MaxIdentities:         2,
		MaxAliasesPerIdentity: 2,
		MaxMergesPerIdentity:  2,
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
	cases := []impl.MergeLimits{
		{MaxIdentities: 0, MaxAliasesPerIdentity: 2, MaxMergesPerIdentity: 2, MaxTombstones: 2},
		{MaxIdentities: 2, MaxAliasesPerIdentity: 0, MaxMergesPerIdentity: 2, MaxTombstones: 2},
		{MaxIdentities: 2, MaxAliasesPerIdentity: 2, MaxMergesPerIdentity: 0, MaxTombstones: 2},
		{MaxIdentities: 2, MaxAliasesPerIdentity: 2, MaxMergesPerIdentity: 2, MaxTombstones: 0},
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

func TestOpenRegistersIdentityGeneration(t *testing.T) {
	ledger := newTestLedger()
	view := openIdentity(t, ledger, "alice", 2)
	if view.ID != "alice" || view.Generation != 2 || view.Aliases != 0 || view.Merges != 0 || view.Retired {
		t.Fatalf("identity view = %+v, want generation 2 without aliases or merges", view)
	}
	if stored, ok := ledger.Identity("alice"); !ok || stored.Generation != 2 {
		t.Fatalf("Identity() = %+v/%v, want the registered identity", stored, ok)
	}
	if got := ledger.Generation("alice"); got != 2 {
		t.Fatalf("Generation() = %d, want 2", got)
	}
	if ids := ledger.IdentityIDs(); len(ids) != 1 || ids[0] != "alice" {
		t.Fatalf("IdentityIDs() = %+v, want [alice]", ids)
	}
	if stats := ledger.Stats(); stats.Identities != 1 || stats.Aliases != 0 {
		t.Fatalf("stats = %+v, want one identity without aliases", stats)
	}
}

func TestAttachAddsAlias(t *testing.T) {
	ledger := newTestLedger()
	openIdentity(t, ledger, "alice", 1)
	alias := attachAlias(t, ledger, "alice", "alice@corp")
	if alias.Identity != "alice" || alias.Alias != "alice@corp" || alias.Generation != 1 || !alias.Active {
		t.Fatalf("alias = %+v, want an active alias of alice", alias)
	}
	if stored, ok := ledger.Alias("alice", "alice@corp"); !ok || !stored.Active {
		t.Fatalf("Alias() = %+v/%v, want the attached alias", stored, ok)
	}
	if aliases := ledger.Aliases("alice"); len(aliases) != 1 || aliases[0].Alias != "alice@corp" {
		t.Fatalf("Aliases() = %+v, want one alias", aliases)
	}
	if resolved, ok := ledger.Resolve("alice@corp"); !ok || resolved != "alice" {
		t.Fatalf("Resolve() = %q/%v, want alice", resolved, ok)
	}
	if view, ok := ledger.Identity("alice"); !ok || view.Aliases != 1 {
		t.Fatalf("Identity() = %+v/%v, want one alias", view, ok)
	}
	if stats := ledger.Stats(); stats.Aliases != 1 {
		t.Fatalf("stats = %+v, want one alias", stats)
	}
}

func TestCommitMergesSourceAndRollbackRestores(t *testing.T) {
	ledger := newTestLedger()
	openIdentity(t, ledger, "alice", 1)
	openIdentity(t, ledger, "bob", 1)
	attachAlias(t, ledger, "bob", "bob@corp")
	merged := commitMerge(t, ledger, "alice", 1, 9, "bob")
	if merged.Target != "alice" || merged.Source != "bob" || merged.Seq != 9 || merged.Generation != 1 || merged.Depth != 1 {
		t.Fatalf("merge = %+v, want merge 9 of bob into alice", merged)
	}
	if _, ok := ledger.Identity("bob"); ok {
		t.Fatalf("Identity(bob) still reports the absorbed source")
	}
	if view, ok := ledger.Identity("alice"); !ok || view.Merges != 1 {
		t.Fatalf("Identity(alice) = %+v/%v, want one absorbed source", view, ok)
	}
	if resolved, ok := ledger.Resolve("bob@corp"); !ok || resolved != "alice" {
		t.Fatalf("Resolve(bob@corp) = %q/%v, want alice", resolved, ok)
	}
	tombstones := ledger.Tombstones()
	if len(tombstones) != 1 || tombstones[0].Identity != "bob" || tombstones[0].MergedInto != "alice" || tombstones[0].Aliases != 1 {
		t.Fatalf("Tombstones() = %+v, want the bob merge record", tombstones)
	}
	if stats := ledger.Stats(); stats.Merges != 1 || stats.Tombstones != 1 {
		t.Fatalf("stats = %+v, want one merge and one tombstone", stats)
	}
	if err := ledger.Rollback("alice", 9); err != nil {
		t.Fatalf("Rollback failed: %v", err)
	}
	if view, ok := ledger.Identity("bob"); !ok || view.Aliases != 1 {
		t.Fatalf("Identity(bob) after rollback = %+v/%v, want the restored identity", view, ok)
	}
	if view, ok := ledger.Identity("alice"); !ok || view.Merges != 0 {
		t.Fatalf("Identity(alice) after rollback = %+v/%v, want no absorbed sources", view, ok)
	}
	if resolved, ok := ledger.Resolve("bob@corp"); !ok || resolved != "bob" {
		t.Fatalf("Resolve(bob@corp) after rollback = %q/%v, want bob", resolved, ok)
	}
	if got := len(ledger.Tombstones()); got != 0 {
		t.Fatalf("len(Tombstones()) after rollback = %d, want 0", got)
	}
	if stats := ledger.Stats(); stats.RolledBack != 1 || stats.Merges != 0 {
		t.Fatalf("stats = %+v, want one rollback without merges", stats)
	}
	if err := ledger.Rollback("alice", 9); !errors.Is(err, impl.ErrMergeNotFound) {
		t.Fatalf("repeated rollback error = %v, want ErrMergeNotFound", err)
	}
}

func TestResolveFollowsAlias(t *testing.T) {
	ledger := newTestLedger()
	openIdentity(t, ledger, "alice", 1)
	attachAlias(t, ledger, "alice", "a@corp")
	if resolved, ok := ledger.Resolve("a@corp"); !ok || resolved != "alice" {
		t.Fatalf("Resolve() = %q/%v, want alice", resolved, ok)
	}
	if _, ok := ledger.Resolve("missing@corp"); ok {
		t.Fatalf("Resolve(missing@corp) = true, want false")
	}
	openIdentity(t, ledger, "bob", 1)
	attachAlias(t, ledger, "bob", "b@corp")
	commitMerge(t, ledger, "alice", 1, 1, "bob")
	if resolved, ok := ledger.Resolve("b@corp"); !ok || resolved != "alice" {
		t.Fatalf("Resolve(b@corp) after merge = %q/%v, want alice", resolved, ok)
	}
	if err := ledger.Rollback("alice", 1); err != nil {
		t.Fatalf("Rollback failed: %v", err)
	}
	if resolved, ok := ledger.Resolve("b@corp"); !ok || resolved != "bob" {
		t.Fatalf("Resolve(b@corp) after rollback = %q/%v, want bob", resolved, ok)
	}
}

// Rejections.

func TestOpenRejectsStaleAndDuplicateGeneration(t *testing.T) {
	ledger := newTestLedger()
	openIdentity(t, ledger, "alice", 1)
	if _, err := ledger.Open("alice", 1); !errors.Is(err, impl.ErrIdentityExists) {
		t.Fatalf("duplicate generation error = %v, want ErrIdentityExists", err)
	}
	if _, err := ledger.Open("alice", 0); !errors.Is(err, impl.ErrInvalidArgument) {
		t.Fatalf("zero generation error = %v, want ErrInvalidArgument", err)
	}
	next := openIdentity(t, ledger, "alice", 2)
	if next.Generation != 2 {
		t.Fatalf("next generation = %+v, want generation 2", next)
	}
	if _, err := ledger.Open("alice", 1); !errors.Is(err, impl.ErrStaleGeneration) {
		t.Fatalf("stale generation error = %v, want ErrStaleGeneration", err)
	}
}

func TestAttachRejectsDuplicateAndTakenAlias(t *testing.T) {
	ledger := newTestLedger()
	openIdentity(t, ledger, "alice", 1)
	attachAlias(t, ledger, "alice", "shared@corp")
	if _, err := ledger.Attach("alice", "shared@corp"); !errors.Is(err, impl.ErrAliasExists) {
		t.Fatalf("duplicate alias error = %v, want ErrAliasExists", err)
	}
	openIdentity(t, ledger, "bob", 1)
	if _, err := ledger.Attach("bob", "shared@corp"); !errors.Is(err, impl.ErrAliasTaken) {
		t.Fatalf("taken alias error = %v, want ErrAliasTaken", err)
	}
	if _, err := ledger.Attach("alice", ""); !errors.Is(err, impl.ErrInvalidArgument) {
		t.Fatalf("empty alias error = %v, want ErrInvalidArgument", err)
	}
	if _, err := ledger.Attach("", "x@corp"); !errors.Is(err, impl.ErrInvalidArgument) {
		t.Fatalf("empty identity error = %v, want ErrInvalidArgument", err)
	}
	if _, err := ledger.Attach("missing", "x@corp"); !errors.Is(err, impl.ErrIdentityNotFound) {
		t.Fatalf("unknown identity error = %v, want ErrIdentityNotFound", err)
	}
	if got := len(ledger.Aliases("alice")); got != 1 {
		t.Fatalf("len(Aliases(alice)) after rejections = %d, want 1", got)
	}
}

func TestCommitRejectsUnknownRepeatedAndMergedSource(t *testing.T) {
	ledger := newTestLedger()
	openIdentity(t, ledger, "alice", 1)
	openIdentity(t, ledger, "bob", 1)
	openIdentity(t, ledger, "carol", 1)
	if _, err := ledger.Commit("alice", 2, 1, "bob"); !errors.Is(err, impl.ErrStaleGeneration) {
		t.Fatalf("stale generation error = %v, want ErrStaleGeneration", err)
	}
	if _, err := ledger.Commit("missing", 1, 1, "bob"); !errors.Is(err, impl.ErrIdentityNotFound) {
		t.Fatalf("unknown target error = %v, want ErrIdentityNotFound", err)
	}
	if _, err := ledger.Commit("alice", 1, 1, "missing"); !errors.Is(err, impl.ErrIdentityNotFound) {
		t.Fatalf("unknown source error = %v, want ErrIdentityNotFound", err)
	}
	if _, err := ledger.Commit("alice", 1, 1, "alice"); !errors.Is(err, impl.ErrInvalidArgument) {
		t.Fatalf("self merge error = %v, want ErrInvalidArgument", err)
	}
	commitMerge(t, ledger, "alice", 1, 1, "bob")
	if _, err := ledger.Commit("alice", 1, 1, "carol"); !errors.Is(err, impl.ErrMergeExists) {
		t.Fatalf("duplicate merge error = %v, want ErrMergeExists", err)
	}
	if _, err := ledger.Commit("alice", 1, 2, "bob"); !errors.Is(err, impl.ErrSourceMerged) {
		t.Fatalf("merged source error = %v, want ErrSourceMerged", err)
	}
	commitMerge(t, ledger, "alice", 1, 2, "carol")
	if view, ok := ledger.Identity("alice"); !ok || view.Merges != 2 {
		t.Fatalf("Identity(alice) = %+v/%v, want two absorbed sources", view, ok)
	}
	if stats := ledger.Stats(); stats.Rejected == 0 || stats.Merges != 2 {
		t.Fatalf("stats = %+v, want two merges and recorded rejections", stats)
	}
}

// Quotas.

func TestIdentityQuotaRejectsExtraIdentity(t *testing.T) {
	limits := testLimits()
	limits.MaxIdentities = 2
	ledger := impl.NewIdentityMergeLedger(limits)
	openIdentity(t, ledger, "alice", 1)
	openIdentity(t, ledger, "bob", 1)
	if _, err := ledger.Open("carol", 1); !errors.Is(err, impl.ErrIdentityCap) {
		t.Fatalf("identity over capacity error = %v, want ErrIdentityCap", err)
	}
	if err := ledger.Retire("alice"); err != nil {
		t.Fatalf("Retire failed: %v", err)
	}
	openIdentity(t, ledger, "carol", 1)
	if got := len(ledger.IdentityIDs()); got != 2 {
		t.Fatalf("len(IdentityIDs()) = %d, want 2 active identities", got)
	}
}

func TestAliasAndMergeQuotaRejectsExtra(t *testing.T) {
	limits := testLimits()
	limits.MaxAliasesPerIdentity = 1
	limits.MaxMergesPerIdentity = 1
	ledger := impl.NewIdentityMergeLedger(limits)
	openIdentity(t, ledger, "alice", 1)
	openIdentity(t, ledger, "bob", 1)
	openIdentity(t, ledger, "carol", 1)
	attachAlias(t, ledger, "alice", "a@corp")
	if _, err := ledger.Attach("alice", "b@corp"); !errors.Is(err, impl.ErrAliasCap) {
		t.Fatalf("alias over capacity error = %v, want ErrAliasCap", err)
	}
	commitMerge(t, ledger, "alice", 1, 1, "bob")
	if _, err := ledger.Commit("alice", 1, 2, "carol"); !errors.Is(err, impl.ErrMergeCap) {
		t.Fatalf("merge over capacity error = %v, want ErrMergeCap", err)
	}
	if err := ledger.Rollback("alice", 1); err != nil {
		t.Fatalf("Rollback failed: %v", err)
	}
	commitMerge(t, ledger, "alice", 1, 2, "carol")
	if view, ok := ledger.Identity("alice"); !ok || view.Merges != 1 {
		t.Fatalf("Identity(alice) = %+v/%v, want one absorbed source", view, ok)
	}
}

// Export and load.

func TestExportLoadRoundTripRestoresLedger(t *testing.T) {
	ledger := newTestLedger()
	openIdentity(t, ledger, "alice", 1)
	attachAlias(t, ledger, "alice", "alice@corp")
	openIdentity(t, ledger, "bob", 1)
	attachAlias(t, ledger, "bob", "bob@corp")
	commitMerge(t, ledger, "alice", 1, 1, "bob")
	openIdentity(t, ledger, "carol", 1)
	if err := ledger.Retire("carol"); err != nil {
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
	restored := impl.NewIdentityMergeLedger(testLimits())
	if err := restored.LoadLedger(snapshot); err != nil {
		t.Fatalf("LoadLedger failed: %v", err)
	}
	if got := restored.Limits(); got != testLimits() {
		t.Fatalf("restored Limits() = %+v, want %+v", got, testLimits())
	}
	view, ok := restored.Identity("alice")
	if !ok || view.Generation != 1 || view.Aliases != 1 || view.Merges != 1 {
		t.Fatalf("restored Identity() = %+v/%v, want one alias and one absorbed source", view, ok)
	}
	if _, ok := restored.Identity("bob"); ok {
		t.Fatalf("restored Identity(bob) still reports the absorbed source")
	}
	if alias, ok := restored.Alias("alice", "alice@corp"); !ok || !alias.Active {
		t.Fatalf("restored Alias() = %+v/%v, want the active alias", alias, ok)
	}
	if resolved, ok := restored.Resolve("bob@corp"); !ok || resolved != "alice" {
		t.Fatalf("restored Resolve(bob@corp) = %q/%v, want alice", resolved, ok)
	}
	tombstones := restored.Tombstones()
	if len(tombstones) != 2 || tombstones[0].Identity != "bob" || tombstones[0].MergedInto != "alice" || tombstones[1].Identity != "carol" || tombstones[1].MergedInto != "" {
		t.Fatalf("restored Tombstones() = %+v, want the bob merge and the carol retirement", tombstones)
	}
	if stats := restored.Stats(); stats.Identities != 1 || stats.Retired != 1 || stats.Aliases != 2 || stats.Merges != 1 || stats.Tombstones != 2 {
		t.Fatalf("restored stats = %+v, want alice active with two aliases and two tombstones", stats)
	}
	attachAlias(t, restored, "alice", "alice@home")
	if got := len(restored.Aliases("alice")); got != 2 {
		t.Fatalf("len(Aliases(alice)) after restore = %d, want 2", got)
	}
	if err := restored.Rollback("alice", 1); err != nil {
		t.Fatalf("Rollback after restore failed: %v", err)
	}
	if _, ok := restored.Identity("bob"); !ok {
		t.Fatalf("Identity(bob) after restore and rollback = false, want true")
	}
	if got := len(restored.Tombstones()); got != 1 {
		t.Fatalf("len(Tombstones()) after rollback = %d, want 1", got)
	}
}

func TestLoadLedgerRejectsMalformedAndKeepsState(t *testing.T) {
	ledger := newTestLedger()
	openIdentity(t, ledger, "alice", 1)
	attachAlias(t, ledger, "alice", "alice@corp")
	openIdentity(t, ledger, "bob", 1)
	commitMerge(t, ledger, "alice", 1, 1, "bob")
	if err := ledger.LoadLedger(impl.MergeSnapshot{}); !errors.Is(err, impl.ErrBadSnapshot) {
		t.Fatalf("empty snapshot error = %v, want ErrBadSnapshot", err)
	}
	if view, ok := ledger.Identity("alice"); !ok || view.Aliases != 1 || view.Merges != 1 {
		t.Fatalf("Identity() after rejected load = %+v/%v, want the active merge", view, ok)
	}
	if _, ok := ledger.Identity("bob"); ok {
		t.Fatalf("Identity(bob) after rejected load = true, want the source to stay absorbed")
	}
	if got := len(ledger.Tombstones()); got != 1 {
		t.Fatalf("len(Tombstones()) after rejected load = %d, want 1", got)
	}
}

// Generation, retirement and concurrency.

func TestOpenNextGenerationClearsAliasesAndMerges(t *testing.T) {
	ledger := newTestLedger()
	openIdentity(t, ledger, "alice", 1)
	attachAlias(t, ledger, "alice", "alice@corp")
	openIdentity(t, ledger, "bob", 1)
	commitMerge(t, ledger, "alice", 1, 1, "bob")
	next := openIdentity(t, ledger, "alice", 2)
	if next.Generation != 2 || next.Aliases != 0 || next.Merges != 0 || next.Retired {
		t.Fatalf("identity view = %+v, want a clean generation 2", next)
	}
	if got := len(ledger.Aliases("alice")); got != 0 {
		t.Fatalf("len(Aliases(alice)) after the switch = %d, want 0", got)
	}
	if view, ok := ledger.Identity("bob"); !ok || view.Aliases != 0 {
		t.Fatalf("Identity(bob) after the switch = %+v/%v, want the restored source", view, ok)
	}
	if got := len(ledger.Tombstones()); got != 0 {
		t.Fatalf("len(Tombstones()) after the switch = %d, want 0", got)
	}
	if _, err := ledger.Commit("alice", 1, 2, "bob"); !errors.Is(err, impl.ErrStaleGeneration) {
		t.Fatalf("merge on the old generation error = %v, want ErrStaleGeneration", err)
	}
	attachAlias(t, ledger, "alice", "alice@new")
	commitMerge(t, ledger, "alice", 2, 2, "bob")
	if view, ok := ledger.Identity("alice"); !ok || view.Aliases != 1 || view.Merges != 1 {
		t.Fatalf("Identity(alice) = %+v/%v, want one alias and one merge in generation 2", view, ok)
	}
}

func TestRetireWritesTombstone(t *testing.T) {
	ledger := newTestLedger()
	if err := ledger.Retire("missing"); !errors.Is(err, impl.ErrIdentityNotFound) {
		t.Fatalf("unknown retire error = %v, want ErrIdentityNotFound", err)
	}
	openIdentity(t, ledger, "alice", 1)
	if err := ledger.Retire("alice"); err != nil {
		t.Fatalf("Retire failed: %v", err)
	}
	if !ledger.Retired("alice") {
		t.Fatalf("Retired() = false, want true")
	}
	if view, ok := ledger.Identity("alice"); !ok || !view.Retired || view.Aliases != 0 || view.Merges != 0 {
		t.Fatalf("Identity() = %+v/%v, want a clean retired identity", view, ok)
	}
	tombstones := ledger.Tombstones()
	if len(tombstones) != 1 || tombstones[0].Identity != "alice" || tombstones[0].Generation != 1 || tombstones[0].Aliases != 0 || tombstones[0].MergedInto != "" {
		t.Fatalf("Tombstones() = %+v, want the alice retirement record", tombstones)
	}
	if _, err := ledger.Attach("alice", "alice@corp"); !errors.Is(err, impl.ErrIdentityRetired) {
		t.Fatalf("attach after retire error = %v, want ErrIdentityRetired", err)
	}
	if _, err := ledger.Commit("alice", 1, 1, "bob"); !errors.Is(err, impl.ErrIdentityRetired) {
		t.Fatalf("merge after retire error = %v, want ErrIdentityRetired", err)
	}
	if err := ledger.Retire("alice"); !errors.Is(err, impl.ErrIdentityRetired) {
		t.Fatalf("repeated retire error = %v, want ErrIdentityRetired", err)
	}
	if got := len(ledger.IdentityIDs()); got != 0 {
		t.Fatalf("len(IdentityIDs()) after retire = %d, want 0", got)
	}
}

func TestRetireRejectsBusyIdentity(t *testing.T) {
	ledger := newTestLedger()
	openIdentity(t, ledger, "alice", 1)
	attachAlias(t, ledger, "alice", "alice@corp")
	if err := ledger.Retire("alice"); !errors.Is(err, impl.ErrIdentityBusy) {
		t.Fatalf("retire with an alias error = %v, want ErrIdentityBusy", err)
	}
	openIdentity(t, ledger, "bob", 1)
	commitMerge(t, ledger, "alice", 1, 1, "bob")
	if err := ledger.Retire("alice"); !errors.Is(err, impl.ErrIdentityBusy) {
		t.Fatalf("retire with a merge error = %v, want ErrIdentityBusy", err)
	}
	openIdentity(t, ledger, "carol", 1)
	if err := ledger.Retire("carol"); err != nil {
		t.Fatalf("Retire(carol) failed: %v", err)
	}
	if got := len(ledger.IdentityIDs()); got != 1 {
		t.Fatalf("len(IdentityIDs()) = %d, want one active identity", got)
	}
	if stats := ledger.Stats(); stats.Retired != 1 || stats.Tombstones != 2 {
		t.Fatalf("stats = %+v, want one retired identity and two tombstones", stats)
	}
}

func TestConcurrentCommitDifferentMerges(t *testing.T) {
	limits := testLimits()
	limits.MaxIdentities = 9
	limits.MaxMergesPerIdentity = 8
	limits.MaxTombstones = 8
	ledger := impl.NewIdentityMergeLedger(limits)
	openIdentity(t, ledger, "alice", 1)
	const workers = 8
	for i := 0; i < workers; i++ {
		openIdentity(t, ledger, sourceID(i), 1)
	}
	var wg sync.WaitGroup
	errs := make([]error, workers)
	wg.Add(workers)
	for i := 0; i < workers; i++ {
		go func(i int) {
			defer wg.Done()
			_, errs[i] = ledger.Commit("alice", 1, uint64(i+1), sourceID(i))
		}(i)
	}
	wg.Wait()
	for i, err := range errs {
		if err != nil {
			t.Fatalf("merge %d failed: %v", i+1, err)
		}
	}
	if view, ok := ledger.Identity("alice"); !ok || view.Merges != workers {
		t.Fatalf("Identity(alice) = %+v/%v, want %d absorbed sources", view, ok, workers)
	}
	if got := len(ledger.Tombstones()); got != workers {
		t.Fatalf("len(Tombstones()) = %d, want %d", got, workers)
	}
	for i := 0; i < workers; i++ {
		if _, ok := ledger.Identity(sourceID(i)); ok {
			t.Fatalf("Identity(%q) still reports the absorbed source", sourceID(i))
		}
	}
	if stats := ledger.Stats(); stats.Merges != workers || stats.Rejected != 0 {
		t.Fatalf("stats = %+v, want %d merges", stats, workers)
	}
}

func TestConcurrentAttachDifferentAliases(t *testing.T) {
	limits := testLimits()
	limits.MaxAliasesPerIdentity = 8
	ledger := impl.NewIdentityMergeLedger(limits)
	openIdentity(t, ledger, "alice", 1)
	const workers = 8
	var wg sync.WaitGroup
	errs := make([]error, workers)
	wg.Add(workers)
	for i := 0; i < workers; i++ {
		go func(i int) {
			defer wg.Done()
			_, errs[i] = ledger.Attach("alice", aliasID(i))
		}(i)
	}
	wg.Wait()
	for i, err := range errs {
		if err != nil {
			t.Fatalf("alias %d attach failed: %v", i, err)
		}
	}
	if got := len(ledger.Aliases("alice")); got != workers {
		t.Fatalf("len(Aliases(alice)) = %d, want %d", got, workers)
	}
	if view, ok := ledger.Identity("alice"); !ok || view.Aliases != workers {
		t.Fatalf("Identity(alice) = %+v/%v, want %d aliases", view, ok, workers)
	}
	if stats := ledger.Stats(); stats.Aliases != workers {
		t.Fatalf("stats = %+v, want %d aliases", stats, workers)
	}
}

func sourceID(i int) string {
	return "source-" + string(rune('a'+i))
}

func aliasID(i int) string {
	return "alias-" + string(rune('a'+i)) + "@corp"
}
