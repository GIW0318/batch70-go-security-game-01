package task

import (
	"errors"
	"sync"
	"testing"

	impl "gsb/batch70-go-game-keyframe-tombstone"
)

func testKeyframeLimits() impl.KeyframeLimits {
	return impl.KeyframeLimits{
		MaxStreams:            8,
		MaxKeyframesPerStream: 4,
		MaxBytesPerStream:     1000,
		MaxKeyframeBytes:      256,
		MaxTombstones:         8,
	}
}

func newTestLedger() *impl.KeyframeTombstoneLedger {
	return impl.NewKeyframeTombstoneLedger(testKeyframeLimits())
}

func openStream(t *testing.T, ledger *impl.KeyframeTombstoneLedger, id string, generation uint64, capacity int) impl.StreamView {
	t.Helper()
	view, err := ledger.Open(id, generation, capacity)
	if err != nil {
		t.Fatalf("Open(%q, %d, %d) failed: %v", id, generation, capacity, err)
	}
	return view
}

func attachFrame(t *testing.T, ledger *impl.KeyframeTombstoneLedger, id string, frame uint64, bytes int) impl.KeyframeView {
	t.Helper()
	view, err := ledger.Attach(id, frame, bytes)
	if err != nil {
		t.Fatalf("Attach(%q, %d, %d) failed: %v", id, frame, bytes, err)
	}
	return view
}

func commitFrame(t *testing.T, ledger *impl.KeyframeTombstoneLedger, id string, frame uint64) impl.KeyframeView {
	t.Helper()
	view, err := ledger.Commit(id, frame)
	if err != nil {
		t.Fatalf("Commit(%q, %d) failed: %v", id, frame, err)
	}
	return view
}

// Construction and limits.

func TestNewLedgerStartsEmptyAndRegistersStream(t *testing.T) {
	ledger := newTestLedger()
	if got := len(ledger.StreamIDs()); got != 0 {
		t.Fatalf("len(StreamIDs()) = %d, want 0", got)
	}
	if got := ledger.Limits(); got != testKeyframeLimits() {
		t.Fatalf("Limits() = %+v, want %+v", got, testKeyframeLimits())
	}
	view := openStream(t, ledger, "reel-a", 1, 120)
	if view.ID != "reel-a" || view.Generation != 1 || view.Capacity != 120 || view.Spent != 0 || view.Keyframes != 0 || view.Sealed != 0 {
		t.Fatalf("stream view = %+v, want generation 1 with a capacity of 120", view)
	}
	if got := ledger.Generation("reel-a"); got != 1 {
		t.Fatalf("Generation() = %d, want 1", got)
	}
	if got := ledger.Remaining("reel-a"); got != 120 {
		t.Fatalf("Remaining() = %d, want 120", got)
	}
	if stats := ledger.Stats(); stats.Streams != 1 || stats.Keyframes != 0 || stats.Spent != 0 {
		t.Fatalf("stats = %+v, want one stream without keyframes", stats)
	}
}

