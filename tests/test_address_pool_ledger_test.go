package task

import (
	"errors"
	"sync"
	"testing"

	impl "gsb/batch70-go-infra-address-pool-tombstone"
)

func testPoolLimits() impl.PoolLimits {
	return impl.PoolLimits{
		MaxPools:            8,
		MaxAddressesPerPool: 64,
		MaxLeasesPerPool:    32,
		MaxReleasesPerPool:  16,
		MaxTombstones:       8,
	}
}

func newTestLedger() *impl.AddressPoolLedger {
	return impl.NewAddressPoolLedger(testPoolLimits())
}

func openPool(t *testing.T, ledger *impl.AddressPoolLedger, id string, generation uint64, capacity int) impl.PoolView {
	t.Helper()
	view, err := ledger.Open(id, generation, capacity)
	if err != nil {
		t.Fatalf("Open(%q, %d, %d) failed: %v", id, generation, capacity, err)
	}
	return view
}

func attachAddress(t *testing.T, ledger *impl.AddressPoolLedger, pool, address string) impl.AddressView {
	t.Helper()
	view, err := ledger.Attach(pool, address)
	if err != nil {
		t.Fatalf("Attach(%q, %q) failed: %v", pool, address, err)
	}
	return view
}

func leaseAddress(t *testing.T, ledger *impl.AddressPoolLedger, pool, address, owner string) impl.AddressView {
	t.Helper()
	view, err := ledger.Commit(pool, address, owner)
	if err != nil {
		t.Fatalf("Commit(%q, %q, %q) failed: %v", pool, address, owner, err)
	}
	return view
}

func releaseAddress(t *testing.T, ledger *impl.AddressPoolLedger, pool, address string) impl.ReleaseView {
	t.Helper()
	view, err := ledger.Rollback(pool, address)
	if err != nil {
		t.Fatalf("Rollback(%q, %q) failed: %v", pool, address, err)
	}
	return view
}

// Construction and limits.

func TestNewLedgerStartsEmptyAndOpensPool(t *testing.T) {
	ledger := newTestLedger()
	if got := len(ledger.PoolIDs()); got != 0 {
		t.Fatalf("len(PoolIDs()) = %d, want 0", got)
	}
	if got := ledger.Remaining("pool-a"); got != 0 {
		t.Fatalf("Remaining() = %d, want 0", got)
	}
	if got := ledger.Leased("pool-a"); got != 0 {
		t.Fatalf("Leased() = %d, want 0", got)
	}
	view := openPool(t, ledger, "pool-a", 1, 40)
	if view.ID != "pool-a" || view.Generation != 1 || view.Capacity != 40 || view.Addresses != 0 || view.Leased != 0 || view.Retired {
		t.Fatalf("pool view = %+v, want generation 1 with an address capacity of 40", view)
	}
	if got := ledger.Remaining("pool-a"); got != 40 {
		t.Fatalf("Remaining() = %d, want 40", got)
	}
	if stats := ledger.Stats(); stats.Pools != 1 || stats.Addresses != 0 || stats.Leased != 0 {
		t.Fatalf("stats = %+v, want one pool without addresses", stats)
	}
}

