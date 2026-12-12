package task

import (
	"errors"
	"sync"
	"testing"

	impl "gsb/batch70-go-infra-directory-entry-index"
)

func testDirectoryLimits() impl.DirectoryLimits {
	return impl.DirectoryLimits{
		MaxDirectories:         8,
		MaxNamesPerDirectory:   6,
		MaxEntriesPerDirectory: 12,
		MaxNameBytes:           32,
		MaxEntryBytes:          4096,
		MaxTombstones:          8,
	}
}

func newTestIndex() *impl.DirectoryEntryIndex {
	return impl.NewDirectoryEntryIndex(testDirectoryLimits())
}

func openDirectory(t *testing.T, index *impl.DirectoryEntryIndex, id string, generation uint64, capacity int) impl.DirectoryView {
	t.Helper()
	view, err := index.Open(id, generation, capacity)
	if err != nil {
		t.Fatalf("Open(%q, %d, %d) failed: %v", id, generation, capacity, err)
	}
	return view
}

func attachName(t *testing.T, index *impl.DirectoryEntryIndex, id, name, target string) impl.NameView {
	t.Helper()
	view, err := index.Attach(id, name, target)
	if err != nil {
		t.Fatalf("Attach(%q, %q, %q) failed: %v", id, name, target, err)
	}
	return view
}

func commitEntry(t *testing.T, index *impl.DirectoryEntryIndex, id, name string, bytes int) impl.EntryView {
	t.Helper()
	view, err := index.Commit(id, name, bytes)
	if err != nil {
		t.Fatalf("Commit(%q, %q, %d) failed: %v", id, name, bytes, err)
	}
	return view
}

// Construction and limits.

func TestNewIndexStartsEmptyAndOpensDirectory(t *testing.T) {
	index := newTestIndex()
	if got := len(index.DirectoryIDs()); got != 0 {
		t.Fatalf("len(DirectoryIDs()) = %d, want 0", got)
	}
	if got := index.Remaining("dir-a"); got != 0 {
		t.Fatalf("Remaining() = %d, want 0", got)
	}
	view := openDirectory(t, index, "dir-a", 1, 8)
	if view.ID != "dir-a" || view.Generation != 1 || view.Capacity != 8 || view.Entries != 0 || view.Names != 0 || view.Bytes != 0 || view.Retired {
		t.Fatalf("directory view = %+v, want generation 1 with eight entry slots", view)
	}
	if got := index.Generation("dir-a"); got != 1 {
		t.Fatalf("Generation() = %d, want 1", got)
	}
	if got := index.Remaining("dir-a"); got != 8 {
		t.Fatalf("Remaining() = %d, want 8", got)
	}
	if stats := index.Stats(); stats.Directories != 1 || stats.Entries != 0 || stats.Names != 0 {
		t.Fatalf("stats = %+v, want one empty directory", stats)
	}
}

func TestApplyLimitsReplacesAndRejectsInvalid(t *testing.T) {
	index := newTestIndex()
	limits := impl.DirectoryLimits{
		MaxDirectories:         3,
		MaxNamesPerDirectory:   2,
		MaxEntriesPerDirectory: 4,
		MaxNameBytes:           16,
		MaxEntryBytes:          1024,
		MaxTombstones:          2,
	}
	applied, err := index.ApplyLimits(limits)
	if err != nil {
		t.Fatalf("ApplyLimits failed: %v", err)
	}
	if applied != limits {
		t.Fatalf("applied limits = %+v, want %+v", applied, limits)
	}
	if got := index.Limits(); got != limits {
		t.Fatalf("Limits() = %+v, want %+v", got, limits)
	}
	cases := []impl.DirectoryLimits{
		{MaxDirectories: 0, MaxNamesPerDirectory: 2, MaxEntriesPerDirectory: 4, MaxNameBytes: 16, MaxEntryBytes: 1024, MaxTombstones: 2},
		{MaxDirectories: 3, MaxNamesPerDirectory: 0, MaxEntriesPerDirectory: 4, MaxNameBytes: 16, MaxEntryBytes: 1024, MaxTombstones: 2},
		{MaxDirectories: 3, MaxNamesPerDirectory: 2, MaxEntriesPerDirectory: 0, MaxNameBytes: 16, MaxEntryBytes: 1024, MaxTombstones: 2},
		{MaxDirectories: 3, MaxNamesPerDirectory: 2, MaxEntriesPerDirectory: 4, MaxNameBytes: 0, MaxEntryBytes: 1024, MaxTombstones: 2},
		{MaxDirectories: 3, MaxNamesPerDirectory: 2, MaxEntriesPerDirectory: 4, MaxNameBytes: 16, MaxEntryBytes: 0, MaxTombstones: 2},
		{MaxDirectories: 3, MaxNamesPerDirectory: 2, MaxEntriesPerDirectory: 4, MaxNameBytes: 16, MaxEntryBytes: 1024, MaxTombstones: 0},
	}
	for i, invalid := range cases {
		if _, err := index.ApplyLimits(invalid); !errors.Is(err, impl.ErrInvalidArgument) {
			t.Fatalf("case %d: ApplyLimits error = %v, want ErrInvalidArgument", i, err)
		}
	}
	if got := index.Limits(); got != limits {
		t.Fatalf("Limits() = %+v, want the accepted bounds", got)
	}
}

