package task

import (
	"errors"
	"sync"
	"testing"

	impl "gsb/batch70-go-game-trade-settlement-ledger"
)

func testTradeLimits() impl.TradeLimits {
	return impl.TradeLimits{
		MaxAccounts:          12,
		MaxTrades:            24,
		MaxAmount:            100,
		MaxPendingPerAccount: 4,
		MaxEntriesPerAccount: 8,
		MaxTombstones:        6,
	}
}

func newTestLedger() *impl.TradeLedger {
	return impl.NewTradeLedger(testTradeLimits())
}

func openAccount(t *testing.T, l *impl.TradeLedger, id string, generation uint64, opening int) impl.AccountView {
	t.Helper()
	view, err := l.Open(id, generation, opening)
	if err != nil {
		t.Fatalf("Open(%q, %d, %d) failed: %v", id, generation, opening, err)
	}
	return view
}

func attachTrade(t *testing.T, l *impl.TradeLedger, tradeID, payer, payee string, amount int) impl.TradeView {
	t.Helper()
	view, err := l.Attach(tradeID, payer, payee, amount)
	if err != nil {
		t.Fatalf("Attach(%q, %q, %q, %d) failed: %v", tradeID, payer, payee, amount, err)
	}
	return view
}

func commitTrade(t *testing.T, l *impl.TradeLedger, tradeID string) impl.TradeView {
	t.Helper()
	view, err := l.Commit(tradeID)
	if err != nil {
		t.Fatalf("Commit(%q) failed: %v", tradeID, err)
	}
	return view
}

// Construction and limits.

func TestNewLedgerStartsEmptyAndOpensAccount(t *testing.T) {
	l := newTestLedger()
	if got := len(l.AccountIDs()); got != 0 {
		t.Fatalf("len(AccountIDs()) = %d, want 0", got)
	}
	if got := l.EntryTotal(); got != 0 {
		t.Fatalf("EntryTotal() = %d, want 0", got)
	}
	if got := l.Limits(); got != testTradeLimits() {
		t.Fatalf("Limits() = %+v, want %+v", got, testTradeLimits())
	}
	view := openAccount(t, l, "acct-a", 1, 40)
	if view.ID != "acct-a" || view.Generation != 1 || view.Opening != 40 || view.Balance != 40 || view.Entries != 0 || view.Pending != 0 {
		t.Fatalf("account view = %+v, want an opening balance of 40", view)
	}
	if stored, ok := l.Account("acct-a"); !ok || stored.Balance != 40 {
		t.Fatalf("Account() = %+v/%v, want the registered account", stored, ok)
	}
	if got := l.Balance("acct-a"); got != 40 {
		t.Fatalf("Balance() = %d, want 40", got)
	}
	if got := l.Generation("acct-a"); got != 1 {
		t.Fatalf("Generation() = %d, want 1", got)
	}
	if stats := l.Stats(); stats.Accounts != 1 || stats.Trades != 0 || stats.Entries != 0 {
		t.Fatalf("stats = %+v, want one account without trades", stats)
	}
}

func TestApplyLimitsReplacesAndRejectsInvalid(t *testing.T) {
	l := newTestLedger()
	limits := impl.TradeLimits{
		MaxAccounts:          16,
		MaxTrades:            32,
		MaxAmount:            200,
		MaxPendingPerAccount: 6,
		MaxEntriesPerAccount: 10,
		MaxTombstones:        8,
	}
	if err := l.ApplyLimits(limits); err != nil {
		t.Fatalf("ApplyLimits failed: %v", err)
	}
	if got := l.Limits(); got != limits {
		t.Fatalf("Limits() = %+v, want %+v", got, limits)
	}
	cases := []impl.TradeLimits{
		{MaxAccounts: 0, MaxTrades: limits.MaxTrades, MaxAmount: limits.MaxAmount, MaxPendingPerAccount: limits.MaxPendingPerAccount, MaxEntriesPerAccount: limits.MaxEntriesPerAccount, MaxTombstones: limits.MaxTombstones},
		{MaxAccounts: 2, MaxTrades: 0, MaxAmount: limits.MaxAmount, MaxPendingPerAccount: limits.MaxPendingPerAccount, MaxEntriesPerAccount: limits.MaxEntriesPerAccount, MaxTombstones: limits.MaxTombstones},
		{MaxAccounts: 2, MaxTrades: 2, MaxAmount: 0, MaxPendingPerAccount: limits.MaxPendingPerAccount, MaxEntriesPerAccount: limits.MaxEntriesPerAccount, MaxTombstones: limits.MaxTombstones},
		{MaxAccounts: 2, MaxTrades: 2, MaxAmount: 4, MaxPendingPerAccount: 0, MaxEntriesPerAccount: limits.MaxEntriesPerAccount, MaxTombstones: limits.MaxTombstones},
		{MaxAccounts: 2, MaxTrades: 2, MaxAmount: 4, MaxPendingPerAccount: 2, MaxEntriesPerAccount: 0, MaxTombstones: limits.MaxTombstones},
		{MaxAccounts: 2, MaxTrades: 2, MaxAmount: 4, MaxPendingPerAccount: 2, MaxEntriesPerAccount: 2, MaxTombstones: 0},
	}
	for i, invalid := range cases {
		if err := l.ApplyLimits(invalid); !errors.Is(err, impl.ErrInvalidArgument) {
			t.Fatalf("case %d: ApplyLimits error = %v, want ErrInvalidArgument", i, err)
		}
	}
	if got := l.Limits(); got != limits {
		t.Fatalf("Limits() = %+v, want the applied bounds to survive rejected replacements", got)
	}
}