func TestApplyLimitsReplacesAndRejectsInvalid(t *testing.T) {
	ledger := newTestLedger()
	limits := impl.KeyframeLimits{
		MaxStreams:            3,
		MaxKeyframesPerStream: 2,
		MaxBytesPerStream:     80,
		MaxKeyframeBytes:      32,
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
	cases := []impl.KeyframeLimits{
		{MaxStreams: 0, MaxKeyframesPerStream: 2, MaxBytesPerStream: 80, MaxKeyframeBytes: 32, MaxTombstones: 2},
		{MaxStreams: 3, MaxKeyframesPerStream: 0, MaxBytesPerStream: 80, MaxKeyframeBytes: 32, MaxTombstones: 2},
		{MaxStreams: 3, MaxKeyframesPerStream: 2, MaxBytesPerStream: 0, MaxKeyframeBytes: 32, MaxTombstones: 2},
		{MaxStreams: 3, MaxKeyframesPerStream: 2, MaxBytesPerStream: 80, MaxKeyframeBytes: 0, MaxTombstones: 2},
		{MaxStreams: 3, MaxKeyframesPerStream: 2, MaxBytesPerStream: 80, MaxKeyframeBytes: 32, MaxTombstones: 0},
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

func TestOpenRejectsDuplicateAndStaleGeneration(t *testing.T) {
	ledger := newTestLedger()
	openStream(t, ledger, "reel-a", 1, 100)
	if _, err := ledger.Open("reel-a", 1, 100); !errors.Is(err, impl.ErrStreamExists) {
		t.Fatalf("duplicate generation error = %v, want ErrStreamExists", err)
	}
	if _, err := ledger.Open("reel-a", 0, 100); !errors.Is(err, impl.ErrInvalidArgument) {
		t.Fatalf("zero generation error = %v, want ErrInvalidArgument", err)
	}
	next := openStream(t, ledger, "reel-a", 2, 90)
	if next.Generation != 2 || next.Capacity != 90 {
		t.Fatalf("next generation = %+v, want generation 2 with a capacity of 90", next)
	}
	if _, err := ledger.Open("reel-a", 1, 100); !errors.Is(err, impl.ErrStaleGeneration) {
		t.Fatalf("stale generation error = %v, want ErrStaleGeneration", err)
	}
}

func TestAttachRegistersKeyframe(t *testing.T) {
	ledger := newTestLedger()
	openStream(t, ledger, "reel-a", 1, 100)
	view := attachFrame(t, ledger, "reel-a", 7, 40)
	if view.Stream != "reel-a" || view.Frame != 7 || view.Bytes != 40 || view.Generation != 1 || view.Sealed {
		t.Fatalf("keyframe = %+v, want frame 7 of forty bytes in generation 1", view)
	}
	if stored, ok := ledger.Keyframe("reel-a", 7); !ok || stored.Bytes != 40 || stored.Sealed {
		t.Fatalf("Keyframe() = %+v/%v, want the registered keyframe", stored, ok)
	}
	if frames := ledger.Keyframes("reel-a"); len(frames) != 1 || frames[0].Frame != 7 {
		t.Fatalf("Keyframes() = %+v, want frame 7", frames)
	}
	if got := ledger.Pending("reel-a"); got != 1 {
		t.Fatalf("Pending() = %d, want 1", got)
	}
	if got := ledger.Spent("reel-a"); got != 0 {
		t.Fatalf("Spent() = %d, want 0 before the seal", got)
	}
	if stats := ledger.Stats(); stats.Keyframes != 1 || stats.Sealed != 0 {
		t.Fatalf("stats = %+v, want one unsealed keyframe", stats)
	}
}

func TestCommitSealsKeyframeAndChargesBytes(t *testing.T) {
	ledger := newTestLedger()
	openStream(t, ledger, "reel-a", 1, 100)
	attachFrame(t, ledger, "reel-a", 7, 40)
	sealed := commitFrame(t, ledger, "reel-a", 7)
	if sealed.Frame != 7 || sealed.Bytes != 40 || !sealed.Sealed || sealed.Generation != 1 {
		t.Fatalf("sealed keyframe = %+v, want frame 7 sealed for forty bytes", sealed)
	}
	if got := ledger.Spent("reel-a"); got != 40 {
		t.Fatalf("Spent() = %d, want 40", got)
	}
	if got := ledger.Remaining("reel-a"); got != 60 {
		t.Fatalf("Remaining() = %d, want 60", got)
	}
	if got := ledger.Outstanding("reel-a"); got != 1 {
		t.Fatalf("Outstanding() = %d, want 1", got)
	}
	if got := ledger.Pending("reel-a"); got != 0 {
		t.Fatalf("Pending() = %d, want 0 after the seal", got)
	}
	if view, ok := ledger.Stream("reel-a"); !ok || view.Spent != 40 || view.Sealed != 1 || view.Keyframes != 1 {
		t.Fatalf("Stream() = %+v/%v, want forty spent bytes over one sealed keyframe", view, ok)
	}
	if stats := ledger.Stats(); stats.Sealed != 1 || stats.Spent != 40 {
		t.Fatalf("stats = %+v, want one seal holding forty bytes", stats)
	}
}

func TestRollbackUnsealsAndRefunds(t *testing.T) {
	ledger := newTestLedger()
	openStream(t, ledger, "reel-a", 1, 100)
	attachFrame(t, ledger, "reel-a", 5, 25)
	commitFrame(t, ledger, "reel-a", 5)
	if err := ledger.Rollback("reel-a", 5); err != nil {
		t.Fatalf("Rollback failed: %v", err)
	}
	if stored, ok := ledger.Keyframe("reel-a", 5); !ok || stored.Sealed {
		t.Fatalf("Keyframe() = %+v/%v, want an unsealed keyframe", stored, ok)
	}
	if got := ledger.Spent("reel-a"); got != 0 {
		t.Fatalf("Spent() = %d, want 0", got)
	}
	if got := ledger.Remaining("reel-a"); got != 100 {
		t.Fatalf("Remaining() = %d, want 100", got)
	}
	if got := ledger.Outstanding("reel-a"); got != 0 {
		t.Fatalf("Outstanding() = %d, want 0", got)
	}
	if got := ledger.Pending("reel-a"); got != 1 {
		t.Fatalf("Pending() = %d, want 1", got)
	}
	if stats := ledger.Stats(); stats.RolledBack != 1 || stats.Sealed != 0 {
		t.Fatalf("stats = %+v, want one rollback and no seal", stats)
	}
	if err := ledger.Rollback("reel-a", 5); !errors.Is(err, impl.ErrKeyframeNotSealed) {
		t.Fatalf("repeated rollback error = %v, want ErrKeyframeNotSealed", err)
	}
}

// Rejections.

func TestAttachRejectsDuplicateZeroAndTombstoned(t *testing.T) {
	ledger := newTestLedger()
	openStream(t, ledger, "reel-a", 1, 100)
	attachFrame(t, ledger, "reel-a", 1, 10)
	if _, err := ledger.Attach("reel-a", 1, 10); !errors.Is(err, impl.ErrKeyframeExists) {
		t.Fatalf("duplicate keyframe error = %v, want ErrKeyframeExists", err)
	}
	if _, err := ledger.Attach("reel-a", 2, 0); !errors.Is(err, impl.ErrInvalidArgument) {
		t.Fatalf("zero size error = %v, want ErrInvalidArgument", err)
	}
	if _, err := ledger.Attach("reel-a", 3, 300); !errors.Is(err, impl.ErrFrameTooLarge) {
		t.Fatalf("oversize keyframe error = %v, want ErrFrameTooLarge", err)
	}
	if _, err := ledger.Attach("reel-missing", 1, 10); !errors.Is(err, impl.ErrStreamNotFound) {
		t.Fatalf("unknown stream error = %v, want ErrStreamNotFound", err)
	}
	attachFrame(t, ledger, "reel-a", 4, 10)
	if err := ledger.Retire("reel-a", 4); err != nil {
		t.Fatalf("Retire failed: %v", err)
	}
	if _, err := ledger.Attach("reel-a", 4, 10); !errors.Is(err, impl.ErrKeyframeRetired) {
		t.Fatalf("attach after retire error = %v, want ErrKeyframeRetired", err)
	}
}

func TestCommitRejectsUnknownDuplicateAndOverCapacity(t *testing.T) {
	ledger := newTestLedger()
	openStream(t, ledger, "reel-a", 1, 100)
	if _, err := ledger.Commit("reel-a", 9); !errors.Is(err, impl.ErrKeyframeNotFound) {
		t.Fatalf("unknown keyframe error = %v, want ErrKeyframeNotFound", err)
	}
	attachFrame(t, ledger, "reel-a", 7, 10)
	attachFrame(t, ledger, "reel-a", 8, 95)
	commitFrame(t, ledger, "reel-a", 7)
	if _, err := ledger.Commit("reel-a", 7); !errors.Is(err, impl.ErrKeyframeSealed) {
		t.Fatalf("duplicate seal error = %v, want ErrKeyframeSealed", err)
	}
	if _, err := ledger.Commit("reel-a", 8); !errors.Is(err, impl.ErrInsufficientBytes) {
		t.Fatalf("over capacity error = %v, want ErrInsufficientBytes", err)
	}
	if got := ledger.Spent("reel-a"); got != 10 {
		t.Fatalf("Spent() after rejections = %d, want 10", got)
	}
	if got := ledger.Outstanding("reel-a"); got != 1 {
		t.Fatalf("Outstanding() after rejections = %d, want 1", got)
	}
	if stats := ledger.Stats(); stats.Rejected == 0 {
		t.Fatalf("stats = %+v, want recorded rejections", stats)
	}
}

// Generation and tombstones.

func TestOpenNextGenerationClearsKeyframes(t *testing.T) {
	ledger := newTestLedger()
	openStream(t, ledger, "reel-a", 1, 100)
	attachFrame(t, ledger, "reel-a", 1, 20)
	commitFrame(t, ledger, "reel-a", 1)
	next := openStream(t, ledger, "reel-a", 2, 70)
	if next.Generation != 2 || next.Capacity != 70 || next.Spent != 0 || next.Keyframes != 0 || next.Sealed != 0 {
		t.Fatalf("stream view = %+v, want generation 2 with a capacity of 70 and no keyframes", next)
	}
	if got := ledger.Spent("reel-a"); got != 0 {
		t.Fatalf("Spent() after the switch = %d, want 0", got)
	}
	if _, ok := ledger.Keyframe("reel-a", 1); ok {
		t.Fatalf("Keyframe() still reports a keyframe of the old generation")
	}
	if got := ledger.Pending("reel-a"); got != 0 {
		t.Fatalf("Pending() after the switch = %d, want 0", got)
	}
	attachFrame(t, ledger, "reel-a", 1, 20)
	commitFrame(t, ledger, "reel-a", 1)
	if got := ledger.Spent("reel-a"); got != 20 {
		t.Fatalf("Spent() after a new seal = %d, want 20", got)
	}
}

func TestRetireWritesTombstoneAndReleasesBytes(t *testing.T) {
	ledger := newTestLedger()
	openStream(t, ledger, "reel-a", 1, 100)
	attachFrame(t, ledger, "reel-a", 3, 10)
	commitFrame(t, ledger, "reel-a", 3)
	if err := ledger.Retire("reel-a", 3); err != nil {
		t.Fatalf("Retire failed: %v", err)
	}
	if !ledger.Retired("reel-a", 3) {
		t.Fatalf("Retired() = false, want true")
	}
	if _, ok := ledger.Keyframe("reel-a", 3); ok {
		t.Fatalf("Keyframe() still reports the retired keyframe")
	}
	if got := ledger.Spent("reel-a"); got != 0 {
		t.Fatalf("Spent() = %d, want 0", got)
	}
	if got := ledger.Remaining("reel-a"); got != 100 {
		t.Fatalf("Remaining() = %d, want 100", got)
	}
	tombstone, ok := ledger.Tombstone("reel-a", 3)
	if !ok || tombstone.Stream != "reel-a" || tombstone.Frame != 3 || tombstone.Generation != 1 || tombstone.Bytes != 10 {
		t.Fatalf("Tombstone() = %+v/%v, want frame 3 of generation 1 with ten bytes", tombstone, ok)
	}
	if got := len(ledger.Tombstones()); got != 1 {
		t.Fatalf("len(Tombstones()) = %d, want 1", got)
	}
	if _, err := ledger.Commit("reel-a", 3); !errors.Is(err, impl.ErrKeyframeRetired) {
		t.Fatalf("commit after retire error = %v, want ErrKeyframeRetired", err)
	}
	if stats := ledger.Stats(); stats.Retired != 1 || stats.Tombstones != 1 {
		t.Fatalf("stats = %+v, want one retirement and one tombstone", stats)
	}
}

func TestRetireRejectsUnknownRepeatedAndTombstoneCap(t *testing.T) {
	limits := testKeyframeLimits()
	limits.MaxTombstones = 1
	ledger := impl.NewKeyframeTombstoneLedger(limits)
	if err := ledger.Retire("reel-missing", 1); !errors.Is(err, impl.ErrKeyframeNotFound) {
		t.Fatalf("unknown retire error = %v, want ErrKeyframeNotFound", err)
	}
	openStream(t, ledger, "reel-a", 1, 50)
	attachFrame(t, ledger, "reel-a", 1, 5)
	if err := ledger.Retire("reel-a", 1); err != nil {
		t.Fatalf("Retire failed: %v", err)
	}
	if err := ledger.Retire("reel-a", 1); !errors.Is(err, impl.ErrKeyframeRetired) {
		t.Fatalf("repeated retire error = %v, want ErrKeyframeRetired", err)
	}
	openStream(t, ledger, "reel-b", 1, 50)
	attachFrame(t, ledger, "reel-b", 9, 5)
	if err := ledger.Retire("reel-b", 9); !errors.Is(err, impl.ErrTombstoneCap) {
		t.Fatalf("tombstone over capacity error = %v, want ErrTombstoneCap", err)
	}
	if ledger.Retired("reel-b", 9) {
		t.Fatalf("Retired() = true after a rejected retire")
	}
	if got := ledger.PruneTombstones(0); got != 1 {
		t.Fatalf("PruneTombstones(0) = %d, want 1", got)
	}
	if err := ledger.Retire("reel-b", 9); err != nil {
		t.Fatalf("Retire after pruning failed: %v", err)
	}
}

// Quotas.

func TestStreamAndKeyframeQuotas(t *testing.T) {
	limits := testKeyframeLimits()
	limits.MaxStreams = 2
	limits.MaxKeyframesPerStream = 2
	ledger := impl.NewKeyframeTombstoneLedger(limits)
	openStream(t, ledger, "reel-a", 1, 50)
	openStream(t, ledger, "reel-b", 1, 50)
	if _, err := ledger.Open("reel-c", 1, 50); !errors.Is(err, impl.ErrStreamCap) {
		t.Fatalf("stream over capacity error = %v, want ErrStreamCap", err)
	}
	attachFrame(t, ledger, "reel-a", 1, 5)
	attachFrame(t, ledger, "reel-a", 2, 5)
	if _, err := ledger.Attach("reel-a", 3, 5); !errors.Is(err, impl.ErrKeyframeCap) {
		t.Fatalf("keyframe over capacity error = %v, want ErrKeyframeCap", err)
	}
	if got := len(ledger.StreamIDs()); got != 2 {
		t.Fatalf("len(StreamIDs()) = %d, want 2", got)
	}
}

// Export and load.

func TestExportLoadRoundTripRestoresLedger(t *testing.T) {
	ledger := newTestLedger()
	openStream(t, ledger, "reel-a", 1, 90)
	attachFrame(t, ledger, "reel-a", 4, 30)
	commitFrame(t, ledger, "reel-a", 4)
	attachFrame(t, ledger, "reel-a", 5, 10)
	openStream(t, ledger, "reel-b", 1, 40)
	attachFrame(t, ledger, "reel-b", 9, 5)
	commitFrame(t, ledger, "reel-b", 9)
	if err := ledger.Retire("reel-b", 9); err != nil {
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
	restored := impl.NewKeyframeTombstoneLedger(testKeyframeLimits())
	if err := restored.LoadLedger(snapshot); err != nil {
		t.Fatalf("LoadLedger failed: %v", err)
	}
	if got := restored.Limits(); got != testKeyframeLimits() {
		t.Fatalf("restored Limits() = %+v, want %+v", got, testKeyframeLimits())
	}
	if got := restored.Generation("reel-a"); got != 1 {
		t.Fatalf("restored Generation() = %d, want 1", got)
	}
	if got := restored.Spent("reel-a"); got != 30 {
		t.Fatalf("restored Spent() = %d, want 30", got)
	}
	if got := restored.Remaining("reel-a"); got != 60 {
		t.Fatalf("restored Remaining() = %d, want 60", got)
	}
	if stored, ok := restored.Keyframe("reel-a", 4); !ok || !stored.Sealed || stored.Bytes != 30 {
		t.Fatalf("restored Keyframe() = %+v/%v, want the sealed thirty byte frame", stored, ok)
	}
	if got := restored.Pending("reel-a"); got != 1 {
		t.Fatalf("restored Pending() = %d, want 1", got)
	}
	tombstone, ok := restored.Tombstone("reel-b", 9)
	if !ok || tombstone.Bytes != 5 || tombstone.Generation != 1 {
		t.Fatalf("restored Tombstone() = %+v/%v, want the five byte frame of generation 1", tombstone, ok)
	}
	if got := len(restored.Tombstones()); got != 1 {
		t.Fatalf("restored len(Tombstones()) = %d, want 1", got)
	}
	if stats := restored.Stats(); stats.Keyframes != 2 || stats.Spent != 30 || stats.Tombstones != 1 {
		t.Fatalf("restored stats = %+v, want two keyframes, thirty spent bytes and one tombstone", stats)
	}
	commitFrame(t, restored, "reel-a", 5)
	if got := restored.Spent("reel-a"); got != 40 {
		t.Fatalf("Spent() after restore and seal = %d, want 40", got)
	}
}

func TestLoadLedgerRejectsMalformedAndKeepsState(t *testing.T) {
	ledger := newTestLedger()
	openStream(t, ledger, "reel-a", 1, 60)
	attachFrame(t, ledger, "reel-a", 1, 12)
	commitFrame(t, ledger, "reel-a", 1)
	if err := ledger.LoadLedger(impl.KeyframeSnapshot{}); !errors.Is(err, impl.ErrBadSnapshot) {
		t.Fatalf("empty snapshot error = %v, want ErrBadSnapshot", err)
	}
	if got := ledger.Spent("reel-a"); got != 12 {
		t.Fatalf("Spent() after rejected load = %d, want 12", got)
	}
	if _, ok := ledger.Keyframe("reel-a", 1); !ok {
		t.Fatalf("Keyframe() missing after rejected load")
	}
	if got := len(ledger.StreamIDs()); got != 1 {
		t.Fatalf("len(StreamIDs()) after rejected load = %d, want 1", got)
	}
}

// Concurrency.

func TestConcurrentRetireDifferentFrames(t *testing.T) {
	ledger := newTestLedger()
	openStream(t, ledger, "reel-a", 1, 1000)
	const workers = 8
	for i := 0; i < workers; i++ {
		attachFrame(t, ledger, "reel-a", uint64(i+1), 1)
	}
	var wg sync.WaitGroup
	errs := make([]error, workers)
	wg.Add(workers)
	for i := 0; i < workers; i++ {
		go func(i int) {
			defer wg.Done()
			errs[i] = ledger.Retire("reel-a", uint64(i+1))
		}(i)
	}
	wg.Wait()
	for i, err := range errs {
		if err != nil {
			t.Fatalf("frame %d retire failed: %v", i+1, err)
		}
	}
	if got := ledger.Spent("reel-a"); got != 0 {
		t.Fatalf("Spent() = %d, want 0", got)
	}
	if got := len(ledger.Tombstones()); got != workers {
		t.Fatalf("len(Tombstones()) = %d, want %d", got, workers)
	}
	if stats := ledger.Stats(); stats.Retired != workers {
		t.Fatalf("stats = %+v, want %d retirements", stats, workers)
	}
}
