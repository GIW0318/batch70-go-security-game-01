package task

import (
	"errors"
	"sync"
	"testing"

	impl "gsb/batch70-go-infra-bandwidth-quota"
)

func testQuotaLimits() impl.BandwidthLimits {
	return impl.BandwidthLimits{
		MaxChannels:        8,
		MaxLanesPerChannel: 6,
		MaxPoolPerChannel:  1000,
		MaxBurst:           64,
		MaxTombstones:      6,
	}
}

func newTestBook() *impl.BandwidthQuotaBook {
	return impl.NewBandwidthQuotaBook(testQuotaLimits())
}

func openChannel(t *testing.T, book *impl.BandwidthQuotaBook, id string, generation uint64, pool int) impl.ChannelView {
	t.Helper()
	view, err := book.Open(id, generation, pool)
	if err != nil {
		t.Fatalf("Open(%q, %d, %d) failed: %v", id, generation, pool, err)
	}
	return view
}

func attachLane(t *testing.T, book *impl.BandwidthQuotaBook, channelID, lane string, weight int) impl.LaneView {
	t.Helper()
	view, err := book.Attach(channelID, lane, weight)
	if err != nil {
		t.Fatalf("Attach(%q, %q, %d) failed: %v", channelID, lane, weight, err)
	}
	return view
}

func reserveQuota(t *testing.T, book *impl.BandwidthQuotaBook, channelID, lane string, reservation uint64, units int) impl.ReservationView {
	t.Helper()
	view, err := book.Commit(channelID, lane, reservation, units)
	if err != nil {
		t.Fatalf("Commit(%q, %q, %d, %d) failed: %v", channelID, lane, reservation, units, err)
	}
	return view
}

// Construction and limits.

func TestNewBookStartsEmpty(t *testing.T) {
	book := newTestBook()
	if got := len(book.ChannelIDs()); got != 0 {
		t.Fatalf("len(ChannelIDs()) = %d, want 0", got)
	}
	if view, ok := book.Channel("chan-a"); ok {
		t.Fatalf("Channel() = %+v, want no channel", view)
	}
	if got := book.Generation("chan-a"); got != 0 {
		t.Fatalf("Generation() = %d, want 0", got)
	}
	if got := book.Used("chan-a"); got != 0 {
		t.Fatalf("Used() = %d, want 0", got)
	}
	if got := book.CachedBytes(); got != 0 {
		t.Fatalf("CachedBytes() = %d, want 0", got)
	}
	view := openChannel(t, book, "chan-a", 1, 100)
	if view.ID != "chan-a" || view.Generation != 1 || view.Pool != 100 || view.Used != 0 || view.Lanes != 0 || view.Retired {
		t.Fatalf("channel view = %+v, want an empty first generation", view)
	}
	if got := book.Remaining("chan-a"); got != 100 {
		t.Fatalf("Remaining() = %d, want 100", got)
	}
}

func TestApplyLimitsReplacesBounds(t *testing.T) {
	book := newTestBook()
	limits := impl.BandwidthLimits{
		MaxChannels:        4,
		MaxLanesPerChannel: 3,
		MaxPoolPerChannel:  500,
		MaxBurst:           32,
		MaxTombstones:      2,
	}
	applied, err := book.ApplyLimits(limits)
	if err != nil {
		t.Fatalf("ApplyLimits failed: %v", err)
	}
	if applied != limits {
		t.Fatalf("applied limits = %+v, want %+v", applied, limits)
	}
	if got := book.Limits(); got != limits {
		t.Fatalf("Limits() = %+v, want %+v", got, limits)
	}
	openChannel(t, book, "chan-a", 1, 400)
}