// Main lifecycle.

func TestAttachMergesAndReplacesNameBinding(t *testing.T) {
	index := newTestIndex()
	openDirectory(t, index, "dir-a", 1, 8)
	view := attachName(t, index, "dir-a", "alpha", "/data/alpha")
	if view.Directory != "dir-a" || view.Name != "alpha" || view.Target != "/data/alpha" || view.Generation != 1 {
		t.Fatalf("name view = %+v, want alpha mapped to /data/alpha", view)
	}
	merged := attachName(t, index, "dir-a", "alpha", "/data/alpha-v2")
	if merged.Target != "/data/alpha-v2" {
		t.Fatalf("merged target = %q, want /data/alpha-v2", merged.Target)
	}
	attachName(t, index, "dir-a", "beta", "/data/beta")
	names := index.Names("dir-a")
	if len(names) != 2 || names[0].Name != "alpha" || names[0].Target != "/data/alpha-v2" || names[1].Name != "beta" {
		t.Fatalf("Names() = %+v, want alpha replaced and beta merged", names)
	}
	openDirectory(t, index, "dir-b", 1, 4)
	attachName(t, index, "dir-b", "alpha", "/mirror/alpha")
	if got := index.Lookup("alpha"); len(got) != 2 || got[0] != "dir-a" || got[1] != "dir-b" {
		t.Fatalf("Lookup(alpha) = %+v, want both directories", got)
	}
	if got := index.Lookup("gamma"); len(got) != 0 {
		t.Fatalf("Lookup(gamma) = %+v, want no directory", got)
	}
	if stats := index.Stats(); stats.Names != 3 || stats.Directories != 2 {
		t.Fatalf("stats = %+v, want three name bindings over two directories", stats)
	}
}

func TestCommitStoresEntryAndConsumesCapacity(t *testing.T) {
	index := newTestIndex()
	openDirectory(t, index, "dir-a", 1, 10)
	attachName(t, index, "dir-a", "alpha", "/data/alpha")
	first := commitEntry(t, index, "dir-a", "alpha", 512)
	if first.Directory != "dir-a" || first.Name != "alpha" || first.Entry != 1 || first.Bytes != 512 || first.Generation != 1 {
		t.Fatalf("entry = %+v, want the first 512-byte entry of dir-a", first)
	}
	if got := index.Remaining("dir-a"); got != 9 {
		t.Fatalf("Remaining() = %d, want 9", got)
	}
	attachName(t, index, "dir-a", "beta", "/data/beta")
	second := commitEntry(t, index, "dir-a", "beta", 128)
	if second.Entry != 2 || second.Bytes != 128 {
		t.Fatalf("entry = %+v, want the second entry with 128 bytes", second)
	}
	directory, ok := index.Directory("dir-a")
	if !ok || directory.Entries != 2 || directory.Bytes != 640 || directory.Names != 2 || directory.Capacity != 10 {
		t.Fatalf("Directory() = %+v/%v, want two entries holding 640 bytes", directory, ok)
	}
	if got := index.Remaining("dir-a"); got != 8 {
		t.Fatalf("Remaining() = %d, want 8", got)
	}
	if stats := index.Stats(); stats.Entries != 2 || stats.Bytes != 640 || stats.Names != 2 {
		t.Fatalf("stats = %+v, want two entries and two names", stats)
	}
}

