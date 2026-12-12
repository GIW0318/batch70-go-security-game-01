package task

// batchTable keeps the staged and sealed light samples of every tile together
// with the sealed batch counters and the tombstones of retired tiles. It shares
// the same quota and registration order as the tile table.
type batchTable struct {
	staged    map[string][]LightSample
	sealed    map[string][]LightSample
	stamps    map[string]uint64
	batches   map[string]int
	tombstone map[string]int64
	retireSeq []string
	commitSeq []string
	committed map[string]bool
}

// newBatchTable builds an empty batch table.
func newBatchTable() batchTable {
	return batchTable{
		staged:    make(map[string][]LightSample),
		sealed:    make(map[string][]LightSample),
		stamps:    make(map[string]uint64),
		batches:   make(map[string]int),
		tombstone: make(map[string]int64),
		committed: make(map[string]bool),
	}
}

// stageLight appends one light sample to the staged batch of a tile.
func stageLight(b *batchTable, id string, sample LightSample) {
	b.staged[id] = append(b.staged[id], sample)
}

// stagedLights copies the staged batch of one tile.
func stagedLights(b *batchTable, id string) []LightSample {
	samples := b.staged[id]
	out := make([]LightSample, len(samples))
	copy(out, samples)
	return out
}

// sealBatch moves the staged samples of one tile into the sealed table, stamps
// them with the new generation and reports the generation, added irradiance and
// sealed sample count.
func sealBatch(b *batchTable, id string) (uint64, int64, int) {
	samples := b.staged[id]
	if len(samples) == 0 {
		return b.stamps[id], 0, 0
	}
	next := b.stamps[id] + 1
	var sum int64
	for i := range samples {
		samples[i].Generation = next
		sum += samples[i].Irradiance
	}
	b.sealed[id] = append(b.sealed[id], samples...)
	delete(b.staged, id)
	b.stamps[id] = next
	b.batches[id]++
	if !b.committed[id] {
		b.committed[id] = true
		b.commitSeq = append(b.commitSeq, id)
	}
	return next, sum, len(samples)
}

// discardBatch drops the staged batch of one tile.
func discardBatch(b *batchTable, id string) {
	delete(b.staged, id)
}

// retireTile records a tombstone and drops the staged batch of one tile.
func retireTile(b *batchTable, id string, at int64) {
	if _, ok := b.tombstone[id]; ok {
		return
	}
	b.tombstone[id] = at
	b.retireSeq = append(b.retireSeq, id)
	delete(b.staged, id)
}

// sealedLights copies the sealed samples of one tile in seal order.
func sealedLights(b *batchTable, id string) []LightSample {
	samples := b.sealed[id]
	out := make([]LightSample, len(samples))
	copy(out, samples)
	return out
}

// sealedIrradiance sums the sealed irradiance of one tile.
func sealedIrradiance(b *batchTable, id string) int64 {
	var sum int64
	for _, sample := range b.sealed[id] {
		sum += sample.Irradiance
	}
	return sum
}

// sealedCount reports how many sealed samples one tile holds.
func sealedCount(b *batchTable, id string) int {
	return len(b.sealed[id])
}

// sealedGeneration reports the sealed generation of one tile.
func sealedGeneration(b *batchTable, id string) uint64 {
	return b.stamps[id]
}

// batchCount reports how many batches one tile has sealed.
func batchCount(b *batchTable, id string) int {
	return b.batches[id]
}

// tombstoned reports whether one tile has been retired.
func tombstoned(b *batchTable, id string) bool {
	_, ok := b.tombstone[id]
	return ok
}

// retiredList copies the tombstoned identifiers in retire order.
func retiredList(b *batchTable) []string {
	out := make([]string, len(b.retireSeq))
	copy(out, b.retireSeq)
	return out
}

// committedList copies the identifiers with at least one sealed batch in first
// seal order.
func committedList(b *batchTable) []string {
	out := make([]string, len(b.commitSeq))
	copy(out, b.commitSeq)
	return out
}

// pendingList lists the identifiers that still hold a staged batch.
func pendingList(b *batchTable, order []string) []string {
	var out []string
	for _, id := range order {
		if len(b.staged[id]) > 0 {
			out = append(out, id)
		}
	}
	return out
}

// Commit seals the staged batch of one tile and bumps its bake generation.
func (l *TileLightLedger) Commit(id string) (BakeTile, error) {
	return BakeTile{}, errNotImplemented
}

// Rollback discards the staged batch of one tile without touching its sealed
// irradiance.
func (l *TileLightLedger) Rollback(id string) (BakeTile, error) {
	return BakeTile{}, errNotImplemented
}

// Retire tombstones one tile that holds no pending batch.
func (l *TileLightLedger) Retire(id string) (BakeTile, error) {
	return BakeTile{}, errNotImplemented
}

// Irradiance reports the sealed irradiance of one tile.
func (l *TileLightLedger) Irradiance(id string) int64 {
	return 0
}

// Samples lists the sealed light samples of one tile in seal order.
func (l *TileLightLedger) Samples(id string) []LightSample {
	return nil
}

// SampleCount reports how many lights a tile holds, staged or sealed.
func (l *TileLightLedger) SampleCount(id string) int {
	return 0
}

// TileGeneration reports the sealed bake generation of one tile.
func (l *TileLightLedger) TileGeneration(id string) uint64 {
	return 0
}

// LedgerGeneration reports the generation of the whole ledger.
func (l *TileLightLedger) LedgerGeneration() uint64 {
	return 0
}

// CommittedTiles lists the tiles with at least one sealed batch in first seal
// order.
func (l *TileLightLedger) CommittedTiles() []string {
	return nil
}

// PendingTiles lists the tiles that still hold a staged batch.
func (l *TileLightLedger) PendingTiles() []string {
	return nil
}

// RetiredTiles lists the tombstoned tiles in retire order.
func (l *TileLightLedger) RetiredTiles() []string {
	return nil
}