func TestApplyLimitsRejectsInvalidAndKeepsOld(t *testing.T) {
	book := newTestBook()
	cases := []impl.BandwidthLimits{
		{MaxChannels: 0, MaxLanesPerChannel: 3, MaxPoolPerChannel: 500, MaxBurst: 32, MaxTombstones: 2},
		{MaxChannels: 4, MaxLanesPerChannel: 0, MaxPoolPerChannel: 500, MaxBurst: 32, MaxTombstones: 2},
		{MaxChannels: 4, MaxLanesPerChannel: 3, MaxPoolPerChannel: 0, MaxBurst: 32, MaxTombstones: 2},
		{MaxChannels: 4, MaxLanesPerChannel: 3, MaxPoolPerChannel: 500, MaxBurst: 0, MaxTombstones: 2},
		{MaxChannels: 4, MaxLanesPerChannel: 3, MaxPoolPerChannel: 500, MaxBurst: 32, MaxTombstones: 0},
	}
	for i, limits := range cases {
		if _, err := book.ApplyLimits(limits); !errors.Is(err, impl.ErrInvalidArgument) {
			t.Fatalf("case %d: ApplyLimits error = %v, want ErrInvalidArgument", i, err)
		}
	}
	if got := book.Limits(); got != testQuotaLimits() {
		t.Fatalf("Limits() = %+v, want the original bounds", got)
	}
}

// Main lifecycle.

func TestOpenRegistersChannelPool(t *testing.T) {
	book := newTestBook()
	view := openChannel(t, book, "chan-a", 1, 120)
	if view.ID != "chan-a" || view.Generation != 1 || view.Pool != 120 || view.Used != 0 || view.Lanes != 0 || view.Retired {
		t.Fatalf("channel view = %+v, want generation 1 with a pool of 120", view)
	}
	stored, ok := book.Channel("chan-a")
	if !ok || stored.Generation != 1 || stored.Pool != 120 {
		t.Fatalf("Channel() = %+v/%v, want the registered channel", stored, ok)
	}
	if got := book.Generation("chan-a"); got != 1 {
		t.Fatalf("Generation() = %d, want 1", got)
	}
	if ids := book.ChannelIDs(); len(ids) != 1 || ids[0] != "chan-a" {
		t.Fatalf("ChannelIDs() = %v, want [chan-a]", ids)
	}
	if stats := book.Stats(); stats.Channels != 1 || stats.Reservations != 0 || stats.Granted != 0 {
		t.Fatalf("stats = %+v, want one channel without reservations", stats)
	}
}

func TestAttachRegistersLaneWeight(t *testing.T) {
	book := newTestBook()
	openChannel(t, book, "chan-a", 1, 120)
	view := attachLane(t, book, "chan-a", "voice", 3)
	if view.Channel != "chan-a" || view.Lane != "voice" || view.Weight != 3 || view.Generation != 1 {
		t.Fatalf("lane = %+v, want voice with weight 3 in generation 1", view)
	}
	if lanes := book.Lanes("chan-a"); len(lanes) != 1 || lanes[0].Lane != "voice" || lanes[0].Weight != 3 {
		t.Fatalf("Lanes() = %+v, want one voice lane", lanes)
	}
	if stats := book.Stats(); stats.Lanes != 1 {
		t.Fatalf("stats = %+v, want one lane", stats)
	}
}

func TestCommitDeductsQuota(t *testing.T) {
	book := newTestBook()
	openChannel(t, book, "chan-a", 1, 100)
	attachLane(t, book, "chan-a", "voice", 4)
	reservation := reserveQuota(t, book, "chan-a", "voice", 7, 5)
	if reservation.Channel != "chan-a" || reservation.Lane != "voice" || reservation.Reservation != 7 || reservation.Units != 5 || reservation.Bytes != 20 || reservation.Generation != 1 {
		t.Fatalf("reservation = %+v, want five units at weight 4", reservation)
	}
	if got := book.Used("chan-a"); got != 20 {
		t.Fatalf("Used() = %d, want 20", got)
	}
	if got := book.Remaining("chan-a"); got != 80 {
		t.Fatalf("Remaining() = %d, want 80", got)
	}
	if got := book.ChannelIDs(); len(got) != 1 {
		t.Fatalf("len(ChannelIDs()) = %d, want 1", len(got))
	}
	if stats := book.Stats(); stats.Reservations != 1 || stats.Granted != 20 {
		t.Fatalf("stats = %+v, want one reservation holding 20", stats)
	}
}

