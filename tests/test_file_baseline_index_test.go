package task

import (
	"errors"
	"sync"
	"testing"

	impl "gsb/batch70-go-security-file-baseline-index"
)

func testBaselineLimits() impl.BaselineLimits {
	return impl.BaselineLimits{
		MaxBaselines:          5,
		MaxFilesPerBaseline:   6,
		MaxDigestsPerBaseline: 6,
		MaxOutstandingBatch:   4,
		MaxTombstones:         6,
	}
}

func newTestIndex() *impl.FileBaselineIndex {
	return impl.NewFileBaselineIndex(testBaselineLimits())
}

func openBaseline(t *testing.T, index *impl.FileBaselineIndex, baseline string, generation uint64, capacity int) impl.BaselineView {
	t.Helper()
	view, err := index.Open(baseline, generation, capacity)
	if err != nil {
		t.Fatalf("Open(%q, %d, %d) failed: %v", baseline, generation, capacity, err)
	}
	return view
}

func attachFile(t *testing.T, index *impl.FileBaselineIndex, baseline, path, digest string, size int) impl.FileView {
	t.Helper()
	file, err := index.Attach(baseline, path, digest, size)
	if err != nil {
		t.Fatalf("Attach(%q, %q, %q, %d) failed: %v", baseline, path, digest, size, err)
	}
	return file
}

func commitFile(t *testing.T, index *impl.FileBaselineIndex, baseline string, generation uint64, batch uint64, path string) impl.DigestBatchView {
	t.Helper()
	merged, err := index.Commit(baseline, generation, batch, path)
	if err != nil {
		t.Fatalf("Commit(%q, %d, %d, %q) failed: %v", baseline, generation, batch, path, err)
	}
	return merged
}

// Construction and limits.

func TestNewIndexStartsEmptyAndOpensBaseline(t *testing.T) {
	index := newTestIndex()
	if got := len(index.BaselineIDs()); got != 0 {
		t.Fatalf("len(BaselineIDs()) = %d, want 0", got)
	}
	if got := index.Limits(); got != testBaselineLimits() {
		t.Fatalf("Limits() = %+v, want %+v", got, testBaselineLimits())
	}
	view := openBaseline(t, index, "base-os", 1, 200)
	if view.ID != "base-os" || view.Generation != 1 || view.Capacity != 200 || view.Files != 0 || view.Digests != 0 || view.Bytes != 0 || view.Batches != 0 || view.Retired {
		t.Fatalf("baseline view = %+v, want generation 1 with a capacity of 200", view)
	}
	if got := index.Generation("base-os"); got != 1 {
		t.Fatalf("Generation() = %d, want 1", got)
	}
	if got := index.Used("base-os"); got != 0 {
		t.Fatalf("Used() = %d, want 0", got)
	}
	if got := index.Remaining("base-os"); got != 200 {
		t.Fatalf("Remaining() = %d, want 200", got)
	}
	if got := index.IndexSize(); got != 0 {
		t.Fatalf("IndexSize() = %d, want 0", got)
	}
	if stats := index.Stats(); stats.Baselines != 1 || stats.Files != 0 || stats.Bytes != 0 {
		t.Fatalf("stats = %+v, want one baseline without files", stats)
	}
}

