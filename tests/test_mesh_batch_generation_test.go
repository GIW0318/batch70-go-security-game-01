package task

import (
	"errors"
	"sync"
	"testing"

	impl "gsb/batch70-go-game-mesh-batch-generation"
)

func testLimits() impl.MeshLimits {
	return impl.MeshLimits{
		MaxBatches:        8,
		MaxPartsPerBatch:  4,
		MaxWeightPerBatch: 1000,
		MaxPartWeight:     16,
		MaxTombstones:     8,
	}
}

func newTestIndex() *impl.MeshBatchIndex {
	return impl.NewMeshBatchIndex(testLimits())
}

func openBatch(t *testing.T, index *impl.MeshBatchIndex, id string, generation uint64) impl.BatchView {
	t.Helper()
	view, err := index.Open(id, generation)
	if err != nil {
		t.Fatalf("Open(%q, %d) failed: %v", id, generation, err)
	}
	return view
}

func attachPart(t *testing.T, index *impl.MeshBatchIndex, id, mesh string, weight int) impl.PartView {
	t.Helper()
	view, err := index.Attach(id, mesh, weight)
	if err != nil {
		t.Fatalf("Attach(%q, %q, %d) failed: %v", id, mesh, weight, err)
	}
	return view
}

func commitBatch(t *testing.T, index *impl.MeshBatchIndex, id string, generation uint64) impl.BatchView {
	t.Helper()
	view, err := index.Commit(id, generation)
	if err != nil {
		t.Fatalf("Commit(%q, %d) failed: %v", id, generation, err)
	}
	return view
}

// Construction and limits.

func TestNewIndexStartsEmptyAndOpensBatch(t *testing.T) {
	index := newTestIndex()
	if got := len(index.BatchIDs()); got != 0 {
		t.Fatalf("len(BatchIDs()) = %d, want 0", got)
	}
	if got := index.Limits(); got != testLimits() {
		t.Fatalf("Limits() = %+v, want %+v", got, testLimits())
	}
	view := openBatch(t, index, "batch-a", 1)
	if view.ID != "batch-a" || view.Generation != 1 || view.Parts != 0 ||
		view.Weight != 0 || view.Version != 0 || view.Retired {
		t.Fatalf("batch view = %+v, want generation 1 without parts", view)
	}
	if got := index.Weight("batch-a"); got != 0 {
		t.Fatalf("Weight() = %d, want 0", got)
	}
	if got := index.Version("batch-a"); got != 0 {
		t.Fatalf("Version() = %d, want 0", got)
	}
	if stats := index.Stats(); stats.Batches != 1 || stats.Parts != 0 || stats.Merges != 0 {
		t.Fatalf("stats = %+v, want one batch without merges", stats)
	}
}

func TestApplyLimitsReplacesAndRejectsInvalid(t *testing.T) {
	index := newTestIndex()
	limits := impl.MeshLimits{
		MaxBatches:        12,
		MaxPartsPerBatch:  6,
		MaxWeightPerBatch: 800,
		MaxPartWeight:     20,
		MaxTombstones:     10,
	}
	if err := index.ApplyLimits(limits); err != nil {
		t.Fatalf("ApplyLimits failed: %v", err)
	}
	if got := index.Limits(); got != limits {
		t.Fatalf("Limits() = %+v, want %+v", got, limits)
	}
	cases := []impl.MeshLimits{
		{MaxBatches: 0, MaxPartsPerBatch: 6, MaxWeightPerBatch: 800, MaxPartWeight: 20, MaxTombstones: 10},
		{MaxBatches: 12, MaxPartsPerBatch: 0, MaxWeightPerBatch: 800, MaxPartWeight: 20, MaxTombstones: 10},
		{MaxBatches: 12, MaxPartsPerBatch: 6, MaxWeightPerBatch: 0, MaxPartWeight: 20, MaxTombstones: 10},
		{MaxBatches: 12, MaxPartsPerBatch: 6, MaxWeightPerBatch: 800, MaxPartWeight: 0, MaxTombstones: 10},
		{MaxBatches: 12, MaxPartsPerBatch: 6, MaxWeightPerBatch: 800, MaxPartWeight: 20, MaxTombstones: 0},
	}
	for i, invalid := range cases {
		if err := index.ApplyLimits(invalid); !errors.Is(err, impl.ErrInvalidArgument) {
			t.Fatalf("case %d: ApplyLimits error = %v, want ErrInvalidArgument", i, err)
		}
	}
	if got := index.Limits(); got != limits {
		t.Fatalf("Limits() = %+v, want the applied bounds to survive rejected replacements", got)
	}
}