func TestRollbackReturnsQuota(t *testing.T) {
	book := newTestBook()
	openChannel(t, book, "chan-a", 1, 100)
	attachLane(t, book, "chan-a", "voice", 2)
	reserveQuota(t, book, "chan-a", "voice", 4, 6)
	if err := book.Rollback("chan-a", 4); err != nil {
		t.Fatalf("Rollback failed: %v", err)
	}
	if got := book.Used("chan-a"); got != 0 {
		t.Fatalf("Used() = %d, want 0", got)
	}
	if got := book.Remaining("chan-a"); got != 100 {
		t.Fatalf("Remaining() = %d, want 100", got)
	}
	if stats := book.Stats(); stats.RolledBack != 1 || stats.Reservations != 1 || stats.Granted != 0 {
		t.Fatalf("stats = %+v, want one rollback after one reservation", stats)
	}
}

// Rejections.

func TestOpenRejectsDuplicateStaleAndOverCapacity(t *testing.T) {
	limits := testQuotaLimits()
	limits.MaxChannels = 2
	book := impl.NewBandwidthQuotaBook(limits)
	openChannel(t, book, "chan-a", 1, 100)
	if _, err := book.Open("chan-a", 1, 100); !errors.Is(err, impl.ErrChannelExists) {
		t.Fatalf("duplicate generation error = %v, want ErrChannelExists", err)
	}
	if _, err := book.Open("chan-a", 0, 100); !errors.Is(err, impl.ErrInvalidArgument) {
		t.Fatalf("zero generation error = %v, want ErrInvalidArgument", err)
	}
	if _, err := book.Open("chan-b", 1, 0); !errors.Is(err, impl.ErrInvalidArgument) {
		t.Fatalf("zero pool error = %v, want ErrInvalidArgument", err)
	}
	if _, err := book.Open("chan-b", 1, 1001); !errors.Is(err, impl.ErrPoolCapacity) {
		t.Fatalf("large pool error = %v, want ErrPoolCapacity", err)
	}
	openChannel(t, book, "chan-b", 1, 100)
	if _, err := book.Open("chan-c", 1, 100); !errors.Is(err, impl.ErrChannelCap) {
		t.Fatalf("channel over capacity error = %v, want ErrChannelCap", err)
	}
	openChannel(t, book, "chan-a", 2, 100)
	if _, err := book.Open("chan-a", 1, 100); !errors.Is(err, impl.ErrStaleGeneration) {
		t.Fatalf("stale generation error = %v, want ErrStaleGeneration", err)
	}
}

func TestAttachRejectsUnknownDuplicateWeightAndOverCapacity(t *testing.T) {
	limits := testQuotaLimits()
	limits.MaxLanesPerChannel = 2
	book := impl.NewBandwidthQuotaBook(limits)
	openChannel(t, book, "chan-a", 1, 100)
	attachLane(t, book, "chan-a", "voice", 1)
	attachLane(t, book, "chan-a", "video", 1)
	if _, err := book.Attach("chan-a", "voice", 1); !errors.Is(err, impl.ErrLaneExists) {
		t.Fatalf("duplicate lane error = %v, want ErrLaneExists", err)
	}
	if _, err := book.Attach("chan-missing", "voice", 1); !errors.Is(err, impl.ErrChannelNotFound) {
		t.Fatalf("unknown channel error = %v, want ErrChannelNotFound", err)
	}
	if _, err := book.Attach("chan-a", "", 1); !errors.Is(err, impl.ErrInvalidArgument) {
		t.Fatalf("empty lane error = %v, want ErrInvalidArgument", err)
	}
	if _, err := book.Attach("chan-a", "probe", 0); !errors.Is(err, impl.ErrInvalidArgument) {
		t.Fatalf("zero weight error = %v, want ErrInvalidArgument", err)
	}
	if _, err := book.Attach("chan-a", "probe", 1); !errors.Is(err, impl.ErrLaneCap) {
		t.Fatalf("lane over capacity error = %v, want ErrLaneCap", err)
	}
	if lanes := book.Lanes("chan-a"); len(lanes) != 2 {
		t.Fatalf("Lanes() = %+v, want two lanes", lanes)
	}
}

