package task

import (
	"errors"
	"testing"

	impl "gsb/batch70-go-game-playlist-generation"
)

// Generation, tombstone, export and load.

func TestAttachRejectsDuplicateAndZeroWeight(t *testing.T) {
	ledger := newTestPlaylistLedger()
	openPlaylist(t, ledger, "playlist-a", 1, 60000)
	attachTrack(t, ledger, "playlist-a", "main-theme", "audio", 2)
	if _, err := ledger.Attach("playlist-a", "main-theme", "audio", 2); !errors.Is(err, impl.ErrTrackExists) {
		t.Fatalf("duplicate track error = %v, want ErrTrackExists", err)
	}
	if _, err := ledger.Attach("playlist-a", "credits", "text", 0); !errors.Is(err, impl.ErrInvalidArgument) {
		t.Fatalf("zero weight error = %v, want ErrInvalidArgument", err)
	}
	if _, err := ledger.Attach("playlist-a", "credits", "text", 6); !errors.Is(err, impl.ErrInvalidArgument) {
		t.Fatalf("weight over the limit error = %v, want ErrInvalidArgument", err)
	}
	if _, err := ledger.Attach("playlist-missing", "credits", "text", 1); !errors.Is(err, impl.ErrPlaylistNotFound) {
		t.Fatalf("unknown playlist error = %v, want ErrPlaylistNotFound", err)
	}
	if tracks := ledger.Tracks("playlist-a"); len(tracks) != 1 {
		t.Fatalf("Tracks() = %+v, want one track", tracks)
	}
}

func TestOpenNextGenerationTombstonesOldEntries(t *testing.T) {
	ledger := newTestPlaylistLedger()
	openPlaylist(t, ledger, "playlist-a", 1, 50000)
	attachTrack(t, ledger, "playlist-a", "opening", "video", 1)
	commitEntry(t, ledger, "playlist-a", "opening", "intro", 1, 10000)
	commitEntry(t, ledger, "playlist-a", "opening", "credits", 1, 5000)
	if got := ledger.Used("playlist-a"); got != 15000 {
		t.Fatalf("Used() = %d, want 15000", got)
	}
	next := openPlaylist(t, ledger, "playlist-a", 2, 80000)
	if next.Generation != 2 || next.Capacity != 80000 || next.Used != 0 || next.Tracks != 1 || next.Entries != 0 {
		t.Fatalf("playlist view = %+v, want generation 2 with a capacity of 80000 and one track", next)
	}
	if got := ledger.Used("playlist-a"); got != 0 {
		t.Fatalf("Used() after the switch = %d, want 0", got)
	}
	if got := ledger.Remaining("playlist-a"); got != 80000 {
		t.Fatalf("Remaining() after the switch = %d, want 80000", got)
	}
	if _, ok := ledger.Entry("playlist-a", "intro"); ok {
		t.Fatalf("Entry() still reports an entry of the old generation")
	}
	if tracks := ledger.Tracks("playlist-a"); len(tracks) != 1 {
		t.Fatalf("Tracks() = %+v, want the track to survive the switch", tracks)
	}
	tombstones := ledger.Tombstones()
	if len(tombstones) != 1 {
		t.Fatalf("len(Tombstones()) = %d, want 1", len(tombstones))
	}
	if tombstones[0].ID != "playlist-a" || tombstones[0].Generation != 1 || tombstones[0].Tracks != 1 || tombstones[0].Entries != 2 || tombstones[0].Used != 15000 {
		t.Fatalf("tombstone = %+v, want the 15000-unit record of generation 1", tombstones[0])
	}
	if stats := ledger.Stats(); stats.Tombstones != 1 {
		t.Fatalf("stats = %+v, want one tombstone", stats)
	}
	commitEntry(t, ledger, "playlist-a", "opening", "trailer", 1, 2000)
	if got := ledger.Used("playlist-a"); got != 2000 {
		t.Fatalf("Used() after a fresh commit = %d, want 2000", got)
	}
}

