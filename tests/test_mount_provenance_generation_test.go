package task

import (
	"errors"
	"sync"
	"testing"

	impl "gsb/batch70-go-security-mount-provenance-generation"
)

func testLimits() impl.MountLimits {
	return impl.MountLimits{
		MaxMounts:            8,
		MaxSourcesPerMount:   4,
		MaxBytesPerMount:     1000,
		MaxPendingTransition: 16,
		MaxTombstones:        8,
	}
}

func newTestIndex() *impl.MountProvenanceIndex {
	return impl.NewMountProvenanceIndex(testLimits())
}

func openMount(t *testing.T, index *impl.MountProvenanceIndex, mount string, generation uint64, version uint64, capacity int) impl.MountView {
	t.Helper()
	view, err := index.Open(mount, generation, version, capacity)
	if err != nil {
		t.Fatalf("Open(%q, %d, %d, %d) failed: %v", mount, generation, version, capacity, err)
	}
	return view
}

func attachSource(t *testing.T, index *impl.MountProvenanceIndex, mount, source, digest string, bytes int) impl.SourceView {
	t.Helper()
	view, err := index.Attach(mount, source, digest, bytes)
	if err != nil {
		t.Fatalf("Attach(%q, %q, %q, %d) failed: %v", mount, source, digest, bytes, err)
	}
	return view
}

func commitTransition(t *testing.T, index *impl.MountProvenanceIndex, mount string, generation uint64, transition uint64, version uint64) impl.ProvenanceView {
	t.Helper()
	view, err := index.Commit(mount, generation, transition, version)
	if err != nil {
		t.Fatalf("Commit(%q, %d, %d, %d) failed: %v", mount, generation, transition, version, err)
	}
	return view
}

// Construction and limits.

func TestNewIndexStartsEmptyAndOpensMount(t *testing.T) {
	index := newTestIndex()
	if got := len(index.MountIDs()); got != 0 {
		t.Fatalf("len(MountIDs()) = %d, want 0", got)
	}
	if got := index.Limits(); got != testLimits() {
		t.Fatalf("Limits() = %+v, want %+v", got, testLimits())
	}
	view := openMount(t, index, "mnt-etc", 1, 1, 500)
	if view.ID != "mnt-etc" || view.Generation != 1 || view.Version != 1 || view.Capacity != 500 || view.Used != 0 || view.Sources != 0 || view.Pending != 0 || view.Retired {
		t.Fatalf("mount view = %+v, want generation 1 version 1 with a capacity of 500", view)
	}
	if got := index.Remaining("mnt-etc"); got != 500 {
		t.Fatalf("Remaining() = %d, want 500", got)
	}
	if stats := index.Stats(); stats.Mounts != 1 || stats.Sources != 0 || stats.Bytes != 0 {
		t.Fatalf("stats = %+v, want one mount without sources", stats)
	}
}

