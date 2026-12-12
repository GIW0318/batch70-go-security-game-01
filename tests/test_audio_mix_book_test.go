package task

import (
	"errors"
	"testing"

	impl "gsb/batch70-go-game-audio-mix-quota"
)

func testMixLimits() impl.MixLimits {
	return impl.MixLimits{
		MaxVoices:           8,
		MaxChannelsPerVoice: 4,
		MaxUnitsPerVoice:    1000,
		MaxOccupancyUnits:   64,
		MaxOutstanding:      16,
		MaxTombstones:       8,
	}
}

func newTestBook() *impl.AudioMixBook {
	return impl.NewAudioMixBook(testMixLimits())
}

func openVoice(t *testing.T, book *impl.AudioMixBook, id string, generation uint64, capacity int) impl.VoiceView {
	t.Helper()
	view, err := book.Open(id, generation, capacity)
	if err != nil {
		t.Fatalf("Open(%q, %d, %d) failed: %v", id, generation, capacity, err)
	}
	return view
}

func attachChannel(t *testing.T, book *impl.AudioMixBook, id, channel string, width int) impl.ChannelView {
	t.Helper()
	view, err := book.Attach(id, channel, width)
	if err != nil {
		t.Fatalf("Attach(%q, %q, %d) failed: %v", id, channel, width, err)
	}
	return view
}

func occupyUnits(t *testing.T, book *impl.AudioMixBook, id, channel string, occupancy uint64, units int) impl.OccupancyView {
	t.Helper()
	view, err := book.Commit(id, channel, occupancy, units)
	if err != nil {
		t.Fatalf("Commit(%q, %q, %d, %d) failed: %v", id, channel, occupancy, units, err)
	}
	return view
}

// Construction and limits.

func TestNewBookStartsEmptyAndOpensVoice(t *testing.T) {
	book := newTestBook()
	if got := len(book.VoiceIDs()); got != 0 {
		t.Fatalf("len(VoiceIDs()) = %d, want 0", got)
	}
	if got := book.Occupied("voice-a"); got != 0 {
		t.Fatalf("Occupied() = %d, want 0", got)
	}
	view := openVoice(t, book, "voice-a", 1, 44)
	if view.ID != "voice-a" || view.Generation != 1 || view.Capacity != 44 || view.Occupied != 0 || view.Channels != 0 || view.Retired {
		t.Fatalf("voice view = %+v, want generation 1 with a capacity of 44", view)
	}
	if got := book.Generation("voice-a"); got != 1 {
		t.Fatalf("Generation() = %d, want 1", got)
	}
	if stats := book.Stats(); stats.Voices != 1 || stats.Occupied != 0 || stats.Committed != 0 {
		t.Fatalf("stats = %+v, want one voice without occupancies", stats)
	}
}