func TestTombstoneQuotaAndPrune(t *testing.T) {
	limits := testPlaylistLimits()
	limits.MaxTombstones = 2
	ledger := impl.NewPlaylistLedger(limits)
	openPlaylist(t, ledger, "playlist-a", 1, 30000)
	attachTrack(t, ledger, "playlist-a", "opening", "video", 1)
	commitEntry(t, ledger, "playlist-a", "opening", "intro", 1, 1000)
	openPlaylist(t, ledger, "playlist-a", 2, 30000)
	openPlaylist(t, ledger, "playlist-a", 3, 30000)
	if _, err := ledger.Open("playlist-a", 4, 30000); !errors.Is(err, impl.ErrTombstoneCap) {
		t.Fatalf("tombstone over capacity error = %v, want ErrTombstoneCap", err)
	}
	if got := ledger.Generation("playlist-a"); got != 3 {
		t.Fatalf("Generation() after a rejected switch = %d, want 3", got)
	}
	if got := ledger.PruneTombstones(1); got != 1 {
		t.Fatalf("PruneTombstones(1) = %d, want 1", got)
	}
	if got := len(ledger.Tombstones()); got != 1 {
		t.Fatalf("len(Tombstones()) = %d, want 1", got)
	}
	openPlaylist(t, ledger, "playlist-a", 4, 30000)
	if got := ledger.Generation("playlist-a"); got != 4 {
		t.Fatalf("Generation() after the switch = %d, want 4", got)
	}
	if tombstone, ok := ledger.Tombstone("playlist-a"); !ok || tombstone.Generation != 3 {
		t.Fatalf("Tombstone() = %+v/%v, want the newest record of generation 3", tombstone, ok)
	}
	if got := ledger.PruneTombstones(0); got != 2 {
		t.Fatalf("PruneTombstones(0) = %d, want 2", got)
	}
	if got := len(ledger.Tombstones()); got != 0 {
		t.Fatalf("len(Tombstones()) = %d, want 0", got)
	}
}

func TestRetireWritesTombstoneAndPrune(t *testing.T) {
	ledger := newTestPlaylistLedger()
	openPlaylist(t, ledger, "playlist-a", 1, 50000)
	attachTrack(t, ledger, "playlist-a", "opening", "video", 1)
	commitEntry(t, ledger, "playlist-a", "opening", "intro", 1, 2000)
	if err := ledger.Retire("playlist-a"); !errors.Is(err, impl.ErrPlaylistBusy) {
		t.Fatalf("retire with entries error = %v, want ErrPlaylistBusy", err)
	}
	if err := ledger.Rollback("playlist-a", "intro", 1); err != nil {
		t.Fatalf("Rollback failed: %v", err)
	}
	if err := ledger.Retire("playlist-a"); err != nil {
		t.Fatalf("Retire failed: %v", err)
	}
	if !ledger.Retired("playlist-a") {
		t.Fatalf("Retired() = false, want true")
	}
	if view, ok := ledger.Playlist("playlist-a"); !ok || !view.Retired || view.Used != 0 {
		t.Fatalf("Playlist() = %+v/%v, want a clean retired playlist", view, ok)
	}
	tombstone, ok := ledger.Tombstone("playlist-a")
	if !ok || tombstone.ID != "playlist-a" || tombstone.Generation != 1 || tombstone.Tracks != 1 || tombstone.Entries != 0 || tombstone.Used != 0 {
		t.Fatalf("Tombstone() = %+v/%v, want a clean tombstone of generation 1", tombstone, ok)
	}
	if got := ledger.Stats().Retired; got != 1 {
		t.Fatalf("stats.Retired = %d, want 1", got)
	}
	if _, err := ledger.Commit("playlist-a", "opening", "intro", 2, 1000); !errors.Is(err, impl.ErrPlaylistRetired) {
		t.Fatalf("commit after retire error = %v, want ErrPlaylistRetired", err)
	}
	if _, err := ledger.Attach("playlist-a", "credits", "text", 1); !errors.Is(err, impl.ErrPlaylistRetired) {
		t.Fatalf("attach after retire error = %v, want ErrPlaylistRetired", err)
	}
	for _, id := range []string{"playlist-b", "playlist-c"} {
		openPlaylist(t, ledger, id, 1, 20000)
		if err := ledger.Retire(id); err != nil {
			t.Fatalf("Retire(%q) failed: %v", id, err)
		}
	}
	if got := len(ledger.Tombstones()); got != 3 {
		t.Fatalf("len(Tombstones()) = %d, want 3", got)
	}
	if got := ledger.PruneTombstones(2); got != 1 {
		t.Fatalf("PruneTombstones(2) = %d, want 1", got)
	}
	if _, ok := ledger.Tombstone("playlist-a"); ok {
		t.Fatalf("Tombstone() still reports the pruned playlist")
	}
	if got := ledger.PruneTombstones(0); got != 2 {
		t.Fatalf("PruneTombstones(0) = %d, want 2", got)
	}
}