func TestRollbackReturnsCapacity(t *testing.T) {
	index := newTestIndex()
	openDirectory(t, index, "dir-a", 1, 6)
	attachName(t, index, "dir-a", "alpha", "/data/alpha")
	attachName(t, index, "dir-a", "beta", "/data/beta")
	commitEntry(t, index, "dir-a", "alpha", 300)
	commitEntry(t, index, "dir-a", "beta", 200)
	if err := index.Rollback("dir-a", "alpha"); err != nil {
		t.Fatalf("Rollback failed: %v", err)
	}
	if got := index.Remaining("dir-a"); got != 5 {
		t.Fatalf("Remaining() = %d, want 5", got)
	}
	directory, ok := index.Directory("dir-a")
	if !ok || directory.Entries != 1 || directory.Bytes != 200 {
		t.Fatalf("Directory() = %+v/%v, want one 200-byte entry", directory, ok)
	}
	if err := index.Rollback("dir-a", "alpha"); !errors.Is(err, impl.ErrEntryNotFound) {
		t.Fatalf("repeated rollback error = %v, want ErrEntryNotFound", err)
	}
	if err := index.Rollback("dir-a", "beta"); err != nil {
		t.Fatalf("Rollback(beta) failed: %v", err)
	}
	directory, ok = index.Directory("dir-a")
	if !ok || directory.Entries != 0 || directory.Bytes != 0 {
		t.Fatalf("Directory() = %+v/%v, want an empty directory", directory, ok)
	}
	if stats := index.Stats(); stats.RolledBack != 2 || stats.Entries != 0 || stats.Bytes != 0 {
		t.Fatalf("stats = %+v, want two rollbacks and no entries", stats)
	}
}

// Rejections.

func TestOpenRejectsDuplicateStaleAndZeroGeneration(t *testing.T) {
	index := newTestIndex()
	openDirectory(t, index, "dir-a", 1, 8)
	if _, err := index.Open("dir-a", 1, 8); !errors.Is(err, impl.ErrDirectoryExists) {
		t.Fatalf("duplicate generation error = %v, want ErrDirectoryExists", err)
	}
	if _, err := index.Open("dir-a", 0, 8); !errors.Is(err, impl.ErrInvalidArgument) {
		t.Fatalf("zero generation error = %v, want ErrInvalidArgument", err)
	}
	if _, err := index.Open("dir-a", 2, 0); !errors.Is(err, impl.ErrInvalidArgument) {
		t.Fatalf("zero capacity error = %v, want ErrInvalidArgument", err)
	}
	if _, err := index.Open("dir-a", 2, 13); !errors.Is(err, impl.ErrInvalidArgument) {
		t.Fatalf("capacity over the limit error = %v, want ErrInvalidArgument", err)
	}
	next := openDirectory(t, index, "dir-a", 2, 5)
	if next.Generation != 2 || next.Capacity != 5 {
		t.Fatalf("next generation = %+v, want generation 2 with five slots", next)
	}
	if _, err := index.Open("dir-a", 1, 8); !errors.Is(err, impl.ErrStaleGeneration) {
		t.Fatalf("stale generation error = %v, want ErrStaleGeneration", err)
	}
	if got := index.Generation("dir-a"); got != 2 {
		t.Fatalf("Generation() = %d, want 2", got)
	}
}

