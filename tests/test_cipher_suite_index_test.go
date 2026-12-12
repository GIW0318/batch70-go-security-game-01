package task

import (
	"errors"
	"sync"
	"testing"

	impl "gsb/batch70-go-security-cipher-suite-index"
)

func testCipherLimits() impl.CipherLimits {
	return impl.CipherLimits{
		MaxProfiles:         8,
		MaxSuitesPerProfile: 4,
		MaxSlotsPerProfile:  16,
		MaxRankValue:        64,
		MaxTombstones:       8,
	}
}

func newTestIndex() *impl.CipherSuiteIndex {
	return impl.NewCipherSuiteIndex(testCipherLimits())
}

func openProfile(t *testing.T, index *impl.CipherSuiteIndex, id string, generation uint64, slots int) impl.ProfileView {
	t.Helper()
	view, err := index.Open(id, generation, slots)
	if err != nil {
		t.Fatalf("Open(%q, %d, %d) failed: %v", id, generation, slots, err)
	}
	return view
}

func attachSuite(t *testing.T, index *impl.CipherSuiteIndex, id, suite string, priority int) impl.SuiteView {
	t.Helper()
	view, err := index.Attach(id, suite, priority)
	if err != nil {
		t.Fatalf("Attach(%q, %q, %d) failed: %v", id, suite, priority, err)
	}
	return view
}

func commitRank(t *testing.T, index *impl.CipherSuiteIndex, id, suite string, revision uint64, rank int) impl.RankView {
	t.Helper()
	sealed, err := index.Commit(id, suite, revision, rank)
	if err != nil {
		t.Fatalf("Commit(%q, %q, %d, %d) failed: %v", id, suite, revision, rank, err)
	}
	return sealed
}

// Construction and limits.

func TestNewIndexStartsEmptyAndOpensProfile(t *testing.T) {
	index := newTestIndex()
	if got := len(index.ProfileIDs()); got != 0 {
		t.Fatalf("len(ProfileIDs()) = %d, want 0", got)
	}
	if got := index.Outstanding("profile-a"); got != 0 {
		t.Fatalf("Outstanding() = %d, want 0", got)
	}
	view := openProfile(t, index, "profile-a", 1, 8)
	if view.ID != "profile-a" || view.Generation != 1 || view.Slots != 8 || view.Ranked != 0 || view.Suites != 0 || view.Retired {
		t.Fatalf("profile view = %+v, want generation 1 with eight slots", view)
	}
	if got := index.Generation("profile-a"); got != 1 {
		t.Fatalf("Generation() = %d, want 1", got)
	}
	stored, ok := index.Profile("profile-a")
	if !ok || stored.Slots != 8 {
		t.Fatalf("Profile() = %+v/%v, want the registered profile", stored, ok)
	}
	if stats := index.Stats(); stats.Profiles != 1 || stats.Ranked != 0 || stats.Sealed != 0 {
		t.Fatalf("stats = %+v, want one profile without ranking rows", stats)
	}
}

