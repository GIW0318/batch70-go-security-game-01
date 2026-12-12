package task

import (
	"errors"
	"sync"
	"testing"

	impl "gsb/batch70-go-infra-tier-migration-ledger"
)

func testMigrationLimits() impl.MigrationLimits {
	return impl.MigrationLimits{
		MaxTiers:          6,
		MaxObjectsPerTier: 4,
		MaxBytesPerTier:   1000,
		MaxMovesPerObject: 4,
		MaxTombstones:     4,
	}
}

func newTestLedger() *impl.TierMigrationLedger {
	return impl.NewTierMigrationLedger(testMigrationLimits())
}

func openTier(t *testing.T, ledger *impl.TierMigrationLedger, id string, generation uint64, capacity int) impl.TierView {
	t.Helper()
	view, err := ledger.Open(id, generation, capacity)
	if err != nil {
		t.Fatalf("Open(%q, %d, %d) failed: %v", id, generation, capacity, err)
	}
	return view
}

func attachObject(t *testing.T, ledger *impl.TierMigrationLedger, id, tier string, bytes int) impl.ObjectView {
	t.Helper()
	view, err := ledger.Attach(id, tier, bytes)
	if err != nil {
		t.Fatalf("Attach(%q, %q, %d) failed: %v", id, tier, bytes, err)
	}
	return view
}

func migrateObject(t *testing.T, ledger *impl.TierMigrationLedger, id, tier string, seq uint64) impl.MigrationView {
	t.Helper()
	view, err := ledger.Commit(id, tier, seq)
	if err != nil {
		t.Fatalf("Commit(%q, %q, %d) failed: %v", id, tier, seq, err)
	}
	return view
}

func hasID(ids []string, want string) bool {
	for _, id := range ids {
		if id == want {
			return true
		}
	}
	return false
}

// Construction and limits.

func TestNewLedgerStartsEmptyAndOpensTier(t *testing.T) {
	ledger := newTestLedger()
	if got := len(ledger.TierIDs()); got != 0 {
		t.Fatalf("len(TierIDs()) = %d, want 0", got)
	}
	if _, ok := ledger.Object("obj-a"); ok {
		t.Fatalf("Object(obj-a) reported an unregistered object")
	}
	view := openTier(t, ledger, "hot", 1, 1000)
	if view.ID != "hot" || view.Generation != 1 || view.Capacity != 1000 || view.Bytes != 0 || view.Objects != 0 {
		t.Fatalf("tier view = %+v, want generation 1 with a capacity of 1000", view)
	}
	if got := ledger.Remaining("hot"); got != 1000 {
		t.Fatalf("Remaining() = %d, want 1000", got)
	}
	if stats := ledger.Stats(); stats.Tiers != 1 || stats.Objects != 0 || stats.Bytes != 0 {
		t.Fatalf("stats = %+v, want one tier without objects", stats)
	}
}