// Main lifecycle.

func TestOpenRejectsDuplicateStaleAndRetired(t *testing.T) {
	l := newTestLedger()
	if _, err := l.Open("", 1, 0); !errors.Is(err, impl.ErrInvalidArgument) {
		t.Fatalf("empty identifier error = %v, want ErrInvalidArgument", err)
	}
	if _, err := l.Open("acct-a", 0, 0); !errors.Is(err, impl.ErrInvalidArgument) {
		t.Fatalf("zero generation error = %v, want ErrInvalidArgument", err)
	}
	if _, err := l.Open("acct-a", 1, -1); !errors.Is(err, impl.ErrInvalidArgument) {
		t.Fatalf("negative opening error = %v, want ErrInvalidArgument", err)
	}
	openAccount(t, l, "acct-a", 2, 0)
	if _, err := l.Open("acct-a", 2, 0); !errors.Is(err, impl.ErrAccountExists) {
		t.Fatalf("duplicate account error = %v, want ErrAccountExists", err)
	}
	if _, err := l.Open("acct-a", 1, 0); !errors.Is(err, impl.ErrStaleGeneration) {
		t.Fatalf("stale generation error = %v, want ErrStaleGeneration", err)
	}
	if err := l.Retire("acct-a"); err != nil {
		t.Fatalf("Retire failed: %v", err)
	}
	if _, err := l.Open("acct-a", 3, 0); !errors.Is(err, impl.ErrAccountExists) {
		t.Fatalf("reopen retired identifier error = %v, want ErrAccountExists", err)
	}
	if stats := l.Stats(); stats.Rejected < 4 {
		t.Fatalf("stats = %+v, want at least four rejections", stats)
	}
}

func TestRebuildRecomputesAccountLedger(t *testing.T) {
	l := newTestLedger()
	openAccount(t, l, "acct-a", 1, 100)
	openAccount(t, l, "acct-b", 1, 0)
	openAccount(t, l, "acct-c", 1, 50)
	attachTrade(t, l, "trade-1", "acct-a", "acct-b", 30)
	commitTrade(t, l, "trade-1")
	view, err := l.Rebuild("acct-a")
	if err != nil {
		t.Fatalf("Rebuild failed: %v", err)
	}
	if view.Generation != 2 || view.Balance != 70 || view.Entries != 1 {
		t.Fatalf("account after rebuild = %+v, want balance 70 in generation 2", view)
	}
	rebuilt, err := l.Rebuild("acct-b")
	if err != nil {
		t.Fatalf("Rebuild(acct-b) failed: %v", err)
	}
	if rebuilt.Generation != 2 || rebuilt.Balance != 30 {
		t.Fatalf("account b after rebuild = %+v, want balance 30 in generation 2", rebuilt)
	}
	attachTrade(t, l, "trade-2", "acct-b", "acct-a", 10)
	if _, err := l.Rebuild("acct-a"); !errors.Is(err, impl.ErrAccountBusy) {
		t.Fatalf("rebuild with a pending trade error = %v, want ErrAccountBusy", err)
	}
	if _, err := l.Rollback("trade-2"); err != nil {
		t.Fatalf("Rollback failed: %v", err)
	}
	if _, err := l.Rebuild("acct-missing"); !errors.Is(err, impl.ErrAccountNotFound) {
		t.Fatalf("unknown account rebuild error = %v, want ErrAccountNotFound", err)
	}
	openAccount(t, l, "acct-d", 1, 0)
	if err := l.Retire("acct-d"); err != nil {
		t.Fatalf("Retire failed: %v", err)
	}
	if _, err := l.Rebuild("acct-d"); !errors.Is(err, impl.ErrAccountRetired) {
		t.Fatalf("retired account rebuild error = %v, want ErrAccountRetired", err)
	}
	if stats := l.Stats(); stats.Rebuilt != 2 {
		t.Fatalf("stats = %+v, want two rebuilds", stats)
	}
}