func TestCommitRejectsUnknownDuplicateBurstAndOverPool(t *testing.T) {
	book := newTestBook()
	openChannel(t, book, "chan-a", 1, 100)
	attachLane(t, book, "chan-a", "voice", 3)
	if _, err := book.Commit("chan-a", "missing", 1, 1); !errors.Is(err, impl.ErrLaneNotFound) {
		t.Fatalf("unknown lane error = %v, want ErrLaneNotFound", err)
	}
	if _, err := book.Commit("chan-missing", "voice", 1, 1); !errors.Is(err, impl.ErrChannelNotFound) {
		t.Fatalf("unknown channel error = %v, want ErrChannelNotFound", err)
	}
	if _, err := book.Commit("chan-a", "voice", 0, 1); !errors.Is(err, impl.ErrInvalidArgument) {
		t.Fatalf("zero reservation error = %v, want ErrInvalidArgument", err)
	}
	if _, err := book.Commit("chan-a", "voice", 1, 0); !errors.Is(err, impl.ErrInvalidArgument) {
		t.Fatalf("zero units error = %v, want ErrInvalidArgument", err)
	}
	reserveQuota(t, book, "chan-a", "voice", 7, 10)
	if _, err := book.Commit("chan-a", "voice", 7, 10); !errors.Is(err, impl.ErrReservationExists) {
		t.Fatalf("duplicate reservation error = %v, want ErrReservationExists", err)
	}
	if _, err := book.Commit("chan-a", "voice", 8, 25); !errors.Is(err, impl.ErrBurstTooLarge) {
		t.Fatalf("burst too large error = %v, want ErrBurstTooLarge", err)
	}
	reserveQuota(t, book, "chan-a", "voice", 9, 20)
	if _, err := book.Commit("chan-a", "voice", 10, 4); !errors.Is(err, impl.ErrQuotaExhausted) {
		t.Fatalf("exhausted pool error = %v, want ErrQuotaExhausted", err)
	}
	if got := book.Used("chan-a"); got != 90 {
		t.Fatalf("Used() after rejections = %d, want 90", got)
	}
}

// Quotas and concurrency.

func TestOpenNextGenerationClearsReservations(t *testing.T) {
	book := newTestBook()
	openChannel(t, book, "chan-a", 1, 100)
	attachLane(t, book, "chan-a", "voice", 2)
	reserveQuota(t, book, "chan-a", "voice", 1, 10)
	next := openChannel(t, book, "chan-a", 2, 150)
	if next.Generation != 2 || next.Pool != 150 || next.Used != 0 || next.Lanes != 1 {
		t.Fatalf("channel view = %+v, want generation 2 with one lane and no usage", next)
	}
	if got := book.Used("chan-a"); got != 0 {
		t.Fatalf("Used() after the switch = %d, want 0", got)
	}
	if got := book.Remaining("chan-a"); got != 150 {
		t.Fatalf("Remaining() after the switch = %d, want 150", got)
	}
	if err := book.Rollback("chan-a", 1); !errors.Is(err, impl.ErrReservationNotFound) {
		t.Fatalf("rollback of an old reservation error = %v, want ErrReservationNotFound", err)
	}
	if lanes := book.Lanes("chan-a"); len(lanes) != 1 || lanes[0].Generation != 2 {
		t.Fatalf("Lanes() = %+v, want the lane carried into generation 2", lanes)
	}
	tombstone, ok := book.Tombstone("chan-a")
	if !ok || tombstone.Generation != 1 || tombstone.Lanes != 1 || tombstone.Used != 20 {
		t.Fatalf("Tombstone() = %+v/%v, want the retired first generation", tombstone, ok)
	}
	reserveQuota(t, book, "chan-a", "voice", 2, 4)
	if got := book.Used("chan-a"); got != 8 {
		t.Fatalf("Used() after the new generation reservation = %d, want 8", got)
	}
}