func TestAttachRejectsUnknownLongAndRetired(t *testing.T) {
	index := newTestIndex()
	if _, err := index.Attach("dir-missing", "alpha", "/data/alpha"); !errors.Is(err, impl.ErrDirectoryNotFound) {
		t.Fatalf("unknown directory error = %v, want ErrDirectoryNotFound", err)
	}
	openDirectory(t, index, "dir-a", 1, 4)
	if _, err := index.Attach("dir-a", "", "/data/empty"); !errors.Is(err, impl.ErrInvalidArgument) {
		t.Fatalf("empty name error = %v, want ErrInvalidArgument", err)
	}
	if _, err := index.Attach("dir-a", "alpha", ""); !errors.Is(err, impl.ErrInvalidArgument) {
		t.Fatalf("empty target error = %v, want ErrInvalidArgument", err)
	}
	if _, err := index.Attach("dir-a", "directory-entry-name-that-is-too-long", "/data/alpha"); !errors.Is(err, impl.ErrNameTooLong) {
		t.Fatalf("long name error = %v, want ErrNameTooLong", err)
	}
	if err := index.Retire("dir-a"); err != nil {
		t.Fatalf("Retire failed: %v", err)
	}
	if _, err := index.Attach("dir-a", "alpha", "/data/alpha"); !errors.Is(err, impl.ErrDirectoryRetired) {
		t.Fatalf("attach after retire error = %v, want ErrDirectoryRetired", err)
	}
	if got := len(index.Names("dir-a")); got != 0 {
		t.Fatalf("len(Names()) = %d, want 0", got)
	}
}

func TestCommitRejectsUnattachedDuplicateAndExhausted(t *testing.T) {
	index := newTestIndex()
	if _, err := index.Commit("dir-missing", "alpha", 1); !errors.Is(err, impl.ErrDirectoryNotFound) {
		t.Fatalf("unknown directory error = %v, want ErrDirectoryNotFound", err)
	}
	openDirectory(t, index, "dir-a", 1, 2)
	if _, err := index.Commit("dir-a", "ghost", 1); !errors.Is(err, impl.ErrNameNotFound) {
		t.Fatalf("unattached name error = %v, want ErrNameNotFound", err)
	}
	attachName(t, index, "dir-a", "alpha", "/data/alpha")
	attachName(t, index, "dir-a", "beta", "/data/beta")
	attachName(t, index, "dir-a", "gamma", "/data/gamma")
	if _, err := index.Commit("dir-a", "alpha", 0); !errors.Is(err, impl.ErrInvalidArgument) {
		t.Fatalf("zero bytes error = %v, want ErrInvalidArgument", err)
	}
	if _, err := index.Commit("dir-a", "alpha", 4097); !errors.Is(err, impl.ErrInvalidArgument) {
		t.Fatalf("oversized entry error = %v, want ErrInvalidArgument", err)
	}
	commitEntry(t, index, "dir-a", "alpha", 100)
	if _, err := index.Commit("dir-a", "alpha", 100); !errors.Is(err, impl.ErrEntryExists) {
		t.Fatalf("duplicate entry error = %v, want ErrEntryExists", err)
	}
	commitEntry(t, index, "dir-a", "beta", 100)
	if _, err := index.Commit("dir-a", "gamma", 100); !errors.Is(err, impl.ErrEntryCap) {
		t.Fatalf("entry over capacity error = %v, want ErrEntryCap", err)
	}
	directory, ok := index.Directory("dir-a")
	if !ok || directory.Entries != 2 || directory.Bytes != 200 {
		t.Fatalf("Directory() = %+v/%v, want two 100-byte entries", directory, ok)
	}
	if stats := index.Stats(); stats.Rejected == 0 || stats.Entries != 2 {
		t.Fatalf("stats = %+v, want recorded rejections and two entries", stats)
	}
}

// Quotas.