func TestAttachRegistersPendingTrade(t *testing.T) {
	l := newTestLedger()
	openAccount(t, l, "acct-a", 1, 50)
	openAccount(t, l, "acct-b", 1, 0)
	view := attachTrade(t, l, "trade-1", "acct-a", "acct-b", 20)
	if view.ID != "trade-1" || view.Payer != "acct-a" || view.Payee != "acct-b" || view.Amount != 20 || view.Posted || view.Reversed {
		t.Fatalf("trade view = %+v, want a pending trade of 20", view)
	}
	if stored, ok := l.Trade("trade-1"); !ok || stored.Amount != 20 {
		t.Fatalf("Trade() = %+v/%v, want the registered trade", stored, ok)
	}
	if ids := l.TradeIDs(); len(ids) != 1 || ids[0] != "trade-1" {
		t.Fatalf("TradeIDs() = %v, want [trade-1]", ids)
	}
	if pending := l.Pending(); len(pending) != 1 || pending[0] != "trade-1" {
		t.Fatalf("Pending() = %v, want [trade-1]", pending)
	}
	if got := l.Balance("acct-a"); got != 50 {
		t.Fatalf("Balance(acct-a) = %d, want 50 before the posting", got)
	}
	if got := l.Balance("acct-b"); got != 0 {
		t.Fatalf("Balance(acct-b) = %d, want 0 before the posting", got)
	}
	if got := l.EntryTotal(); got != 0 {
		t.Fatalf("EntryTotal() = %d, want 0 before the posting", got)
	}
	if view, ok := l.Account("acct-a"); !ok || view.Pending != 1 {
		t.Fatalf("Account(acct-a) = %+v/%v, want one pending trade", view, ok)
	}
	if stats := l.Stats(); stats.Trades != 1 || stats.Posted != 0 || stats.Entries != 0 {
		t.Fatalf("stats = %+v, want one pending trade", stats)
	}
}

func TestCommitPostsDoubleEntry(t *testing.T) {
	l := newTestLedger()
	openAccount(t, l, "acct-a", 1, 100)
	openAccount(t, l, "acct-b", 1, 10)
	attachTrade(t, l, "trade-1", "acct-a", "acct-b", 30)
	view := commitTrade(t, l, "trade-1")
	if !view.Posted || view.Reversed {
		t.Fatalf("trade after commit = %+v, want a posted trade", view)
	}
	if got := l.Balance("acct-a"); got != 70 {
		t.Fatalf("Balance(acct-a) = %d, want 70", got)
	}
	if got := l.Balance("acct-b"); got != 40 {
		t.Fatalf("Balance(acct-b) = %d, want 40", got)
	}
	debits := l.Entries("acct-a")
	if len(debits) != 1 || debits[0].Trade != "trade-1" || debits[0].Side != "debit" || debits[0].Amount != 30 || debits[0].Generation != 1 || debits[0].Seq == 0 {
		t.Fatalf("Entries(acct-a) = %+v, want one debit entry", debits)
	}
	credits := l.Entries("acct-b")
	if len(credits) != 1 || credits[0].Side != "credit" || credits[0].Amount != 30 {
		t.Fatalf("Entries(acct-b) = %+v, want one credit entry", credits)
	}
	if got := l.EntryCount("acct-a"); got != 1 {
		t.Fatalf("EntryCount() = %d, want 1", got)
	}
	if got := l.EntryTotal(); got != 2 {
		t.Fatalf("EntryTotal() = %d, want 2", got)
	}
	if pending := l.Pending(); len(pending) != 0 {
		t.Fatalf("Pending() = %v, want none after the posting", pending)
	}
	if stats := l.Stats(); stats.Posted != 1 || stats.Entries != 2 {
		t.Fatalf("stats = %+v, want one posting with two entries", stats)
	}
	if _, err := l.Commit("trade-1"); !errors.Is(err, impl.ErrTradePosted) {
		t.Fatalf("second commit error = %v, want ErrTradePosted", err)
	}
	if got := l.Balance("acct-a"); got != 70 {
		t.Fatalf("Balance(acct-a) after the rejected commit = %d, want 70", got)
	}
}