// Main lifecycle.

func TestOpenRegistersBatchGeneration(t *testing.T) {
	index := newTestIndex()
	first := openBatch(t, index, "batch-a", 3)
	if first.ID != "batch-a" || first.Generation != 3 || first.Parts != 0 || first.Version != 0 {
		t.Fatalf("batch view = %+v, want generation 3 without parts", first)
	}
	openBatch(t, index, "batch-b", 1)
	ids := index.BatchIDs()
	if len(ids) != 2 || ids[0] != "batch-a" || ids[1] != "batch-b" {
		t.Fatalf("BatchIDs() = %v, want batch-a then batch-b", ids)
	}
	if got := index.Generation("batch-a"); got != 3 {
		t.Fatalf("Generation() = %d, want 3", got)
	}
	if stats := index.Stats(); stats.Batches != 2 || stats.Retired != 0 {
		t.Fatalf("stats = %+v, want two active batches", stats)
	}
}

func TestAttachStagesPartWeight(t *testing.T) {
	index := newTestIndex()
	openBatch(t, index, "batch-a", 1)
	part := attachPart(t, index, "batch-a", "rock", 3)
	if part.Batch != "batch-a" || part.Mesh != "rock" || part.Weight != 3 || part.Generation != 1 {
		t.Fatalf("part = %+v, want rock of weight 3 in generation 1", part)
	}
	if got := index.Weight("batch-a"); got != 0 {
		t.Fatalf("Weight() = %d, want the staged weight not to count before a merge", got)
	}
	if parts := index.Parts("batch-a"); len(parts) != 0 {
		t.Fatalf("Parts() = %+v, want no sealed part before a merge", parts)
	}
	view := commitBatch(t, index, "batch-a", 1)
	if view.Generation != 2 || view.Parts != 1 || view.Weight != 3 || view.Version != 1 {
		t.Fatalf("batch after merge = %+v, want one part of weight 3 in generation 2 at version 1", view)
	}
	parts := index.Parts("batch-a")
	if len(parts) != 1 || parts[0].Mesh != "rock" || parts[0].Generation != 2 {
		t.Fatalf("Parts() = %+v, want the sealed rock part of generation 2", parts)
	}
}

func TestCommitSealsPartsAndAdvancesVersion(t *testing.T) {
	index := newTestIndex()
	openBatch(t, index, "batch-a", 1)
	attachPart(t, index, "batch-a", "rock", 2)
	attachPart(t, index, "batch-a", "sand", 3)
	view := commitBatch(t, index, "batch-a", 1)
	if view.Generation != 2 || view.Parts != 2 || view.Weight != 5 || view.Version != 1 {
		t.Fatalf("batch after merge = %+v, want two parts of weight 5 in generation 2 at version 1", view)
	}
	if got := index.Weight("batch-a"); got != 5 {
		t.Fatalf("Weight() = %d, want 5", got)
	}
	if got := index.Version("batch-a"); got != 1 {
		t.Fatalf("Version() = %d, want 1", got)
	}
	parts := index.Parts("batch-a")
	if len(parts) != 2 || parts[0].Mesh != "rock" || parts[1].Mesh != "sand" ||
		parts[0].Weight != 2 || parts[1].Weight != 3 || parts[0].Generation != 2 || parts[1].Generation != 2 {
		t.Fatalf("Parts() = %+v, want rock then sand sealed in generation 2", parts)
	}
	if stats := index.Stats(); stats.Merges != 1 || stats.Parts != 2 || stats.Weight != 5 {
		t.Fatalf("stats = %+v, want one merge with two parts of weight 5", stats)
	}
	again := commitBatch(t, index, "batch-a", 2)
	if again.Generation != 2 || again.Version != 1 || again.Parts != 2 {
		t.Fatalf("batch after an empty merge = %+v, want the generation and version to stand still", again)
	}
}