func TestDirectoryAndNameQuotaRejectsExtra(t *testing.T) {
	limits := testDirectoryLimits()
	limits.MaxDirectories = 2
	limits.MaxNamesPerDirectory = 2
	index := impl.NewDirectoryEntryIndex(limits)
	openDirectory(t, index, "dir-a", 1, 4)
	openDirectory(t, index, "dir-b", 1, 4)
	if _, err := index.Open("dir-c", 1, 4); !errors.Is(err, impl.ErrDirectoryCap) {
		t.Fatalf("directory over capacity error = %v, want ErrDirectoryCap", err)
	}
	attachName(t, index, "dir-a", "alpha", "/data/alpha")
	attachName(t, index, "dir-a", "beta", "/data/beta")
	if _, err := index.Attach("dir-a", "gamma", "/data/gamma"); !errors.Is(err, impl.ErrNameCap) {
		t.Fatalf("name over capacity error = %v, want ErrNameCap", err)
	}
	merged := attachName(t, index, "dir-a", "alpha", "/data/alpha-v2")
	if merged.Target != "/data/alpha-v2" {
		t.Fatalf("merged target = %q, want /data/alpha-v2", merged.Target)
	}
	if got := len(index.Names("dir-a")); got != 2 {
		t.Fatalf("len(Names()) = %d, want 2", got)
	}
	if got := len(index.DirectoryIDs()); got != 2 {
		t.Fatalf("len(DirectoryIDs()) = %d, want 2", got)
	}
}

func TestOpenNextGenerationClearsEntriesAndNames(t *testing.T) {
	index := newTestIndex()
	openDirectory(t, index, "dir-a", 1, 10)
	attachName(t, index, "dir-a", "alpha", "/data/alpha")
	attachName(t, index, "dir-a", "beta", "/data/beta")
	commitEntry(t, index, "dir-a", "alpha", 256)
	next := openDirectory(t, index, "dir-a", 2, 4)
	if next.Generation != 2 || next.Capacity != 4 || next.Entries != 0 || next.Names != 0 || next.Bytes != 0 || next.Retired {
		t.Fatalf("next generation = %+v, want an empty generation 2 with four slots", next)
	}
	if got := index.Remaining("dir-a"); got != 4 {
		t.Fatalf("Remaining() = %d, want 4", got)
	}
	if got := len(index.Names("dir-a")); got != 0 {
		t.Fatalf("len(Names()) = %d, want 0", got)
	}
	if got := index.Lookup("alpha"); len(got) != 0 {
		t.Fatalf("Lookup(alpha) = %+v, want no directory", got)
	}
	if _, err := index.Commit("dir-a", "alpha", 64); !errors.Is(err, impl.ErrNameNotFound) {
		t.Fatalf("commit of a stale name error = %v, want ErrNameNotFound", err)
	}
	if stats := index.Stats(); stats.Entries != 0 || stats.Names != 0 || stats.Bytes != 0 {
		t.Fatalf("stats = %+v, want a cleared generation", stats)
	}
}

// Generation and tombstones.

func TestRetireRejectsBusyUnknownAndRetired(t *testing.T) {
	index := newTestIndex()
	if err := index.Retire("dir-missing"); !errors.Is(err, impl.ErrDirectoryNotFound) {
		t.Fatalf("unknown retire error = %v, want ErrDirectoryNotFound", err)
	}
	openDirectory(t, index, "dir-a", 1, 4)
	attachName(t, index, "dir-a", "alpha", "/data/alpha")
	commitEntry(t, index, "dir-a", "alpha", 64)
	if err := index.Retire("dir-a"); !errors.Is(err, impl.ErrEntryBusy) {
		t.Fatalf("retire with entries error = %v, want ErrEntryBusy", err)
	}
	if index.Retired("dir-a") {
		t.Fatalf("Retired() = true after a rejected retire")
	}
	if err := index.Rollback("dir-a", "alpha"); err != nil {
		t.Fatalf("Rollback failed: %v", err)
	}
	if err := index.Retire("dir-a"); err != nil {
		t.Fatalf("Retire failed: %v", err)
	}
	if !index.Retired("dir-a") {
		t.Fatalf("Retired() = false, want true")
	}
	if err := index.Retire("dir-a"); !errors.Is(err, impl.ErrDirectoryRetired) {
		t.Fatalf("repeated retire error = %v, want ErrDirectoryRetired", err)
	}
	if _, err := index.Commit("dir-a", "alpha", 64); !errors.Is(err, impl.ErrDirectoryRetired) {
		t.Fatalf("commit after retire error = %v, want ErrDirectoryRetired", err)
	}
}