func TestCommitRejectsInsufficientFunds(t *testing.T) {
	l := newTestLedger()
	openAccount(t, l, "acct-a", 1, 10)
	openAccount(t, l, "acct-b", 1, 0)
	attachTrade(t, l, "trade-1", "acct-a", "acct-b", 25)
	if _, err := l.Commit("trade-1"); !errors.Is(err, impl.ErrInsufficientFunds) {
		t.Fatalf("overdraft commit error = %v, want ErrInsufficientFunds", err)
	}
	if got := l.Balance("acct-a"); got != 10 {
		t.Fatalf("Balance(acct-a) = %d, want 10 after the rejected commit", got)
	}
	if got := l.Balance("acct-b"); got != 0 {
		t.Fatalf("Balance(acct-b) = %d, want 0 after the rejected commit", got)
	}
	if pending := l.Pending(); len(pending) != 1 || pending[0] != "trade-1" {
		t.Fatalf("Pending() = %v, want the trade to stay pending", pending)
	}
	if got := l.EntryTotal(); got != 0 {
		t.Fatalf("EntryTotal() = %d, want 0 after the rejected commit", got)
	}
	if _, err := l.Rollback("trade-1"); err != nil {
		t.Fatalf("Rollback failed: %v", err)
	}
	if stats := l.Stats(); stats.Posted != 0 || stats.Rejected < 1 {
		t.Fatalf("stats = %+v, want no posting and at least one rejection", stats)
	}
}

func TestRollbackCancelsPendingTrade(t *testing.T) {
	l := newTestLedger()
	openAccount(t, l, "acct-a", 1, 20)
	openAccount(t, l, "acct-b", 1, 0)
	attachTrade(t, l, "trade-1", "acct-a", "acct-b", 20)
	view, err := l.Rollback("trade-1")
	if err != nil {
		t.Fatalf("Rollback failed: %v", err)
	}
	if view.Posted || !view.Reversed {
		t.Fatalf("trade after cancel = %+v, want a reversed pending trade", view)
	}
	if pending := l.Pending(); len(pending) != 0 {
		t.Fatalf("Pending() = %v, want none after the cancel", pending)
	}
	if got := l.EntryTotal(); got != 0 {
		t.Fatalf("EntryTotal() = %d, want 0 after a cancelled trade", got)
	}
	if got := l.Balance("acct-a"); got != 20 {
		t.Fatalf("Balance(acct-a) = %d, want 20", got)
	}
	if _, err := l.Commit("trade-1"); !errors.Is(err, impl.ErrTradeReversed) {
		t.Fatalf("commit after cancel error = %v, want ErrTradeReversed", err)
	}
	if _, err := l.Rollback("trade-1"); !errors.Is(err, impl.ErrTradeReversed) {
		t.Fatalf("second cancel error = %v, want ErrTradeReversed", err)
	}
	if stats := l.Stats(); stats.Reversed != 1 || stats.Posted != 0 {
		t.Fatalf("stats = %+v, want one reversal and no posting", stats)
	}
}

func TestRollbackReversesPostedTrade(t *testing.T) {
	l := newTestLedger()
	openAccount(t, l, "acct-a", 1, 100)
	openAccount(t, l, "acct-b", 1, 0)
	attachTrade(t, l, "trade-1", "acct-a", "acct-b", 30)
	commitTrade(t, l, "trade-1")
	view, err := l.Rollback("trade-1")
	if err != nil {
		t.Fatalf("Rollback failed: %v", err)
	}
	if !view.Posted || !view.Reversed {
		t.Fatalf("trade after reversal = %+v, want a posted and reversed trade", view)
	}
	if got := l.Balance("acct-a"); got != 100 {
		t.Fatalf("Balance(acct-a) = %d, want the opening balance restored", got)
	}
	if got := l.Balance("acct-b"); got != 0 {
		t.Fatalf("Balance(acct-b) = %d, want 0 after the reversal", got)
	}
	entries := l.Entries("acct-a")
	if len(entries) != 2 || entries[0].Side != "debit" || entries[1].Side != "credit" {
		t.Fatalf("Entries(acct-a) = %+v, want a debit then a credit", entries)
	}
	if got := l.EntryTotal(); got != 4 {
		t.Fatalf("EntryTotal() = %d, want 4 after the reversal", got)
	}
	if _, err := l.Rollback("trade-1"); !errors.Is(err, impl.ErrTradeReversed) {
		t.Fatalf("second reversal error = %v, want ErrTradeReversed", err)
	}
	if _, err := l.Rollback("trade-missing"); !errors.Is(err, impl.ErrTradeNotFound) {
		t.Fatalf("unknown trade error = %v, want ErrTradeNotFound", err)
	}
	if _, err := l.Commit("trade-1"); !errors.Is(err, impl.ErrTradeReversed) {
		t.Fatalf("commit after reversal error = %v, want ErrTradeReversed", err)
	}
	if stats := l.Stats(); stats.Posted != 1 || stats.Reversed != 1 || stats.Entries != 4 {
		t.Fatalf("stats = %+v, want one posting and one reversal with four entries", stats)
	}
}