func TestConcurrentCommitDifferentReservations(t *testing.T) {
	book := newTestBook()
	openChannel(t, book, "chan-a", 1, 1000)
	attachLane(t, book, "chan-a", "voice", 1)
	const workers = 8
	var wg sync.WaitGroup
	errs := make([]error, workers)
	wg.Add(workers)
	for i := 0; i < workers; i++ {
		go func(i int) {
			defer wg.Done()
			_, errs[i] = book.Commit("chan-a", "voice", uint64(i+1), 2)
		}(i)
	}
	wg.Wait()
	for i, err := range errs {
		if err != nil {
			t.Fatalf("reservation %d failed: %v", i+1, err)
		}
	}
	if got := book.Used("chan-a"); got != workers*2 {
		t.Fatalf("Used() = %d, want %d", got, workers*2)
	}
	if stats := book.Stats(); stats.Reservations != workers || stats.Granted != workers*2 {
		t.Fatalf("stats = %+v, want %d reservations holding %d", stats, workers, workers*2)
	}
}

// Tombstone, export and load.

func TestRetireWritesTombstoneAndRejectsFurtherWrites(t *testing.T) {
	book := newTestBook()
	openChannel(t, book, "chan-a", 1, 100)
	attachLane(t, book, "chan-a", "voice", 2)
	reserveQuota(t, book, "chan-a", "voice", 3, 5)
	if err := book.Retire("chan-a"); !errors.Is(err, impl.ErrChannelBusy) {
		t.Fatalf("retire with a live reservation error = %v, want ErrChannelBusy", err)
	}
	if err := book.Rollback("chan-a", 3); err != nil {
		t.Fatalf("Rollback failed: %v", err)
	}
	if err := book.Retire("chan-a"); err != nil {
		t.Fatalf("Retire failed: %v", err)
	}
	if !book.Retired("chan-a") {
		t.Fatalf("Retired() = false, want true")
	}
	if view, ok := book.Channel("chan-a"); !ok || !view.Retired {
		t.Fatalf("Channel() = %+v/%v, want a retired channel", view, ok)
	}
	tombstone, ok := book.Tombstone("chan-a")
	if !ok || tombstone.ID != "chan-a" || tombstone.Generation != 1 || tombstone.Lanes != 1 || tombstone.Used != 0 {
		t.Fatalf("Tombstone() = %+v/%v, want a clean tombstone of generation 1", tombstone, ok)
	}
	if _, err := book.Commit("chan-a", "voice", 4, 1); !errors.Is(err, impl.ErrChannelRetired) {
		t.Fatalf("commit after retire error = %v, want ErrChannelRetired", err)
	}
	if _, err := book.Attach("chan-a", "probe", 1); !errors.Is(err, impl.ErrChannelRetired) {
		t.Fatalf("attach after retire error = %v, want ErrChannelRetired", err)
	}
	if err := book.Retire("chan-a"); !errors.Is(err, impl.ErrChannelRetired) {
		t.Fatalf("second retire error = %v, want ErrChannelRetired", err)
	}
	for _, id := range []string{"chan-b", "chan-c"} {
		openChannel(t, book, id, 1, 20)
		if err := book.Retire(id); err != nil {
			t.Fatalf("Retire(%q) failed: %v", id, err)
		}
	}
	if got := len(book.Tombstones()); got != 3 {
		t.Fatalf("len(Tombstones()) = %d, want 3", got)
	}
	if stats := book.Stats(); stats.Retired != 3 || stats.Tombstones != 3 {
		t.Fatalf("stats = %+v, want three retired channels and three tombstones", stats)
	}
}

