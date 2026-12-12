package task

import (
	"errors"
	"sync"
	"testing"

	impl "gsb/batch70-go-game-audio-mix-quota"
)

func mixVoiceID(i int) string {
	return "voice-" + string(rune('a'+i))
}

// Rejections.

func TestCommitRejectsDuplicateOversizeAndExhausted(t *testing.T) {
	book := newTestBook()
	openVoice(t, book, "voice-a", 1, 10)
	attachChannel(t, book, "voice-a", "front-left", 2)
	occupyUnits(t, book, "voice-a", "front-left", 1, 5)
	if _, err := book.Commit("voice-a", "front-left", 1, 5); !errors.Is(err, impl.ErrOccupancyExists) {
		t.Fatalf("duplicate occupancy error = %v, want ErrOccupancyExists", err)
	}
	if _, err := book.Commit("voice-a", "front-left", 2, 65); !errors.Is(err, impl.ErrOccupancyLarge) {
		t.Fatalf("oversize occupancy error = %v, want ErrOccupancyLarge", err)
	}
	if _, err := book.Commit("voice-a", "front-left", 3, 1); !errors.Is(err, impl.ErrUnitsExhausted) {
		t.Fatalf("exhausted units error = %v, want ErrUnitsExhausted", err)
	}
	if _, err := book.Commit("voice-a", "rear", 4, 1); !errors.Is(err, impl.ErrChannelNotFound) {
		t.Fatalf("unknown channel error = %v, want ErrChannelNotFound", err)
	}
	if _, err := book.Commit("voice-missing", "front-left", 5, 1); !errors.Is(err, impl.ErrVoiceNotFound) {
		t.Fatalf("unknown voice error = %v, want ErrVoiceNotFound", err)
	}
	if got := book.Occupied("voice-a"); got != 10 {
		t.Fatalf("Occupied() after rejections = %d, want 10", got)
	}
	if stats := book.Stats(); stats.Committed != 1 || stats.Rejected == 0 {
		t.Fatalf("stats = %+v, want one occupancy and recorded rejections", stats)
	}
}

// Quotas.

func TestQuotaRejectsExtraVoiceChannelAndOccupancy(t *testing.T) {
	voiceLimits := testMixLimits()
	voiceLimits.MaxVoices = 2
	voiceBook := impl.NewAudioMixBook(voiceLimits)
	openVoice(t, voiceBook, "voice-a", 1, 20)
	openVoice(t, voiceBook, "voice-b", 1, 20)
	if _, err := voiceBook.Open("voice-c", 1, 20); !errors.Is(err, impl.ErrVoiceCap) {
		t.Fatalf("voice over capacity error = %v, want ErrVoiceCap", err)
	}

	channelLimits := testMixLimits()
	channelLimits.MaxChannelsPerVoice = 2
	channelBook := impl.NewAudioMixBook(channelLimits)
	openVoice(t, channelBook, "voice-a", 1, 60)
	attachChannel(t, channelBook, "voice-a", "front-left", 1)
	attachChannel(t, channelBook, "voice-a", "front-right", 1)
	if _, err := channelBook.Attach("voice-a", "rear", 1); !errors.Is(err, impl.ErrChannelCap) {
		t.Fatalf("channel over capacity error = %v, want ErrChannelCap", err)
	}

	occupancyLimits := testMixLimits()
	occupancyLimits.MaxOutstanding = 2
	occupancyBook := impl.NewAudioMixBook(occupancyLimits)
	openVoice(t, occupancyBook, "voice-a", 1, 100)
	attachChannel(t, occupancyBook, "voice-a", "front-left", 1)
	occupyUnits(t, occupancyBook, "voice-a", "front-left", 1, 1)
	occupyUnits(t, occupancyBook, "voice-a", "front-left", 2, 1)
	if _, err := occupancyBook.Commit("voice-a", "front-left", 3, 1); !errors.Is(err, impl.ErrOutstandingCap) {
		t.Fatalf("occupancy over capacity error = %v, want ErrOutstandingCap", err)
	}
	if occupancies := occupancyBook.Occupancies("voice-a"); len(occupancies) != 2 {
		t.Fatalf("Occupancies() = %+v, want two occupied occupancies", occupancies)
	}
}