func TestRetireRejectsUnknownAndRepeated(t *testing.T) {
	ledger := newTestPlaylistLedger()
	if err := ledger.Retire("playlist-missing"); !errors.Is(err, impl.ErrPlaylistNotFound) {
		t.Fatalf("unknown retire error = %v, want ErrPlaylistNotFound", err)
	}
	openPlaylist(t, ledger, "playlist-a", 1, 20000)
	if err := ledger.Retire("playlist-a"); err != nil {
		t.Fatalf("Retire failed: %v", err)
	}
	if err := ledger.Retire("playlist-a"); !errors.Is(err, impl.ErrPlaylistRetired) {
		t.Fatalf("repeated retire error = %v, want ErrPlaylistRetired", err)
	}
	if got := len(ledger.Tombstones()); got != 1 {
		t.Fatalf("len(Tombstones()) = %d, want 1", got)
	}
}

func TestExportLoadRoundTripRestoresLedger(t *testing.T) {
	ledger := newTestPlaylistLedger()
	openPlaylist(t, ledger, "playlist-a", 1, 60000)
	attachTrack(t, ledger, "playlist-a", "main-theme", "audio", 2)
	commitEntry(t, ledger, "playlist-a", "main-theme", "intro", 1, 8000)
	openPlaylist(t, ledger, "playlist-b", 1, 30000)
	attachTrack(t, ledger, "playlist-b", "credits", "text", 1)
	commitEntry(t, ledger, "playlist-b", "credits", "outro", 1, 2000)
	if err := ledger.Rollback("playlist-b", "outro", 1); err != nil {
		t.Fatalf("Rollback failed: %v", err)
	}
	if err := ledger.Retire("playlist-b"); err != nil {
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
	restored := impl.NewPlaylistLedger(testPlaylistLimits())
	if err := restored.LoadLedger(snapshot); err != nil {
		t.Fatalf("LoadLedger failed: %v", err)
	}
	if got := restored.Limits(); got != testPlaylistLimits() {
		t.Fatalf("restored Limits() = %+v, want %+v", got, testPlaylistLimits())
	}
	if got := restored.Generation("playlist-a"); got != 1 {
		t.Fatalf("restored Generation() = %d, want 1", got)
	}
	if got := restored.Used("playlist-a"); got != 8000 {
		t.Fatalf("restored Used() = %d, want 8000", got)
	}
	if got := restored.Remaining("playlist-a"); got != 52000 {
		t.Fatalf("restored Remaining() = %d, want 52000", got)
	}
	if entry, ok := restored.Entry("playlist-a", "intro"); !ok || entry.Duration != 8000 {
		t.Fatalf("restored Entry() = %+v/%v, want the intro of 8000", entry, ok)
	}
	if got := restored.EntryCount("playlist-a"); got != 1 {
		t.Fatalf("restored EntryCount() = %d, want 1", got)
	}
	if !restored.Retired("playlist-b") {
		t.Fatalf("restored Retired(playlist-b) = false, want true")
	}
	tombstones := restored.Tombstones()
	if len(tombstones) != 1 || tombstones[0].ID != "playlist-b" || tombstones[0].Used != 0 {
		t.Fatalf("restored Tombstones() = %+v, want the clean playlist-b record", tombstones)
	}
	if stats := restored.Stats(); stats.Used != 8000 || stats.Entries != 1 || stats.Tombstones != 1 {
		t.Fatalf("restored stats = %+v, want 8000 used and one tombstone", stats)
	}
	commitEntry(t, restored, "playlist-a", "main-theme", "intro", 2, 2000)
	if got := restored.Used("playlist-a"); got != 2000 {
		t.Fatalf("Used() after restore and advance = %d, want 2000", got)
	}
	if _, err := restored.Commit("playlist-b", "credits", "outro", 2, 1000); !errors.Is(err, impl.ErrPlaylistRetired) {
		t.Fatalf("commit on the restored retired playlist error = %v, want ErrPlaylistRetired", err)
	}
}

func TestLoadLedgerRejectsMalformedAndKeepsState(t *testing.T) {
	ledger := newTestPlaylistLedger()
	openPlaylist(t, ledger, "playlist-a", 1, 40000)
	attachTrack(t, ledger, "playlist-a", "main-theme", "audio", 1)
	commitEntry(t, ledger, "playlist-a", "main-theme", "intro", 1, 2000)
	if err := ledger.LoadLedger(impl.PlaylistSnapshot{}); !errors.Is(err, impl.ErrBadSnapshot) {
		t.Fatalf("empty snapshot error = %v, want ErrBadSnapshot", err)
	}
	if got := ledger.Used("playlist-a"); got != 2000 {
		t.Fatalf("Used() after rejected load = %d, want 2000", got)
	}
	if _, ok := ledger.Entry("playlist-a", "intro"); !ok {
		t.Fatalf("Entry() missing after rejected load")
	}
	if got := len(ledger.PlaylistIDs()); got != 1 {
		t.Fatalf("len(PlaylistIDs()) after rejected load = %d, want 1", got)
	}
}