func TestRollbackDropsStagedParts(t *testing.T) {
	index := newTestIndex()
	openBatch(t, index, "batch-a", 1)
	attachPart(t, index, "batch-a", "rock", 2)
	commitBatch(t, index, "batch-a", 1)
	attachPart(t, index, "batch-a", "sand", 3)
	view, err := index.Rollback("batch-a")
	if err != nil {
		t.Fatalf("Rollback failed: %v", err)
	}
	if view.Generation != 2 || view.Parts != 1 || view.Weight != 2 || view.Version != 1 {
		t.Fatalf("batch after rollback = %+v, want one part of weight 2 in generation 2 at version 1", view)
	}
	if parts := index.Parts("batch-a"); len(parts) != 1 || parts[0].Mesh != "rock" {
		t.Fatalf("Parts() = %+v, want only the sealed rock part", parts)
	}
	again := commitBatch(t, index, "batch-a", 2)
	if again.Generation != 2 || again.Version != 1 {
		t.Fatalf("batch after the rollback and an empty merge = %+v, want generation 2 at version 1", again)
	}
	if stats := index.Stats(); stats.RolledBack != 1 || stats.Merges != 1 {
		t.Fatalf("stats = %+v, want one merge and one rollback", stats)
	}
}

// Rejections.

func TestOpenRejectsDuplicateStaleAndInvalid(t *testing.T) {
	index := newTestIndex()
	if _, err := index.Open("", 1); !errors.Is(err, impl.ErrInvalidArgument) {
		t.Fatalf("empty identifier error = %v, want ErrInvalidArgument", err)
	}
	if _, err := index.Open("batch-a", 0); !errors.Is(err, impl.ErrInvalidArgument) {
		t.Fatalf("zero generation error = %v, want ErrInvalidArgument", err)
	}
	openBatch(t, index, "batch-a", 1)
	if _, err := index.Open("batch-a", 1); !errors.Is(err, impl.ErrBatchExists) {
		t.Fatalf("duplicate generation error = %v, want ErrBatchExists", err)
	}
	next := openBatch(t, index, "batch-a", 2)
	if next.Generation != 2 || next.Parts != 0 {
		t.Fatalf("next generation = %+v, want a clean generation 2", next)
	}
	if _, err := index.Open("batch-a", 1); !errors.Is(err, impl.ErrStaleGeneration) {
		t.Fatalf("stale generation error = %v, want ErrStaleGeneration", err)
	}
	if _, err := index.Retire("batch-a"); err != nil {
		t.Fatalf("Retire failed: %v", err)
	}
	if _, err := index.Open("batch-a", 3); !errors.Is(err, impl.ErrBatchExists) {
		t.Fatalf("reopen retired identifier error = %v, want ErrBatchExists", err)
	}
}

