package task

import (
	"errors"
	"strconv"
	"sync"
	"testing"

	impl "gsb/batch70-go-game-playlist-generation"
)

func testPlaylistLimits() impl.PlaylistLimits {
	return impl.PlaylistLimits{
		MaxPlaylists:           8,
		MaxTracksPerPlaylist:   4,
		MaxEntriesPerPlaylist:  8,
		MaxTrackWeight:         5,
		MaxEntryDuration:       30000,
		MaxCapacityPerPlaylist: 120000,
		MaxTombstones:          8,
	}
}

func newTestPlaylistLedger() *impl.PlaylistLedger {
	return impl.NewPlaylistLedger(testPlaylistLimits())
}

func openPlaylist(t *testing.T, ledger *impl.PlaylistLedger, id string, generation uint64, capacity int) impl.PlaylistView {
	t.Helper()
	view, err := ledger.Open(id, generation, capacity)
	if err != nil {
		t.Fatalf("Open(%q, %d, %d) failed: %v", id, generation, capacity, err)
	}
	return view
}

func attachTrack(t *testing.T, ledger *impl.PlaylistLedger, id, track, kind string, weight int) impl.TrackView {
	t.Helper()
	view, err := ledger.Attach(id, track, kind, weight)
	if err != nil {
		t.Fatalf("Attach(%q, %q, %q, %d) failed: %v", id, track, kind, weight, err)
	}
	return view
}

func commitEntry(t *testing.T, ledger *impl.PlaylistLedger, id, track, entry string, version uint64, duration int) impl.EntryView {
	t.Helper()
	view, err := ledger.Commit(id, track, entry, version, duration)
	if err != nil {
		t.Fatalf("Commit(%q, %q, %q, %d, %d) failed: %v", id, track, entry, version, duration, err)
	}
	return view
}

// Construction and main lifecycle.

func TestNewLedgerStartsEmptyAndOpensPlaylist(t *testing.T) {
	ledger := newTestPlaylistLedger()
	if got := len(ledger.PlaylistIDs()); got != 0 {
		t.Fatalf("len(PlaylistIDs()) = %d, want 0", got)
	}
	if got := ledger.Used("playlist-a"); got != 0 {
		t.Fatalf("Used() = %d, want 0", got)
	}
	view := openPlaylist(t, ledger, "playlist-a", 1, 120000)
	if view.ID != "playlist-a" || view.Generation != 1 || view.Capacity != 120000 || view.Used != 0 || view.Tracks != 0 || view.Entries != 0 || view.Retired {
		t.Fatalf("playlist view = %+v, want generation 1 with a capacity of 120000", view)
	}
	if got := ledger.Generation("playlist-a"); got != 1 {
		t.Fatalf("Generation() = %d, want 1", got)
	}
	if got := ledger.Remaining("playlist-a"); got != 120000 {
		t.Fatalf("Remaining() = %d, want 120000", got)
	}
	if stats := ledger.Stats(); stats.Playlists != 1 || stats.Used != 0 || stats.Entries != 0 {
		t.Fatalf("stats = %+v, want one playlist without entries", stats)
	}
}