func TestApplyLimitsReplacesAndRejectsInvalid(t *testing.T) {
	index := newTestIndex()
	limits := impl.CipherLimits{
		MaxProfiles:         3,
		MaxSuitesPerProfile: 2,
		MaxSlotsPerProfile:  6,
		MaxRankValue:        10,
		MaxTombstones:       2,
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
	cases := []impl.CipherLimits{
		{MaxProfiles: 0, MaxSuitesPerProfile: 2, MaxSlotsPerProfile: 6, MaxRankValue: 10, MaxTombstones: 2},
		{MaxProfiles: 3, MaxSuitesPerProfile: 0, MaxSlotsPerProfile: 6, MaxRankValue: 10, MaxTombstones: 2},
		{MaxProfiles: 3, MaxSuitesPerProfile: 2, MaxSlotsPerProfile: 0, MaxRankValue: 10, MaxTombstones: 2},
		{MaxProfiles: 3, MaxSuitesPerProfile: 2, MaxSlotsPerProfile: 6, MaxRankValue: 0, MaxTombstones: 2},
		{MaxProfiles: 3, MaxSuitesPerProfile: 2, MaxSlotsPerProfile: 6, MaxRankValue: 10, MaxTombstones: 0},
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

func TestOpenRegistersProfileSlots(t *testing.T) {
	index := newTestIndex()
	view := openProfile(t, index, "profile-a", 1, 12)
	if view.ID != "profile-a" || view.Generation != 1 || view.Slots != 12 || view.Ranked != 0 || view.Suites != 0 || view.Retired {
		t.Fatalf("profile view = %+v, want generation 1 with twelve slots", view)
	}
	if got := index.Generation("profile-a"); got != 1 {
		t.Fatalf("Generation() = %d, want 1", got)
	}
	if got := len(index.ProfileIDs()); got != 1 {
		t.Fatalf("len(ProfileIDs()) = %d, want 1", got)
	}
	if stats := index.Stats(); stats.Profiles != 1 || stats.Suites != 0 || stats.Ranked != 0 {
		t.Fatalf("stats = %+v, want one profile without suites", stats)
	}
}

func TestAttachRegistersSuitePriority(t *testing.T) {
	index := newTestIndex()
	openProfile(t, index, "profile-a", 1, 12)
	view := attachSuite(t, index, "profile-a", "aes128", 5)
	if view.Profile != "profile-a" || view.Suite != "aes128" || view.Priority != 5 || view.Generation != 1 {
		t.Fatalf("suite = %+v, want aes128 with priority 5", view)
	}
	if stored, ok := index.Suite("profile-a", "aes128"); !ok || stored.Priority != 5 {
		t.Fatalf("Suite() = %+v/%v, want the attached suite", stored, ok)
	}
	if suites := index.Suites("profile-a"); len(suites) != 1 || suites[0].Suite != "aes128" {
		t.Fatalf("Suites() = %+v, want one aes128 suite", suites)
	}
	if stored, ok := index.Profile("profile-a"); !ok || stored.Suites != 1 {
		t.Fatalf("Profile() = %+v/%v, want one suite", stored, ok)
	}
	if stats := index.Stats(); stats.Suites != 1 {
		t.Fatalf("stats = %+v, want one suite", stats)
	}
}

func TestCommitSealsRankAndConsumesSlot(t *testing.T) {
	index := newTestIndex()
	openProfile(t, index, "profile-a", 1, 10)
	attachSuite(t, index, "profile-a", "aes256", 20)
	sealed := commitRank(t, index, "profile-a", "aes256", 7, 1)
	if sealed.Profile != "profile-a" || sealed.Suite != "aes256" || sealed.Revision != 7 || sealed.Rank != 1 || sealed.Generation != 1 {
		t.Fatalf("rank = %+v, want revision 7 at rank 1", sealed)
	}
	if stored, ok := index.Profile("profile-a"); !ok || stored.Ranked != 1 {
		t.Fatalf("Profile() = %+v/%v, want one ranked suite", stored, ok)
	}
	if got := index.Outstanding("profile-a"); got != 1 {
		t.Fatalf("Outstanding() = %d, want 1", got)
	}
	if stored, ok := index.Rank("profile-a", 7); !ok || stored.Rank != 1 {
		t.Fatalf("Rank() = %+v/%v, want the sealed ranking row", stored, ok)
	}
	if ranking := index.Ranking("profile-a"); len(ranking) != 1 || ranking[0].Revision != 7 {
		t.Fatalf("Ranking() = %+v, want revision 7", ranking)
	}
	if stats := index.Stats(); stats.Sealed != 1 || stats.Ranked != 1 {
		t.Fatalf("stats = %+v, want one sealed ranking row", stats)
	}
}

func TestRollbackReleasesSlot(t *testing.T) {
	index := newTestIndex()
	openProfile(t, index, "profile-a", 1, 10)
	attachSuite(t, index, "profile-a", "aes128", 2)
	commitRank(t, index, "profile-a", "aes128", 4, 1)
	if err := index.Rollback("profile-a", 4); err != nil {
		t.Fatalf("Rollback failed: %v", err)
	}
	if _, ok := index.Rank("profile-a", 4); ok {
		t.Fatalf("Rank() still reports the rolled back row")
	}
	if stored, ok := index.Profile("profile-a"); !ok || stored.Ranked != 0 {
		t.Fatalf("Profile() = %+v/%v, want no ranked suites", stored, ok)
	}
	if got := index.Outstanding("profile-a"); got != 0 {
		t.Fatalf("Outstanding() = %d, want 0", got)
	}
	if ranking := index.Ranking("profile-a"); len(ranking) != 0 {
		t.Fatalf("Ranking() = %+v, want no ranking rows", ranking)
	}
	if stats := index.Stats(); stats.RolledBack != 1 || stats.Sealed != 1 {
		t.Fatalf("stats = %+v, want one rollback after one seal", stats)
	}
}

func TestPreferenceMergesSuitesByRank(t *testing.T) {
	index := newTestIndex()
	openProfile(t, index, "profile-a", 1, 10)
	attachSuite(t, index, "profile-a", "chacha20", 30)
	attachSuite(t, index, "profile-a", "aes128", 10)
	attachSuite(t, index, "profile-a", "aes256", 20)
	attachSuite(t, index, "profile-a", "camellia", 5)
	commitRank(t, index, "profile-a", "chacha20", 5, 1)
	commitRank(t, index, "profile-a", "aes256", 4, 3)
	commitRank(t, index, "profile-a", "aes128", 2, 2)
	order := index.Preference("profile-a")
	if len(order) != 4 {
		t.Fatalf("len(Preference()) = %d, want 4", len(order))
	}
	for i, want := range []string{"chacha20", "aes128", "aes256", "camellia"} {
		if order[i] != want {
			t.Fatalf("Preference()[%d] = %q, want %q", i, order[i], want)
		}
	}
	if stats := index.Stats(); stats.Compares <= 0 {
		t.Fatalf("stats = %+v, want merge comparisons recorded", stats)
	}
}

// Rejections.

func TestOpenRejectsDuplicateAndStaleGeneration(t *testing.T) {
	index := newTestIndex()
	openProfile(t, index, "profile-a", 1, 10)
	attachSuite(t, index, "profile-a", "aes128", 1)
	commitRank(t, index, "profile-a", "aes128", 1, 1)
	if _, err := index.Open("profile-a", 1, 10); !errors.Is(err, impl.ErrProfileExists) {
		t.Fatalf("duplicate generation error = %v, want ErrProfileExists", err)
	}
	if _, err := index.Open("profile-a", 0, 10); !errors.Is(err, impl.ErrInvalidArgument) {
		t.Fatalf("zero generation error = %v, want ErrInvalidArgument", err)
	}
	next := openProfile(t, index, "profile-a", 2, 12)
	if next.Generation != 2 || next.Ranked != 0 || next.Suites != 1 {
		t.Fatalf("next generation = %+v, want generation 2 with one suite and no ranking rows", next)
	}
	if got := index.Outstanding("profile-a"); got != 0 {
		t.Fatalf("Outstanding() after the switch = %d, want 0", got)
	}
	if _, ok := index.Rank("profile-a", 1); ok {
		t.Fatalf("Rank() still reports a row of the old generation")
	}
	if _, err := index.Open("profile-a", 1, 10); !errors.Is(err, impl.ErrStaleGeneration) {
		t.Fatalf("stale generation error = %v, want ErrStaleGeneration", err)
	}
}

func TestAttachRejectsDuplicateAndZeroPriority(t *testing.T) {
	index := newTestIndex()
	openProfile(t, index, "profile-a", 1, 10)
	attachSuite(t, index, "profile-a", "aes128", 2)
	if _, err := index.Attach("profile-a", "aes128", 2); !errors.Is(err, impl.ErrSuiteExists) {
		t.Fatalf("duplicate suite error = %v, want ErrSuiteExists", err)
	}
	if _, err := index.Attach("profile-a", "aes256", 0); !errors.Is(err, impl.ErrInvalidArgument) {
		t.Fatalf("zero priority error = %v, want ErrInvalidArgument", err)
	}
	if _, err := index.Attach("profile-a", "chacha20", -1); !errors.Is(err, impl.ErrInvalidArgument) {
		t.Fatalf("negative priority error = %v, want ErrInvalidArgument", err)
	}
	if _, err := index.Attach("profile-missing", "aes128", 1); !errors.Is(err, impl.ErrProfileNotFound) {
		t.Fatalf("unknown profile error = %v, want ErrProfileNotFound", err)
	}
	if suites := index.Suites("profile-a"); len(suites) != 1 {
		t.Fatalf("Suites() = %+v, want one suite", suites)
	}
}

func TestCommitRejectsDuplicateRevisionAndOverSlots(t *testing.T) {
	index := newTestIndex()
	openProfile(t, index, "profile-a", 1, 5)
	attachSuite(t, index, "profile-a", "aes128", 1)
	attachSuite(t, index, "profile-a", "aes256", 2)
	commitRank(t, index, "profile-a", "aes128", 1, 1)
	if _, err := index.Commit("profile-a", "aes128", 1, 2); !errors.Is(err, impl.ErrRevisionExists) {
		t.Fatalf("duplicate revision error = %v, want ErrRevisionExists", err)
	}
	if _, err := index.Commit("profile-a", "aes128", 2, 0); !errors.Is(err, impl.ErrRankRange) {
		t.Fatalf("zero rank error = %v, want ErrRankRange", err)
	}
	if _, err := index.Commit("profile-a", "aes128", 3, 65); !errors.Is(err, impl.ErrRankRange) {
		t.Fatalf("oversized rank error = %v, want ErrRankRange", err)
	}
	for revision := uint64(2); revision <= 5; revision++ {
		commitRank(t, index, "profile-a", "aes256", revision, int(revision))
	}
	if _, err := index.Commit("profile-a", "aes256", 6, 6); !errors.Is(err, impl.ErrSlotCap) {
		t.Fatalf("slot over capacity error = %v, want ErrSlotCap", err)
	}
	if stored, ok := index.Profile("profile-a"); !ok || stored.Ranked != 5 {
		t.Fatalf("Profile() = %+v/%v, want five ranked suites", stored, ok)
	}
	if stats := index.Stats(); stats.Sealed != 5 || stats.Rejected == 0 {
		t.Fatalf("stats = %+v, want five seals and recorded rejections", stats)
	}
}

func TestRetireRejectsBusyProfileAndUnknown(t *testing.T) {
	index := newTestIndex()
	if err := index.Retire("profile-missing"); !errors.Is(err, impl.ErrProfileNotFound) {
		t.Fatalf("unknown retire error = %v, want ErrProfileNotFound", err)
	}
	openProfile(t, index, "profile-a", 1, 10)
	attachSuite(t, index, "profile-a", "aes128", 1)
	commitRank(t, index, "profile-a", "aes128", 1, 1)
	if err := index.Retire("profile-a"); !errors.Is(err, impl.ErrProfileBusy) {
		t.Fatalf("retire with ranking rows error = %v, want ErrProfileBusy", err)
	}
	if err := index.Rollback("profile-a", 1); err != nil {
		t.Fatalf("Rollback failed: %v", err)
	}
	if err := index.Retire("profile-a"); err != nil {
		t.Fatalf("Retire failed: %v", err)
	}
	if !index.Retired("profile-a") {
		t.Fatalf("Retired() = false, want true")
	}
	if stored, ok := index.Profile("profile-a"); !ok || !stored.Retired {
		t.Fatalf("Profile() = %+v/%v, want a retired profile", stored, ok)
	}
	tombstone, ok := index.Tombstone("profile-a")
	if !ok || tombstone.ID != "profile-a" || tombstone.Generation != 1 || tombstone.Ranks != 0 {
		t.Fatalf("Tombstone() = %+v/%v, want a clean tombstone of generation 1", tombstone, ok)
	}
	if got := len(index.Tombstones()); got != 1 {
		t.Fatalf("len(Tombstones()) = %d, want 1", got)
	}
	if _, err := index.Commit("profile-a", "aes128", 2, 1); !errors.Is(err, impl.ErrProfileRetired) {
		t.Fatalf("commit after retire error = %v, want ErrProfileRetired", err)
	}
	if err := index.Retire("profile-a"); !errors.Is(err, impl.ErrProfileRetired) {
		t.Fatalf("repeated retire error = %v, want ErrProfileRetired", err)
	}
}

// Quotas.

func TestProfileQuotaRejectsExtraProfile(t *testing.T) {
	limits := testCipherLimits()
	limits.MaxProfiles = 2
	index := impl.NewCipherSuiteIndex(limits)
	openProfile(t, index, "profile-a", 1, 4)
	openProfile(t, index, "profile-b", 1, 4)
	if _, err := index.Open("profile-c", 1, 4); !errors.Is(err, impl.ErrProfileCap) {
		t.Fatalf("profile over capacity error = %v, want ErrProfileCap", err)
	}
	if got := len(index.ProfileIDs()); got != 2 {
		t.Fatalf("len(ProfileIDs()) = %d, want 2", got)
	}
}

func TestSuiteAndSlotQuotaRejectsExtra(t *testing.T) {
	limits := testCipherLimits()
	limits.MaxSuitesPerProfile = 2
	limits.MaxSlotsPerProfile = 2
	index := impl.NewCipherSuiteIndex(limits)
	openProfile(t, index, "profile-a", 1, 2)
	attachSuite(t, index, "profile-a", "aes128", 1)
	attachSuite(t, index, "profile-a", "aes256", 1)
	if _, err := index.Attach("profile-a", "chacha20", 1); !errors.Is(err, impl.ErrSuiteCap) {
		t.Fatalf("suite over capacity error = %v, want ErrSuiteCap", err)
	}
	commitRank(t, index, "profile-a", "aes128", 1, 1)
	commitRank(t, index, "profile-a", "aes256", 2, 2)
	if _, err := index.Commit("profile-a", "aes128", 3, 3); !errors.Is(err, impl.ErrSlotCap) {
		t.Fatalf("slot over capacity error = %v, want ErrSlotCap", err)
	}
	if got := index.Outstanding("profile-a"); got != 2 {
		t.Fatalf("Outstanding() = %d, want 2", got)
	}
}

// Export and load.

func TestExportLoadRoundTripRestoresIndex(t *testing.T) {
	index := newTestIndex()
	openProfile(t, index, "profile-a", 1, 20)
	attachSuite(t, index, "profile-a", "aes128", 10)
	attachSuite(t, index, "profile-a", "aes256", 20)
	commitRank(t, index, "profile-a", "aes128", 5, 1)
	openProfile(t, index, "profile-b", 1, 10)
	attachSuite(t, index, "profile-b", "chacha20", 1)
	commitRank(t, index, "profile-b", "chacha20", 6, 1)
	if err := index.Rollback("profile-b", 6); err != nil {
		t.Fatalf("Rollback failed: %v", err)
	}
	if err := index.Retire("profile-b"); err != nil {
		t.Fatalf("Retire failed: %v", err)
	}
	snapshot, err := index.ExportLedger()
	if err != nil {
		t.Fatalf("ExportLedger failed: %v", err)
	}
	if got := index.CachedBytes(); got <= 0 {
		t.Fatalf("CachedBytes() = %d, want a positive byte count", got)
	}
	if got := index.EncodedSize(); got <= 0 {
		t.Fatalf("EncodedSize() = %d, want a positive byte count", got)
	}
	restored := impl.NewCipherSuiteIndex(testCipherLimits())
	if err := restored.LoadLedger(snapshot); err != nil {
		t.Fatalf("LoadLedger failed: %v", err)
	}
	if got := restored.Limits(); got != testCipherLimits() {
		t.Fatalf("restored Limits() = %+v, want %+v", got, testCipherLimits())
	}
	if got := restored.Generation("profile-a"); got != 1 {
		t.Fatalf("restored Generation() = %d, want 1", got)
	}
	if stored, ok := restored.Profile("profile-a"); !ok || stored.Ranked != 1 || stored.Slots != 20 {
		t.Fatalf("restored Profile() = %+v/%v, want one ranked suite in twenty slots", stored, ok)
	}
	if stored, ok := restored.Rank("profile-a", 5); !ok || stored.Suite != "aes128" {
		t.Fatalf("restored Rank() = %+v/%v, want the aes128 ranking row", stored, ok)
	}
	if tombstones := restored.Tombstones(); len(tombstones) != 1 || tombstones[0] != "profile-b" {
		t.Fatalf("restored Tombstones() = %+v, want [profile-b]", tombstones)
	}
	if stats := restored.Stats(); stats.Ranked != 1 || stats.Tombstones != 1 {
		t.Fatalf("restored stats = %+v, want one ranking row and one tombstone", stats)
	}
	commitRank(t, restored, "profile-a", "aes256", 7, 2)
	if order := restored.Preference("profile-a"); len(order) != 2 || order[0] != "aes128" || order[1] != "aes256" {
		t.Fatalf("Preference() after restore = %+v, want [aes128 aes256]", order)
	}
}

func TestLoadLedgerRejectsMalformedAndKeepsState(t *testing.T) {
	index := newTestIndex()
	openProfile(t, index, "profile-a", 1, 10)
	attachSuite(t, index, "profile-a", "aes128", 1)
	commitRank(t, index, "profile-a", "aes128", 1, 1)
	if err := index.LoadLedger(impl.CipherSnapshot{}); !errors.Is(err, impl.ErrBadSnapshot) {
		t.Fatalf("empty snapshot error = %v, want ErrBadSnapshot", err)
	}
	if stored, ok := index.Profile("profile-a"); !ok || stored.Ranked != 1 {
		t.Fatalf("Profile() after rejected load = %+v/%v, want one ranked suite", stored, ok)
	}
	if _, ok := index.Rank("profile-a", 1); !ok {
		t.Fatalf("Rank() missing after rejected load")
	}
	if got := len(index.ProfileIDs()); got != 1 {
		t.Fatalf("len(ProfileIDs()) after rejected load = %d, want 1", got)
	}
}

// Concurrency.

func TestConcurrentCommitDifferentRevisions(t *testing.T) {
	limits := testCipherLimits()
	limits.MaxSuitesPerProfile = 8
	limits.MaxSlotsPerProfile = 100
	index := impl.NewCipherSuiteIndex(limits)
	openProfile(t, index, "profile-a", 1, 100)
	const workers = 8
	suites := []string{"aes128", "aes256", "chacha20", "camellia", "aria128", "aria256", "sm4", "seed"}
	for i := 0; i < workers; i++ {
		attachSuite(t, index, "profile-a", suites[i], i+1)
	}
	var wg sync.WaitGroup
	errs := make([]error, workers)
	wg.Add(workers)
	for i := 0; i < workers; i++ {
		go func(i int) {
			defer wg.Done()
			_, errs[i] = index.Commit("profile-a", suites[i], uint64(i+1), i+1)
		}(i)
	}
	wg.Wait()
	for i, err := range errs {
		if err != nil {
			t.Fatalf("revision %d failed: %v", i+1, err)
		}
	}
	if stored, ok := index.Profile("profile-a"); !ok || stored.Ranked != workers {
		t.Fatalf("Profile() = %+v/%v, want %d ranked suites", stored, ok, workers)
	}
	if got := index.Outstanding("profile-a"); got != workers {
		t.Fatalf("Outstanding() = %d, want %d", got, workers)
	}
	if stats := index.Stats(); stats.Sealed != workers {
		t.Fatalf("stats = %+v, want %d seals", stats, workers)
	}
	for i := 0; i < workers; i++ {
		if _, ok := index.Rank("profile-a", uint64(i+1)); !ok {
			t.Fatalf("revision %d missing from the index", i+1)
		}
	}
}