func TestApplyLimitsReplacesAndRejectsInvalid(t *testing.T) {
	book := newTestBook()
	limits := impl.MixLimits{
		MaxVoices:           3,
		MaxChannelsPerVoice: 2,
		MaxUnitsPerVoice:    50,
		MaxOccupancyUnits:   8,
		MaxOutstanding:      4,
		MaxTombstones:       2,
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
	cases := []impl.MixLimits{
		{MaxVoices: 0, MaxChannelsPerVoice: 2, MaxUnitsPerVoice: 50, MaxOccupancyUnits: 8, MaxOutstanding: 4, MaxTombstones: 2},
		{MaxVoices: 3, MaxChannelsPerVoice: 0, MaxUnitsPerVoice: 50, MaxOccupancyUnits: 8, MaxOutstanding: 4, MaxTombstones: 2},
		{MaxVoices: 3, MaxChannelsPerVoice: 2, MaxUnitsPerVoice: 0, MaxOccupancyUnits: 8, MaxOutstanding: 4, MaxTombstones: 2},
		{MaxVoices: 3, MaxChannelsPerVoice: 2, MaxUnitsPerVoice: 50, MaxOccupancyUnits: 0, MaxOutstanding: 4, MaxTombstones: 2},
		{MaxVoices: 3, MaxChannelsPerVoice: 2, MaxUnitsPerVoice: 50, MaxOccupancyUnits: 8, MaxOutstanding: 0, MaxTombstones: 2},
		{MaxVoices: 3, MaxChannelsPerVoice: 2, MaxUnitsPerVoice: 50, MaxOccupancyUnits: 8, MaxOutstanding: 4, MaxTombstones: 0},
	}
	for i, invalid := range cases {
		if _, err := book.ApplyLimits(invalid); !errors.Is(err, impl.ErrInvalidArgument) {
			t.Fatalf("case %d: ApplyLimits error = %v, want ErrInvalidArgument", i, err)
		}
	}
	if got := book.Limits(); got != limits {
		t.Fatalf("Limits() = %+v, want the accepted bounds", got)
	}
}

// Main lifecycle.

func TestOpenRegistersVoiceCapacity(t *testing.T) {
	book := newTestBook()
	view := openVoice(t, book, "voice-a", 1, 72)
	if view.ID != "voice-a" || view.Generation != 1 || view.Capacity != 72 || view.Occupied != 0 || view.Channels != 0 || view.Retired {
		t.Fatalf("voice view = %+v, want generation 1 with a capacity of 72", view)
	}
	if stored, ok := book.Voice("voice-a"); !ok || stored.Capacity != 72 || stored.Generation != 1 {
		t.Fatalf("Voice() = %+v/%v, want the registered voice", stored, ok)
	}
	if ids := book.VoiceIDs(); len(ids) != 1 || ids[0] != "voice-a" {
		t.Fatalf("VoiceIDs() = %+v, want [voice-a]", ids)
	}
	if got := book.Remaining("voice-a"); got != 72 {
		t.Fatalf("Remaining() = %d, want 72", got)
	}
	if stats := book.Stats(); stats.Voices != 1 || stats.Channels != 0 || stats.Occupied != 0 {
		t.Fatalf("stats = %+v, want one voice without channels", stats)
	}
}

func TestAttachRegistersChannelWidth(t *testing.T) {
	book := newTestBook()
	openVoice(t, book, "voice-a", 1, 90)
	view := attachChannel(t, book, "voice-a", "front-left", 3)
	if view.Voice != "voice-a" || view.Channel != "front-left" || view.Width != 3 || view.Generation != 1 {
		t.Fatalf("channel = %+v, want front-left with width 3", view)
	}
	if stored, ok := book.Channel("voice-a", "front-left"); !ok || stored.Width != 3 {
		t.Fatalf("Channel() = %+v/%v, want the attached strip", stored, ok)
	}
	if channels := book.Channels("voice-a"); len(channels) != 1 || channels[0].Channel != "front-left" {
		t.Fatalf("Channels() = %+v, want one front-left strip", channels)
	}
	if voice, ok := book.Voice("voice-a"); !ok || voice.Channels != 1 {
		t.Fatalf("Voice() = %+v/%v, want one attached channel", voice, ok)
	}
	if stats := book.Stats(); stats.Channels != 1 {
		t.Fatalf("stats = %+v, want one channel", stats)
	}
}

func TestCommitOccupiesChannelOccupancy(t *testing.T) {
	book := newTestBook()
	openVoice(t, book, "voice-a", 1, 120)
	attachChannel(t, book, "voice-a", "front-left", 4)
	occupancy := occupyUnits(t, book, "voice-a", "front-left", 9, 6)
	if occupancy.Voice != "voice-a" || occupancy.Channel != "front-left" || occupancy.Occupancy != 9 || occupancy.Units != 6 || occupancy.Occupied != 24 || occupancy.Generation != 1 {
		t.Fatalf("occupancy = %+v, want six units costing 24", occupancy)
	}
	if got := book.Occupied("voice-a"); got != 24 {
		t.Fatalf("Occupied() = %d, want 24", got)
	}
	if got := book.Remaining("voice-a"); got != 96 {
		t.Fatalf("Remaining() = %d, want 96", got)
	}
	if stored, ok := book.Occupancy("voice-a", 9); !ok || stored.Occupied != 24 {
		t.Fatalf("Occupancy() = %+v/%v, want the occupied occupancy", stored, ok)
	}
	if occupancies := book.Occupancies("voice-a"); len(occupancies) != 1 || occupancies[0].Occupancy != 9 {
		t.Fatalf("Occupancies() = %+v, want occupancy 9", occupancies)
	}
	if stats := book.Stats(); stats.Committed != 1 || stats.Occupied != 24 {
		t.Fatalf("stats = %+v, want one occupancy holding 24", stats)
	}
}

func TestRollbackReclaimsOccupiedChannels(t *testing.T) {
	book := newTestBook()
	openVoice(t, book, "voice-a", 1, 120)
	attachChannel(t, book, "voice-a", "front-left", 2)
	occupyUnits(t, book, "voice-a", "front-left", 4, 7)
	if err := book.Rollback("voice-a", 4); err != nil {
		t.Fatalf("Rollback failed: %v", err)
	}
	if _, ok := book.Occupancy("voice-a", 4); ok {
		t.Fatalf("Occupancy() still reports the rolled back occupancy")
	}
	if got := book.Occupied("voice-a"); got != 0 {
		t.Fatalf("Occupied() = %d, want 0", got)
	}
	if got := book.Remaining("voice-a"); got != 120 {
		t.Fatalf("Remaining() = %d, want 120", got)
	}
	if stats := book.Stats(); stats.RolledBack != 1 || stats.Occupied != 0 {
		t.Fatalf("stats = %+v, want one rollback and no held units", stats)
	}
}

func TestOpenNextGenerationClearsOccupancies(t *testing.T) {
	book := newTestBook()
	openVoice(t, book, "voice-a", 1, 60)
	attachChannel(t, book, "voice-a", "front-left", 1)
	occupyUnits(t, book, "voice-a", "front-left", 1, 5)
	occupyUnits(t, book, "voice-a", "front-left", 2, 5)
	if got := book.Occupied("voice-a"); got != 10 {
		t.Fatalf("Occupied() = %d, want 10", got)
	}
	next := openVoice(t, book, "voice-a", 2, 90)
	if next.Generation != 2 || next.Capacity != 90 || next.Occupied != 0 || next.Channels != 1 {
		t.Fatalf("voice view = %+v, want generation 2 with a capacity of 90 and one channel", next)
	}
	if got := book.Remaining("voice-a"); got != 90 {
		t.Fatalf("Remaining() after the switch = %d, want 90", got)
	}
	if _, ok := book.Occupancy("voice-a", 1); ok {
		t.Fatalf("Occupancy() still reports an occupancy of the old generation")
	}
	if channels := book.Channels("voice-a"); len(channels) != 1 {
		t.Fatalf("Channels() = %+v, want the strip to survive the switch", channels)
	}
	occupyUnits(t, book, "voice-a", "front-left", 3, 2)
	if got := book.Remaining("voice-a"); got != 88 {
		t.Fatalf("Remaining() = %d, want 88", got)
	}
}

// Rejections.

func TestOpenRejectsDuplicateAndStaleGeneration(t *testing.T) {
	book := newTestBook()
	openVoice(t, book, "voice-a", 1, 60)
	if _, err := book.Open("voice-a", 1, 60); !errors.Is(err, impl.ErrVoiceExists) {
		t.Fatalf("duplicate generation error = %v, want ErrVoiceExists", err)
	}
	if _, err := book.Open("voice-a", 0, 60); !errors.Is(err, impl.ErrInvalidArgument) {
		t.Fatalf("zero generation error = %v, want ErrInvalidArgument", err)
	}
	next := openVoice(t, book, "voice-a", 2, 70)
	if next.Generation != 2 {
		t.Fatalf("next generation = %d, want 2", next.Generation)
	}
	if _, err := book.Open("voice-a", 1, 60); !errors.Is(err, impl.ErrStaleGeneration) {
		t.Fatalf("stale generation error = %v, want ErrStaleGeneration", err)
	}
}

func TestAttachRejectsDuplicateZeroWidthAndUnknown(t *testing.T) {
	book := newTestBook()
	openVoice(t, book, "voice-a", 1, 80)
	attachChannel(t, book, "voice-a", "front-left", 2)
	if _, err := book.Attach("voice-a", "front-left", 2); !errors.Is(err, impl.ErrChannelExists) {
		t.Fatalf("duplicate channel error = %v, want ErrChannelExists", err)
	}
	if _, err := book.Attach("voice-a", "front-right", 0); !errors.Is(err, impl.ErrInvalidArgument) {
		t.Fatalf("zero width error = %v, want ErrInvalidArgument", err)
	}
	if _, err := book.Attach("voice-missing", "front-right", 1); !errors.Is(err, impl.ErrVoiceNotFound) {
		t.Fatalf("unknown voice error = %v, want ErrVoiceNotFound", err)
	}
	if channels := book.Channels("voice-a"); len(channels) != 1 {
		t.Fatalf("Channels() = %+v, want one channel", channels)
	}
}