// Tombstones.

func TestRetireRejectsBusyAndWritesTombstone(t *testing.T) {
	limits := testMixLimits()
	limits.MaxTombstones = 1
	book := impl.NewAudioMixBook(limits)
	if err := book.Retire("voice-missing"); !errors.Is(err, impl.ErrVoiceNotFound) {
		t.Fatalf("unknown retire error = %v, want ErrVoiceNotFound", err)
	}
	openVoice(t, book, "voice-a", 1, 20)
	attachChannel(t, book, "voice-a", "front-left", 1)
	occupyUnits(t, book, "voice-a", "front-left", 1, 2)
	if err := book.Retire("voice-a"); !errors.Is(err, impl.ErrVoiceBusy) {
		t.Fatalf("retire with an occupancy error = %v, want ErrVoiceBusy", err)
	}
	if err := book.Rollback("voice-a", 1); err != nil {
		t.Fatalf("Rollback failed: %v", err)
	}
	if err := book.Retire("voice-a"); err != nil {
		t.Fatalf("Retire failed: %v", err)
	}
	if !book.Retired("voice-a") {
		t.Fatalf("Retired() = false, want true")
	}
	tombstone, ok := book.Tombstone("voice-a")
	if !ok || tombstone.ID != "voice-a" || tombstone.Generation != 1 || tombstone.Occupancies != 1 || tombstone.Occupied != 0 {
		t.Fatalf("Tombstone() = %+v/%v, want a clean tombstone of generation 1", tombstone, ok)
	}
	if _, err := book.Commit("voice-a", "front-left", 2, 1); !errors.Is(err, impl.ErrVoiceRetired) {
		t.Fatalf("commit after retire error = %v, want ErrVoiceRetired", err)
	}
	if err := book.Retire("voice-a"); !errors.Is(err, impl.ErrVoiceRetired) {
		t.Fatalf("repeated retire error = %v, want ErrVoiceRetired", err)
	}
	openVoice(t, book, "voice-b", 1, 20)
	if err := book.Retire("voice-b"); !errors.Is(err, impl.ErrTombstoneCap) {
		t.Fatalf("tombstone over capacity error = %v, want ErrTombstoneCap", err)
	}
	if book.Retired("voice-b") {
		t.Fatalf("Retired() = true after a rejected retire")
	}
	if got := book.PruneTombstones(0); got != 1 {
		t.Fatalf("PruneTombstones(0) = %d, want 1", got)
	}
	if err := book.Retire("voice-b"); err != nil {
		t.Fatalf("Retire after pruning failed: %v", err)
	}
}

// Export and load.