func TestAttachRejectsDuplicatePartAndBadWeight(t *testing.T) {
	index := newTestIndex()
	openBatch(t, index, "batch-a", 1)
	attachPart(t, index, "batch-a", "rock", 2)
	if _, err := index.Attach("batch-a", "rock", 3); !errors.Is(err, impl.ErrPartExists) {
		t.Fatalf("duplicate staged part error = %v, want ErrPartExists", err)
	}
	for _, weight := range []int{0, -1} {
		if _, err := index.Attach("batch-a", "sand", weight); !errors.Is(err, impl.ErrInvalidArgument) {
			t.Fatalf("weight %d error = %v, want ErrInvalidArgument", weight, err)
		}
	}
	if _, err := index.Attach("batch-a", "sand", 17); !errors.Is(err, impl.ErrPartWeight) {
		t.Fatalf("oversize part error = %v, want ErrPartWeight", err)
	}
	if _, err := index.Attach("batch-missing", "sand", 1); !errors.Is(err, impl.ErrBatchNotFound) {
		t.Fatalf("unknown batch error = %v, want ErrBatchNotFound", err)
	}
	commitBatch(t, index, "batch-a", 1)
	attachPart(t, index, "batch-a", "rock", 4)
	if got := index.Weight("batch-a"); got != 2 {
		t.Fatalf("Weight() before the next merge = %d, want the sealed weight 2", got)
	}
}

func TestCommitRejectsRetiredBatch(t *testing.T) {
	index := newTestIndex()
	openBatch(t, index, "batch-a", 1)
	if _, err := index.Retire("batch-a"); err != nil {
		t.Fatalf("Retire failed: %v", err)
	}
	if _, err := index.Commit("batch-a", 1); !errors.Is(err, impl.ErrBatchRetired) {
		t.Fatalf("commit after retire error = %v, want ErrBatchRetired", err)
	}
	if _, err := index.Attach("batch-a", "sand", 1); !errors.Is(err, impl.ErrBatchRetired) {
		t.Fatalf("attach after retire error = %v, want ErrBatchRetired", err)
	}
	if _, err := index.Rollback("batch-a"); !errors.Is(err, impl.ErrBatchRetired) {
		t.Fatalf("rollback after retire error = %v, want ErrBatchRetired", err)
	}
	if view, ok := index.Batch("batch-a"); !ok || !view.Retired {
		t.Fatalf("Batch() = %+v/%v, want a retired batch", view, ok)
	}
	if tombstones := index.Tombstones(); len(tombstones) != 1 || tombstones[0].Batch != "batch-a" {
		t.Fatalf("Tombstones() = %+v, want one batch-a record", tombstones)
	}
}

func TestCommitRejectsStaleGeneration(t *testing.T) {
	index := newTestIndex()
	openBatch(t, index, "batch-a", 1)
	attachPart(t, index, "batch-a", "rock", 2)
	commitBatch(t, index, "batch-a", 1)
	if _, err := index.Commit("batch-a", 1); !errors.Is(err, impl.ErrStaleGeneration) {
		t.Fatalf("stale generation merge error = %v, want ErrStaleGeneration", err)
	}
	if _, err := index.Commit("batch-a", 3); !errors.Is(err, impl.ErrStaleGeneration) {
		t.Fatalf("future generation merge error = %v, want ErrStaleGeneration", err)
	}
	if _, err := index.Commit("batch-missing", 1); !errors.Is(err, impl.ErrBatchNotFound) {
		t.Fatalf("unknown batch error = %v, want ErrBatchNotFound", err)
	}
	if view, ok := index.Batch("batch-a"); !ok || view.Generation != 2 || view.Version != 1 || view.Parts != 1 {
		t.Fatalf("Batch() = %+v/%v, want the rejected merges to leave the batch unchanged", view, ok)
	}
}

// Quotas.