func TestApplyLimitsReplacesAndRejectsInvalid(t *testing.T) {
	ledger := newTestLedger()
	limits := impl.PoolLimits{
		MaxPools:            3,
		MaxAddressesPerPool: 8,
		MaxLeasesPerPool:    4,
		MaxReleasesPerPool:  2,
		MaxTombstones:       2,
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
	openPool(t, ledger, "pool-a", 1, 8)
	if got := ledger.Remaining("pool-a"); got != 8 {
		t.Fatalf("Remaining() = %d, want 8", got)
	}
	cases := []impl.PoolLimits{
		{MaxPools: 0, MaxAddressesPerPool: 8, MaxLeasesPerPool: 4, MaxReleasesPerPool: 2, MaxTombstones: 2},
		{MaxPools: 3, MaxAddressesPerPool: 0, MaxLeasesPerPool: 4, MaxReleasesPerPool: 2, MaxTombstones: 2},
		{MaxPools: 3, MaxAddressesPerPool: 8, MaxLeasesPerPool: 0, MaxReleasesPerPool: 2, MaxTombstones: 2},
		{MaxPools: 3, MaxAddressesPerPool: 8, MaxLeasesPerPool: 4, MaxReleasesPerPool: 0, MaxTombstones: 2},
		{MaxPools: 3, MaxAddressesPerPool: 8, MaxLeasesPerPool: 4, MaxReleasesPerPool: 2, MaxTombstones: 0},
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

// Main lifecycle.

func TestOpenRegistersPoolCapacity(t *testing.T) {
	ledger := newTestLedger()
	view := openPool(t, ledger, "pool-a", 1, 60)
	if view.ID != "pool-a" || view.Generation != 1 || view.Capacity != 60 || view.Addresses != 0 || view.Leased != 0 || view.Retired {
		t.Fatalf("pool view = %+v, want generation 1 with an address capacity of 60", view)
	}
	if stored, ok := ledger.Pool("pool-a"); !ok || stored.Capacity != 60 || stored.Generation != 1 {
		t.Fatalf("Pool() = %+v/%v, want the registered pool", stored, ok)
	}
	if ids := ledger.PoolIDs(); len(ids) != 1 || ids[0] != "pool-a" {
		t.Fatalf("PoolIDs() = %+v, want [pool-a]", ids)
	}
	if stats := ledger.Stats(); stats.Pools != 1 || stats.Retired != 0 || stats.Released != 0 {
		t.Fatalf("stats = %+v, want one active pool without releases", stats)
	}
}

func TestAttachRegistersAddress(t *testing.T) {
	ledger := newTestLedger()
	openPool(t, ledger, "pool-a", 1, 100)
	view := attachAddress(t, ledger, "pool-a", "10.0.0.7")
	if view.Pool != "pool-a" || view.Address != "10.0.0.7" || view.Owner != "" || view.Generation != 1 || view.Leased {
		t.Fatalf("address = %+v, want a free 10.0.0.7 of generation 1", view)
	}
	if stored, ok := ledger.Address("pool-a", "10.0.0.7"); !ok || stored.Leased {
		t.Fatalf("Address() = %+v/%v, want the registered address", stored, ok)
	}
	if addresses := ledger.Addresses("pool-a"); len(addresses) != 1 || addresses[0].Address != "10.0.0.7" {
		t.Fatalf("Addresses() = %+v, want one 10.0.0.7 entry", addresses)
	}
	if got := ledger.Remaining("pool-a"); got != 99 {
		t.Fatalf("Remaining() = %d, want 99", got)
	}
	if stats := ledger.Stats(); stats.Addresses != 1 || stats.Attached != 1 {
		t.Fatalf("stats = %+v, want one registered address", stats)
	}
}

func TestCommitLeasesAddress(t *testing.T) {
	ledger := newTestLedger()
	openPool(t, ledger, "pool-a", 1, 100)
	attachAddress(t, ledger, "pool-a", "10.0.0.7")
	view := leaseAddress(t, ledger, "pool-a", "10.0.0.7", "tenant-a")
	if view.Owner != "tenant-a" || !view.Leased || view.Generation != 1 {
		t.Fatalf("address = %+v, want a lease of 10.0.0.7 to tenant-a", view)
	}
	if got := ledger.Leased("pool-a"); got != 1 {
		t.Fatalf("Leased() = %d, want 1", got)
	}
	if pool, ok := ledger.Pool("pool-a"); !ok || pool.Leased != 1 || pool.Addresses != 1 {
		t.Fatalf("Pool() = %+v/%v, want one leased address", pool, ok)
	}
	if got := ledger.Remaining("pool-a"); got != 99 {
		t.Fatalf("Remaining() = %d, want the lease to leave registration capacity alone", got)
	}
	if stats := ledger.Stats(); stats.Leased != 1 || stats.Attached != 1 {
		t.Fatalf("stats = %+v, want one leased address", stats)
	}
}

func TestRollbackReleasesAddressAndWritesRecord(t *testing.T) {
	ledger := newTestLedger()
	openPool(t, ledger, "pool-a", 1, 100)
	attachAddress(t, ledger, "pool-a", "10.0.0.7")
	leaseAddress(t, ledger, "pool-a", "10.0.0.7", "tenant-a")
	release := releaseAddress(t, ledger, "pool-a", "10.0.0.7")
	if release.Pool != "pool-a" || release.Address != "10.0.0.7" || release.Owner != "tenant-a" || release.Generation != 1 {
		t.Fatalf("release = %+v, want the tenant-a lease of generation 1", release)
	}
	if stored, ok := ledger.Address("pool-a", "10.0.0.7"); !ok || stored.Leased || stored.Owner != "" {
		t.Fatalf("Address() = %+v/%v, want a free address after the release", stored, ok)
	}
	if got := ledger.Leased("pool-a"); got != 0 {
		t.Fatalf("Leased() = %d, want 0", got)
	}
	if releases := ledger.Releases("pool-a"); len(releases) != 1 || releases[0].Address != "10.0.0.7" {
		t.Fatalf("Releases() = %+v, want one release record", releases)
	}
	if stored, ok := ledger.Release("pool-a", "10.0.0.7"); !ok || stored.Owner != "tenant-a" {
		t.Fatalf("Release() = %+v/%v, want the tenant-a record", stored, ok)
	}
	if stats := ledger.Stats(); stats.Released != 1 || stats.Leased != 0 {
		t.Fatalf("stats = %+v, want one release and no active lease", stats)
	}
	if _, err := ledger.Rollback("pool-a", "10.0.0.7"); !errors.Is(err, impl.ErrAddressFree) {
		t.Fatalf("second release error = %v, want ErrAddressFree", err)
	}
	if _, err := ledger.Rollback("pool-a", "10.0.0.99"); !errors.Is(err, impl.ErrAddressNotFound) {
		t.Fatalf("unknown address error = %v, want ErrAddressNotFound", err)
	}
	leaseAddress(t, ledger, "pool-a", "10.0.0.7", "tenant-b")
	if got := ledger.Leased("pool-a"); got != 1 {
		t.Fatalf("Leased() after a new lease = %d, want 1", got)
	}
}

func TestOpenNextGenerationClearsAddresses(t *testing.T) {
	ledger := newTestLedger()
	openPool(t, ledger, "pool-a", 1, 20)
	attachAddress(t, ledger, "pool-a", "10.0.0.7")
	attachAddress(t, ledger, "pool-a", "10.0.0.8")
	leaseAddress(t, ledger, "pool-a", "10.0.0.7", "tenant-a")
	if _, err := ledger.Open("pool-a", 2, 30); !errors.Is(err, impl.ErrPoolBusy) {
		t.Fatalf("switch with a lease error = %v, want ErrPoolBusy", err)
	}
	releaseAddress(t, ledger, "pool-a", "10.0.0.7")
	next := openPool(t, ledger, "pool-a", 2, 30)
	if next.Generation != 2 || next.Capacity != 30 || next.Addresses != 0 || next.Leased != 0 {
		t.Fatalf("pool view = %+v, want a clean generation 2 with a capacity of 30", next)
	}
	if got := ledger.Remaining("pool-a"); got != 30 {
		t.Fatalf("Remaining() after the switch = %d, want 30", got)
	}
	if addresses := ledger.Addresses("pool-a"); len(addresses) != 0 {
		t.Fatalf("Addresses() after the switch = %+v, want none", addresses)
	}
	if _, ok := ledger.Address("pool-a", "10.0.0.7"); ok {
		t.Fatalf("Address() still reports an address of the old generation")
	}
	if releases := ledger.Releases("pool-a"); len(releases) != 1 || releases[0].Address != "10.0.0.7" {
		t.Fatalf("Releases() = %+v, want the release record to survive the switch", releases)
	}
	attachAddress(t, ledger, "pool-a", "10.0.0.9")
	if stored, ok := ledger.Address("pool-a", "10.0.0.9"); !ok || stored.Generation != 2 {
		t.Fatalf("Address() = %+v/%v, want a generation 2 address", stored, ok)
	}
}

// Rejections.

func TestOpenRejectsStaleAndDuplicateGeneration(t *testing.T) {
	ledger := newTestLedger()
	openPool(t, ledger, "pool-a", 1, 50)
	if _, err := ledger.Open("pool-a", 1, 50); !errors.Is(err, impl.ErrPoolExists) {
		t.Fatalf("duplicate generation error = %v, want ErrPoolExists", err)
	}
	if _, err := ledger.Open("pool-a", 0, 50); !errors.Is(err, impl.ErrInvalidArgument) {
		t.Fatalf("zero generation error = %v, want ErrInvalidArgument", err)
	}
	if _, err := ledger.Open("pool-a", 2, 0); !errors.Is(err, impl.ErrInvalidArgument) {
		t.Fatalf("zero capacity error = %v, want ErrInvalidArgument", err)
	}
	if _, err := ledger.Open("pool-b", 1, 65); !errors.Is(err, impl.ErrInvalidArgument) {
		t.Fatalf("over capacity error = %v, want ErrInvalidArgument", err)
	}
	next := openPool(t, ledger, "pool-a", 2, 60)
	if next.Generation != 2 || next.Capacity != 60 {
		t.Fatalf("next generation = %+v, want generation 2 with a capacity of 60", next)
	}
	if _, err := ledger.Open("pool-a", 1, 50); !errors.Is(err, impl.ErrStaleGeneration) {
		t.Fatalf("stale generation error = %v, want ErrStaleGeneration", err)
	}
}

func TestAttachRejectsDuplicateAndOverCapacity(t *testing.T) {
	ledger := newTestLedger()
	if _, err := ledger.Attach("pool-missing", "10.0.0.7"); !errors.Is(err, impl.ErrPoolNotFound) {
		t.Fatalf("unknown pool error = %v, want ErrPoolNotFound", err)
	}
	openPool(t, ledger, "pool-a", 1, 2)
	if _, err := ledger.Attach("pool-a", ""); !errors.Is(err, impl.ErrInvalidArgument) {
		t.Fatalf("empty address error = %v, want ErrInvalidArgument", err)
	}
	attachAddress(t, ledger, "pool-a", "10.0.0.7")
	attachAddress(t, ledger, "pool-a", "10.0.0.8")
	if _, err := ledger.Attach("pool-a", "10.0.0.9"); !errors.Is(err, impl.ErrAddressCap) {
		t.Fatalf("address over capacity error = %v, want ErrAddressCap", err)
	}
	if _, err := ledger.Attach("pool-a", "10.0.0.7"); !errors.Is(err, impl.ErrAddressExists) {
		t.Fatalf("duplicate address error = %v, want ErrAddressExists", err)
	}
	if got := ledger.Remaining("pool-a"); got != 0 {
		t.Fatalf("Remaining() = %d, want 0", got)
	}
	if err := ledger.Retire("pool-a"); err != nil {
		t.Fatalf("Retire failed: %v", err)
	}
	if _, err := ledger.Attach("pool-a", "10.0.0.9"); !errors.Is(err, impl.ErrPoolRetired) {
		t.Fatalf("attach after retire error = %v, want ErrPoolRetired", err)
	}
}

func TestCommitRejectsDoubleLeaseAndUnknown(t *testing.T) {
	ledger := newTestLedger()
	openPool(t, ledger, "pool-a", 1, 10)
	attachAddress(t, ledger, "pool-a", "10.0.0.7")
	attachAddress(t, ledger, "pool-a", "10.0.0.8")
	if _, err := ledger.Commit("pool-a", "10.0.0.99", "tenant-a"); !errors.Is(err, impl.ErrAddressNotFound) {
		t.Fatalf("unknown address error = %v, want ErrAddressNotFound", err)
	}
	if _, err := ledger.Commit("pool-a", "10.0.0.7", ""); !errors.Is(err, impl.ErrInvalidArgument) {
		t.Fatalf("empty owner error = %v, want ErrInvalidArgument", err)
	}
	if _, err := ledger.Commit("pool-missing", "10.0.0.7", "tenant-a"); !errors.Is(err, impl.ErrPoolNotFound) {
		t.Fatalf("unknown pool error = %v, want ErrPoolNotFound", err)
	}
	leaseAddress(t, ledger, "pool-a", "10.0.0.7", "tenant-a")
	if _, err := ledger.Commit("pool-a", "10.0.0.7", "tenant-b"); !errors.Is(err, impl.ErrAddressLeased) {
		t.Fatalf("double lease error = %v, want ErrAddressLeased", err)
	}
	small := impl.NewAddressPoolLedger(impl.PoolLimits{
		MaxPools:            2,
		MaxAddressesPerPool: 8,
		MaxLeasesPerPool:    1,
		MaxReleasesPerPool:  2,
		MaxTombstones:       2,
	})
	openPool(t, small, "pool-b", 1, 8)
	attachAddress(t, small, "pool-b", "10.0.1.1")
	attachAddress(t, small, "pool-b", "10.0.1.2")
	leaseAddress(t, small, "pool-b", "10.0.1.1", "tenant-a")
	if _, err := small.Commit("pool-b", "10.0.1.2", "tenant-b"); !errors.Is(err, impl.ErrLeaseCap) {
		t.Fatalf("lease over capacity error = %v, want ErrLeaseCap", err)
	}
	if got := small.Leased("pool-b"); got != 1 {
		t.Fatalf("Leased() after the rejection = %d, want 1", got)
	}
	if stats := small.Stats(); stats.Rejected == 0 {
		t.Fatalf("stats = %+v, want recorded rejections", stats)
	}
}

func TestRollbackRejectsDoubleRelease(t *testing.T) {
	ledger := newTestLedger()
	openPool(t, ledger, "pool-a", 1, 10)
	attachAddress(t, ledger, "pool-a", "10.0.0.7")
	if _, err := ledger.Rollback("pool-a", "10.0.0.7"); !errors.Is(err, impl.ErrAddressFree) {
		t.Fatalf("release of a free address error = %v, want ErrAddressFree", err)
	}
	if _, err := ledger.Rollback("pool-a", "10.0.0.99"); !errors.Is(err, impl.ErrAddressNotFound) {
		t.Fatalf("unknown address error = %v, want ErrAddressNotFound", err)
	}
	limited := impl.NewAddressPoolLedger(impl.PoolLimits{
		MaxPools:            2,
		MaxAddressesPerPool: 8,
		MaxLeasesPerPool:    4,
		MaxReleasesPerPool:  2,
		MaxTombstones:       2,
	})
	openPool(t, limited, "pool-b", 1, 8)
	for i, address := range []string{"10.0.1.1", "10.0.1.2", "10.0.1.3"} {
		attachAddress(t, limited, "pool-b", address)
		leaseAddress(t, limited, "pool-b", address, "tenant-"+string(rune('a'+i)))
		releaseAddress(t, limited, "pool-b", address)
	}
	releases := limited.Releases("pool-b")
	if len(releases) != 2 || releases[0].Address != "10.0.1.2" || releases[1].Address != "10.0.1.3" {
		t.Fatalf("Releases() = %+v, want the two newest records", releases)
	}
	if _, ok := limited.Release("pool-b", "10.0.1.1"); ok {
		t.Fatalf("Release() still reports the compacted record")
	}
	if stats := limited.Stats(); stats.Released != 3 || stats.Compacted != 1 {
		t.Fatalf("stats = %+v, want three releases and one compaction", stats)
	}
	if _, err := limited.Rollback("pool-b", "10.0.1.3"); !errors.Is(err, impl.ErrAddressFree) {
		t.Fatalf("second release error = %v, want ErrAddressFree", err)
	}
}

func TestRetireWritesTombstoneAndRejectsBusy(t *testing.T) {
	ledger := newTestLedger()
	openPool(t, ledger, "pool-a", 1, 20)
	attachAddress(t, ledger, "pool-a", "10.0.0.7")
	leaseAddress(t, ledger, "pool-a", "10.0.0.7", "tenant-a")
	if err := ledger.Retire("pool-a"); !errors.Is(err, impl.ErrPoolBusy) {
		t.Fatalf("retire with a lease error = %v, want ErrPoolBusy", err)
	}
	releaseAddress(t, ledger, "pool-a", "10.0.0.7")
	if err := ledger.Retire("pool-a"); err != nil {
		t.Fatalf("Retire failed: %v", err)
	}
	if !ledger.Retired("pool-a") {
		t.Fatalf("Retired() = false, want true")
	}
	if view, ok := ledger.Pool("pool-a"); !ok || !view.Retired || view.Addresses != 0 || view.Leased != 0 {
		t.Fatalf("Pool() = %+v/%v, want a clean retired pool", view, ok)
	}
	tombstone, ok := ledger.Tombstone("pool-a")
	if !ok || tombstone.ID != "pool-a" || tombstone.Generation != 1 || tombstone.Addresses != 1 || tombstone.Leased != 0 {
		t.Fatalf("Tombstone() = %+v/%v, want one address and no outstanding lease", tombstone, ok)
	}
	if releases := ledger.Releases("pool-a"); len(releases) != 1 {
		t.Fatalf("Releases() = %+v, want the release record to survive retirement", releases)
	}
	if _, err := ledger.Commit("pool-a", "10.0.0.7", "tenant-b"); !errors.Is(err, impl.ErrPoolRetired) {
		t.Fatalf("commit after retire error = %v, want ErrPoolRetired", err)
	}
	if err := ledger.Retire("pool-a"); !errors.Is(err, impl.ErrPoolRetired) {
		t.Fatalf("repeated retire error = %v, want ErrPoolRetired", err)
	}
	if err := ledger.Retire("pool-missing"); !errors.Is(err, impl.ErrPoolNotFound) {
		t.Fatalf("unknown retire error = %v, want ErrPoolNotFound", err)
	}
	for _, id := range []string{"pool-b", "pool-c"} {
		openPool(t, ledger, id, 1, 20)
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
	if _, ok := ledger.Tombstone("pool-a"); ok {
		t.Fatalf("Tombstone() still reports the pruned pool")
	}
	if got := ledger.PruneTombstones(0); got != 2 {
		t.Fatalf("PruneTombstones(0) = %d, want 2", got)
	}
}

// Quotas.

func TestPoolAndAddressQuotaRejectsExtra(t *testing.T) {
	small := impl.NewAddressPoolLedger(impl.PoolLimits{
		MaxPools:            2,
		MaxAddressesPerPool: 8,
		MaxLeasesPerPool:    2,
		MaxReleasesPerPool:  2,
		MaxTombstones:       1,
	})
	openPool(t, small, "pool-a", 1, 4)
	openPool(t, small, "pool-b", 1, 4)
	if _, err := small.Open("pool-c", 1, 4); !errors.Is(err, impl.ErrPoolCap) {
		t.Fatalf("pool over capacity error = %v, want ErrPoolCap", err)
	}
	if err := small.Retire("pool-a"); err != nil {
		t.Fatalf("Retire failed: %v", err)
	}
	openPool(t, small, "pool-d", 1, 4)
	if got := len(small.PoolIDs()); got != 2 {
		t.Fatalf("len(PoolIDs()) = %d, want 2 active pools", got)
	}
	if err := small.Retire("pool-b"); !errors.Is(err, impl.ErrTombstoneCap) {
		t.Fatalf("tombstone over capacity error = %v, want ErrTombstoneCap", err)
	}
	if small.Retired("pool-b") {
		t.Fatalf("Retired() = true after a rejected retire")
	}
	if got := small.PruneTombstones(0); got != 1 {
		t.Fatalf("PruneTombstones(0) = %d, want 1", got)
	}
	if err := small.Retire("pool-b"); err != nil {
		t.Fatalf("Retire after pruning failed: %v", err)
	}
	tight := impl.NewAddressPoolLedger(impl.PoolLimits{
		MaxPools:            2,
		MaxAddressesPerPool: 2,
		MaxLeasesPerPool:    2,
		MaxReleasesPerPool:  2,
		MaxTombstones:       2,
	})
	openPool(t, tight, "pool-e", 1, 2)
	attachAddress(t, tight, "pool-e", "10.0.2.1")
	attachAddress(t, tight, "pool-e", "10.0.2.2")
	if _, err := tight.Attach("pool-e", "10.0.2.3"); !errors.Is(err, impl.ErrAddressCap) {
		t.Fatalf("address over capacity error = %v, want ErrAddressCap", err)
	}
	leaseAddress(t, tight, "pool-e", "10.0.2.1", "tenant-a")
	leaseAddress(t, tight, "pool-e", "10.0.2.2", "tenant-b")
	if got := tight.Leased("pool-e"); got != 2 {
		t.Fatalf("Leased() = %d, want 2", got)
	}
}

func TestPruneTombstonesKeepsNewest(t *testing.T) {
	ledger := newTestLedger()
	for _, id := range []string{"pool-a", "pool-b", "pool-c"} {
		openPool(t, ledger, id, 1, 10)
		if err := ledger.Retire(id); err != nil {
			t.Fatalf("Retire(%q) failed: %v", id, err)
		}
	}
	if tombstones := ledger.Tombstones(); len(tombstones) != 3 || tombstones[0] != "pool-a" || tombstones[2] != "pool-c" {
		t.Fatalf("Tombstones() = %+v, want [pool-a pool-b pool-c]", tombstones)
	}
	if got := ledger.PruneTombstones(2); got != 1 {
		t.Fatalf("PruneTombstones(2) = %d, want 1", got)
	}
	if tombstones := ledger.Tombstones(); len(tombstones) != 2 || tombstones[0] != "pool-b" {
		t.Fatalf("Tombstones() = %+v, want [pool-b pool-c]", tombstones)
	}
	if _, ok := ledger.Tombstone("pool-a"); ok {
		t.Fatalf("Tombstone() still reports the pruned pool")
	}
	if got := ledger.PruneTombstones(0); got != 2 {
		t.Fatalf("PruneTombstones(0) = %d, want 2", got)
	}
	if got := ledger.PruneTombstones(4); got != 0 {
		t.Fatalf("PruneTombstones(4) on an empty table = %d, want 0", got)
	}
}

// Export and load.

func TestExportLoadRoundTripRestoresLedger(t *testing.T) {
	ledger := newTestLedger()
	openPool(t, ledger, "pool-a", 1, 90)
	attachAddress(t, ledger, "pool-a", "10.0.0.7")
	leaseAddress(t, ledger, "pool-a", "10.0.0.7", "tenant-a")
	attachAddress(t, ledger, "pool-a", "10.0.0.8")
	openPool(t, ledger, "pool-b", 1, 40)
	attachAddress(t, ledger, "pool-b", "10.0.1.1")
	leaseAddress(t, ledger, "pool-b", "10.0.1.1", "tenant-b")
	releaseAddress(t, ledger, "pool-b", "10.0.1.1")
	if err := ledger.Retire("pool-b"); err != nil {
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
	restored := impl.NewAddressPoolLedger(testPoolLimits())
	if err := restored.LoadLedger(snapshot); err != nil {
		t.Fatalf("LoadLedger failed: %v", err)
	}
	if got := restored.Limits(); got != testPoolLimits() {
		t.Fatalf("restored Limits() = %+v, want %+v", got, testPoolLimits())
	}
	if view, ok := restored.Pool("pool-a"); !ok || view.Generation != 1 || view.Capacity != 90 || view.Addresses != 2 || view.Leased != 1 {
		t.Fatalf("restored Pool() = %+v/%v, want two addresses with one lease", view, ok)
	}
	if leased, ok := restored.Address("pool-a", "10.0.0.7"); !ok || !leased.Leased || leased.Owner != "tenant-a" {
		t.Fatalf("restored Address() = %+v/%v, want the tenant-a lease", leased, ok)
	}
	if free, ok := restored.Address("pool-a", "10.0.0.8"); !ok || free.Leased {
		t.Fatalf("restored Address() = %+v/%v, want a free address", free, ok)
	}
	if got := restored.Remaining("pool-a"); got != 88 {
		t.Fatalf("restored Remaining() = %d, want 88", got)
	}
	if got := restored.Leased("pool-a"); got != 1 {
		t.Fatalf("restored Leased() = %d, want 1", got)
	}
	releases := restored.Releases("pool-b")
	if len(releases) != 1 || releases[0].Address != "10.0.1.1" || releases[0].Owner != "tenant-b" {
		t.Fatalf("restored Releases() = %+v, want the tenant-b record", releases)
	}
	if tombstones := restored.Tombstones(); len(tombstones) != 1 || tombstones[0] != "pool-b" {
		t.Fatalf("restored Tombstones() = %+v, want [pool-b]", tombstones)
	}
	if tombstone, ok := restored.Tombstone("pool-b"); !ok || tombstone.Addresses != 1 || tombstone.Leased != 0 {
		t.Fatalf("restored Tombstone() = %+v/%v, want one address and no outstanding lease", tombstone, ok)
	}
	if stats := restored.Stats(); stats.Addresses != 2 || stats.Leased != 1 || stats.Released != 1 || stats.Tombstones != 1 {
		t.Fatalf("restored stats = %+v, want two addresses, one lease, one release and one tombstone", stats)
	}
	attachAddress(t, restored, "pool-a", "10.0.0.9")
	if got := restored.Remaining("pool-a"); got != 87 {
		t.Fatalf("Remaining() after restore and attach = %d, want 87", got)
	}
	releaseAddress(t, restored, "pool-a", "10.0.0.7")
	if got := restored.Leased("pool-a"); got != 0 {
		t.Fatalf("Leased() after release on the restored ledger = %d, want 0", got)
	}
	if _, ok := restored.Release("pool-a", "10.0.0.7"); !ok {
		t.Fatalf("Release() missing the record written after the restore")
	}
}

func TestLoadLedgerRejectsMalformedAndKeepsState(t *testing.T) {
	ledger := newTestLedger()
	openPool(t, ledger, "pool-a", 1, 40)
	attachAddress(t, ledger, "pool-a", "10.0.0.7")
	leaseAddress(t, ledger, "pool-a", "10.0.0.7", "tenant-a")
	if err := ledger.LoadLedger(impl.PoolSnapshot{}); !errors.Is(err, impl.ErrBadSnapshot) {
		t.Fatalf("empty snapshot error = %v, want ErrBadSnapshot", err)
	}
	if got := ledger.Remaining("pool-a"); got != 39 {
		t.Fatalf("Remaining() after rejected load = %d, want 39", got)
	}
	if stored, ok := ledger.Address("pool-a", "10.0.0.7"); !ok || !stored.Leased {
		t.Fatalf("Address() after rejected load = %+v/%v, want the lease", stored, ok)
	}
	if got := ledger.Leased("pool-a"); got != 1 {
		t.Fatalf("Leased() after rejected load = %d, want 1", got)
	}
	if got := len(ledger.PoolIDs()); got != 1 {
		t.Fatalf("len(PoolIDs()) after rejected load = %d, want 1", got)
	}
}

// Concurrency.

func TestConcurrentRollbackDifferentAddresses(t *testing.T) {
	ledger := newTestLedger()
	openPool(t, ledger, "pool-a", 1, 1000)
	const workers = 8
	addresses := make([]string, workers)
	for i := 0; i < workers; i++ {
		addresses[i] = "10.0.0." + string(rune('1'+i))
		attachAddress(t, ledger, "pool-a", addresses[i])
		leaseAddress(t, ledger, "pool-a", addresses[i], "tenant-"+string(rune('a'+i)))
	}
	var wg sync.WaitGroup
	errs := make([]error, workers)
	wg.Add(workers)
	for i := 0; i < workers; i++ {
		go func(i int) {
			defer wg.Done()
			_, errs[i] = ledger.Rollback("pool-a", addresses[i])
		}(i)
	}
	wg.Wait()
	for i, err := range errs {
		if err != nil {
			t.Fatalf("release %d failed: %v", i, err)
		}
	}
	if got := ledger.Leased("pool-a"); got != 0 {
		t.Fatalf("Leased() = %d, want 0", got)
	}
	for i := 0; i < workers; i++ {
		if stored, ok := ledger.Address("pool-a", addresses[i]); !ok || stored.Leased {
			t.Fatalf("Address(%q) = %+v/%v, want a free address", addresses[i], stored, ok)
		}
	}
	if releases := ledger.Releases("pool-a"); len(releases) != workers {
		t.Fatalf("Releases() = %d, want %d", len(releases), workers)
	}
	if stats := ledger.Stats(); stats.Released != workers || stats.Leased != 0 {
		t.Fatalf("stats = %+v, want %d releases and no active lease", stats, workers)
	}
}