func TestExportLoadRoundTripRestoresBook(t *testing.T) {
	book := newTestBook()
	openVoice(t, book, "voice-a", 1, 90)
	attachChannel(t, book, "voice-a", "front-left", 2)
	occupyUnits(t, book, "voice-a", "front-left", 5, 4)
	openVoice(t, book, "voice-b", 1, 40)
	attachChannel(t, book, "voice-b", "rear", 1)
	occupyUnits(t, book, "voice-b", "rear", 6, 3)
	if err := book.Rollback("voice-b", 6); err != nil {
		t.Fatalf("Rollback failed: %v", err)
	}
	if err := book.Retire("voice-b"); err != nil {
		t.Fatalf("Retire failed: %v", err)
	}
	snapshot, err := book.ExportLedger()
	if err != nil {
		t.Fatalf("ExportLedger failed: %v", err)
	}
	if got := book.CachedBytes(); got <= 0 {
		t.Fatalf("CachedBytes() = %d, want a positive byte count", got)
	}
	restored := impl.NewAudioMixBook(testMixLimits())
	if err := restored.LoadLedger(snapshot); err != nil {
		t.Fatalf("LoadLedger failed: %v", err)
	}
	if got := restored.Limits(); got != testMixLimits() {
		t.Fatalf("restored Limits() = %+v, want %+v", got, testMixLimits())
	}
	if got := restored.Generation("voice-a"); got != 1 {
		t.Fatalf("restored Generation() = %d, want 1", got)
	}
	if got := restored.Occupied("voice-a"); got != 8 {
		t.Fatalf("restored Occupied() = %d, want 8", got)
	}
	if got := restored.Remaining("voice-a"); got != 82 {
		t.Fatalf("restored Remaining() = %d, want 82", got)
	}
	if occupancy, ok := restored.Occupancy("voice-a", 5); !ok || occupancy.Occupied != 8 {
		t.Fatalf("restored Occupancy() = %+v/%v, want the eight-unit occupancy", occupancy, ok)
	}
	if tombstones := restored.Tombstones(); len(tombstones) != 1 || tombstones[0] != "voice-b" {
		t.Fatalf("restored Tombstones() = %+v, want [voice-b]", tombstones)
	}
	if stats := restored.Stats(); stats.Occupied != 8 || stats.Tombstones != 1 {
		t.Fatalf("restored stats = %+v, want eight held units and one tombstone", stats)
	}
	occupyUnits(t, restored, "voice-a", "front-left", 7, 2)
	if got := restored.Occupied("voice-a"); got != 12 {
		t.Fatalf("Occupied() after restore and commit = %d, want 12", got)
	}
}

func TestLoadLedgerRejectsMalformedAndKeepsState(t *testing.T) {
	book := newTestBook()
	openVoice(t, book, "voice-a", 1, 60)
	attachChannel(t, book, "voice-a", "front-left", 1)
	occupyUnits(t, book, "voice-a", "front-left", 1, 3)
	if err := book.LoadLedger(impl.MixSnapshot{}); !errors.Is(err, impl.ErrBadSnapshot) {
		t.Fatalf("empty snapshot error = %v, want ErrBadSnapshot", err)
	}
	if got := book.Occupied("voice-a"); got != 3 {
		t.Fatalf("Occupied() after rejected load = %d, want 3", got)
	}
	if _, ok := book.Occupancy("voice-a", 1); !ok {
		t.Fatalf("Occupancy() missing after rejected load")
	}
	if channels := book.Channels("voice-a"); len(channels) != 1 {
		t.Fatalf("Channels() after rejected load = %+v, want one strip", channels)
	}
	if got := len(book.VoiceIDs()); got != 1 {
		t.Fatalf("len(VoiceIDs()) after rejected load = %d, want 1", got)
	}
}

// Concurrency.

func TestConcurrentCommitDifferentVoices(t *testing.T) {
	book := newTestBook()
	const workers = 8
	for i := 0; i < workers; i++ {
		openVoice(t, book, mixVoiceID(i), 1, 100)
		attachChannel(t, book, mixVoiceID(i), "front-left", 1)
	}
	var wg sync.WaitGroup
	errs := make([]error, workers)
	wg.Add(workers)
	for i := 0; i < workers; i++ {
		go func(i int) {
			defer wg.Done()
			_, errs[i] = book.Commit(mixVoiceID(i), "front-left", 1, 1)
		}(i)
	}
	wg.Wait()
	for i, err := range errs {
		if err != nil {
			t.Fatalf("voice %d occupy failed: %v", i, err)
		}
	}
	for i := 0; i < workers; i++ {
		if got := book.Occupied(mixVoiceID(i)); got != 1 {
			t.Fatalf("Occupied(%q) = %d, want 1", mixVoiceID(i), got)
		}
	}
	if stats := book.Stats(); stats.Committed != workers || stats.Occupied != workers {
		t.Fatalf("stats = %+v, want %d occupancies holding %d units", stats, workers, workers)
	}
}