func TestRetireWritesTombstoneAndPrune(t *testing.T) {
	limits := testDirectoryLimits()
	limits.MaxTombstones = 2
	index := impl.NewDirectoryEntryIndex(limits)
	openDirectory(t, index, "dir-a", 1, 4)
	attachName(t, index, "dir-a", "alpha", "/data/alpha")
	attachName(t, index, "dir-a", "beta", "/data/beta")
	commitEntry(t, index, "dir-a", "alpha", 64)
	if err := index.Rollback("dir-a", "alpha"); err != nil {
		t.Fatalf("Rollback failed: %v", err)
	}
	if err := index.Retire("dir-a"); err != nil {
		t.Fatalf("Retire failed: %v", err)
	}
	tombstone, ok := index.Tombstone("dir-a")
	if !ok || tombstone.ID != "dir-a" || tombstone.Generation != 1 || tombstone.Entries != 0 || tombstone.Names != 2 {
		t.Fatalf("Tombstone() = %+v/%v, want generation 1 with two names", tombstone, ok)
	}
	if got := len(index.Tombstones()); got != 1 || index.Tombstones()[0] != "dir-a" {
		t.Fatalf("Tombstones() = %+v, want [dir-a]", index.Tombstones())
	}
	if directory, ok := index.Directory("dir-a"); !ok || !directory.Retired {
		t.Fatalf("Directory() = %+v/%v, want a retired directory", directory, ok)
	}
	openDirectory(t, index, "dir-b", 1, 2)
	if err := index.Retire("dir-b"); err != nil {
		t.Fatalf("Retire(dir-b) failed: %v", err)
	}
	openDirectory(t, index, "dir-c", 1, 2)
	if err := index.Retire("dir-c"); !errors.Is(err, impl.ErrTombstoneCap) {
		t.Fatalf("tombstone over capacity error = %v, want ErrTombstoneCap", err)
	}
	if index.Retired("dir-c") {
		t.Fatalf("Retired() = true after a rejected retire")
	}
	if got := index.PruneTombstones(1); got != 1 {
		t.Fatalf("PruneTombstones(1) = %d, want 1", got)
	}
	if _, ok := index.Tombstone("dir-a"); ok {
		t.Fatalf("Tombstone() still reports the pruned directory")
	}
	if err := index.Retire("dir-c"); err != nil {
		t.Fatalf("Retire after pruning failed: %v", err)
	}
	if got := index.PruneTombstones(0); got != 2 {
		t.Fatalf("PruneTombstones(0) = %d, want 2", got)
	}
	if got := len(index.Tombstones()); got != 0 {
		t.Fatalf("len(Tombstones()) = %d, want 0", got)
	}
}

// Export and load.

func TestExportLoadRoundTripRestoresIndex(t *testing.T) {
	index := newTestIndex()
	openDirectory(t, index, "dir-a", 1, 10)
	attachName(t, index, "dir-a", "alpha", "/data/alpha")
	attachName(t, index, "dir-a", "beta", "/data/beta")
	commitEntry(t, index, "dir-a", "alpha", 512)
	openDirectory(t, index, "dir-b", 1, 4)
	attachName(t, index, "dir-b", "gamma", "/mirror/gamma")
	commitEntry(t, index, "dir-b", "gamma", 64)
	if err := index.Rollback("dir-b", "gamma"); err != nil {
		t.Fatalf("Rollback failed: %v", err)
	}
	if err := index.Retire("dir-b"); err != nil {
		t.Fatalf("Retire failed: %v", err)
	}
	snapshot, err := index.ExportLedger()
	if err != nil {
		t.Fatalf("ExportLedger failed: %v", err)
	}
	restored := impl.NewDirectoryEntryIndex(testDirectoryLimits())
	if err := restored.LoadLedger(snapshot); err != nil {
		t.Fatalf("LoadLedger failed: %v", err)
	}
	if got := restored.Limits(); got != testDirectoryLimits() {
		t.Fatalf("restored Limits() = %+v, want %+v", got, testDirectoryLimits())
	}
	if got := restored.Generation("dir-a"); got != 1 {
		t.Fatalf("restored Generation() = %d, want 1", got)
	}
	directory, ok := restored.Directory("dir-a")
	if !ok || directory.Entries != 1 || directory.Bytes != 512 || directory.Names != 2 || directory.Retired {
		t.Fatalf("restored Directory() = %+v/%v, want one 512-byte entry and two names", directory, ok)
	}
	if got := restored.Remaining("dir-a"); got != 9 {
		t.Fatalf("restored Remaining() = %d, want 9", got)
	}
	if got := restored.Lookup("alpha"); len(got) != 1 || got[0] != "dir-a" {
		t.Fatalf("restored Lookup(alpha) = %+v, want [dir-a]", got)
	}
	if got := restored.Lookup("gamma"); len(got) != 0 {
		t.Fatalf("restored Lookup(gamma) = %+v, want no directory", got)
	}
	if tombstones := restored.Tombstones(); len(tombstones) != 1 || tombstones[0] != "dir-b" {
		t.Fatalf("restored Tombstones() = %+v, want [dir-b]", tombstones)
	}
	if stats := restored.Stats(); stats.Entries != 1 || stats.Bytes != 512 || stats.Names != 2 || stats.Tombstones != 1 || stats.Directories != 1 {
		t.Fatalf("restored stats = %+v, want the exported counters", stats)
	}
	attachName(t, restored, "dir-a", "delta", "/data/delta")
	commitEntry(t, restored, "dir-a", "delta", 128)
	if got := restored.Remaining("dir-a"); got != 8 {
		t.Fatalf("Remaining() after restore and commit = %d, want 8", got)
	}
}