// Rejections.

func TestAttachRejectsBadPartiesAndAmounts(t *testing.T) {
	l := newTestLedger()
	openAccount(t, l, "acct-a", 1, 0)
	openAccount(t, l, "acct-b", 1, 0)
	if _, err := l.Attach("", "acct-a", "acct-b", 1); !errors.Is(err, impl.ErrInvalidArgument) {
		t.Fatalf("empty trade identifier error = %v, want ErrInvalidArgument", err)
	}
	if _, err := l.Attach("trade-1", "", "acct-b", 1); !errors.Is(err, impl.ErrInvalidArgument) {
		t.Fatalf("empty payer error = %v, want ErrInvalidArgument", err)
	}
	if _, err := l.Attach("trade-1", "acct-a", "", 1); !errors.Is(err, impl.ErrInvalidArgument) {
		t.Fatalf("empty payee error = %v, want ErrInvalidArgument", err)
	}
	for _, amount := range []int{0, -1, 101} {
		if _, err := l.Attach("trade-1", "acct-a", "acct-b", amount); !errors.Is(err, impl.ErrInvalidArgument) {
			t.Fatalf("amount %d error = %v, want ErrInvalidArgument", amount, err)
		}
	}
	if _, err := l.Attach("trade-1", "acct-a", "acct-a", 5); !errors.Is(err, impl.ErrSelfTrade) {
		t.Fatalf("self trade error = %v, want ErrSelfTrade", err)
	}
	if _, err := l.Attach("trade-1", "acct-missing", "acct-b", 5); !errors.Is(err, impl.ErrAccountNotFound) {
		t.Fatalf("unknown payer error = %v, want ErrAccountNotFound", err)
	}
	openAccount(t, l, "acct-c", 1, 0)
	if err := l.Retire("acct-c"); err != nil {
		t.Fatalf("Retire failed: %v", err)
	}
	if _, err := l.Attach("trade-2", "acct-a", "acct-c", 5); !errors.Is(err, impl.ErrAccountRetired) {
		t.Fatalf("retired payee error = %v, want ErrAccountRetired", err)
	}
	if ids := l.TradeIDs(); len(ids) != 0 {
		t.Fatalf("TradeIDs() = %v, want no registered trades", ids)
	}
	if stats := l.Stats(); stats.Rejected < 8 {
		t.Fatalf("stats = %+v, want at least eight rejections", stats)
	}
}

// Quotas.

func TestAccountAndPendingCaps(t *testing.T) {
	limits := testTradeLimits()
	limits.MaxAccounts = 2
	limits.MaxPendingPerAccount = 2
	l := impl.NewTradeLedger(limits)
	openAccount(t, l, "acct-a", 1, 100)
	openAccount(t, l, "acct-b", 1, 0)
	if _, err := l.Open("acct-c", 1, 0); !errors.Is(err, impl.ErrAccountCap) {
		t.Fatalf("account over capacity error = %v, want ErrAccountCap", err)
	}
	if err := l.Retire("acct-b"); err != nil {
		t.Fatalf("Retire failed: %v", err)
	}
	openAccount(t, l, "acct-c", 1, 0)
	attachTrade(t, l, "trade-1", "acct-a", "acct-c", 5)
	attachTrade(t, l, "trade-2", "acct-a", "acct-c", 5)
	if _, err := l.Attach("trade-3", "acct-a", "acct-c", 5); !errors.Is(err, impl.ErrPendingCap) {
		t.Fatalf("pending over capacity error = %v, want ErrPendingCap", err)
	}
	if view, ok := l.Account("acct-a"); !ok || view.Pending != 2 {
		t.Fatalf("Account(acct-a) = %+v/%v, want two pending trades", view, ok)
	}
	commitTrade(t, l, "trade-1")
	attachTrade(t, l, "trade-3", "acct-a", "acct-c", 5)
	if ids := l.AccountIDs(); len(ids) != 2 || ids[0] != "acct-a" || ids[1] != "acct-c" {
		t.Fatalf("AccountIDs() = %v, want acct-a then acct-c", ids)
	}
	if stats := l.Stats(); stats.Accounts != 3 || stats.Retired != 1 {
		t.Fatalf("stats = %+v, want three accounts with one retired", stats)
	}
}