func TestApplyLimitsReplacesAndReportsLimits(t *testing.T) {
	ledger := newTestLedger()
	limits := impl.MigrationLimits{
		MaxTiers:          3,
		MaxObjectsPerTier: 2,
		MaxBytesPerTier:   100,
		MaxMovesPerObject: 2,
		MaxTombstones:     2,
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
	openTier(t, ledger, "hot", 1, 64)
	if got := ledger.Remaining("hot"); got != 64 {
		t.Fatalf("Remaining() = %d, want 64", got)
	}
	if got := ledger.Limits(); got != limits {
		t.Fatalf("Limits() after open = %+v, want the accepted bounds", got)
	}
}

func TestApplyLimitsRejectsInvalidAndKeepsOld(t *testing.T) {
	ledger := newTestLedger()
	cases := []impl.MigrationLimits{
		{MaxTiers: 0, MaxObjectsPerTier: 4, MaxBytesPerTier: 1000, MaxMovesPerObject: 4, MaxTombstones: 4},
		{MaxTiers: 6, MaxObjectsPerTier: 0, MaxBytesPerTier: 1000, MaxMovesPerObject: 4, MaxTombstones: 4},
		{MaxTiers: 6, MaxObjectsPerTier: 4, MaxBytesPerTier: 0, MaxMovesPerObject: 4, MaxTombstones: 4},
		{MaxTiers: 6, MaxObjectsPerTier: 4, MaxBytesPerTier: 1000, MaxMovesPerObject: 0, MaxTombstones: 4},
		{MaxTiers: 6, MaxObjectsPerTier: 4, MaxBytesPerTier: 1000, MaxMovesPerObject: 4, MaxTombstones: 0},
	}
	for i, invalid := range cases {
		if _, err := ledger.ApplyLimits(invalid); !errors.Is(err, impl.ErrInvalidArgument) {
			t.Fatalf("case %d: ApplyLimits error = %v, want ErrInvalidArgument", i, err)
		}
	}
	if got := ledger.Limits(); got != testMigrationLimits() {
		t.Fatalf("Limits() = %+v, want the original bounds", got)
	}
}

// Main lifecycle.

func TestAttachRegistersObjectInTier(t *testing.T) {
	ledger := newTestLedger()
	openTier(t, ledger, "hot", 1, 1000)
	view := attachObject(t, ledger, "obj-a", "hot", 200)
	if view.ID != "obj-a" || view.Tier != "hot" || view.Bytes != 200 || view.Moves != 0 || view.Retired {
		t.Fatalf("object view = %+v, want 200 bytes in the hot tier", view)
	}
	if stored, ok := ledger.Object("obj-a"); !ok || stored.Tier != "hot" || stored.Bytes != 200 {
		t.Fatalf("Object() = %+v/%v, want the registered object", stored, ok)
	}
	if ids := ledger.ObjectIDs("hot"); len(ids) != 1 || ids[0] != "obj-a" {
		t.Fatalf("ObjectIDs(hot) = %+v, want [obj-a]", ids)
	}
	if got := ledger.Remaining("hot"); got != 800 {
		t.Fatalf("Remaining() = %d, want 800", got)
	}
	if tier, ok := ledger.Tier("hot"); !ok || tier.Bytes != 200 || tier.Objects != 1 {
		t.Fatalf("Tier() = %+v/%v, want 200 bytes over one object", tier, ok)
	}
	if stats := ledger.Stats(); stats.Objects != 1 || stats.Bytes != 200 || stats.Moves != 0 {
		t.Fatalf("stats = %+v, want one object holding 200 bytes", stats)
	}
}

func TestCommitMovesObjectBetweenTiers(t *testing.T) {
	ledger := newTestLedger()
	openTier(t, ledger, "hot", 1, 1000)
	openTier(t, ledger, "cold", 1, 1000)
	attachObject(t, ledger, "obj-a", "hot", 200)
	migration := migrateObject(t, ledger, "obj-a", "cold", 1)
	if migration.Object != "obj-a" || migration.Seq != 1 || migration.From != "hot" || migration.To != "cold" || migration.Bytes != 200 || migration.Rolled {
		t.Fatalf("migration = %+v, want obj-a moving from hot to cold", migration)
	}
	if stored, ok := ledger.Object("obj-a"); !ok || stored.Tier != "cold" || stored.Moves != 1 {
		t.Fatalf("Object() = %+v/%v, want the object in the cold tier after one move", stored, ok)
	}
	if hot, ok := ledger.Tier("hot"); !ok || hot.Bytes != 0 || hot.Objects != 0 {
		t.Fatalf("Tier(hot) = %+v/%v, want it emptied", hot, ok)
	}
	if cold, ok := ledger.Tier("cold"); !ok || cold.Bytes != 200 || cold.Objects != 1 {
		t.Fatalf("Tier(cold) = %+v/%v, want 200 bytes over one object", cold, ok)
	}
	if got := ledger.Remaining("hot"); got != 1000 {
		t.Fatalf("Remaining(hot) = %d, want 1000", got)
	}
	if got := ledger.Remaining("cold"); got != 800 {
		t.Fatalf("Remaining(cold) = %d, want 800", got)
	}
	if got := ledger.MigrationCount("obj-a"); got != 1 {
		t.Fatalf("MigrationCount() = %d, want 1", got)
	}
	if stored, ok := ledger.Migration("obj-a", 1); !ok || stored.To != "cold" {
		t.Fatalf("Migration() = %+v/%v, want the cold move", stored, ok)
	}
	if migrations := ledger.Migrations("obj-a"); len(migrations) != 1 || migrations[0].Seq != 1 {
		t.Fatalf("Migrations() = %+v, want the first record", migrations)
	}
	if stats := ledger.Stats(); stats.Moves != 1 || stats.Bytes != 200 {
		t.Fatalf("stats = %+v, want one move holding 200 bytes", stats)
	}
}

func TestRollbackReturnsObjectToPreviousTier(t *testing.T) {
	ledger := newTestLedger()
	openTier(t, ledger, "hot", 1, 1000)
	openTier(t, ledger, "cold", 1, 1000)
	attachObject(t, ledger, "obj-a", "hot", 200)
	migrateObject(t, ledger, "obj-a", "cold", 1)
	if err := ledger.Rollback("obj-a", 1); err != nil {
		t.Fatalf("Rollback failed: %v", err)
	}
	if stored, ok := ledger.Object("obj-a"); !ok || stored.Tier != "hot" || stored.Moves != 1 {
		t.Fatalf("Object() = %+v/%v, want the object back in the hot tier", stored, ok)
	}
	if hot, ok := ledger.Tier("hot"); !ok || hot.Bytes != 200 {
		t.Fatalf("Tier(hot) = %+v/%v, want its bytes restored", hot, ok)
	}
	if cold, ok := ledger.Tier("cold"); !ok || cold.Bytes != 0 || cold.Objects != 0 {
		t.Fatalf("Tier(cold) = %+v/%v, want it emptied again", cold, ok)
	}
	if migration, ok := ledger.Migration("obj-a", 1); !ok || !migration.Rolled {
		t.Fatalf("Migration() = %+v/%v, want the record marked as rolled back", migration, ok)
	}
	if err := ledger.Rollback("obj-a", 1); !errors.Is(err, impl.ErrMigrationRolled) {
		t.Fatalf("repeated rollback error = %v, want ErrMigrationRolled", err)
	}
	migrateObject(t, ledger, "obj-a", "cold", 2)
	if err := ledger.Rollback("obj-a", 1); !errors.Is(err, impl.ErrStaleMigration) {
		t.Fatalf("rollback of an older record error = %v, want ErrStaleMigration", err)
	}
	if got := ledger.MigrationCount("obj-a"); got != 2 {
		t.Fatalf("MigrationCount() = %d, want 2", got)
	}
	if stats := ledger.Stats(); stats.RolledBack != 1 || stats.Moves != 2 {
		t.Fatalf("stats = %+v, want one rollback after two moves", stats)
	}
}

func TestObjectIndexTracksTierMembership(t *testing.T) {
	ledger := newTestLedger()
	openTier(t, ledger, "hot", 1, 1000)
	openTier(t, ledger, "cold", 1, 1000)
	attachObject(t, ledger, "obj-a", "hot", 100)
	attachObject(t, ledger, "obj-b", "hot", 50)
	attachObject(t, ledger, "obj-c", "cold", 30)
	if ids := ledger.ObjectIDs("hot"); len(ids) != 2 || !hasID(ids, "obj-a") || !hasID(ids, "obj-b") {
		t.Fatalf("ObjectIDs(hot) = %+v, want obj-a and obj-b", ids)
	}
	migrateObject(t, ledger, "obj-a", "cold", 1)
	if ids := ledger.ObjectIDs("hot"); len(ids) != 1 || ids[0] != "obj-b" {
		t.Fatalf("ObjectIDs(hot) = %+v, want [obj-b]", ids)
	}
	if ids := ledger.ObjectIDs("cold"); len(ids) != 2 || !hasID(ids, "obj-a") || !hasID(ids, "obj-c") {
		t.Fatalf("ObjectIDs(cold) = %+v, want obj-a and obj-c", ids)
	}
	if stored, ok := ledger.Object("obj-a"); !ok || stored.Tier != "cold" {
		t.Fatalf("Object() = %+v/%v, want obj-a in the cold tier", stored, ok)
	}
}

// Rejections.

func TestOpenRejectsDuplicateStaleGeneration(t *testing.T) {
	ledger := newTestLedger()
	openTier(t, ledger, "hot", 1, 100)
	if _, err := ledger.Open("hot", 1, 100); !errors.Is(err, impl.ErrTierExists) {
		t.Fatalf("duplicate tier error = %v, want ErrTierExists", err)
	}
	if _, err := ledger.Open("warm", 0, 100); !errors.Is(err, impl.ErrInvalidArgument) {
		t.Fatalf("zero generation error = %v, want ErrInvalidArgument", err)
	}
	next := openTier(t, ledger, "hot", 2, 200)
	if next.Generation != 2 || next.Capacity != 200 || next.Objects != 0 {
		t.Fatalf("next generation = %+v, want generation 2 with a capacity of 200", next)
	}
	if _, err := ledger.Open("hot", 1, 100); !errors.Is(err, impl.ErrStaleGeneration) {
		t.Fatalf("stale generation error = %v, want ErrStaleGeneration", err)
	}
	attachObject(t, ledger, "obj-a", "hot", 10)
	if _, err := ledger.Open("hot", 3, 300); !errors.Is(err, impl.ErrTierBusy) {
		t.Fatalf("re-provision with an object error = %v, want ErrTierBusy", err)
	}
}

func TestAttachRejectsDuplicateUnknownAndZeroBytes(t *testing.T) {
	ledger := newTestLedger()
	openTier(t, ledger, "hot", 1, 1000)
	if _, err := ledger.Attach("obj-a", "warm", 10); !errors.Is(err, impl.ErrTierNotFound) {
		t.Fatalf("unknown tier error = %v, want ErrTierNotFound", err)
	}
	if _, err := ledger.Attach("obj-a", "hot", 0); !errors.Is(err, impl.ErrInvalidArgument) {
		t.Fatalf("zero bytes error = %v, want ErrInvalidArgument", err)
	}
	if _, err := ledger.Attach("obj-a", "hot", -5); !errors.Is(err, impl.ErrInvalidArgument) {
		t.Fatalf("negative bytes error = %v, want ErrInvalidArgument", err)
	}
	attachObject(t, ledger, "obj-a", "hot", 10)
	if _, err := ledger.Attach("obj-a", "hot", 10); !errors.Is(err, impl.ErrObjectExists) {
		t.Fatalf("duplicate object error = %v, want ErrObjectExists", err)
	}
	if _, err := ledger.Attach("obj-b", "hot", 995); !errors.Is(err, impl.ErrTierQuota) {
		t.Fatalf("tier byte error = %v, want ErrTierQuota", err)
	}
	if _, err := ledger.Attach("obj-c", "hot", 2000); !errors.Is(err, impl.ErrTierQuota) {
		t.Fatalf("oversize object error = %v, want ErrTierQuota", err)
	}
	if ids := ledger.ObjectIDs("hot"); len(ids) != 1 || ids[0] != "obj-a" {
		t.Fatalf("ObjectIDs(hot) = %+v, want [obj-a]", ids)
	}
	if tier, ok := ledger.Tier("hot"); !ok || tier.Bytes != 10 || tier.Objects != 1 {
		t.Fatalf("Tier() = %+v/%v, want ten bytes over one object", tier, ok)
	}
}

func TestCommitRejectsUnknownSameTierAndStaleSeq(t *testing.T) {
	ledger := newTestLedger()
	openTier(t, ledger, "hot", 1, 1000)
	openTier(t, ledger, "cold", 1, 1000)
	attachObject(t, ledger, "obj-a", "hot", 100)
	if _, err := ledger.Commit("obj-missing", "cold", 1); !errors.Is(err, impl.ErrObjectNotFound) {
		t.Fatalf("unknown object error = %v, want ErrObjectNotFound", err)
	}
	if _, err := ledger.Commit("obj-a", "warm", 1); !errors.Is(err, impl.ErrTierNotFound) {
		t.Fatalf("unknown tier error = %v, want ErrTierNotFound", err)
	}
	if _, err := ledger.Commit("obj-a", "hot", 1); !errors.Is(err, impl.ErrSameTier) {
		t.Fatalf("same tier error = %v, want ErrSameTier", err)
	}
	if _, err := ledger.Commit("obj-a", "cold", 0); !errors.Is(err, impl.ErrInvalidArgument) {
		t.Fatalf("zero sequence error = %v, want ErrInvalidArgument", err)
	}
	migrateObject(t, ledger, "obj-a", "cold", 2)
	if _, err := ledger.Commit("obj-a", "hot", 2); !errors.Is(err, impl.ErrMigrationExists) {
		t.Fatalf("repeated sequence error = %v, want ErrMigrationExists", err)
	}
	if _, err := ledger.Commit("obj-a", "hot", 1); !errors.Is(err, impl.ErrStaleMigration) {
		t.Fatalf("stale sequence error = %v, want ErrStaleMigration", err)
	}
	if stored, ok := ledger.Object("obj-a"); !ok || stored.Tier != "cold" || stored.Moves != 1 {
		t.Fatalf("Object() = %+v/%v, want one move to the cold tier", stored, ok)
	}
	if stats := ledger.Stats(); stats.Moves != 1 || stats.Bytes != 100 {
		t.Fatalf("stats = %+v, want one move holding 100 bytes", stats)
	}
}

// Quotas.

func TestCommitRejectsOverCapacityTier(t *testing.T) {
	capacity := testMigrationLimits()
	capacityLedger := impl.NewTierMigrationLedger(capacity)
	openTier(t, capacityLedger, "hot", 1, 1000)
	openTier(t, capacityLedger, "cold", 1, 100)
	attachObject(t, capacityLedger, "obj-a", "hot", 80)
	attachObject(t, capacityLedger, "obj-b", "hot", 80)
	migrateObject(t, capacityLedger, "obj-a", "cold", 1)
	if _, err := capacityLedger.Commit("obj-b", "cold", 1); !errors.Is(err, impl.ErrTierQuota) {
		t.Fatalf("tier capacity error = %v, want ErrTierQuota", err)
	}
	if stored, ok := capacityLedger.Object("obj-b"); !ok || stored.Tier != "hot" {
		t.Fatalf("Object(obj-b) = %+v/%v, want it left in the hot tier", stored, ok)
	}

	objectLimits := testMigrationLimits()
	objectLimits.MaxObjectsPerTier = 2
	objectLedger := impl.NewTierMigrationLedger(objectLimits)
	openTier(t, objectLedger, "hot", 1, 1000)
	openTier(t, objectLedger, "cold", 1, 1000)
	attachObject(t, objectLedger, "obj-a", "hot", 10)
	attachObject(t, objectLedger, "obj-b", "hot", 10)
	attachObject(t, objectLedger, "obj-c", "cold", 10)
	attachObject(t, objectLedger, "obj-d", "cold", 10)
	if _, err := objectLedger.Commit("obj-a", "cold", 1); !errors.Is(err, impl.ErrObjectCap) {
		t.Fatalf("tier object capacity error = %v, want ErrObjectCap", err)
	}
}

func TestTierQuotaRejectsExtraTier(t *testing.T) {
	limits := testMigrationLimits()
	limits.MaxTiers = 2
	ledger := impl.NewTierMigrationLedger(limits)
	openTier(t, ledger, "hot", 1, 100)
	openTier(t, ledger, "cold", 1, 100)
	if _, err := ledger.Open("warm", 1, 100); !errors.Is(err, impl.ErrTierCap) {
		t.Fatalf("tier over capacity error = %v, want ErrTierCap", err)
	}
	if got := len(ledger.TierIDs()); got != 2 {
		t.Fatalf("len(TierIDs()) = %d, want 2", got)
	}

	moveLimits := testMigrationLimits()
	moveLimits.MaxMovesPerObject = 2
	moveLimits.MaxTiers = 4
	moveLedger := impl.NewTierMigrationLedger(moveLimits)
	openTier(t, moveLedger, "hot", 1, 1000)
	openTier(t, moveLedger, "cold", 1, 1000)
	openTier(t, moveLedger, "warm", 1, 1000)
	attachObject(t, moveLedger, "obj-a", "hot", 10)
	migrateObject(t, moveLedger, "obj-a", "cold", 1)
	migrateObject(t, moveLedger, "obj-a", "warm", 2)
	if _, err := moveLedger.Commit("obj-a", "cold", 3); !errors.Is(err, impl.ErrMoveCap) {
		t.Fatalf("move over capacity error = %v, want ErrMoveCap", err)
	}
	if stored, ok := moveLedger.Object("obj-a"); !ok || stored.Moves != 2 || stored.Tier != "warm" {
		t.Fatalf("Object() = %+v/%v, want two moves ending in the warm tier", stored, ok)
	}
}

// Retirement.

func TestRetireWritesTombstoneAndPrune(t *testing.T) {
	ledger := newTestLedger()
	openTier(t, ledger, "hot", 1, 1000)
	attachObject(t, ledger, "obj-a", "hot", 50)
	if err := ledger.Retire("obj-a"); err != nil {
		t.Fatalf("Retire failed: %v", err)
	}
	tombstone, ok := ledger.Tombstone("obj-a")
	if !ok || tombstone.ID != "obj-a" || tombstone.Tier != "hot" || tombstone.Bytes != 50 || tombstone.Moves != 0 {
		t.Fatalf("Tombstone() = %+v/%v, want the fifty byte hot tier record", tombstone, ok)
	}
	if tier, ok := ledger.Tier("hot"); !ok || tier.Bytes != 0 || tier.Objects != 0 {
		t.Fatalf("Tier() = %+v/%v, want the object released", tier, ok)
	}
	if err := ledger.Retire("obj-a"); !errors.Is(err, impl.ErrObjectRetired) {
		t.Fatalf("repeated retire error = %v, want ErrObjectRetired", err)
	}
	if err := ledger.Retire("obj-missing"); !errors.Is(err, impl.ErrObjectNotFound) {
		t.Fatalf("unknown retire error = %v, want ErrObjectNotFound", err)
	}
	if tombstones := ledger.Tombstones(); len(tombstones) != 1 || tombstones[0] != "obj-a" {
		t.Fatalf("Tombstones() = %+v, want [obj-a]", tombstones)
	}
	if got := ledger.PruneTombstones(0); got != 1 {
		t.Fatalf("PruneTombstones(0) = %d, want 1", got)
	}
	if ledger.Retired("obj-a") {
		t.Fatalf("Retired() = true after the tombstone was pruned")
	}

	limits := testMigrationLimits()
	limits.MaxTombstones = 1
	quota := impl.NewTierMigrationLedger(limits)
	openTier(t, quota, "hot", 1, 1000)
	attachObject(t, quota, "obj-b", "hot", 10)
	attachObject(t, quota, "obj-c", "hot", 10)
	if err := quota.Retire("obj-b"); err != nil {
		t.Fatalf("Retire(b) failed: %v", err)
	}
	if err := quota.Retire("obj-c"); !errors.Is(err, impl.ErrTombstoneCap) {
		t.Fatalf("tombstone over capacity error = %v, want ErrTombstoneCap", err)
	}
	if got := quota.PruneTombstones(0); got != 1 {
		t.Fatalf("PruneTombstones(0) = %d, want 1", got)
	}
	if err := quota.Retire("obj-c"); err != nil {
		t.Fatalf("Retire(c) after pruning failed: %v", err)
	}
}

// Export and load.

func TestExportLoadRoundTripRestoresLedger(t *testing.T) {
	ledger := newTestLedger()
	openTier(t, ledger, "hot", 1, 1000)
	openTier(t, ledger, "cold", 1, 1000)
	attachObject(t, ledger, "obj-a", "hot", 200)
	migrateObject(t, ledger, "obj-a", "cold", 1)
	attachObject(t, ledger, "obj-b", "hot", 100)
	attachObject(t, ledger, "obj-c", "hot", 50)
	if err := ledger.Retire("obj-c"); err != nil {
		t.Fatalf("Retire(c) failed: %v", err)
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
	restored := impl.NewTierMigrationLedger(testMigrationLimits())
	if err := restored.LoadLedger(snapshot); err != nil {
		t.Fatalf("LoadLedger failed: %v", err)
	}
	if got := restored.Limits(); got != testMigrationLimits() {
		t.Fatalf("restored Limits() = %+v, want %+v", got, testMigrationLimits())
	}
	if stored, ok := restored.Object("obj-a"); !ok || stored.Tier != "cold" || stored.Bytes != 200 || stored.Moves != 1 {
		t.Fatalf("restored Object() = %+v/%v, want obj-a in the cold tier after one move", stored, ok)
	}
	if hot, ok := restored.Tier("hot"); !ok || hot.Bytes != 100 || hot.Objects != 1 {
		t.Fatalf("restored Tier(hot) = %+v/%v, want obj-b holding 100 bytes", hot, ok)
	}
	if cold, ok := restored.Tier("cold"); !ok || cold.Bytes != 200 || cold.Objects != 1 {
		t.Fatalf("restored Tier(cold) = %+v/%v, want obj-a holding 200 bytes", cold, ok)
	}
	if got := restored.Remaining("hot"); got != 900 {
		t.Fatalf("restored Remaining(hot) = %d, want 900", got)
	}
	if migration, ok := restored.Migration("obj-a", 1); !ok || migration.From != "hot" || migration.To != "cold" || migration.Bytes != 200 || migration.Rolled {
		t.Fatalf("restored Migration() = %+v/%v, want the hot to cold move", migration, ok)
	}
	if got := restored.MigrationCount("obj-a"); got != 1 {
		t.Fatalf("restored MigrationCount() = %d, want 1", got)
	}
	if tombstones := restored.Tombstones(); len(tombstones) != 1 || tombstones[0] != "obj-c" {
		t.Fatalf("restored Tombstones() = %+v, want [obj-c]", tombstones)
	}
	if stats := restored.Stats(); stats.Moves != 1 || stats.Objects != 2 || stats.Bytes != 300 || stats.Tombstones != 1 {
		t.Fatalf("restored stats = %+v, want one move, two objects, 300 bytes and one tombstone", stats)
	}
	migrateObject(t, restored, "obj-a", "hot", 2)
	if got := restored.Remaining("hot"); got != 700 {
		t.Fatalf("Remaining(hot) after restore and move = %d, want 700", got)
	}
}

func TestLoadLedgerRejectsMalformedAndKeepsState(t *testing.T) {
	ledger := newTestLedger()
	openTier(t, ledger, "hot", 1, 1000)
	attachObject(t, ledger, "obj-a", "hot", 40)
	if err := ledger.LoadLedger(impl.LedgerSnapshot{}); !errors.Is(err, impl.ErrBadSnapshot) {
		t.Fatalf("empty snapshot error = %v, want ErrBadSnapshot", err)
	}
	if stored, ok := ledger.Object("obj-a"); !ok || stored.Bytes != 40 || stored.Tier != "hot" {
		t.Fatalf("Object() after rejected load = %+v/%v, want the original object", stored, ok)
	}
	if tier, ok := ledger.Tier("hot"); !ok || tier.Bytes != 40 {
		t.Fatalf("Tier() after rejected load = %+v/%v, want forty bytes", tier, ok)
	}
	if got := len(ledger.TierIDs()); got != 1 {
		t.Fatalf("len(TierIDs()) after rejected load = %d, want 1", got)
	}
	if stats := ledger.Stats(); stats.Objects != 1 || stats.Bytes != 40 {
		t.Fatalf("stats = %+v, want one object holding 40 bytes", stats)
	}
}

// Concurrency.

func TestConcurrentCommitDifferentObjects(t *testing.T) {
	limits := testMigrationLimits()
	limits.MaxObjectsPerTier = 8
	limits.MaxBytesPerTier = 2000
	ledger := impl.NewTierMigrationLedger(limits)
	openTier(t, ledger, "hot", 1, 2000)
	openTier(t, ledger, "cold", 1, 2000)
	const workers = 8
	for i := 0; i < workers; i++ {
		attachObject(t, ledger, objectID(i), "hot", 50)
	}
	var wg sync.WaitGroup
	errs := make([]error, workers)
	wg.Add(workers)
	for i := 0; i < workers; i++ {
		go func(i int) {
			defer wg.Done()
			_, errs[i] = ledger.Commit(objectID(i), "cold", 1)
		}(i)
	}
	wg.Wait()
	for i, err := range errs {
		if err != nil {
			t.Fatalf("object %d failed: %v", i, err)
		}
	}
	if hot, ok := ledger.Tier("hot"); !ok || hot.Bytes != 0 || hot.Objects != 0 {
		t.Fatalf("Tier(hot) = %+v/%v, want it emptied", hot, ok)
	}
	if cold, ok := ledger.Tier("cold"); !ok || cold.Bytes != workers*50 || cold.Objects != workers {
		t.Fatalf("Tier(cold) = %+v/%v, want %d bytes over %d objects", cold, ok, workers*50, workers)
	}
	for i := 0; i < workers; i++ {
		if stored, ok := ledger.Object(objectID(i)); !ok || stored.Tier != "cold" || stored.Moves != 1 {
			t.Fatalf("Object(%q) = %+v/%v, want one move into the cold tier", objectID(i), stored, ok)
		}
	}
	if stats := ledger.Stats(); stats.Moves != workers || stats.Bytes != workers*50 {
		t.Fatalf("stats = %+v, want %d moves holding %d bytes", stats, workers, workers*50)
	}
}

func objectID(i int) string {
	return "obj-" + string(rune('a'+i))
}
