package task

import (
	"errors"
	"sync"
	"testing"

	impl "gsb/batch70-go-security-ip-reputation-quota"
)

func testLimits() impl.ReputationLimits {
	return impl.ReputationLimits{
		MaxBlocks:            5,
		MaxEntriesPerBlock:   4,
		MaxScorePerBlock:     1000,
		MaxOutstandingDebits: 4,
		MaxTombstones:        6,
	}
}

func newTestLedger() *impl.ReputationLedger {
	return impl.NewReputationLedger(testLimits())
}

func openBlock(t *testing.T, ledger *impl.ReputationLedger, block string, generation uint64, capacity int) impl.BlockView {
	t.Helper()
	view, err := ledger.Open(block, generation, capacity)
	if err != nil {
		t.Fatalf("Open(%q, %d, %d) failed: %v", block, generation, capacity, err)
	}
	return view
}

func attachEntry(t *testing.T, ledger *impl.ReputationLedger, block, address, category string, score int) impl.EntryView {
	t.Helper()
	entry, err := ledger.Attach(block, address, category, score)
	if err != nil {
		t.Fatalf("Attach(%q, %q, %q, %d) failed: %v", block, address, category, score, err)
	}
	return entry
}

func commitDebit(t *testing.T, ledger *impl.ReputationLedger, block string, generation, debit uint64, address string) impl.DebitView {
	t.Helper()
	committed, err := ledger.Commit(block, generation, debit, address)
	if err != nil {
		t.Fatalf("Commit(%q, %d, %d, %q) failed: %v", block, generation, debit, address, err)
	}
	return committed
}

// Construction and limits.

func TestNewLedgerStartsEmptyAndOpensBlock(t *testing.T) {
	ledger := newTestLedger()
	if got := len(ledger.Blocks()); got != 0 {
		t.Fatalf("len(Blocks()) = %d, want 0", got)
	}
	if got := ledger.Limits(); got != testLimits() {
		t.Fatalf("Limits() = %+v, want %+v", got, testLimits())
	}
	view := openBlock(t, ledger, "edge-apac", 1, 200)
	if view.ID != "edge-apac" || view.Generation != 1 || view.Capacity != 200 || view.Used != 0 || view.Entries != 0 || view.Debits != 0 || view.Retired {
		t.Fatalf("block view = %+v, want generation 1 with a capacity of 200", view)
	}
	if got := ledger.Generation("edge-apac"); got != 1 {
		t.Fatalf("Generation() = %d, want 1", got)
	}
	if stats := ledger.Stats(); stats.Blocks != 1 || stats.Entries != 0 || stats.Score != 0 || stats.Debits != 0 {
		t.Fatalf("stats = %+v, want one block without entries", stats)
	}
}