func TestBatchAndPartQuotaRejectsExtra(t *testing.T) {
	limits := testLimits()
	limits.MaxBatches = 2
	limits.MaxPartsPerBatch = 2
	index := impl.NewMeshBatchIndex(limits)
	openBatch(t, index, "batch-a", 1)
	openBatch(t, index, "batch-b", 1)
	if _, err := index.Open("batch-c", 1); !errors.Is(err, impl.ErrBatchCap) {
		t.Fatalf("batch over capacity error = %v, want ErrBatchCap", err)
	}
	attachPart(t, index, "batch-a", "rock", 1)
	attachPart(t, index, "batch-a", "sand", 1)
	if _, err := index.Attach("batch-a", "grass", 1); !errors.Is(err, impl.ErrPartCap) {
		t.Fatalf("part over capacity error = %v, want ErrPartCap", err)
	}
	if got := len(index.BatchIDs()); got != 2 {
		t.Fatalf("len(BatchIDs()) = %d, want 2", got)
	}
	if _, err := index.Retire("batch-a"); !errors.Is(err, impl.ErrPartBusy) {
		t.Fatalf("retire with staged parts error = %v, want ErrPartBusy", err)
	}
	if _, err := index.Rollback("batch-a"); err != nil {
		t.Fatalf("Rollback failed: %v", err)
	}
	if _, err := index.Retire("batch-a"); err != nil {
		t.Fatalf("Retire failed: %v", err)
	}
	openBatch(t, index, "batch-d", 1)
	if got := len(index.BatchIDs()); got != 2 {
		t.Fatalf("len(BatchIDs()) = %d, want 2 active batches after a retirement", got)
	}
}

func TestWeightQuotaRejectsExtraPart(t *testing.T) {
	limits := testLimits()
	limits.MaxWeightPerBatch = 10
	index := impl.NewMeshBatchIndex(limits)
	openBatch(t, index, "batch-a", 1)
	attachPart(t, index, "batch-a", "rock", 6)
	if _, err := index.Attach("batch-a", "sand", 6); !errors.Is(err, impl.ErrWeightCap) {
		t.Fatalf("weight over capacity error = %v, want ErrWeightCap", err)
	}
	if got := index.Weight("batch-a"); got != 0 {
		t.Fatalf("Weight() = %d, want the rejected staged part to leave the sealed weight alone", got)
	}
	attachPart(t, index, "batch-a", "sand", 4)
	if view := commitBatch(t, index, "batch-a", 1); view.Weight != 10 || view.Parts != 2 {
		t.Fatalf("batch after merge = %+v, want two parts of weight 10", view)
	}
	if _, err := index.Attach("batch-a", "grass", 1); !errors.Is(err, impl.ErrWeightCap) {
		t.Fatalf("weight over capacity after a merge error = %v, want ErrWeightCap", err)
	}
}

// Generation and tombstones.

func TestSupersededGenerationLeavesTombstone(t *testing.T) {
	index := newTestIndex()
	openBatch(t, index, "batch-a", 1)
	attachPart(t, index, "batch-a", "rock", 2)
	attachPart(t, index, "batch-a", "sand", 3)
	commitBatch(t, index, "batch-a", 1)
	if _, ok := index.Tombstone("batch-a", 1); ok {
		t.Fatalf("Tombstone() reports the empty initial generation")
	}
	attachPart(t, index, "batch-a", "grass", 4)
	commitBatch(t, index, "batch-a", 2)
	tombstone, ok := index.Tombstone("batch-a", 2)
	if !ok || tombstone.Parts != 2 || tombstone.Weight != 5 || tombstone.Version != 1 {
		t.Fatalf("Tombstone() = %+v/%v, want generation 2 with two parts of weight 5 at version 1", tombstone, ok)
	}
	if got := len(index.Tombstones()); got != 1 {
		t.Fatalf("len(Tombstones()) = %d, want 1", got)
	}
	if got := index.Generation("batch-a"); got != 3 {
		t.Fatalf("Generation() = %d, want 3", got)
	}
	if got := index.Version("batch-a"); got != 2 {
		t.Fatalf("Version() = %d, want 2", got)
	}
	if _, err := index.Retire("batch-a"); err != nil {
		t.Fatalf("Retire failed: %v", err)
	}
	final, ok := index.Tombstone("batch-a", 3)
	if !ok || final.Parts != 1 || final.Weight != 4 || final.Version != 2 {
		t.Fatalf("Tombstone() = %+v/%v, want generation 3 with one part of weight 4 at version 2", final, ok)
	}
	if got := len(index.Tombstones()); got != 2 {
		t.Fatalf("len(Tombstones()) = %d, want 2", got)
	}
}