func TestEntryCapPerAccount(t *testing.T) {
	limits := testTradeLimits()
	limits.MaxEntriesPerAccount = 1
	l := impl.NewTradeLedger(limits)
	openAccount(t, l, "acct-a", 1, 100)
	openAccount(t, l, "acct-b", 1, 0)
	attachTrade(t, l, "trade-1", "acct-a", "acct-b", 10)
	commitTrade(t, l, "trade-1")
	attachTrade(t, l, "trade-2", "acct-a", "acct-b", 10)
	if _, err := l.Commit("trade-2"); !errors.Is(err, impl.ErrEntryCap) {
		t.Fatalf("entry over capacity error = %v, want ErrEntryCap", err)
	}
	if got := l.Balance("acct-a"); got != 90 {
		t.Fatalf("Balance(acct-a) = %d, want 90 after the rejected commit", got)
	}
	if got := l.EntryTotal(); got != 2 {
		t.Fatalf("EntryTotal() = %d, want 2", got)
	}
	if _, err := l.Rollback("trade-1"); !errors.Is(err, impl.ErrEntryCap) {
		t.Fatalf("reversal over capacity error = %v, want ErrEntryCap", err)
	}
	if view, ok := l.Trade("trade-1"); !ok || view.Reversed {
		t.Fatalf("Trade(trade-1) = %+v/%v, want an unreversed trade", view, ok)
	}
	if _, err := l.Rollback("trade-2"); err != nil {
		t.Fatalf("Rollback(trade-2) failed: %v", err)
	}
	if stats := l.Stats(); stats.Entries != 2 || stats.Rejected < 2 {
		t.Fatalf("stats = %+v, want two entries and at least two rejections", stats)
	}
}

// Retirement and tombstones.

func TestRetireWritesTombstoneAndBlocksWrites(t *testing.T) {
	limits := testTradeLimits()
	limits.MaxAccounts = 2
	l := impl.NewTradeLedger(limits)
	openAccount(t, l, "acct-a", 1, 40)
	openAccount(t, l, "acct-b", 1, 0)
	if err := l.Retire("acct-a"); !errors.Is(err, impl.ErrBalanceRemaining) {
		t.Fatalf("retire with a balance error = %v, want ErrBalanceRemaining", err)
	}
	attachTrade(t, l, "trade-1", "acct-a", "acct-b", 40)
	commitTrade(t, l, "trade-1")
	attachTrade(t, l, "trade-2", "acct-a", "acct-b", 5)
	if err := l.Retire("acct-a"); !errors.Is(err, impl.ErrAccountBusy) {
		t.Fatalf("retire with a pending trade error = %v, want ErrAccountBusy", err)
	}
	if _, err := l.Rollback("trade-2"); err != nil {
		t.Fatalf("Rollback failed: %v", err)
	}
	if err := l.Retire("acct-a"); err != nil {
		t.Fatalf("Retire failed: %v", err)
	}
	if view, ok := l.Account("acct-a"); !ok || !view.Retired || view.Entries != 0 || view.Balance != 0 {
		t.Fatalf("Account(acct-a) = %+v/%v, want a retired account with no entries", view, ok)
	}
	tombstone, ok := l.Tombstone("acct-a")
	if !ok || tombstone.ID != "acct-a" || tombstone.Generation != 1 || tombstone.Entries != 1 || tombstone.Balance != 0 {
		t.Fatalf("Tombstone() = %+v/%v, want the settled account record", tombstone, ok)
	}
	if !l.Retired("acct-a") {
		t.Fatalf("Retired() = false, want true")
	}
	if tombstones := l.Tombstones(); len(tombstones) != 1 || tombstones[0] != "acct-a" {
		t.Fatalf("Tombstones() = %v, want [acct-a]", tombstones)
	}
	if _, err := l.Attach("trade-3", "acct-a", "acct-b", 1); !errors.Is(err, impl.ErrAccountRetired) {
		t.Fatalf("unsettle from a retired payer error = %v, want ErrAccountRetired", err)
	}
	if _, err := l.Attach("trade-3", "acct-b", "acct-a", 1); !errors.Is(err, impl.ErrAccountRetired) {
		t.Fatalf("unsettle to a retired payee error = %v, want ErrAccountRetired", err)
	}
	if _, err := l.Open("acct-a", 2, 0); !errors.Is(err, impl.ErrAccountExists) {
		t.Fatalf("reopen after retire error = %v, want ErrAccountExists", err)
	}
	if err := l.Retire("acct-a"); !errors.Is(err, impl.ErrAccountRetired) {
		t.Fatalf("second retire error = %v, want ErrAccountRetired", err)
	}
	openAccount(t, l, "acct-c", 1, 0)
	if ids := l.AccountIDs(); len(ids) != 2 || ids[0] != "acct-b" || ids[1] != "acct-c" {
		t.Fatalf("AccountIDs() = %v, want acct-b then acct-c", ids)
	}
	if got := l.EntryTotal(); got != 1 {
		t.Fatalf("EntryTotal() = %d, want the retired account entries released", got)
	}
	if stats := l.Stats(); stats.Accounts != 3 || stats.Retired != 1 || stats.Entries != 2 {
		t.Fatalf("stats = %+v, want three accounts with two posted entries", stats)
	}
}