func TestApplyLimitsReplacesAndRejectsInvalid(t *testing.T) {
	ledger := newTestLedger()
	limits := impl.ReputationLimits{
		MaxBlocks:            2,
		MaxEntriesPerBlock:   2,
		MaxScorePerBlock:     60,
		MaxOutstandingDebits: 2,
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
	cases := []impl.ReputationLimits{
		{MaxBlocks: 0, MaxEntriesPerBlock: 2, MaxScorePerBlock: 60, MaxOutstandingDebits: 2, MaxTombstones: 2},
		{MaxBlocks: 2, MaxEntriesPerBlock: 0, MaxScorePerBlock: 60, MaxOutstandingDebits: 2, MaxTombstones: 2},
		{MaxBlocks: 2, MaxEntriesPerBlock: 2, MaxScorePerBlock: 0, MaxOutstandingDebits: 2, MaxTombstones: 2},
		{MaxBlocks: 2, MaxEntriesPerBlock: 2, MaxScorePerBlock: 60, MaxOutstandingDebits: 0, MaxTombstones: 2},
		{MaxBlocks: 2, MaxEntriesPerBlock: 2, MaxScorePerBlock: 60, MaxOutstandingDebits: 2, MaxTombstones: 0},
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

func TestOpenRegistersBlockGeneration(t *testing.T) {
	ledger := newTestLedger()
	view := openBlock(t, ledger, "edge-apac", 2, 300)
	if view.ID != "edge-apac" || view.Generation != 2 || view.Capacity != 300 || view.Used != 0 || view.Entries != 0 || view.Debits != 0 || view.Retired {
		t.Fatalf("block view = %+v, want generation 2 with a capacity of 300", view)
	}
	if stored, ok := ledger.Block("edge-apac"); !ok || stored.Capacity != 300 || stored.Generation != 2 {
		t.Fatalf("Block() = %+v/%v, want the registered block", stored, ok)
	}
	if ids := ledger.Blocks(); len(ids) != 1 || ids[0] != "edge-apac" {
		t.Fatalf("Blocks() = %+v, want [edge-apac]", ids)
	}
	if got := ledger.Remaining("edge-apac"); got != 300 {
		t.Fatalf("Remaining() = %d, want 300", got)
	}
}

func TestAttachRegistersReputationEntry(t *testing.T) {
	ledger := newTestLedger()
	openBlock(t, ledger, "edge-apac", 1, 200)
	entry := attachEntry(t, ledger, "edge-apac", "203.0.113.9", "scanner", 40)
	if entry.Block != "edge-apac" || entry.Address != "203.0.113.9" || entry.Category != "scanner" || entry.Score != 40 || entry.Generation != 1 || entry.Debited {
		t.Fatalf("entry = %+v, want a pending forty point reputation entry", entry)
	}
	if stored, ok := ledger.Entry("edge-apac", "203.0.113.9"); !ok || stored.Score != 40 || stored.Debited {
		t.Fatalf("Entry() = %+v/%v, want the registered entry", stored, ok)
	}
	if entries := ledger.Entries("edge-apac"); len(entries) != 1 || entries[0].Address != "203.0.113.9" {
		t.Fatalf("Entries() = %+v, want one reputation entry", entries)
	}
	if got := ledger.Remaining("edge-apac"); got != 160 {
		t.Fatalf("Remaining() = %d, want 160", got)
	}
	if stats := ledger.Stats(); stats.Entries != 1 || stats.Score != 40 {
		t.Fatalf("stats = %+v, want one entry holding forty score", stats)
	}
}

func TestCommitDebitsAndRollbackReturns(t *testing.T) {
	ledger := newTestLedger()
	openBlock(t, ledger, "edge-apac", 1, 300)
	attachEntry(t, ledger, "edge-apac", "203.0.113.9", "scanner", 40)
	committed := commitDebit(t, ledger, "edge-apac", 1, 9, "203.0.113.9")
	if committed.Block != "edge-apac" || committed.Debit != 9 || committed.Address != "203.0.113.9" || committed.Score != 40 || committed.Generation != 1 {
		t.Fatalf("debit = %+v, want debit 9 consuming forty score", committed)
	}
	if got := ledger.Outstanding("edge-apac"); got != 1 {
		t.Fatalf("Outstanding() = %d, want 1", got)
	}
	if entry, ok := ledger.Entry("edge-apac", "203.0.113.9"); !ok || !entry.Debited {
		t.Fatalf("Entry() = %+v/%v, want a debited entry", entry, ok)
	}
	if err := ledger.Rollback("edge-apac", 9); err != nil {
		t.Fatalf("Rollback failed: %v", err)
	}
	if entry, ok := ledger.Entry("edge-apac", "203.0.113.9"); !ok || entry.Debited {
		t.Fatalf("Entry() after rollback = %+v/%v, want a pending entry", entry, ok)
	}
	if got := ledger.Outstanding("edge-apac"); got != 0 {
		t.Fatalf("Outstanding() after rollback = %d, want 0", got)
	}
	if stats := ledger.Stats(); stats.RolledBack != 1 || stats.Debits != 0 || stats.Score != 40 {
		t.Fatalf("stats = %+v, want one rollback with the entry still holding forty score", stats)
	}
}

func TestEntriesListReturnsPendingState(t *testing.T) {
	ledger := newTestLedger()
	openBlock(t, ledger, "edge-apac", 1, 200)
	attachEntry(t, ledger, "edge-apac", "203.0.113.9", "scanner", 20)
	attachEntry(t, ledger, "edge-apac", "198.51.100.7", "spray", 15)
	entries := ledger.Entries("edge-apac")
	if len(entries) != 2 {
		t.Fatalf("len(Entries()) = %d, want 2", len(entries))
	}
	seen := make(map[string]int, len(entries))
	for _, entry := range entries {
		seen[entry.Address] = entry.Score
	}
	if seen["203.0.113.9"] != 20 || seen["198.51.100.7"] != 15 {
		t.Fatalf("Entries() = %+v, want both registered addresses", entries)
	}
	if got := ledger.Remaining("edge-apac"); got != 165 {
		t.Fatalf("Remaining() = %d, want 165", got)
	}
}

// Rejections.

func TestOpenRejectsStaleAndDuplicateGeneration(t *testing.T) {
	ledger := newTestLedger()
	openBlock(t, ledger, "edge-apac", 1, 100)
	if _, err := ledger.Open("edge-apac", 1, 100); !errors.Is(err, impl.ErrBlockExists) {
		t.Fatalf("duplicate generation error = %v, want ErrBlockExists", err)
	}
	if _, err := ledger.Open("edge-apac", 0, 100); !errors.Is(err, impl.ErrInvalidArgument) {
		t.Fatalf("zero generation error = %v, want ErrInvalidArgument", err)
	}
	next := openBlock(t, ledger, "edge-apac", 2, 120)
	if next.Generation != 2 || next.Capacity != 120 {
		t.Fatalf("next generation = %+v, want generation 2 with a capacity of 120", next)
	}
	if _, err := ledger.Open("edge-apac", 1, 100); !errors.Is(err, impl.ErrStaleGeneration) {
		t.Fatalf("stale generation error = %v, want ErrStaleGeneration", err)
	}
}

func TestAttachRejectsDuplicateAndZeroScore(t *testing.T) {
	ledger := newTestLedger()
	openBlock(t, ledger, "edge-apac", 1, 200)
	attachEntry(t, ledger, "edge-apac", "203.0.113.9", "scanner", 40)
	if _, err := ledger.Attach("edge-apac", "203.0.113.9", "spray", 10); !errors.Is(err, impl.ErrEntryExists) {
		t.Fatalf("duplicate entry error = %v, want ErrEntryExists", err)
	}
	if _, err := ledger.Attach("edge-apac", "203.0.113.10", "scanner", 0); !errors.Is(err, impl.ErrInvalidArgument) {
		t.Fatalf("zero score error = %v, want ErrInvalidArgument", err)
	}
	if _, err := ledger.Attach("edge-apac", "203.0.113.10", "", 10); !errors.Is(err, impl.ErrInvalidArgument) {
		t.Fatalf("empty category error = %v, want ErrInvalidArgument", err)
	}
	if _, err := ledger.Attach("edge-apac", "", "scanner", 10); !errors.Is(err, impl.ErrInvalidArgument) {
		t.Fatalf("empty address error = %v, want ErrInvalidArgument", err)
	}
	if _, err := ledger.Attach("edge-missing", "203.0.113.10", "scanner", 10); !errors.Is(err, impl.ErrBlockNotFound) {
		t.Fatalf("unknown block error = %v, want ErrBlockNotFound", err)
	}
	if got := len(ledger.Entries("edge-apac")); got != 1 {
		t.Fatalf("len(Entries()) after rejections = %d, want 1", got)
	}
}

func TestCommitRejectsDuplicateDebitAndDebitedEntry(t *testing.T) {
	ledger := newTestLedger()
	openBlock(t, ledger, "edge-apac", 1, 200)
	attachEntry(t, ledger, "edge-apac", "203.0.113.9", "scanner", 20)
	attachEntry(t, ledger, "edge-apac", "198.51.100.7", "spray", 20)
	if _, err := ledger.Commit("edge-apac", 2, 1, "203.0.113.9"); !errors.Is(err, impl.ErrStaleGeneration) {
		t.Fatalf("stale generation error = %v, want ErrStaleGeneration", err)
	}
	if _, err := ledger.Commit("edge-apac", 1, 1, "198.51.100.99"); !errors.Is(err, impl.ErrEntryNotFound) {
		t.Fatalf("unknown entry error = %v, want ErrEntryNotFound", err)
	}
	commitDebit(t, ledger, "edge-apac", 1, 1, "203.0.113.9")
	if _, err := ledger.Commit("edge-apac", 1, 1, "198.51.100.7"); !errors.Is(err, impl.ErrDebitExists) {
		t.Fatalf("duplicate debit error = %v, want ErrDebitExists", err)
	}
	if _, err := ledger.Commit("edge-apac", 1, 2, "203.0.113.9"); !errors.Is(err, impl.ErrEntryDebited) {
		t.Fatalf("repeated entry error = %v, want ErrEntryDebited", err)
	}
	if got := ledger.Outstanding("edge-apac"); got != 1 {
		t.Fatalf("Outstanding() after rejections = %d, want 1", got)
	}
	if stats := ledger.Stats(); stats.Rejected == 0 || stats.Debits != 1 {
		t.Fatalf("stats = %+v, want one debit and recorded rejections", stats)
	}
}

func TestRollbackRejectsUnknownDebitAndRepeatedReturn(t *testing.T) {
	ledger := newTestLedger()
	openBlock(t, ledger, "edge-apac", 1, 200)
	attachEntry(t, ledger, "edge-apac", "203.0.113.9", "scanner", 20)
	commitDebit(t, ledger, "edge-apac", 1, 4, "203.0.113.9")
	if err := ledger.Rollback("edge-apac", 5); !errors.Is(err, impl.ErrDebitNotFound) {
		t.Fatalf("unknown debit rollback error = %v, want ErrDebitNotFound", err)
	}
	if err := ledger.Rollback("edge-apac", 4); err != nil {
		t.Fatalf("Rollback failed: %v", err)
	}
	if err := ledger.Rollback("edge-apac", 4); !errors.Is(err, impl.ErrDebitNotFound) {
		t.Fatalf("repeated rollback error = %v, want ErrDebitNotFound", err)
	}
	if got := ledger.Outstanding("edge-apac"); got != 0 {
		t.Fatalf("Outstanding() = %d, want 0", got)
	}
	if stats := ledger.Stats(); stats.RolledBack != 1 || stats.Score != 20 {
		t.Fatalf("stats = %+v, want one rollback with twenty score retained", stats)
	}
}

// Quotas.

func TestBlockQuotaRejectsExtraBlock(t *testing.T) {
	limits := testLimits()
	limits.MaxBlocks = 2
	ledger := impl.NewReputationLedger(limits)
	openBlock(t, ledger, "edge-a", 1, 50)
	openBlock(t, ledger, "edge-b", 1, 50)
	if _, err := ledger.Open("edge-c", 1, 50); !errors.Is(err, impl.ErrBlockCap) {
		t.Fatalf("block over capacity error = %v, want ErrBlockCap", err)
	}
	if err := ledger.Retire("edge-a"); err != nil {
		t.Fatalf("Retire failed: %v", err)
	}
	openBlock(t, ledger, "edge-c", 1, 50)
	if got := len(ledger.Blocks()); got != 2 {
		t.Fatalf("len(Blocks()) = %d, want 2 active blocks", got)
	}
}

func TestEntryAndScoreQuotaRejectsExtra(t *testing.T) {
	limits := testLimits()
	limits.MaxEntriesPerBlock = 2
	limits.MaxScorePerBlock = 25
	ledger := impl.NewReputationLedger(limits)
	openBlock(t, ledger, "edge-apac", 1, 100)
	attachEntry(t, ledger, "edge-apac", "203.0.113.9", "scanner", 10)
	attachEntry(t, ledger, "edge-apac", "198.51.100.7", "spray", 10)
	if _, err := ledger.Attach("edge-apac", "192.0.2.5", "brute", 5); !errors.Is(err, impl.ErrEntryCap) {
		t.Fatalf("entry over capacity error = %v, want ErrEntryCap", err)
	}
	openBlock(t, ledger, "edge-audit", 1, 100)
	attachEntry(t, ledger, "edge-audit", "203.0.113.77", "scanner", 15)
	if _, err := ledger.Attach("edge-audit", "203.0.113.78", "scanner", 11); !errors.Is(err, impl.ErrScoreExhausted) {
		t.Fatalf("score quota error = %v, want ErrScoreExhausted", err)
	}
	if got := len(ledger.Entries("edge-apac")); got != 2 {
		t.Fatalf("len(Entries()) = %d, want 2", got)
	}
}

func TestOutstandingDebitQuotaRejectsExtra(t *testing.T) {
	limits := testLimits()
	limits.MaxEntriesPerBlock = 4
	limits.MaxOutstandingDebits = 1
	ledger := impl.NewReputationLedger(limits)
	openBlock(t, ledger, "edge-apac", 1, 100)
	attachEntry(t, ledger, "edge-apac", "203.0.113.9", "scanner", 10)
	attachEntry(t, ledger, "edge-apac", "198.51.100.7", "spray", 10)
	commitDebit(t, ledger, "edge-apac", 1, 1, "203.0.113.9")
	if _, err := ledger.Commit("edge-apac", 1, 2, "198.51.100.7"); !errors.Is(err, impl.ErrDebitCap) {
		t.Fatalf("debit over capacity error = %v, want ErrDebitCap", err)
	}
	if err := ledger.Rollback("edge-apac", 1); err != nil {
		t.Fatalf("Rollback failed: %v", err)
	}
	commitDebit(t, ledger, "edge-apac", 1, 2, "198.51.100.7")
	if got := ledger.Outstanding("edge-apac"); got != 1 {
		t.Fatalf("Outstanding() = %d, want 1", got)
	}
}

// Generations and tombstones.

func TestOpenNextGenerationClearsEntriesAndDebits(t *testing.T) {
	ledger := newTestLedger()
	openBlock(t, ledger, "edge-apac", 1, 200)
	attachEntry(t, ledger, "edge-apac", "203.0.113.9", "scanner", 30)
	commitDebit(t, ledger, "edge-apac", 1, 1, "203.0.113.9")
	next := openBlock(t, ledger, "edge-apac", 2, 120)
	if next.Generation != 2 || next.Capacity != 120 || next.Used != 0 || next.Entries != 0 || next.Debits != 0 {
		t.Fatalf("block view = %+v, want a clean generation 2 with a capacity of 120", next)
	}
	if _, ok := ledger.Entry("edge-apac", "203.0.113.9"); ok {
		t.Fatalf("Entry() still reports an entry of the old generation")
	}
	if got := ledger.Outstanding("edge-apac"); got != 0 {
		t.Fatalf("Outstanding() after the switch = %d, want 0", got)
	}
	if _, err := ledger.Commit("edge-apac", 1, 2, "203.0.113.10"); !errors.Is(err, impl.ErrStaleGeneration) {
		t.Fatalf("commit on the old generation error = %v, want ErrStaleGeneration", err)
	}
	attachEntry(t, ledger, "edge-apac", "203.0.113.10", "spray", 20)
	if got := ledger.Remaining("edge-apac"); got != 100 {
		t.Fatalf("Remaining() = %d, want 100", got)
	}
}

func TestRetireWritesTombstoneAndPrunes(t *testing.T) {
	ledger := newTestLedger()
	if err := ledger.Retire("edge-missing"); !errors.Is(err, impl.ErrBlockNotFound) {
		t.Fatalf("unknown retire error = %v, want ErrBlockNotFound", err)
	}
	openBlock(t, ledger, "edge-apac", 1, 200)
	attachEntry(t, ledger, "edge-apac", "203.0.113.9", "scanner", 30)
	commitDebit(t, ledger, "edge-apac", 1, 1, "203.0.113.9")
	if err := ledger.Retire("edge-apac"); !errors.Is(err, impl.ErrBlockBusy) {
		t.Fatalf("retire with an outstanding debit error = %v, want ErrBlockBusy", err)
	}
	if err := ledger.Rollback("edge-apac", 1); err != nil {
		t.Fatalf("Rollback failed: %v", err)
	}
	if err := ledger.Retire("edge-apac"); err != nil {
		t.Fatalf("Retire failed: %v", err)
	}
	if !ledger.Retired("edge-apac") {
		t.Fatalf("Retired() = false, want true")
	}
	if view, ok := ledger.Block("edge-apac"); !ok || !view.Retired || view.Used != 0 || view.Entries != 0 || view.Debits != 0 {
		t.Fatalf("Block() = %+v/%v, want a clean retired block", view, ok)
	}
	var tombstone impl.BlockTombstone
	found := false
	for _, record := range ledger.Tombstones() {
		if record.Block == "edge-apac" {
			tombstone, found = record, true
		}
	}
	if !found || tombstone.Generation != 1 || tombstone.Entries != 1 || tombstone.Score != 30 || tombstone.Debits != 1 {
		t.Fatalf("Tombstones() = %+v, want one tombstone holding the purged entry", ledger.Tombstones())
	}
	if _, err := ledger.Attach("edge-apac", "203.0.113.10", "spray", 10); !errors.Is(err, impl.ErrBlockRetired) {
		t.Fatalf("attach after retire error = %v, want ErrBlockRetired", err)
	}
	if err := ledger.Retire("edge-apac"); !errors.Is(err, impl.ErrBlockRetired) {
		t.Fatalf("repeated retire error = %v, want ErrBlockRetired", err)
	}
	for _, block := range []string{"edge-b", "edge-c"} {
		openBlock(t, ledger, block, 1, 20)
		if err := ledger.Retire(block); err != nil {
			t.Fatalf("Retire(%q) failed: %v", block, err)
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
		if record.Block == "edge-apac" {
			t.Fatalf("Tombstones() still reports the pruned block")
		}
	}
}

// Export and load.

func TestExportLoadRoundTripRestoresLedger(t *testing.T) {
	ledger := newTestLedger()
	openBlock(t, ledger, "edge-apac", 1, 300)
	attachEntry(t, ledger, "edge-apac", "203.0.113.9", "scanner", 40)
	commitDebit(t, ledger, "edge-apac", 1, 1, "203.0.113.9")
	openBlock(t, ledger, "edge-emea", 1, 100)
	attachEntry(t, ledger, "edge-emea", "198.51.100.7", "spray", 10)
	if err := ledger.Retire("edge-emea"); err != nil {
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
	restored := impl.NewReputationLedger(testLimits())
	if err := restored.LoadLedger(snapshot); err != nil {
		t.Fatalf("LoadLedger failed: %v", err)
	}
	if got := restored.Limits(); got != testLimits() {
		t.Fatalf("restored Limits() = %+v, want %+v", got, testLimits())
	}
	view, ok := restored.Block("edge-apac")
	if !ok || view.Generation != 1 || view.Capacity != 300 || view.Used != 40 || view.Entries != 1 || view.Debits != 1 {
		t.Fatalf("restored Block() = %+v/%v, want one debited entry holding forty score", view, ok)
	}
	if entry, ok := restored.Entry("edge-apac", "203.0.113.9"); !ok || !entry.Debited || entry.Score != 40 {
		t.Fatalf("restored Entry() = %+v/%v, want the debited entry", entry, ok)
	}
	if got := restored.Outstanding("edge-apac"); got != 1 {
		t.Fatalf("restored Outstanding() = %d, want 1", got)
	}
	if got := restored.Remaining("edge-apac"); got != 260 {
		t.Fatalf("restored Remaining() = %d, want 260", got)
	}
	if tombstones := restored.Tombstones(); len(tombstones) != 1 || tombstones[0].Block != "edge-emea" || tombstones[0].Entries != 1 || tombstones[0].Score != 10 {
		t.Fatalf("restored Tombstones() = %+v, want the retired block tombstone", tombstones)
	}
	if stats := restored.Stats(); stats.Blocks != 1 || stats.Retired != 1 || stats.Entries != 1 || stats.Score != 40 || stats.Debits != 1 || stats.Tombstones != 1 {
		t.Fatalf("restored stats = %+v, want one active block and one tombstone", stats)
	}
}

func TestLoadLedgerRejectsMalformedAndKeepsState(t *testing.T) {
	ledger := newTestLedger()
	openBlock(t, ledger, "edge-apac", 1, 100)
	attachEntry(t, ledger, "edge-apac", "203.0.113.9", "scanner", 25)
	commitDebit(t, ledger, "edge-apac", 1, 1, "203.0.113.9")
	if err := ledger.LoadLedger(impl.ReputationSnapshot{}); !errors.Is(err, impl.ErrBadSnapshot) {
		t.Fatalf("empty snapshot error = %v, want ErrBadSnapshot", err)
	}
	if got := ledger.Remaining("edge-apac"); got != 75 {
		t.Fatalf("Remaining() after rejected load = %d, want 75", got)
	}
	if entry, ok := ledger.Entry("edge-apac", "203.0.113.9"); !ok || !entry.Debited {
		t.Fatalf("Entry() after rejected load = %+v/%v, want the debited entry", entry, ok)
	}
	if got := ledger.Outstanding("edge-apac"); got != 1 {
		t.Fatalf("Outstanding() after rejected load = %d, want 1", got)
	}
	if got := len(ledger.Blocks()); got != 1 {
		t.Fatalf("len(Blocks()) after rejected load = %d, want 1", got)
	}
}

// Concurrency.

func TestConcurrentAttachDifferentAddresses(t *testing.T) {
	limits := testLimits()
	limits.MaxEntriesPerBlock = 8
	limits.MaxScorePerBlock = 1000
	ledger := impl.NewReputationLedger(limits)
	openBlock(t, ledger, "edge-apac", 1, 800)
	const workers = 8
	var wg sync.WaitGroup
	errs := make([]error, workers)
	wg.Add(workers)
	for i := 0; i < workers; i++ {
		go func(i int) {
			defer wg.Done()
			_, errs[i] = ledger.Attach("edge-apac", addressID(i), "scanner", 10)
		}(i)
	}
	wg.Wait()
	for i, err := range errs {
		if err != nil {
			t.Fatalf("entry %d attach failed: %v", i, err)
		}
	}
	if got := len(ledger.Entries("edge-apac")); got != workers {
		t.Fatalf("len(Entries()) = %d, want %d", got, workers)
	}
	if got := ledger.Remaining("edge-apac"); got != 800-workers*10 {
		t.Fatalf("Remaining() = %d, want %d", got, 800-workers*10)
	}
	if stats := ledger.Stats(); stats.Entries != workers || stats.Rejected != 0 {
		t.Fatalf("stats = %+v, want %d registered entries", stats, workers)
	}
}

func addressID(i int) string {
	return "198.51.100." + string(rune('a'+i))
}