func TestExportLoadRoundTripRestoresBook(t *testing.T) {
	book := newTestBook()
	openChannel(t, book, "chan-a", 1, 100)
	attachLane(t, book, "chan-a", "voice", 2)
	reserveQuota(t, book, "chan-a", "voice", 5, 4)
	openChannel(t, book, "chan-b", 1, 60)
	attachLane(t, book, "chan-b", "video", 1)
	reserveQuota(t, book, "chan-b", "video", 6, 3)
	openChannel(t, book, "chan-b", 2, 60)
	openChannel(t, book, "chan-c", 1, 30)
	if err := book.Retire("chan-c"); err != nil {
		t.Fatalf("Retire failed: %v", err)
	}
	snapshot, err := book.ExportLedger()
	if err != nil {
		t.Fatalf("ExportLedger failed: %v", err)
	}
	if got := book.EncodedSize(); got <= 0 {
		t.Fatalf("EncodedSize() = %d, want a positive byte count", got)
	}
	if got := book.CachedBytes(); got <= 0 {
		t.Fatalf("CachedBytes() = %d, want a positive byte count", got)
	}
	restored := impl.NewBandwidthQuotaBook(testQuotaLimits())
	if err := restored.LoadLedger(snapshot); err != nil {
		t.Fatalf("LoadLedger failed: %v", err)
	}
	if got := restored.Limits(); got != testQuotaLimits() {
		t.Fatalf("restored Limits() = %+v, want %+v", got, testQuotaLimits())
	}
	if got := restored.Generation("chan-a"); got != 1 {
		t.Fatalf("restored Generation() = %d, want 1", got)
	}
	if got := restored.Used("chan-a"); got != 8 {
		t.Fatalf("restored Used() = %d, want 8", got)
	}
	if got := restored.Remaining("chan-a"); got != 92 {
		t.Fatalf("restored Remaining() = %d, want 92", got)
	}
	if lanes := restored.Lanes("chan-a"); len(lanes) != 1 || lanes[0].Weight != 2 {
		t.Fatalf("restored Lanes() = %+v, want the voice lane", lanes)
	}
	if tombstone, ok := restored.Tombstone("chan-b"); !ok || tombstone.Generation != 1 || tombstone.Lanes != 1 || tombstone.Used != 3 {
		t.Fatalf("restored Tombstone() = %+v/%v, want the first generation of chan-b", tombstone, ok)
	}
	if tombstones := restored.Tombstones(); len(tombstones) != 2 {
		t.Fatalf("restored Tombstones() = %+v, want two records", tombstones)
	}
	if stats := restored.Stats(); stats.Reservations != 1 || stats.Granted != 8 || stats.Tombstones != 2 {
		t.Fatalf("restored stats = %+v, want one live reservation and two tombstones", stats)
	}
	reserveQuota(t, restored, "chan-a", "voice", 7, 2)
	if got := restored.Used("chan-a"); got != 12 {
		t.Fatalf("Used() after restore and reservation = %d, want 12", got)
	}
}

func TestLoadLedgerRejectsMalformedAndKeepsState(t *testing.T) {
	book := newTestBook()
	openChannel(t, book, "chan-a", 1, 100)
	attachLane(t, book, "chan-a", "voice", 1)
	reserveQuota(t, book, "chan-a", "voice", 1, 2)
	if err := book.LoadLedger(impl.ChannelSnapshot{}); !errors.Is(err, impl.ErrBadSnapshot) {
		t.Fatalf("empty snapshot error = %v, want ErrBadSnapshot", err)
	}
	if got := book.Used("chan-a"); got != 2 {
		t.Fatalf("Used() after rejected load = %d, want 2", got)
	}
	if got := book.Generation("chan-a"); got != 1 {
		t.Fatalf("Generation() after rejected load = %d, want 1", got)
	}
	if ids := book.ChannelIDs(); len(ids) != 1 {
		t.Fatalf("ChannelIDs() after rejected load = %v, want one channel", ids)
	}
	if lanes := book.Lanes("chan-a"); len(lanes) != 1 {
		t.Fatalf("Lanes() after rejected load = %+v, want one lane", lanes)
	}
}