func TestPruneTombstonesKeepsNewest(t *testing.T) {
	limits := testTradeLimits()
	limits.MaxTombstones = 2
	l := impl.NewTradeLedger(limits)
	openAccount(t, l, "acct-a", 1, 0)
	openAccount(t, l, "acct-b", 1, 0)
	openAccount(t, l, "acct-c", 1, 0)
	if err := l.Retire("acct-a"); err != nil {
		t.Fatalf("Retire(acct-a) failed: %v", err)
	}
	if err := l.Retire("acct-b"); err != nil {
		t.Fatalf("Retire(acct-b) failed: %v", err)
	}
	openAccount(t, l, "acct-d", 1, 0)
	if err := l.Retire("acct-d"); !errors.Is(err, impl.ErrTombstoneCap) {
		t.Fatalf("tombstone over capacity error = %v, want ErrTombstoneCap", err)
	}
	if got := l.PruneTombstones(1); got != 1 {
		t.Fatalf("PruneTombstones(1) = %d, want 1", got)
	}
	if tombstones := l.Tombstones(); len(tombstones) != 1 || tombstones[0] != "acct-b" {
		t.Fatalf("Tombstones() = %v, want [acct-b]", tombstones)
	}
	if _, ok := l.Tombstone("acct-a"); ok {
		t.Fatalf("Tombstone() still reports the pruned account")
	}
	if got := l.PruneTombstones(0); got != 1 {
		t.Fatalf("PruneTombstones(0) = %d, want 1", got)
	}
	if got := len(l.Tombstones()); got != 0 {
		t.Fatalf("len(Tombstones()) = %d, want 0", got)
	}
	if err := l.Retire("acct-d"); err != nil {
		t.Fatalf("Retire(acct-d) after pruning failed: %v", err)
	}
	if stats := l.Stats(); stats.Tombstones != 1 || stats.Retired != 3 {
		t.Fatalf("stats = %+v, want three retired accounts with one live tombstone", stats)
	}
}

// Export and load.