func TestApplyLimitsReplacesAndRejectsInvalid(t *testing.T) {
	index := newTestIndex()
	limits := impl.BaselineLimits{
		MaxBaselines:          2,
		MaxFilesPerBaseline:   3,
		MaxDigestsPerBaseline: 3,
		MaxOutstandingBatch:   2,
		MaxTombstones:         1,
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
	cases := []impl.BaselineLimits{
		{MaxBaselines: 0, MaxFilesPerBaseline: 3, MaxDigestsPerBaseline: 3, MaxOutstandingBatch: 2, MaxTombstones: 1},
		{MaxBaselines: 2, MaxFilesPerBaseline: 0, MaxDigestsPerBaseline: 3, MaxOutstandingBatch: 2, MaxTombstones: 1},
		{MaxBaselines: 2, MaxFilesPerBaseline: 3, MaxDigestsPerBaseline: 0, MaxOutstandingBatch: 2, MaxTombstones: 1},
		{MaxBaselines: 2, MaxFilesPerBaseline: 3, MaxDigestsPerBaseline: 3, MaxOutstandingBatch: 0, MaxTombstones: 1},
		{MaxBaselines: 2, MaxFilesPerBaseline: 3, MaxDigestsPerBaseline: 3, MaxOutstandingBatch: 2, MaxTombstones: 0},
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

func TestOpenRejectsDuplicateAndStaleGeneration(t *testing.T) {
	index := newTestIndex()
	openBaseline(t, index, "base-os", 1, 100)
	if _, err := index.Open("base-os", 1, 100); !errors.Is(err, impl.ErrBaselineExists) {
		t.Fatalf("duplicate generation error = %v, want ErrBaselineExists", err)
	}
	if _, err := index.Open("base-os", 0, 100); !errors.Is(err, impl.ErrInvalidArgument) {
		t.Fatalf("zero generation error = %v, want ErrInvalidArgument", err)
	}
	next := openBaseline(t, index, "base-os", 2, 120)
	if next.Generation != 2 || next.Capacity != 120 {
		t.Fatalf("next generation = %+v, want generation 2 with a capacity of 120", next)
	}
	if _, err := index.Open("base-os", 1, 100); !errors.Is(err, impl.ErrStaleGeneration) {
		t.Fatalf("stale generation error = %v, want ErrStaleGeneration", err)
	}
}

// Main lifecycle.

func TestAttachRegistersFile(t *testing.T) {
	index := newTestIndex()
	openBaseline(t, index, "base-os", 1, 300)
	file := attachFile(t, index, "base-os", "/etc/passwd", "sha256:aa", 40)
	if file.Baseline != "base-os" || file.Path != "/etc/passwd" || file.Digest != "sha256:aa" || file.Size != 40 || file.Generation != 1 || file.Merged {
		t.Fatalf("file = %+v, want a pending forty byte file", file)
	}
	if stored, ok := index.File("base-os", "/etc/passwd"); !ok || stored.Size != 40 || stored.Merged {
		t.Fatalf("File() = %+v/%v, want the registered file", stored, ok)
	}
	if files := index.Files("base-os"); len(files) != 1 || files[0].Path != "/etc/passwd" {
		t.Fatalf("Files() = %+v, want one file", files)
	}
	if baselines := index.ByDigest("sha256:aa"); len(baselines) != 1 || baselines[0] != "base-os" {
		t.Fatalf("ByDigest() = %+v, want [base-os]", baselines)
	}
	if got := index.Used("base-os"); got != 1 {
		t.Fatalf("Used() = %d, want 1", got)
	}
	if got := index.Remaining("base-os"); got != 299 {
		t.Fatalf("Remaining() = %d, want 299", got)
	}
	if stats := index.Stats(); stats.Files != 1 || stats.Bytes != 40 || stats.Compares > 8 {
		t.Fatalf("stats = %+v, want one file holding forty bytes and at most eight comparisons", stats)
	}
}

func TestCommitMergesDigestAndRollback(t *testing.T) {
	index := newTestIndex()
	openBaseline(t, index, "base-os", 1, 300)
	attachFile(t, index, "base-os", "/etc/passwd", "sha256:aa", 40)
	merged := commitFile(t, index, "base-os", 1, 9, "/etc/passwd")
	if merged.Baseline != "base-os" || merged.Batch != 9 || merged.Path != "/etc/passwd" || merged.Digest != "sha256:aa" || merged.Size != 40 || merged.Generation != 1 {
		t.Fatalf("digest batch = %+v, want batch 9 merging /etc/passwd", merged)
	}
	if got := index.MergedCount("base-os"); got != 1 {
		t.Fatalf("MergedCount() = %d, want 1", got)
	}
	if file, ok := index.File("base-os", "/etc/passwd"); !ok || !file.Merged {
		t.Fatalf("File() = %+v/%v, want a merged file", file, ok)
	}
	if err := index.Rollback("base-os", 9); err != nil {
		t.Fatalf("Rollback failed: %v", err)
	}
	if file, ok := index.File("base-os", "/etc/passwd"); !ok || file.Merged {
		t.Fatalf("File() after rollback = %+v/%v, want a pending file", file, ok)
	}
	if got := index.MergedCount("base-os"); got != 0 {
		t.Fatalf("MergedCount() after rollback = %d, want 0", got)
	}
	if err := index.Rollback("base-os", 10); !errors.Is(err, impl.ErrBatchNotFound) {
		t.Fatalf("unknown batch rollback error = %v, want ErrBatchNotFound", err)
	}
	if stats := index.Stats(); stats.RolledBack != 1 || stats.Merged != 0 || stats.Bytes != 40 {
		t.Fatalf("stats = %+v, want one rollback with the file still holding forty bytes", stats)
	}
}

func TestByDigestListsBaselines(t *testing.T) {
	index := newTestIndex()
	openBaseline(t, index, "base-a", 1, 40)
	openBaseline(t, index, "base-b", 1, 40)
	attachFile(t, index, "base-a", "/bin/sh", "sha256:shared", 10)
	attachFile(t, index, "base-b", "/usr/bin/sh", "sha256:shared", 12)
	attachFile(t, index, "base-b", "/etc/hosts", "sha256:other", 8)
	shared := index.ByDigest("sha256:shared")
	if len(shared) != 2 || shared[0] != "base-a" || shared[1] != "base-b" {
		t.Fatalf("ByDigest(shared) = %+v, want [base-a base-b]", shared)
	}
	if other := index.ByDigest("sha256:other"); len(other) != 1 || other[0] != "base-b" {
		t.Fatalf("ByDigest(other) = %+v, want [base-b]", other)
	}
	if missing := index.ByDigest("sha256:missing"); len(missing) != 0 {
		t.Fatalf("ByDigest(missing) = %+v, want none", missing)
	}
	if got := index.IndexSize(); got != 2 {
		t.Fatalf("IndexSize() = %d, want 2 distinct digests", got)
	}
}

// Rejections.

func TestAttachRejectsDuplicateAndInvalid(t *testing.T) {
	index := newTestIndex()
	openBaseline(t, index, "base-os", 1, 200)
	attachFile(t, index, "base-os", "/etc/passwd", "sha256:aa", 40)
	if _, err := index.Attach("base-os", "/etc/passwd", "sha256:bb", 10); !errors.Is(err, impl.ErrFileExists) {
		t.Fatalf("duplicate file error = %v, want ErrFileExists", err)
	}
	if _, err := index.Attach("base-os", "/etc/hosts", "sha256:bb", 0); !errors.Is(err, impl.ErrInvalidArgument) {
		t.Fatalf("zero size error = %v, want ErrInvalidArgument", err)
	}
	if _, err := index.Attach("base-os", "", "sha256:bb", 10); !errors.Is(err, impl.ErrInvalidArgument) {
		t.Fatalf("empty path error = %v, want ErrInvalidArgument", err)
	}
	if _, err := index.Attach("base-os", "/etc/hosts", "", 10); !errors.Is(err, impl.ErrInvalidArgument) {
		t.Fatalf("empty digest error = %v, want ErrInvalidArgument", err)
	}
	if _, err := index.Attach("base-missing", "/etc/hosts", "sha256:bb", 10); !errors.Is(err, impl.ErrBaselineNotFound) {
		t.Fatalf("unknown baseline error = %v, want ErrBaselineNotFound", err)
	}
	if got := len(index.Files("base-os")); got != 1 {
		t.Fatalf("len(Files()) after rejections = %d, want 1", got)
	}
}

func TestCommitRejectsDuplicateBatchAndMergedFile(t *testing.T) {
	index := newTestIndex()
	openBaseline(t, index, "base-os", 1, 200)
	attachFile(t, index, "base-os", "/etc/passwd", "sha256:aa", 20)
	attachFile(t, index, "base-os", "/etc/hosts", "sha256:bb", 20)
	if _, err := index.Commit("base-os", 2, 1, "/etc/passwd"); !errors.Is(err, impl.ErrStaleGeneration) {
		t.Fatalf("stale generation error = %v, want ErrStaleGeneration", err)
	}
	if _, err := index.Commit("base-os", 1, 1, "/etc/missing"); !errors.Is(err, impl.ErrFileNotFound) {
		t.Fatalf("unknown file error = %v, want ErrFileNotFound", err)
	}
	commitFile(t, index, "base-os", 1, 1, "/etc/passwd")
	if _, err := index.Commit("base-os", 1, 1, "/etc/hosts"); !errors.Is(err, impl.ErrBatchExists) {
		t.Fatalf("duplicate batch error = %v, want ErrBatchExists", err)
	}
	if _, err := index.Commit("base-os", 1, 2, "/etc/passwd"); !errors.Is(err, impl.ErrFileMerged) {
		t.Fatalf("repeated file error = %v, want ErrFileMerged", err)
	}
	if got := index.MergedCount("base-os"); got != 1 {
		t.Fatalf("MergedCount() after rejections = %d, want 1", got)
	}
	if stats := index.Stats(); stats.Rejected == 0 || stats.Merged != 1 {
		t.Fatalf("stats = %+v, want one merge and recorded rejections", stats)
	}
}

// Generation and tombstone.

func TestOpenNextGenerationClearsFilesAndBatches(t *testing.T) {
	index := newTestIndex()
	openBaseline(t, index, "base-os", 1, 50)
	attachFile(t, index, "base-os", "/etc/passwd", "sha256:aa", 10)
	attachFile(t, index, "base-os", "/etc/hosts", "sha256:bb", 10)
	commitFile(t, index, "base-os", 1, 1, "/etc/passwd")
	if got := index.MergedCount("base-os"); got != 1 {
		t.Fatalf("MergedCount() = %d, want 1", got)
	}
	next := openBaseline(t, index, "base-os", 2, 80)
	if next.Generation != 2 || next.Capacity != 80 || next.Files != 0 || next.Digests != 0 || next.Bytes != 0 || next.Batches != 0 {
		t.Fatalf("baseline view = %+v, want a clean generation 2 with a capacity of 80", next)
	}
	if got := index.MergedCount("base-os"); got != 0 {
		t.Fatalf("MergedCount() after the switch = %d, want 0", got)
	}
	if _, ok := index.File("base-os", "/etc/passwd"); ok {
		t.Fatalf("File() still reports a file of the old generation")
	}
	if shared := index.ByDigest("sha256:aa"); len(shared) != 0 {
		t.Fatalf("ByDigest() = %+v, want none after the switch", shared)
	}
	if got := index.IndexSize(); got != 0 {
		t.Fatalf("IndexSize() after the switch = %d, want 0", got)
	}
	attachFile(t, index, "base-os", "/etc/passwd", "sha256:cc", 4)
	commitFile(t, index, "base-os", 2, 3, "/etc/passwd")
	if got := index.MergedCount("base-os"); got != 1 {
		t.Fatalf("MergedCount() after reattaching = %d, want 1", got)
	}
}

func TestRetireWritesTombstoneAndPrune(t *testing.T) {
	index := newTestIndex()
	openBaseline(t, index, "base-os", 1, 20)
	attachFile(t, index, "base-os", "/etc/passwd", "sha256:aa", 5)
	commitFile(t, index, "base-os", 1, 1, "/etc/passwd")
	if err := index.Retire("base-os"); !errors.Is(err, impl.ErrBaselineBusy) {
		t.Fatalf("retire with merged batches error = %v, want ErrBaselineBusy", err)
	}
	if err := index.Rollback("base-os", 1); err != nil {
		t.Fatalf("Rollback failed: %v", err)
	}
	if err := index.Retire("base-os"); err != nil {
		t.Fatalf("Retire failed: %v", err)
	}
	if !index.Retired("base-os") {
		t.Fatalf("Retired() = false, want true")
	}
	if view, ok := index.Baseline("base-os"); !ok || !view.Retired {
		t.Fatalf("Baseline() = %+v/%v, want a retired baseline", view, ok)
	}
	tombstone, ok := index.Tombstone("base-os")
	if !ok || tombstone.ID != "base-os" || tombstone.Generation != 1 || tombstone.Files != 1 || tombstone.Digests != 1 || tombstone.Bytes != 5 || tombstone.Batches != 0 {
		t.Fatalf("Tombstone() = %+v/%v, want a clean tombstone of generation 1", tombstone, ok)
	}
	if got := len(index.Tombstones()); got != 1 {
		t.Fatalf("len(Tombstones()) = %d, want 1", got)
	}
	if got := index.TombstoneBytes(); got <= 0 {
		t.Fatalf("TombstoneBytes() = %d, want a positive byte count", got)
	}
	if _, err := index.Attach("base-os", "/etc/hosts", "sha256:bb", 1); !errors.Is(err, impl.ErrBaselineRetired) {
		t.Fatalf("attach after retire error = %v, want ErrBaselineRetired", err)
	}
	for _, id := range []string{"base-ops", "base-fin"} {
		openBaseline(t, index, id, 1, 20)
		if err := index.Retire(id); err != nil {
			t.Fatalf("Retire(%q) failed: %v", id, err)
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
	if _, ok := index.Tombstone("base-os"); ok {
		t.Fatalf("Tombstone() still reports the pruned baseline")
	}
	if got := index.PruneTombstones(0); got != 2 {
		t.Fatalf("PruneTombstones(0) = %d, want 2", got)
	}
	if got := len(index.Tombstones()); got != 0 {
		t.Fatalf("len(Tombstones()) = %d, want 0", got)
	}
}

func TestRetireRejectsUnknownAndRetired(t *testing.T) {
	index := newTestIndex()
	if err := index.Retire("base-missing"); !errors.Is(err, impl.ErrBaselineNotFound) {
		t.Fatalf("unknown retire error = %v, want ErrBaselineNotFound", err)
	}
	openBaseline(t, index, "base-os", 1, 20)
	if err := index.Retire("base-os"); err != nil {
		t.Fatalf("Retire failed: %v", err)
	}
	if err := index.Retire("base-os"); !errors.Is(err, impl.ErrBaselineRetired) {
		t.Fatalf("repeated retire error = %v, want ErrBaselineRetired", err)
	}
	if got := len(index.Tombstones()); got != 1 {
		t.Fatalf("len(Tombstones()) = %d, want 1", got)
	}
}

func TestRetireRejectsTombstoneOverCapacity(t *testing.T) {
	limits := testBaselineLimits()
	limits.MaxTombstones = 1
	index := impl.NewFileBaselineIndex(limits)
	openBaseline(t, index, "base-a", 1, 20)
	openBaseline(t, index, "base-b", 1, 20)
	if err := index.Retire("base-a"); err != nil {
		t.Fatalf("Retire(base-a) failed: %v", err)
	}
	if err := index.Retire("base-b"); !errors.Is(err, impl.ErrTombstoneCap) {
		t.Fatalf("tombstone over capacity error = %v, want ErrTombstoneCap", err)
	}
	if index.Retired("base-b") {
		t.Fatalf("Retired() = true after a rejected retire")
	}
	if got := len(index.Tombstones()); got != 1 {
		t.Fatalf("len(Tombstones()) = %d, want 1", got)
	}
}

// Quotas.

func TestBaselineAndFileQuotaRejectsExtra(t *testing.T) {
	limits := testBaselineLimits()
	limits.MaxBaselines = 2
	limits.MaxFilesPerBaseline = 2
	index := impl.NewFileBaselineIndex(limits)
	openBaseline(t, index, "base-a", 1, 50)
	openBaseline(t, index, "base-b", 1, 50)
	if _, err := index.Open("base-c", 1, 50); !errors.Is(err, impl.ErrBaselineCap) {
		t.Fatalf("baseline over capacity error = %v, want ErrBaselineCap", err)
	}
	attachFile(t, index, "base-a", "/bin/sh", "sha256:aa", 10)
	attachFile(t, index, "base-a", "/bin/ls", "sha256:bb", 10)
	if _, err := index.Attach("base-a", "/bin/cat", "sha256:cc", 10); !errors.Is(err, impl.ErrFileCap) {
		t.Fatalf("file over capacity error = %v, want ErrFileCap", err)
	}
	if got := len(index.Files("base-a")); got != 2 {
		t.Fatalf("len(Files()) = %d, want 2", got)
	}
}

func TestDigestAndBatchQuotaRejectsExtra(t *testing.T) {
	limits := testBaselineLimits()
	limits.MaxFilesPerBaseline = 8
	limits.MaxDigestsPerBaseline = 2
	limits.MaxOutstandingBatch = 2
	index := impl.NewFileBaselineIndex(limits)
	openBaseline(t, index, "base-os", 1, 100)
	attachFile(t, index, "base-os", "/bin/sh", "sha256:aa", 10)
	attachFile(t, index, "base-os", "/bin/ls", "sha256:bb", 10)
	if _, err := index.Attach("base-os", "/bin/cat", "sha256:cc", 10); !errors.Is(err, impl.ErrDigestCap) {
		t.Fatalf("digest over capacity error = %v, want ErrDigestCap", err)
	}
	commitFile(t, index, "base-os", 1, 1, "/bin/sh")
	commitFile(t, index, "base-os", 1, 2, "/bin/ls")
	attachFile(t, index, "base-os", "/bin/cp", "sha256:aa", 5)
	if _, err := index.Commit("base-os", 1, 3, "/bin/cp"); !errors.Is(err, impl.ErrBatchCap) {
		t.Fatalf("batch over capacity error = %v, want ErrBatchCap", err)
	}
	if got := index.MergedCount("base-os"); got != 2 {
		t.Fatalf("MergedCount() = %d, want 2", got)
	}
}

// Export and load.

func TestExportLoadRoundTripRestoresIndex(t *testing.T) {
	index := newTestIndex()
	openBaseline(t, index, "base-os", 1, 60)
	attachFile(t, index, "base-os", "/bin/sh", "sha256:aa", 20)
	attachFile(t, index, "base-os", "/bin/ls", "sha256:bb", 10)
	commitFile(t, index, "base-os", 1, 5, "/bin/sh")
	openBaseline(t, index, "base-app", 1, 30)
	attachFile(t, index, "base-app", "/opt/app", "sha256:cc", 15)
	commitFile(t, index, "base-app", 1, 6, "/opt/app")
	if err := index.Rollback("base-app", 6); err != nil {
		t.Fatalf("Rollback failed: %v", err)
	}
	if err := index.Retire("base-app"); err != nil {
		t.Fatalf("Retire failed: %v", err)
	}
	snapshot, err := index.ExportLedger()
	if err != nil {
		t.Fatalf("ExportLedger failed: %v", err)
	}
	if got := index.EncodedSize(); got <= 0 {
		t.Fatalf("EncodedSize() = %d, want a positive byte count", got)
	}
	if got := index.CachedBytes(); got <= 0 {
		t.Fatalf("CachedBytes() = %d, want a positive byte count", got)
	}
	restored := impl.NewFileBaselineIndex(testBaselineLimits())
	if err := restored.LoadLedger(snapshot); err != nil {
		t.Fatalf("LoadLedger failed: %v", err)
	}
	if got := restored.Limits(); got != testBaselineLimits() {
		t.Fatalf("restored Limits() = %+v, want %+v", got, testBaselineLimits())
	}
	if got := restored.Generation("base-os"); got != 1 {
		t.Fatalf("restored Generation() = %d, want 1", got)
	}
	if file, ok := restored.File("base-os", "/bin/sh"); !ok || !file.Merged || file.Size != 20 {
		t.Fatalf("restored File() = %+v/%v, want the merged /bin/sh", file, ok)
	}
	if files := restored.Files("base-os"); len(files) != 2 {
		t.Fatalf("restored Files() = %+v, want two files", files)
	}
	if got := restored.MergedCount("base-os"); got != 1 {
		t.Fatalf("restored MergedCount() = %d, want 1", got)
	}
	if shared := restored.ByDigest("sha256:aa"); len(shared) != 1 || shared[0] != "base-os" {
		t.Fatalf("restored ByDigest() = %+v, want [base-os]", shared)
	}
	tombstones := restored.Tombstones()
	if len(tombstones) != 1 || tombstones[0].ID != "base-app" || tombstones[0].Files != 1 {
		t.Fatalf("restored Tombstones() = %+v, want the base-app tombstone", tombstones)
	}
	if stats := restored.Stats(); stats.Files != 2 || stats.Merged != 1 || stats.Tombstones != 1 {
		t.Fatalf("restored stats = %+v, want two files with one merge and one tombstone", stats)
	}
	commitFile(t, restored, "base-os", 1, 7, "/bin/ls")
	if got := restored.MergedCount("base-os"); got != 2 {
		t.Fatalf("MergedCount() after restore and commit = %d, want 2", got)
	}
}

func TestLoadLedgerRejectsMalformedAndKeepsState(t *testing.T) {
	index := newTestIndex()
	openBaseline(t, index, "base-os", 1, 40)
	attachFile(t, index, "base-os", "/bin/sh", "sha256:aa", 15)
	commitFile(t, index, "base-os", 1, 1, "/bin/sh")
	if err := index.LoadLedger(impl.BaselineSnapshot{}); !errors.Is(err, impl.ErrBadSnapshot) {
		t.Fatalf("empty snapshot error = %v, want ErrBadSnapshot", err)
	}
	if got := index.MergedCount("base-os"); got != 1 {
		t.Fatalf("MergedCount() after rejected load = %d, want 1", got)
	}
	if file, ok := index.File("base-os", "/bin/sh"); !ok || !file.Merged {
		t.Fatalf("File() missing after rejected load")
	}
	if got := len(index.BaselineIDs()); got != 1 {
		t.Fatalf("len(BaselineIDs()) after rejected load = %d, want 1", got)
	}
}

// Concurrency.

func TestConcurrentAttachDifferentFiles(t *testing.T) {
	limits := testBaselineLimits()
	limits.MaxFilesPerBaseline = 8
	limits.MaxDigestsPerBaseline = 8
	index := impl.NewFileBaselineIndex(limits)
	openBaseline(t, index, "base-os", 1, 800)
	const workers = 8
	var wg sync.WaitGroup
	errs := make([]error, workers)
	wg.Add(workers)
	for i := 0; i < workers; i++ {
		go func(i int) {
			defer wg.Done()
			_, errs[i] = index.Attach("base-os", filePath(i), fileDigest(i), 10)
		}(i)
	}
	wg.Wait()
	for i, err := range errs {
		if err != nil {
			t.Fatalf("file %d attach failed: %v", i, err)
		}
	}
	if got := len(index.Files("base-os")); got != workers {
		t.Fatalf("len(Files()) = %d, want %d", got, workers)
	}
	if stats := index.Stats(); stats.Files != workers || stats.Bytes != workers*10 || stats.Rejected != 0 {
		t.Fatalf("stats = %+v, want %d files holding %d bytes", stats, workers, workers*10)
	}
	for i := 0; i < workers; i++ {
		if file, ok := index.File("base-os", filePath(i)); !ok || file.Size != 10 {
			t.Fatalf("file %d = %+v/%v, want the registered file", i+1, file, ok)
		}
	}
}

func filePath(i int) string {
	return "/var/tmp/file-" + string(rune('a'+i))
}

func fileDigest(i int) string {
	return "sha256:" + string(rune('a'+i))
}