func TestApplyLimitsReplacesAndRejectsInvalid(t *testing.T) {
	index := newTestIndex()
	limits := impl.MountLimits{
		MaxMounts:            3,
		MaxSourcesPerMount:   2,
		MaxBytesPerMount:     500,
		MaxPendingTransition: 4,
		MaxTombstones:        2,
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
	cases := []impl.MountLimits{
		{MaxMounts: 0, MaxSourcesPerMount: 2, MaxBytesPerMount: 500, MaxPendingTransition: 4, MaxTombstones: 2},
		{MaxMounts: 3, MaxSourcesPerMount: 0, MaxBytesPerMount: 500, MaxPendingTransition: 4, MaxTombstones: 2},
		{MaxMounts: 3, MaxSourcesPerMount: 2, MaxBytesPerMount: 0, MaxPendingTransition: 4, MaxTombstones: 2},
		{MaxMounts: 3, MaxSourcesPerMount: 2, MaxBytesPerMount: 500, MaxPendingTransition: 0, MaxTombstones: 2},
		{MaxMounts: 3, MaxSourcesPerMount: 2, MaxBytesPerMount: 500, MaxPendingTransition: 4, MaxTombstones: 0},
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

func TestOpenRegistersMountVersion(t *testing.T) {
	index := newTestIndex()
	view := openMount(t, index, "mnt-etc", 2, 3, 300)
	if view.ID != "mnt-etc" || view.Generation != 2 || view.Version != 3 || view.Capacity != 300 || view.Used != 0 || view.Sources != 0 || view.Pending != 0 || view.Retired {
		t.Fatalf("mount view = %+v, want generation 2 version 3 with a capacity of 300", view)
	}
	if stored, ok := index.Mount("mnt-etc"); !ok || stored.Capacity != 300 || stored.Version != 3 {
		t.Fatalf("Mount() = %+v/%v, want the registered mount", stored, ok)
	}
	if got := index.Generation("mnt-etc"); got != 2 {
		t.Fatalf("Generation() = %d, want 2", got)
	}
	if got := index.Version("mnt-etc"); got != 3 {
		t.Fatalf("Version() = %d, want 3", got)
	}
	if ids := index.MountIDs(); len(ids) != 1 || ids[0] != "mnt-etc" {
		t.Fatalf("MountIDs() = %+v, want [mnt-etc]", ids)
	}
	if stats := index.Stats(); stats.Mounts != 1 || stats.Sources != 0 {
		t.Fatalf("stats = %+v, want one mount without sources", stats)
	}
}

func TestAttachRegistersProvenanceSource(t *testing.T) {
	index := newTestIndex()
	openMount(t, index, "mnt-etc", 1, 1, 500)
	source := attachSource(t, index, "mnt-etc", "etc-passwd", "sha256:aa11", 140)
	if source.Mount != "mnt-etc" || source.Source != "etc-passwd" || source.Digest != "sha256:aa11" || source.Bytes != 140 || source.Generation != 1 {
		t.Fatalf("source = %+v, want etc-passwd holding 140 bytes", source)
	}
	if stored, ok := index.Source("mnt-etc", "etc-passwd"); !ok || stored.Bytes != 140 {
		t.Fatalf("Source() = %+v/%v, want the attached source", stored, ok)
	}
	if sources := index.Sources("mnt-etc"); len(sources) != 1 || sources[0].Source != "etc-passwd" {
		t.Fatalf("Sources() = %+v, want one source", sources)
	}
	if got := index.Remaining("mnt-etc"); got != 360 {
		t.Fatalf("Remaining() = %d, want 360", got)
	}
	if stats := index.Stats(); stats.Sources != 1 || stats.Bytes != 140 {
		t.Fatalf("stats = %+v, want one source holding 140 bytes", stats)
	}
}

func TestCommitAdvancesVersionAndRollbackRewinds(t *testing.T) {
	index := newTestIndex()
	openMount(t, index, "mnt-etc", 1, 1, 500)
	attachSource(t, index, "mnt-etc", "etc-passwd", "sha256:aa11", 60)
	transition := commitTransition(t, index, "mnt-etc", 1, 7, 2)
	if transition.Mount != "mnt-etc" || transition.Transition != 7 || transition.Version != 2 || transition.PriorVersion != 1 || transition.Sources != 1 || transition.Bytes != 60 || transition.Generation != 1 {
		t.Fatalf("transition = %+v, want transition 7 advancing version 1 to 2", transition)
	}
	if got := index.Version("mnt-etc"); got != 2 {
		t.Fatalf("Version() = %d, want 2", got)
	}
	if got := index.Outstanding("mnt-etc"); got != 1 {
		t.Fatalf("Outstanding() = %d, want 1", got)
	}
	if stored, ok := index.Transition("mnt-etc", 7); !ok || stored.PriorVersion != 1 {
		t.Fatalf("Transition() = %+v/%v, want the sealed transition", stored, ok)
	}
	if err := index.Rollback("mnt-etc", 7); err != nil {
		t.Fatalf("Rollback failed: %v", err)
	}
	if _, ok := index.Transition("mnt-etc", 7); ok {
		t.Fatalf("Transition() still reports the rolled back transition")
	}
	if got := index.Version("mnt-etc"); got != 1 {
		t.Fatalf("Version() after rollback = %d, want 1", got)
	}
	if got := index.Outstanding("mnt-etc"); got != 0 {
		t.Fatalf("Outstanding() after rollback = %d, want 0", got)
	}
	if stats := index.Stats(); stats.RolledBack != 1 || stats.Transitions != 1 {
		t.Fatalf("stats = %+v, want one rollback after one transition", stats)
	}
}

// Rejections.

func TestOpenRejectsStaleAndDuplicateGeneration(t *testing.T) {
	index := newTestIndex()
	openMount(t, index, "mnt-etc", 1, 1, 100)
	if _, err := index.Open("mnt-etc", 1, 1, 100); !errors.Is(err, impl.ErrMountExists) {
		t.Fatalf("duplicate generation error = %v, want ErrMountExists", err)
	}
	if _, err := index.Open("mnt-etc", 0, 1, 100); !errors.Is(err, impl.ErrInvalidArgument) {
		t.Fatalf("zero generation error = %v, want ErrInvalidArgument", err)
	}
	if _, err := index.Open("mnt-etc", 2, 0, 100); !errors.Is(err, impl.ErrInvalidArgument) {
		t.Fatalf("zero version error = %v, want ErrInvalidArgument", err)
	}
	next := openMount(t, index, "mnt-etc", 2, 2, 120)
	if next.Generation != 2 || next.Version != 2 || next.Capacity != 120 {
		t.Fatalf("next generation = %+v, want generation 2 version 2 with a capacity of 120", next)
	}
	if _, err := index.Open("mnt-etc", 1, 1, 100); !errors.Is(err, impl.ErrStaleGeneration) {
		t.Fatalf("stale generation error = %v, want ErrStaleGeneration", err)
	}
}

func TestAttachRejectsDuplicateAndZeroBytes(t *testing.T) {
	index := newTestIndex()
	openMount(t, index, "mnt-etc", 1, 1, 500)
	attachSource(t, index, "mnt-etc", "etc-passwd", "sha256:aa11", 140)
	if _, err := index.Attach("mnt-etc", "etc-passwd", "sha256:bb22", 10); !errors.Is(err, impl.ErrSourceExists) {
		t.Fatalf("duplicate source error = %v, want ErrSourceExists", err)
	}
	if _, err := index.Attach("mnt-etc", "etc-shadow", "sha256:cc33", 0); !errors.Is(err, impl.ErrInvalidArgument) {
		t.Fatalf("zero byte error = %v, want ErrInvalidArgument", err)
	}
	if _, err := index.Attach("mnt-etc", "", "sha256:cc33", 10); !errors.Is(err, impl.ErrInvalidArgument) {
		t.Fatalf("empty source error = %v, want ErrInvalidArgument", err)
	}
	if _, err := index.Attach("mnt-etc", "etc-shadow", "", 10); !errors.Is(err, impl.ErrInvalidArgument) {
		t.Fatalf("empty digest error = %v, want ErrInvalidArgument", err)
	}
	if _, err := index.Attach("mnt-missing", "etc-shadow", "sha256:cc33", 10); !errors.Is(err, impl.ErrMountNotFound) {
		t.Fatalf("unknown mount error = %v, want ErrMountNotFound", err)
	}
	if got := len(index.Sources("mnt-etc")); got != 1 {
		t.Fatalf("len(Sources()) after rejections = %d, want 1", got)
	}
}

func TestCommitRejectsDuplicateAndStaleVersion(t *testing.T) {
	index := newTestIndex()
	openMount(t, index, "mnt-etc", 1, 1, 500)
	attachSource(t, index, "mnt-etc", "etc-passwd", "sha256:aa11", 40)
	commitTransition(t, index, "mnt-etc", 1, 1, 2)
	if _, err := index.Commit("mnt-etc", 1, 1, 3); !errors.Is(err, impl.ErrTransitionExists) {
		t.Fatalf("duplicate transition error = %v, want ErrTransitionExists", err)
	}
	if _, err := index.Commit("mnt-etc", 1, 2, 2); !errors.Is(err, impl.ErrStaleVersion) {
		t.Fatalf("stale version error = %v, want ErrStaleVersion", err)
	}
	if _, err := index.Commit("mnt-etc", 1, 0, 3); !errors.Is(err, impl.ErrInvalidArgument) {
		t.Fatalf("zero transition error = %v, want ErrInvalidArgument", err)
	}
	if _, err := index.Commit("mnt-missing", 1, 2, 3); !errors.Is(err, impl.ErrMountNotFound) {
		t.Fatalf("unknown mount error = %v, want ErrMountNotFound", err)
	}
	if got := index.Outstanding("mnt-etc"); got != 1 {
		t.Fatalf("Outstanding() after rejections = %d, want 1", got)
	}
	if stats := index.Stats(); stats.Transitions != 1 || stats.Rejected == 0 {
		t.Fatalf("stats = %+v, want one transition and recorded rejections", stats)
	}
}

// Retirement and tombstones.

func TestRetireWritesTombstoneAndPrune(t *testing.T) {
	index := newTestIndex()
	if err := index.Retire("mnt-missing"); !errors.Is(err, impl.ErrMountNotFound) {
		t.Fatalf("unknown retire error = %v, want ErrMountNotFound", err)
	}
	openMount(t, index, "mnt-a", 1, 1, 200)
	attachSource(t, index, "mnt-a", "etc-passwd", "sha256:aa11", 90)
	commitTransition(t, index, "mnt-a", 1, 1, 2)
	if err := index.Retire("mnt-a"); !errors.Is(err, impl.ErrMountBusy) {
		t.Fatalf("retire with a pending transition error = %v, want ErrMountBusy", err)
	}
	if err := index.Rollback("mnt-a", 1); err != nil {
		t.Fatalf("Rollback failed: %v", err)
	}
	if err := index.Retire("mnt-a"); err != nil {
		t.Fatalf("Retire failed: %v", err)
	}
	if !index.Retired("mnt-a") {
		t.Fatalf("Retired() = false, want true")
	}
	if view, ok := index.Mount("mnt-a"); !ok || !view.Retired || view.Used != 0 || view.Sources != 0 || view.Pending != 0 {
		t.Fatalf("Mount() = %+v/%v, want a clean retired mount", view, ok)
	}
	tombstone, ok := index.Tombstone("mnt-a")
	if !ok || tombstone.Mount != "mnt-a" || tombstone.Generation != 1 || tombstone.Version != 1 || tombstone.Sources != 1 || tombstone.Bytes != 90 || tombstone.Transitions != 1 {
		t.Fatalf("Tombstone() = %+v/%v, want one tombstone holding the unmounted source", tombstone, ok)
	}
	if _, err := index.Attach("mnt-a", "etc-shadow", "sha256:cc33", 10); !errors.Is(err, impl.ErrMountRetired) {
		t.Fatalf("attach after retire error = %v, want ErrMountRetired", err)
	}
	if _, err := index.Commit("mnt-a", 1, 2, 2); !errors.Is(err, impl.ErrMountRetired) {
		t.Fatalf("commit after retire error = %v, want ErrMountRetired", err)
	}
	if err := index.Retire("mnt-a"); !errors.Is(err, impl.ErrMountRetired) {
		t.Fatalf("repeated retire error = %v, want ErrMountRetired", err)
	}
	for _, mount := range []string{"mnt-b", "mnt-c"} {
		openMount(t, index, mount, 1, 1, 50)
		if err := index.Retire(mount); err != nil {
			t.Fatalf("Retire(%q) failed: %v", mount, err)
		}
	}
	if got := len(index.Tombstones()); got != 3 {
		t.Fatalf("len(Tombstones()) = %d, want 3", got)
	}
	if got := index.PruneTombstones(2); got != 1 {
		t.Fatalf("PruneTombstones(2) = %d, want 1", got)
	}
	if got := len(index.Tombstones()); got != 2 {
		t.Fatalf("len(Tombstones()) = %d, want 2", got)
	}
	if _, ok := index.Tombstone("mnt-a"); ok {
		t.Fatalf("Tombstone() still reports the pruned mount")
	}
	if got := index.PruneTombstones(0); got != 2 {
		t.Fatalf("PruneTombstones(0) = %d, want 2", got)
	}
	if got := index.Stats().Tombstones; got != 0 {
		t.Fatalf("Stats().Tombstones = %d, want 0", got)
	}
}

func TestRetireRejectsUnknownAndRepeated(t *testing.T) {
	index := newTestIndex()
	if err := index.Retire("mnt-missing"); !errors.Is(err, impl.ErrMountNotFound) {
		t.Fatalf("unknown retire error = %v, want ErrMountNotFound", err)
	}
	openMount(t, index, "mnt-a", 1, 1, 50)
	if err := index.Retire("mnt-a"); err != nil {
		t.Fatalf("Retire failed: %v", err)
	}
	if err := index.Retire("mnt-a"); !errors.Is(err, impl.ErrMountRetired) {
		t.Fatalf("repeated retire error = %v, want ErrMountRetired", err)
	}
	if got := index.Stats().Tombstones; got != 1 {
		t.Fatalf("Stats().Tombstones = %d, want 1", got)
	}
}

// Quotas.

func TestQuotaRejectsExtraMountSourceAndTransition(t *testing.T) {
	mountLimits := testLimits()
	mountLimits.MaxMounts = 2
	mountIndex := impl.NewMountProvenanceIndex(mountLimits)
	openMount(t, mountIndex, "mnt-a", 1, 1, 50)
	openMount(t, mountIndex, "mnt-b", 1, 1, 50)
	if _, err := mountIndex.Open("mnt-c", 1, 1, 50); !errors.Is(err, impl.ErrMountCap) {
		t.Fatalf("mount over capacity error = %v, want ErrMountCap", err)
	}
	if err := mountIndex.Retire("mnt-a"); err != nil {
		t.Fatalf("Retire failed: %v", err)
	}
	openMount(t, mountIndex, "mnt-c", 1, 1, 50)

	sourceLimits := testLimits()
	sourceLimits.MaxSourcesPerMount = 2
	sourceIndex := impl.NewMountProvenanceIndex(sourceLimits)
	openMount(t, sourceIndex, "mnt-a", 1, 1, 100)
	attachSource(t, sourceIndex, "mnt-a", "s1", "sha256:01", 1)
	attachSource(t, sourceIndex, "mnt-a", "s2", "sha256:02", 1)
	if _, err := sourceIndex.Attach("mnt-a", "s3", "sha256:03", 1); !errors.Is(err, impl.ErrSourceCap) {
		t.Fatalf("source over capacity error = %v, want ErrSourceCap", err)
	}

	transitionLimits := testLimits()
	transitionLimits.MaxPendingTransition = 1
	transitionIndex := impl.NewMountProvenanceIndex(transitionLimits)
	openMount(t, transitionIndex, "mnt-a", 1, 1, 100)
	commitTransition(t, transitionIndex, "mnt-a", 1, 1, 2)
	if _, err := transitionIndex.Commit("mnt-a", 1, 2, 3); !errors.Is(err, impl.ErrTransitionCap) {
		t.Fatalf("transition over capacity error = %v, want ErrTransitionCap", err)
	}
}

func TestOpenNextGenerationClearsSourcesAndTransitions(t *testing.T) {
	index := newTestIndex()
	openMount(t, index, "mnt-a", 1, 1, 300)
	attachSource(t, index, "mnt-a", "etc-passwd", "sha256:aa11", 70)
	commitTransition(t, index, "mnt-a", 1, 1, 2)
	next := openMount(t, index, "mnt-a", 2, 1, 220)
	if next.Generation != 2 || next.Version != 1 || next.Capacity != 220 || next.Used != 0 || next.Sources != 0 || next.Pending != 0 {
		t.Fatalf("mount view = %+v, want a clean generation 2 version 1 with a capacity of 220", next)
	}
	if _, ok := index.Source("mnt-a", "etc-passwd"); ok {
		t.Fatalf("Source() still reports a source of the old generation")
	}
	if _, ok := index.Transition("mnt-a", 1); ok {
		t.Fatalf("Transition() still reports a transition of the old generation")
	}
	if _, err := index.Commit("mnt-a", 1, 2, 2); !errors.Is(err, impl.ErrStaleGeneration) {
		t.Fatalf("commit on the old generation error = %v, want ErrStaleGeneration", err)
	}
	attachSource(t, index, "mnt-a", "etc-shadow", "sha256:cc33", 30)
	commitTransition(t, index, "mnt-a", 2, 2, 2)
	if got := index.Remaining("mnt-a"); got != 190 {
		t.Fatalf("Remaining() = %d, want 190", got)
	}
	if got := index.Outstanding("mnt-a"); got != 1 {
		t.Fatalf("Outstanding() = %d, want 1", got)
	}
}

// Export and load.

func TestExportLoadRoundTripRestoresIndex(t *testing.T) {
	index := newTestIndex()
	openMount(t, index, "mnt-a", 1, 1, 400)
	attachSource(t, index, "mnt-a", "etc-passwd", "sha256:aa11", 80)
	commitTransition(t, index, "mnt-a", 1, 5, 3)
	openMount(t, index, "mnt-b", 1, 1, 120)
	attachSource(t, index, "mnt-b", "proc-mounts", "sha256:dd44", 30)
	if err := index.Retire("mnt-b"); err != nil {
		t.Fatalf("Retire failed: %v", err)
	}
	snapshot, err := index.ExportLedger()
	if err != nil {
		t.Fatalf("ExportLedger failed: %v", err)
	}
	if got := index.CachedBytes(); got <= 0 {
		t.Fatalf("CachedBytes() = %d, want a positive byte count", got)
	}
	restored := impl.NewMountProvenanceIndex(testLimits())
	if err := restored.LoadLedger(snapshot); err != nil {
		t.Fatalf("LoadLedger failed: %v", err)
	}
	if got := restored.Limits(); got != testLimits() {
		t.Fatalf("restored Limits() = %+v, want %+v", got, testLimits())
	}
	view, ok := restored.Mount("mnt-a")
	if !ok || view.Generation != 1 || view.Version != 3 || view.Capacity != 400 || view.Used != 80 || view.Sources != 1 || view.Pending != 1 {
		t.Fatalf("restored Mount() = %+v/%v, want one source and one transition at version 3", view, ok)
	}
	if source, ok := restored.Source("mnt-a", "etc-passwd"); !ok || source.Bytes != 80 {
		t.Fatalf("restored Source() = %+v/%v, want the attached source", source, ok)
	}
	if transition, ok := restored.Transition("mnt-a", 5); !ok || transition.PriorVersion != 1 || transition.Bytes != 80 {
		t.Fatalf("restored Transition() = %+v/%v, want the sealed transition", transition, ok)
	}
	if tombstones := restored.Tombstones(); len(tombstones) != 1 || tombstones[0] != "mnt-b" {
		t.Fatalf("restored Tombstones() = %+v, want [mnt-b]", tombstones)
	}
	if tombstone, ok := restored.Tombstone("mnt-b"); !ok || tombstone.Sources != 1 || tombstone.Bytes != 30 {
		t.Fatalf("restored Tombstone() = %+v/%v, want the unmounted mount", tombstone, ok)
	}
	if stats := restored.Stats(); stats.Mounts != 1 || stats.Retired != 1 || stats.Sources != 1 || stats.Bytes != 80 || stats.Transitions != 1 || stats.Tombstones != 1 {
		t.Fatalf("restored stats = %+v, want one active mount and one tombstone", stats)
	}
	attachSource(t, restored, "mnt-a", "etc-shadow", "sha256:cc33", 20)
	if got := restored.Remaining("mnt-a"); got != 300 {
		t.Fatalf("Remaining() after restore and attach = %d, want 300", got)
	}
}

func TestLoadLedgerRejectsMalformedAndKeepsState(t *testing.T) {
	index := newTestIndex()
	openMount(t, index, "mnt-a", 1, 1, 200)
	attachSource(t, index, "mnt-a", "etc-passwd", "sha256:aa11", 50)
	commitTransition(t, index, "mnt-a", 1, 1, 2)
	if err := index.LoadLedger(impl.MountSnapshot{}); !errors.Is(err, impl.ErrBadSnapshot) {
		t.Fatalf("empty snapshot error = %v, want ErrBadSnapshot", err)
	}
	if got := index.Remaining("mnt-a"); got != 150 {
		t.Fatalf("Remaining() after rejected load = %d, want 150", got)
	}
	if transition, ok := index.Transition("mnt-a", 1); !ok || transition.Version != 2 {
		t.Fatalf("Transition() after rejected load = %+v/%v, want the sealed transition", transition, ok)
	}
	if got := len(index.MountIDs()); got != 1 {
		t.Fatalf("len(MountIDs()) after rejected load = %d, want 1", got)
	}
}

// Concurrency.

func TestConcurrentAttachDifferentSources(t *testing.T) {
	limits := testLimits()
	limits.MaxSourcesPerMount = 8
	limits.MaxBytesPerMount = 500
	index := impl.NewMountProvenanceIndex(limits)
	openMount(t, index, "mnt-a", 1, 1, 500)
	const workers = 8
	var wg sync.WaitGroup
	errs := make([]error, workers)
	wg.Add(workers)
	for i := 0; i < workers; i++ {
		go func(i int) {
			defer wg.Done()
			_, errs[i] = index.Attach("mnt-a", sourceID(i), "sha256:ee55", 10)
		}(i)
	}
	wg.Wait()
	for i, err := range errs {
		if err != nil {
			t.Fatalf("source %d attach failed: %v", i, err)
		}
	}
	if got := len(index.Sources("mnt-a")); got != workers {
		t.Fatalf("len(Sources()) = %d, want %d", got, workers)
	}
	if got := index.Remaining("mnt-a"); got != 500-workers*10 {
		t.Fatalf("Remaining() = %d, want %d", got, 500-workers*10)
	}
	for i := 0; i < workers; i++ {
		if source, ok := index.Source("mnt-a", sourceID(i)); !ok || source.Bytes != 10 {
			t.Fatalf("source %d = %+v/%v, want the attached source", i, source, ok)
		}
	}
	if stats := index.Stats(); stats.Sources != workers || stats.Rejected != 0 {
		t.Fatalf("stats = %+v, want %d sources", stats, workers)
	}
}

func sourceID(i int) string {
	return "src-" + string(rune('a'+i))
}
