package task

// generationTable keeps the stamp of every account generation together with the
// tombstones of retired accounts. It is the second half of the ledger and shares
// the same account quota and registration order as the account table.
type generationTable struct {
	stamps    map[string]uint64
	tombstone map[string]TombstoneView
	retireSeq []string
}

// newGenerationTable builds an empty generation table.
func newGenerationTable() generationTable {
	return generationTable{
		stamps:    make(map[string]uint64),
		tombstone: make(map[string]TombstoneView),
	}
}

// stamp reports the current generation of one account.
func (g *generationTable) stamp(id string) uint64 {
	return g.stamps[id]
}

// advance bumps the generation of one account and reports the new value.
func (g *generationTable) advance(id string) uint64 {
	next := g.stamps[id] + 1
	g.stamps[id] = next
	return next
}

// reset replaces the generation of one account.
func (g *generationTable) reset(id string, generation uint64) {
	g.stamps[id] = generation
}

// record writes the tombstone of one retired account.
func (g *generationTable) record(id string, view TombstoneView) {
	if _, ok := g.tombstone[id]; ok {
		return
	}
	g.tombstone[id] = view
	g.retireSeq = append(g.retireSeq, id)
}

// tombstoned reports whether one account has been retired.
func (g *generationTable) tombstoned(id string) bool {
	_, ok := g.tombstone[id]
	return ok
}

// tombstoneOf returns the tombstone record of one retired account.
func (g *generationTable) tombstoneOf(id string) (TombstoneView, bool) {
	view, ok := g.tombstone[id]
	return view, ok
}

// retiredIDs copies the tombstoned identifiers in retirement order.
func (g *generationTable) retiredIDs() []string {
	out := make([]string, len(g.retireSeq))
	copy(out, g.retireSeq)
	return out
}

// prune keeps the newest tombstones and reports how many older records were
// dropped.
func (g *generationTable) prune(keep int) int {
	if keep < 0 {
		keep = 0
	}
	if keep >= len(g.retireSeq) {
		return 0
	}
	drop := len(g.retireSeq) - keep
	for _, id := range g.retireSeq[:drop] {
		delete(g.tombstone, id)
	}
	g.retireSeq = append([]string(nil), g.retireSeq[drop:]...)
	return drop
}

// entryDelta reports the signed balance change one entry has on an account.
func entryDelta(entry EntryView) int {
	if entry.Side == sideCredit {
		return entry.Amount
	}
	return -entry.Amount
}

// entriesTotal sums the signed balance changes of one entry list.
func entriesTotal(entries []EntryView) int {
	var sum int
	for _, entry := range entries {
		sum += entryDelta(entry)
	}
	return sum
}

// entryBytes estimates the resident bytes of one account entry list.
func entryBytes(entries []EntryView) int64 {
	var total int64
	for _, entry := range entries {
		total += int64(len(entry.Trade) + len(entry.Account) + len(entry.Side) + 48)
	}
	return total
}

// tradeTouches reports whether a trade names the given account on either side.
func tradeTouches(trade TradeView, accountID string) bool {
	return trade.Payer == accountID || trade.Payee == accountID
}

// Generation reports the current generation of one account.
func (l *TradeLedger) Generation(accountID string) uint64 {
	return 0
}

// Rebuild recomputes the balance of one account from its posted entries and
// advances its generation.
func (l *TradeLedger) Rebuild(accountID string) (AccountView, error) {
	return AccountView{}, errNotImplemented
}

// Entries lists the posted entries of one account in posting order.
func (l *TradeLedger) Entries(accountID string) []EntryView {
	return nil
}

// EntryCount reports how many posted entries one account holds.
func (l *TradeLedger) EntryCount(accountID string) int {
	return 0
}

// EntryTotal reports how many posted entries the whole ledger holds.
func (l *TradeLedger) EntryTotal() int {
	return 0
}

// Reversed reports whether one trade has been reversed.
func (l *TradeLedger) Reversed(tradeID string) bool {
	return false
}

// AccountTrades lists the trades that name one account on either side.
func (l *TradeLedger) AccountTrades(accountID string) []string {
	return nil
}

// Retire tombstones one account whose balance is fully settled.
func (l *TradeLedger) Retire(accountID string) error {
	return errNotImplemented
}

// Retired reports whether one account has been retired.
func (l *TradeLedger) Retired(accountID string) bool {
	return false
}

// Tombstones lists the retired account identifiers in retirement order.
func (l *TradeLedger) Tombstones() []string {
	return nil
}

// Tombstone returns the tombstone record of one retired account.
func (l *TradeLedger) Tombstone(accountID string) (TombstoneView, bool) {
	return TombstoneView{}, false
}

// PruneTombstones keeps the newest tombstone records and reports how many
// older records were discarded.
func (l *TradeLedger) PruneTombstones(keep int) int {
	return 0
}