func TestApplyLimitsReplacesAndRejectsInvalid(t *testing.T) {
	ledger := newTestPlaylistLedger()
	limits := impl.PlaylistLimits{
		MaxPlaylists:           3,
		MaxTracksPerPlaylist:   2,
		MaxEntriesPerPlaylist:  4,
		MaxTrackWeight:         2,
		MaxEntryDuration:       10000,
		MaxCapacityPerPlaylist: 50000,
		MaxTombstones:          2,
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
	cases := []impl.PlaylistLimits{
		{MaxPlaylists: 0, MaxTracksPerPlaylist: 2, MaxEntriesPerPlaylist: 4, MaxTrackWeight: 2, MaxEntryDuration: 10000, MaxCapacityPerPlaylist: 50000, MaxTombstones: 2},
		{MaxPlaylists: 3, MaxTracksPerPlaylist: 0, MaxEntriesPerPlaylist: 4, MaxTrackWeight: 2, MaxEntryDuration: 10000, MaxCapacityPerPlaylist: 50000, MaxTombstones: 2},
		{MaxPlaylists: 3, MaxTracksPerPlaylist: 2, MaxEntriesPerPlaylist: 0, MaxTrackWeight: 2, MaxEntryDuration: 10000, MaxCapacityPerPlaylist: 50000, MaxTombstones: 2},
		{MaxPlaylists: 3, MaxTracksPerPlaylist: 2, MaxEntriesPerPlaylist: 4, MaxTrackWeight: 0, MaxEntryDuration: 10000, MaxCapacityPerPlaylist: 50000, MaxTombstones: 2},
		{MaxPlaylists: 3, MaxTracksPerPlaylist: 2, MaxEntriesPerPlaylist: 4, MaxTrackWeight: 2, MaxEntryDuration: 0, MaxCapacityPerPlaylist: 50000, MaxTombstones: 2},
		{MaxPlaylists: 3, MaxTracksPerPlaylist: 2, MaxEntriesPerPlaylist: 4, MaxTrackWeight: 2, MaxEntryDuration: 10000, MaxCapacityPerPlaylist: 0, MaxTombstones: 2},
		{MaxPlaylists: 3, MaxTracksPerPlaylist: 2, MaxEntriesPerPlaylist: 4, MaxTrackWeight: 2, MaxEntryDuration: 10000, MaxCapacityPerPlaylist: 50000, MaxTombstones: 0},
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

func TestAttachRegistersTrack(t *testing.T) {
	ledger := newTestPlaylistLedger()
	openPlaylist(t, ledger, "playlist-a", 1, 90000)
	view := attachTrack(t, ledger, "playlist-a", "main-theme", "audio", 3)
	if view.Playlist != "playlist-a" || view.Track != "main-theme" || view.Kind != "audio" || view.Weight != 3 || view.Generation != 1 {
		t.Fatalf("track = %+v, want an audio track of weight 3", view)
	}
	if got := ledger.TrackWeight("playlist-a", "main-theme"); got != 3 {
		t.Fatalf("TrackWeight() = %d, want 3", got)
	}
	if stored, ok := ledger.Track("playlist-a", "main-theme"); !ok || stored.Kind != "audio" {
		t.Fatalf("Track() = %+v/%v, want the attached track", stored, ok)
	}
	if tracks := ledger.Tracks("playlist-a"); len(tracks) != 1 || tracks[0].Track != "main-theme" {
		t.Fatalf("Tracks() = %+v, want one main-theme track", tracks)
	}
	if stats := ledger.Stats(); stats.Tracks != 1 {
		t.Fatalf("stats = %+v, want one track", stats)
	}
}

func TestCommitAdvancesEntryVersion(t *testing.T) {
	ledger := newTestPlaylistLedger()
	openPlaylist(t, ledger, "playlist-a", 1, 90000)
	attachTrack(t, ledger, "playlist-a", "opening", "video", 1)
	view := commitEntry(t, ledger, "playlist-a", "opening", "intro", 1, 18000)
	if view.Playlist != "playlist-a" || view.Track != "opening" || view.Entry != "intro" || view.Version != 1 || view.Duration != 18000 || view.Generation != 1 {
		t.Fatalf("entry = %+v, want intro version 1 lasting 18000", view)
	}
	if got := ledger.Used("playlist-a"); got != 18000 {
		t.Fatalf("Used() = %d, want 18000", got)
	}
	if got := ledger.Remaining("playlist-a"); got != 72000 {
		t.Fatalf("Remaining() = %d, want 72000", got)
	}
	if got := ledger.EntryCount("playlist-a"); got != 1 {
		t.Fatalf("EntryCount() = %d, want 1", got)
	}
	if stored, ok := ledger.Entry("playlist-a", "intro"); !ok || stored.Duration != 18000 {
		t.Fatalf("Entry() = %+v/%v, want the committed entry", stored, ok)
	}
	if entries := ledger.Entries("playlist-a"); len(entries) != 1 || entries[0].Entry != "intro" {
		t.Fatalf("Entries() = %+v, want one intro entry", entries)
	}
	if stats := ledger.Stats(); stats.Committed != 1 || stats.Entries != 1 || stats.Used != 18000 {
		t.Fatalf("stats = %+v, want one committed entry holding 18000", stats)
	}
}

func TestCommitReplacesLowerVersionAndAdjustsUsage(t *testing.T) {
	ledger := newTestPlaylistLedger()
	openPlaylist(t, ledger, "playlist-a", 1, 60000)
	attachTrack(t, ledger, "playlist-a", "opening", "video", 1)
	commitEntry(t, ledger, "playlist-a", "opening", "intro", 1, 20000)
	view := commitEntry(t, ledger, "playlist-a", "opening", "intro", 2, 30000)
	if view.Version != 2 || view.Duration != 30000 {
		t.Fatalf("entry = %+v, want version 2 lasting 30000", view)
	}
	if got := ledger.Used("playlist-a"); got != 30000 {
		t.Fatalf("Used() = %d, want 30000", got)
	}
	if got := ledger.Remaining("playlist-a"); got != 30000 {
		t.Fatalf("Remaining() = %d, want 30000", got)
	}
	if got := len(ledger.Entries("playlist-a")); got != 1 {
		t.Fatalf("len(Entries()) = %d, want 1", got)
	}
	if stats := ledger.Stats(); stats.Superseded != 1 || stats.Entries != 1 || stats.Used != 30000 {
		t.Fatalf("stats = %+v, want one superseded version", stats)
	}
	commitEntry(t, ledger, "playlist-a", "opening", "intro", 3, 5000)
	if got := ledger.Used("playlist-a"); got != 5000 {
		t.Fatalf("Used() after the shorter version = %d, want 5000", got)
	}
	if stats := ledger.Stats(); stats.Superseded != 2 {
		t.Fatalf("stats = %+v, want two superseded versions", stats)
	}
}

func TestRollbackRemovesCurrentVersion(t *testing.T) {
	ledger := newTestPlaylistLedger()
	openPlaylist(t, ledger, "playlist-a", 1, 60000)
	attachTrack(t, ledger, "playlist-a", "opening", "video", 1)
	commitEntry(t, ledger, "playlist-a", "opening", "intro", 1, 12000)
	if err := ledger.Rollback("playlist-a", "intro", 1); err != nil {
		t.Fatalf("Rollback failed: %v", err)
	}
	if _, ok := ledger.Entry("playlist-a", "intro"); ok {
		t.Fatalf("Entry() still reports the rolled back version")
	}
	if got := ledger.Used("playlist-a"); got != 0 {
		t.Fatalf("Used() = %d, want 0", got)
	}
	if got := ledger.Remaining("playlist-a"); got != 60000 {
		t.Fatalf("Remaining() = %d, want 60000", got)
	}
	if got := ledger.EntryCount("playlist-a"); got != 0 {
		t.Fatalf("EntryCount() = %d, want 0", got)
	}
	if stats := ledger.Stats(); stats.RolledBack != 1 || stats.Entries != 0 || stats.Used != 0 {
		t.Fatalf("stats = %+v, want one rollback and no live entry", stats)
	}
	if err := ledger.Rollback("playlist-a", "intro", 1); !errors.Is(err, impl.ErrEntryNotFound) {
		t.Fatalf("repeated rollback error = %v, want ErrEntryNotFound", err)
	}
}

// Rejections and quotas.

func TestOpenRejectsDuplicateAndStaleGeneration(t *testing.T) {
	ledger := newTestPlaylistLedger()
	openPlaylist(t, ledger, "playlist-a", 1, 50000)
	if _, err := ledger.Open("playlist-a", 1, 50000); !errors.Is(err, impl.ErrPlaylistExists) {
		t.Fatalf("duplicate generation error = %v, want ErrPlaylistExists", err)
	}
	if _, err := ledger.Open("playlist-a", 0, 50000); !errors.Is(err, impl.ErrInvalidArgument) {
		t.Fatalf("zero generation error = %v, want ErrInvalidArgument", err)
	}
	next := openPlaylist(t, ledger, "playlist-a", 2, 60000)
	if next.Generation != 2 {
		t.Fatalf("next generation = %d, want 2", next.Generation)
	}
	if _, err := ledger.Open("playlist-a", 1, 50000); !errors.Is(err, impl.ErrStaleGeneration) {
		t.Fatalf("stale generation error = %v, want ErrStaleGeneration", err)
	}
}

func TestCommitRejectsDuplicateStaleAndUnknownTrack(t *testing.T) {
	ledger := newTestPlaylistLedger()
	openPlaylist(t, ledger, "playlist-a", 1, 90000)
	attachTrack(t, ledger, "playlist-a", "opening", "video", 1)
	commitEntry(t, ledger, "playlist-a", "opening", "intro", 1, 10000)
	if _, err := ledger.Commit("playlist-a", "opening", "intro", 1, 10000); !errors.Is(err, impl.ErrEntryExists) {
		t.Fatalf("duplicate version error = %v, want ErrEntryExists", err)
	}
	commitEntry(t, ledger, "playlist-a", "opening", "intro", 3, 5000)
	if _, err := ledger.Commit("playlist-a", "opening", "intro", 2, 4000); !errors.Is(err, impl.ErrStaleVersion) {
		t.Fatalf("stale version error = %v, want ErrStaleVersion", err)
	}
	if _, err := ledger.Commit("playlist-a", "missing", "intro", 4, 4000); !errors.Is(err, impl.ErrTrackNotFound) {
		t.Fatalf("unknown track error = %v, want ErrTrackNotFound", err)
	}
	if _, err := ledger.Commit("playlist-a", "opening", "intro", 4, 0); !errors.Is(err, impl.ErrInvalidArgument) {
		t.Fatalf("zero duration error = %v, want ErrInvalidArgument", err)
	}
	if _, err := ledger.Commit("playlist-a", "opening", "intro", 4, 40000); !errors.Is(err, impl.ErrEntryTooLong) {
		t.Fatalf("oversized entry error = %v, want ErrEntryTooLong", err)
	}
	if got := ledger.Used("playlist-a"); got != 5000 {
		t.Fatalf("Used() after rejections = %d, want 5000", got)
	}
	if got := len(ledger.Entries("playlist-a")); got != 1 {
		t.Fatalf("len(Entries()) after rejections = %d, want 1", got)
	}
	if stats := ledger.Stats(); stats.Rejected == 0 || stats.Superseded != 1 {
		t.Fatalf("stats = %+v, want recorded rejections", stats)
	}
}

func TestPlaylistTrackEntryQuotaRejectsExtra(t *testing.T) {
	limits := testPlaylistLimits()
	limits.MaxPlaylists = 2
	limits.MaxTracksPerPlaylist = 2
	limits.MaxEntriesPerPlaylist = 2
	limits.MaxCapacityPerPlaylist = 40000
	limits.MaxEntryDuration = 50000
	ledger := impl.NewPlaylistLedger(limits)
	openPlaylist(t, ledger, "playlist-a", 1, 20000)
	openPlaylist(t, ledger, "playlist-b", 1, 20000)
	if _, err := ledger.Open("playlist-c", 1, 20000); !errors.Is(err, impl.ErrPlaylistCap) {
		t.Fatalf("playlist over capacity error = %v, want ErrPlaylistCap", err)
	}
	attachTrack(t, ledger, "playlist-a", "track-1", "audio", 1)
	attachTrack(t, ledger, "playlist-a", "track-2", "video", 1)
	if _, err := ledger.Attach("playlist-a", "track-3", "audio", 1); !errors.Is(err, impl.ErrTrackCap) {
		t.Fatalf("track over capacity error = %v, want ErrTrackCap", err)
	}
	commitEntry(t, ledger, "playlist-a", "track-1", "entry-1", 1, 1000)
	commitEntry(t, ledger, "playlist-a", "track-2", "entry-2", 1, 1000)
	if _, err := ledger.Commit("playlist-a", "track-1", "entry-3", 1, 1000); !errors.Is(err, impl.ErrEntryCap) {
		t.Fatalf("entry over capacity error = %v, want ErrEntryCap", err)
	}
	if _, err := ledger.Commit("playlist-a", "track-1", "entry-1", 2, 39500); !errors.Is(err, impl.ErrCapacityExhausted) {
		t.Fatalf("duration over capacity error = %v, want ErrCapacityExhausted", err)
	}
	if got := ledger.Used("playlist-a"); got != 2000 {
		t.Fatalf("Used() = %d, want 2000", got)
	}
}

// Concurrency.

func TestConcurrentCommitDifferentEntries(t *testing.T) {
	ledger := newTestPlaylistLedger()
	openPlaylist(t, ledger, "playlist-a", 1, 90000)
	attachTrack(t, ledger, "playlist-a", "opening", "video", 1)
	const workers = 8
	var wg sync.WaitGroup
	errs := make([]error, workers)
	wg.Add(workers)
	for i := 0; i < workers; i++ {
		go func(i int) {
			defer wg.Done()
			_, errs[i] = ledger.Commit("playlist-a", "opening", fmtEntry(i), 1, 1000)
		}(i)
	}
	wg.Wait()
	for i, err := range errs {
		if err != nil {
			t.Fatalf("entry %d failed: %v", i, err)
		}
	}
	if got := ledger.Used("playlist-a"); got != workers*1000 {
		t.Fatalf("Used() = %d, want %d", got, workers*1000)
	}
	if got := ledger.EntryCount("playlist-a"); got != workers {
		t.Fatalf("EntryCount() = %d, want %d", got, workers)
	}
	if stats := ledger.Stats(); stats.Committed != workers {
		t.Fatalf("stats = %+v, want %d commits", stats, workers)
	}
	for i := 0; i < workers; i++ {
		if _, ok := ledger.Entry("playlist-a", fmtEntry(i)); !ok {
			t.Fatalf("entry %d missing from the ledger", i)
		}
	}
}

func fmtEntry(i int) string {
	return "entry-" + strconv.Itoa(i)
}