func TestRetireTombstonesBatchAndPrunes(t *testing.T) {
	index := newTestIndex()
	openBatch(t, index, "batch-a", 1)
	attachPart(t, index, "batch-a", "rock", 2)
	if _, err := index.Retire("batch-a"); !errors.Is(err, impl.ErrPartBusy) {
		t.Fatalf("retire with a staged part error = %v, want ErrPartBusy", err)
	}
	if _, err := index.Rollback("batch-a"); err != nil {
		t.Fatalf("Rollback failed: %v", err)
	}
	if _, err := index.Retire("batch-a"); err != nil {
		t.Fatalf("Retire failed: %v", err)
	}
	if !index.Retired("batch-a") {
		t.Fatalf("Retired() = false, want true")
	}
	if view, ok := index.Batch("batch-a"); !ok || !view.Retired || view.Parts != 0 || view.Weight != 0 {
		t.Fatalf("Batch() = %+v/%v, want a clean retired batch", view, ok)
	}
	tombstone, ok := index.Tombstone("batch-a", 1)
	if !ok || tombstone.Parts != 0 || tombstone.Weight != 0 || tombstone.Version != 0 {
		t.Fatalf("Tombstone() = %+v/%v, want an empty generation 1 record", tombstone, ok)
	}
	for _, id := range []string{"batch-b", "batch-c"} {
		openBatch(t, index, id, 1)
		if _, err := index.Retire(id); err != nil {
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
	if _, ok := index.Tombstone("batch-a", 1); ok {
		t.Fatalf("Tombstone() still reports the pruned batch")
	}
	if got := index.PruneTombstones(0); got != 2 {
		t.Fatalf("PruneTombstones(0) = %d, want 2", got)
	}
	if got := len(index.Tombstones()); got != 0 {
		t.Fatalf("len(Tombstones()) = %d, want 0", got)
	}
}

// Export and load.

func TestExportLoadRoundTripRestoresBatches(t *testing.T) {
	index := newTestIndex()
	openBatch(t, index, "batch-a", 1)
	attachPart(t, index, "batch-a", "rock", 2)
	attachPart(t, index, "batch-a", "sand", 3)
	commitBatch(t, index, "batch-a", 1)
	attachPart(t, index, "batch-a", "grass", 1)
	commitBatch(t, index, "batch-a", 2)
	openBatch(t, index, "batch-b", 1)
	attachPart(t, index, "batch-b", "water", 1)
	commitBatch(t, index, "batch-b", 1)
	if _, err := index.Retire("batch-b"); err != nil {
		t.Fatalf("Retire failed: %v", err)
	}
	snapshot, err := index.ExportLedger()
	if err != nil {
		t.Fatalf("ExportLedger failed: %v", err)
	}
	if got := index.CachedBytes(); got <= 0 {
		t.Fatalf("CachedBytes() = %d, want a positive byte count", got)
	}
	restored := impl.NewMeshBatchIndex(testLimits())
	if err := restored.LoadLedger(snapshot); err != nil {
		t.Fatalf("LoadLedger failed: %v", err)
	}
	if got := restored.Limits(); got != testLimits() {
		t.Fatalf("restored Limits() = %+v, want %+v", got, testLimits())
	}
	if got := restored.Generation("batch-a"); got != 3 {
		t.Fatalf("restored Generation() = %d, want 3", got)
	}
	if got := restored.Version("batch-a"); got != 2 {
		t.Fatalf("restored Version() = %d, want 2", got)
	}
	parts := restored.Parts("batch-a")
	if len(parts) != 1 || parts[0].Mesh != "grass" || parts[0].Weight != 1 {
		t.Fatalf("restored Parts() = %+v, want the grass part of weight 1", parts)
	}
	if got := restored.Weight("batch-a"); got != 1 {
		t.Fatalf("restored Weight() = %d, want 1", got)
	}
	if got := len(restored.Tombstones()); got != 2 {
		t.Fatalf("restored Tombstones() = %d, want 2", got)
	}
	if stats := restored.Stats(); stats.Batches != 1 || stats.Parts != 1 || stats.Tombstones != 2 {
		t.Fatalf("restored stats = %+v, want one active batch, one part and two tombstones", stats)
	}
	attachPart(t, restored, "batch-a", "snow", 2)
	view := commitBatch(t, restored, "batch-a", 3)
	if view.Generation != 4 || view.Parts != 1 || view.Weight != 2 || view.Version != 3 {
		t.Fatalf("batch after restore merge = %+v, want the snow part of weight 2 in generation 4 at version 3", view)
	}
	if _, ok := restored.Tombstone("batch-a", 3); !ok {
		t.Fatalf("Tombstone() missing the superseded generation 3 record")
	}
}

func TestLoadRejectsMalformedAndKeepsState(t *testing.T) {
	index := newTestIndex()
	openBatch(t, index, "batch-a", 1)
	attachPart(t, index, "batch-a", "rock", 2)
	commitBatch(t, index, "batch-a", 1)
	if err := index.LoadLedger(impl.BatchSnapshot{}); !errors.Is(err, impl.ErrBadSnapshot) {
		t.Fatalf("empty snapshot error = %v, want ErrBadSnapshot", err)
	}
	if got := index.Generation("batch-a"); got != 2 {
		t.Fatalf("Generation() after rejected load = %d, want 2", got)
	}
	if parts := index.Parts("batch-a"); len(parts) != 1 || parts[0].Mesh != "rock" {
		t.Fatalf("Parts() after rejected load = %+v, want the rock part", parts)
	}
	if got := len(index.BatchIDs()); got != 1 {
		t.Fatalf("len(BatchIDs()) after rejected load = %d, want 1", got)
	}
	if got := index.Version("batch-a"); got != 1 {
		t.Fatalf("Version() after rejected load = %d, want 1", got)
	}
}

// Concurrency.

func TestConcurrentDistinctBatchesCommitIndependently(t *testing.T) {
	index := newTestIndex()
	const workers = 8
	var wg sync.WaitGroup
	errs := make([]error, workers)
	wg.Add(workers)
	for i := 0; i < workers; i++ {
		go func(i int) {
			defer wg.Done()
			id := batchID(i)
			if _, err := index.Open(id, 1); err != nil {
				errs[i] = err
				return
			}
			if _, err := index.Attach(id, "rock", 1); err != nil {
				errs[i] = err
				return
			}
			_, errs[i] = index.Commit(id, 1)
		}(i)
	}
	wg.Wait()
	for i, err := range errs {
		if err != nil {
			t.Fatalf("batch %d failed: %v", i, err)
		}
	}
	if stats := index.Stats(); stats.Merges != workers || stats.Parts != workers || stats.Weight != workers {
		t.Fatalf("stats = %+v, want %d merges with %d parts of weight %d", stats, workers, workers, workers)
	}
	if got := len(index.Tombstones()); got != 0 {
		t.Fatalf("len(Tombstones()) = %d, want 0 before any supersede", got)
	}
	for i := 0; i < workers; i++ {
		view, ok := index.Batch(batchID(i))
		if !ok || view.Generation != 2 || view.Parts != 1 || view.Weight != 1 || view.Version != 1 {
			t.Fatalf("batch %s = %+v/%v, want one part of weight 1 in generation 2 at version 1", batchID(i), view, ok)
		}
	}
}

func batchID(i int) string {
	return "batch-" + string(rune('a'+i))
}