func TestLoadLedgerRejectsMalformedAndKeepsState(t *testing.T) {
	index := newTestIndex()
	openDirectory(t, index, "dir-a", 1, 10)
	attachName(t, index, "dir-a", "alpha", "/data/alpha")
	commitEntry(t, index, "dir-a", "alpha", 128)
	if err := index.LoadLedger(impl.DirectorySnapshot{}); !errors.Is(err, impl.ErrBadSnapshot) {
		t.Fatalf("empty snapshot error = %v, want ErrBadSnapshot", err)
	}
	directory, ok := index.Directory("dir-a")
	if !ok || directory.Entries != 1 || directory.Bytes != 128 {
		t.Fatalf("Directory() after rejected load = %+v/%v, want the original entry", directory, ok)
	}
	if got := index.Remaining("dir-a"); got != 9 {
		t.Fatalf("Remaining() after rejected load = %d, want 9", got)
	}
	if got := len(index.Names("dir-a")); got != 1 {
		t.Fatalf("len(Names()) after rejected load = %d, want 1", got)
	}
	if got := len(index.DirectoryIDs()); got != 1 {
		t.Fatalf("len(DirectoryIDs()) after rejected load = %d, want 1", got)
	}
}

// Concurrency.

func TestConcurrentCommitDifferentNames(t *testing.T) {
	index := newTestIndex()
	openDirectory(t, index, "dir-a", 1, 32)
	names := []string{"alpha", "beta", "gamma", "delta", "epsilon", "zeta", "eta", "theta"}
	const workers = 8
	for _, name := range names {
		attachName(t, index, "dir-a", name, "/data/"+name)
	}
	var wg sync.WaitGroup
	errs := make([]error, workers)
	wg.Add(workers)
	for i := 0; i < workers; i++ {
		go func(i int) {
			defer wg.Done()
			_, errs[i] = index.Commit("dir-a", names[i], 16)
		}(i)
	}
	wg.Wait()
	for i, err := range errs {
		if err != nil {
			t.Fatalf("commit %q failed: %v", names[i], err)
		}
	}
	directory, ok := index.Directory("dir-a")
	if !ok || directory.Entries != workers || directory.Bytes != workers*16 {
		t.Fatalf("Directory() = %+v/%v, want %d entries holding %d bytes", directory, ok, workers, workers*16)
	}
	if got := index.Remaining("dir-a"); got != 32-workers {
		t.Fatalf("Remaining() = %d, want %d", got, 32-workers)
	}
	if stats := index.Stats(); stats.Entries != workers || stats.Rejected != 0 {
		t.Fatalf("stats = %+v, want %d entries without rejections", stats, workers)
	}
}