func TestExportLoadRestoresLedger(t *testing.T) {
	l := newTestLedger()
	openAccount(t, l, "acct-a", 1, 100)
	openAccount(t, l, "acct-b", 1, 0)
	openAccount(t, l, "acct-c", 1, 0)
	openAccount(t, l, "acct-d", 1, 0)
	attachTrade(t, l, "trade-1", "acct-a", "acct-b", 30)
	commitTrade(t, l, "trade-1")
	attachTrade(t, l, "trade-2", "acct-b", "acct-a", 10)
	if err := l.Retire("acct-d"); err != nil {
		t.Fatalf("Retire failed: %v", err)
	}
	snapshot, err := l.ExportLedger()
	if err != nil {
		t.Fatalf("ExportLedger failed: %v", err)
	}
	restored := impl.NewTradeLedger(testTradeLimits())
	if err := restored.LoadLedger(snapshot); err != nil {
		t.Fatalf("LoadLedger failed: %v", err)
	}
	if got := restored.Limits(); got != testTradeLimits() {
		t.Fatalf("restored Limits() = %+v, want %+v", got, testTradeLimits())
	}
	if got := restored.Balance("acct-a"); got != 70 {
		t.Fatalf("restored Balance(acct-a) = %d, want 70", got)
	}
	if got := restored.Balance("acct-b"); got != 30 {
		t.Fatalf("restored Balance(acct-b) = %d, want 30", got)
	}
	if entries := restored.Entries("acct-a"); len(entries) != 1 || entries[0].Side != "debit" || entries[0].Amount != 30 {
		t.Fatalf("restored Entries(acct-a) = %+v, want the posted debit", entries)
	}
	if got := restored.EntryTotal(); got != 2 {
		t.Fatalf("restored EntryTotal() = %d, want 2", got)
	}
	if view, ok := restored.Trade("trade-1"); !ok || !view.Posted || view.Reversed {
		t.Fatalf("restored Trade(trade-1) = %+v/%v, want a posted trade", view, ok)
	}
	if pending := restored.Pending(); len(pending) != 1 || pending[0] != "trade-2" {
		t.Fatalf("restored Pending() = %v, want [trade-2]", pending)
	}
	if tombstones := restored.Tombstones(); len(tombstones) != 1 || tombstones[0] != "acct-d" {
		t.Fatalf("restored Tombstones() = %v, want [acct-d]", tombstones)
	}
	if tombstone, ok := restored.Tombstone("acct-d"); !ok || tombstone.Balance != 0 || tombstone.Entries != 0 {
		t.Fatalf("restored Tombstone() = %+v/%v, want a settled record", tombstone, ok)
	}
	if restored.Stats() != l.Stats() {
		t.Fatalf("restored stats = %+v, want %+v", restored.Stats(), l.Stats())
	}
	commitTrade(t, restored, "trade-2")
	if got := restored.Balance("acct-a"); got != 80 {
		t.Fatalf("Balance(acct-a) after the restored commit = %d, want 80", got)
	}
	if got := restored.Balance("acct-b"); got != 20 {
		t.Fatalf("Balance(acct-b) after the restored commit = %d, want 20", got)
	}
	if err := restored.LoadLedger(impl.TradeSnapshot{}); !errors.Is(err, impl.ErrBadSnapshot) {
		t.Fatalf("empty snapshot error = %v, want ErrBadSnapshot", err)
	}
	if got := restored.Balance("acct-a"); got != 80 {
		t.Fatalf("Balance(acct-a) after rejected load = %d, want 80", got)
	}
	if pending := restored.Pending(); len(pending) != 0 {
		t.Fatalf("Pending() after rejected load = %v, want none", pending)
	}
}

// Concurrency.

func TestConcurrentDistinctTradesAllPosted(t *testing.T) {
	limits := testTradeLimits()
	limits.MaxAccounts = 32
	limits.MaxTrades = 32
	limits.MaxPendingPerAccount = 16
	limits.MaxEntriesPerAccount = 16
	l := impl.NewTradeLedger(limits)
	openAccount(t, l, "hub", 1, 0)
	const workers = 8
	for i := 0; i < workers; i++ {
		openAccount(t, l, "leaf-"+string(rune('a'+i)), 1, 10)
	}
	var wg sync.WaitGroup
	errs := make([]error, workers)
	wg.Add(workers)
	for i := 0; i < workers; i++ {
		go func(i int) {
			defer wg.Done()
			tradeID := "trade-" + string(rune('a'+i))
			leaf := "leaf-" + string(rune('a'+i))
			if _, err := l.Attach(tradeID, leaf, "hub", 1); err != nil {
				errs[i] = err
				return
			}
			_, errs[i] = l.Commit(tradeID)
		}(i)
	}
	wg.Wait()
	for i, err := range errs {
		if err != nil {
			t.Fatalf("worker %d failed: %v", i, err)
		}
	}
	if got := l.Balance("hub"); got != workers {
		t.Fatalf("Balance(hub) = %d, want %d", got, workers)
	}
	if got := l.EntryTotal(); got != workers*2 {
		t.Fatalf("EntryTotal() = %d, want %d", got, workers*2)
	}
	if stats := l.Stats(); stats.Posted != workers || stats.Entries != workers*2 {
		t.Fatalf("stats = %+v, want %d postings", stats, workers)
	}
	for i := 0; i < workers; i++ {
		leaf := "leaf-" + string(rune('a'+i))
		if got := l.Balance(leaf); got != 9 {
			t.Fatalf("Balance(%s) = %d, want 9", leaf, got)
		}
		if got := l.EntryCount(leaf); got != 1 {
			t.Fatalf("EntryCount(%s) = %d, want 1", leaf, got)
		}
	}
}
