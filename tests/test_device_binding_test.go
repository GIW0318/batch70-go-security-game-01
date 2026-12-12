package task

import (
	"errors"
	"sync"
	"testing"

	impl "gsb/batch70-go-security-device-binding-tombstone"
)

func testLimits() impl.BindingLimits {
	return impl.BindingLimits{
		MaxAccounts:           5,
		MaxBindingsPerAccount: 4,
		MaxBytesPerAccount:    1000,
		MaxTombstones:         6,
	}
}

func newTestBook() *impl.DeviceBindingBook {
	return impl.NewDeviceBindingBook(testLimits())
}

func openAccount(t *testing.T, book *impl.DeviceBindingBook, account string, generation uint64, capacity int) impl.AccountView {
	t.Helper()
	view, err := book.Open(account, generation, capacity)
	if err != nil {
		t.Fatalf("Open(%q, %d, %d) failed: %v", account, generation, capacity, err)
	}
	return view
}

func attachDevice(t *testing.T, book *impl.DeviceBindingBook, account, device, fingerprint string, size int) impl.BindingView {
	t.Helper()
	binding, err := book.Attach(account, device, fingerprint, size)
	if err != nil {
		t.Fatalf("Attach(%q, %q, %q, %d) failed: %v", account, device, fingerprint, size, err)
	}
	return binding
}

func commitUnbind(t *testing.T, book *impl.DeviceBindingBook, account string, generation uint64, seq uint64, device string) impl.UnbindTombstone {
	t.Helper()
	tombstone, err := book.Commit(account, generation, seq, device)
	if err != nil {
		t.Fatalf("Commit(%q, %d, %d, %q) failed: %v", account, generation, seq, device, err)
	}
	return tombstone
}

// Construction and limits.

func TestNewBookStartsEmptyAndOpensAccount(t *testing.T) {
	book := newTestBook()
	if got := len(book.AccountIDs()); got != 0 {
		t.Fatalf("len(AccountIDs()) = %d, want 0", got)
	}
	if got := book.Limits(); got != testLimits() {
		t.Fatalf("Limits() = %+v, want %+v", got, testLimits())
	}
	view := openAccount(t, book, "user-alice", 1, 500)
	if view.ID != "user-alice" || view.Generation != 1 || view.Capacity != 500 || view.Used != 0 || view.Bindings != 0 || view.Tombstones != 0 || view.Retired {
		t.Fatalf("account view = %+v, want generation 1 with a capacity of 500", view)
	}
	if got := book.Bound("user-alice"); got != 0 {
		t.Fatalf("Bound() = %d, want 0", got)
	}
	if stats := book.Stats(); stats.Accounts != 1 || stats.Bindings != 0 || stats.Bytes != 0 || stats.Tombstones != 0 {
		t.Fatalf("stats = %+v, want one account without bindings", stats)
	}
}

func TestApplyLimitsReplacesAndRejectsInvalid(t *testing.T) {
	book := newTestBook()
	limits := impl.BindingLimits{
		MaxAccounts:           2,
		MaxBindingsPerAccount: 2,
		MaxBytesPerAccount:    60,
		MaxTombstones:         2,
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
	cases := []impl.BindingLimits{
		{MaxAccounts: 0, MaxBindingsPerAccount: 2, MaxBytesPerAccount: 60, MaxTombstones: 2},
		{MaxAccounts: 2, MaxBindingsPerAccount: 0, MaxBytesPerAccount: 60, MaxTombstones: 2},
		{MaxAccounts: 2, MaxBindingsPerAccount: 2, MaxBytesPerAccount: 0, MaxTombstones: 2},
		{MaxAccounts: 2, MaxBindingsPerAccount: 2, MaxBytesPerAccount: 60, MaxTombstones: 0},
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

func TestOpenRegistersAccountGeneration(t *testing.T) {
	book := newTestBook()
	view := openAccount(t, book, "user-alice", 2, 300)
	if view.ID != "user-alice" || view.Generation != 2 || view.Capacity != 300 || view.Used != 0 || view.Bindings != 0 || view.Tombstones != 0 || view.Retired {
		t.Fatalf("account view = %+v, want generation 2 with a capacity of 300", view)
	}
	if stored, ok := book.Account("user-alice"); !ok || stored.Capacity != 300 || stored.Generation != 2 {
		t.Fatalf("Account() = %+v/%v, want the registered account", stored, ok)
	}
	if got := book.Generation("user-alice"); got != 2 {
		t.Fatalf("Generation() = %d, want 2", got)
	}
	if ids := book.AccountIDs(); len(ids) != 1 || ids[0] != "user-alice" {
		t.Fatalf("AccountIDs() = %+v, want [user-alice]", ids)
	}
	if stats := book.Stats(); stats.Accounts != 1 || stats.Bindings != 0 {
		t.Fatalf("stats = %+v, want one account without bindings", stats)
	}
}

func TestAttachBindsDevice(t *testing.T) {
	book := newTestBook()
	openAccount(t, book, "user-alice", 1, 200)
	binding := attachDevice(t, book, "user-alice", "device-phone", "sha256:phone", 40)
	if binding.Account != "user-alice" || binding.Device != "device-phone" || binding.Fingerprint != "sha256:phone" || binding.Bytes != 40 || binding.Generation != 1 || !binding.Bound {
		t.Fatalf("binding = %+v, want a bound forty byte phone", binding)
	}
	if stored, ok := book.Binding("user-alice", "device-phone"); !ok || stored.Bytes != 40 || !stored.Bound {
		t.Fatalf("Binding() = %+v/%v, want the bound device", stored, ok)
	}
	if bindings := book.Bindings("user-alice"); len(bindings) != 1 || bindings[0].Device != "device-phone" {
		t.Fatalf("Bindings() = %+v, want one bound device", bindings)
	}
	if devices := book.Devices("user-alice"); len(devices) != 1 || devices[0] != "device-phone" {
		t.Fatalf("Devices() = %+v, want [device-phone]", devices)
	}
	if accounts := book.AccountsForDevice("device-phone"); len(accounts) != 1 || accounts[0] != "user-alice" {
		t.Fatalf("AccountsForDevice() = %+v, want [user-alice]", accounts)
	}
	if view, ok := book.Account("user-alice"); !ok || view.Used != 40 || view.Bindings != 1 {
		t.Fatalf("Account() = %+v/%v, want one binding holding forty bytes", view, ok)
	}
	if stats := book.Stats(); stats.Bindings != 1 || stats.Bytes != 40 {
		t.Fatalf("stats = %+v, want one binding holding forty bytes", stats)
	}
}

func TestCommitUnbindsAndWritesTombstone(t *testing.T) {
	book := newTestBook()
	openAccount(t, book, "user-alice", 1, 300)
	attachDevice(t, book, "user-alice", "device-phone", "sha256:phone", 40)
	tombstone := commitUnbind(t, book, "user-alice", 1, 9, "device-phone")
	if tombstone.Account != "user-alice" || tombstone.Device != "device-phone" || tombstone.Fingerprint != "sha256:phone" || tombstone.Bytes != 40 || tombstone.Generation != 1 || tombstone.Seq != 9 {
		t.Fatalf("tombstone = %+v, want release 9 of the phone binding", tombstone)
	}
	if binding, ok := book.Binding("user-alice", "device-phone"); ok || binding.Bound {
		t.Fatalf("Binding() = %+v/%v, want no active binding", binding, ok)
	}
	if got := book.Bound("user-alice"); got != 0 {
		t.Fatalf("Bound() = %d, want 0", got)
	}
	if bindings := book.Bindings("user-alice"); len(bindings) != 0 {
		t.Fatalf("Bindings() = %+v, want none", bindings)
	}
	if devices := book.Devices("user-alice"); len(devices) != 0 {
		t.Fatalf("Devices() = %+v, want none", devices)
	}
	if accounts := book.AccountsForDevice("device-phone"); len(accounts) != 0 {
		t.Fatalf("AccountsForDevice() = %+v, want none", accounts)
	}
	if !book.Unbound("user-alice", "device-phone") {
		t.Fatalf("Unbound() = false, want true")
	}
	if view, ok := book.Account("user-alice"); !ok || view.Used != 0 || view.Bindings != 0 || view.Tombstones != 1 {
		t.Fatalf("Account() = %+v/%v, want a released binding and one tombstone", view, ok)
	}
	if got := len(book.Tombstones()); got != 1 {
		t.Fatalf("len(Tombstones()) = %d, want 1", got)
	}
	if stats := book.Stats(); stats.Unbound != 1 || stats.Tombstones != 1 || stats.Bytes != 0 {
		t.Fatalf("stats = %+v, want one release without held bytes", stats)
	}
}

func TestRollbackRestoresBinding(t *testing.T) {
	book := newTestBook()
	openAccount(t, book, "user-alice", 1, 300)
	attachDevice(t, book, "user-alice", "device-phone", "sha256:phone", 40)
	commitUnbind(t, book, "user-alice", 1, 9, "device-phone")
	if err := book.Rollback("user-alice", 9); err != nil {
		t.Fatalf("Rollback failed: %v", err)
	}
	if binding, ok := book.Binding("user-alice", "device-phone"); !ok || !binding.Bound || binding.Bytes != 40 {
		t.Fatalf("Binding() after rollback = %+v/%v, want the restored phone", binding, ok)
	}
	if got := book.Bound("user-alice"); got != 1 {
		t.Fatalf("Bound() after rollback = %d, want 1", got)
	}
	if book.Unbound("user-alice", "device-phone") {
		t.Fatalf("Unbound() = true after the rollback")
	}
	if view, ok := book.Account("user-alice"); !ok || view.Used != 40 || view.Bindings != 1 || view.Tombstones != 0 {
		t.Fatalf("Account() = %+v/%v, want the restored binding without tombstones", view, ok)
	}
	if got := len(book.Tombstones()); got != 0 {
		t.Fatalf("len(Tombstones()) = %d, want 0", got)
	}
	if stats := book.Stats(); stats.Restored != 1 || stats.Bindings != 1 || stats.Bytes != 40 {
		t.Fatalf("stats = %+v, want one restored binding holding forty bytes", stats)
	}
	if err := book.Rollback("user-alice", 9); !errors.Is(err, impl.ErrTombstoneNotFound) {
		t.Fatalf("repeated rollback error = %v, want ErrTombstoneNotFound", err)
	}
}

// Rejections.

func TestOpenRejectsStaleAndDuplicateGeneration(t *testing.T) {
	book := newTestBook()
	openAccount(t, book, "user-alice", 1, 100)
	if _, err := book.Open("user-alice", 1, 100); !errors.Is(err, impl.ErrAccountExists) {
		t.Fatalf("duplicate generation error = %v, want ErrAccountExists", err)
	}
	if _, err := book.Open("user-alice", 0, 100); !errors.Is(err, impl.ErrInvalidArgument) {
		t.Fatalf("zero generation error = %v, want ErrInvalidArgument", err)
	}
	next := openAccount(t, book, "user-alice", 2, 120)
	if next.Generation != 2 || next.Capacity != 120 {
		t.Fatalf("next generation = %+v, want generation 2 with a capacity of 120", next)
	}
	if _, err := book.Open("user-alice", 1, 100); !errors.Is(err, impl.ErrStaleGeneration) {
		t.Fatalf("stale generation error = %v, want ErrStaleGeneration", err)
	}
}

func TestAttachRejectsDuplicateAndBadInput(t *testing.T) {
	book := newTestBook()
	openAccount(t, book, "user-alice", 1, 200)
	attachDevice(t, book, "user-alice", "device-phone", "sha256:phone", 40)
	if _, err := book.Attach("user-alice", "device-phone", "sha256:other", 10); !errors.Is(err, impl.ErrBindingExists) {
		t.Fatalf("duplicate device error = %v, want ErrBindingExists", err)
	}
	if _, err := book.Attach("user-alice", "device-tablet", "sha256:tablet", 0); !errors.Is(err, impl.ErrInvalidArgument) {
		t.Fatalf("zero size error = %v, want ErrInvalidArgument", err)
	}
	if _, err := book.Attach("user-alice", "device-tablet", "", 10); !errors.Is(err, impl.ErrInvalidArgument) {
		t.Fatalf("empty fingerprint error = %v, want ErrInvalidArgument", err)
	}
	if _, err := book.Attach("user-alice", "", "sha256:tablet", 10); !errors.Is(err, impl.ErrInvalidArgument) {
		t.Fatalf("empty device error = %v, want ErrInvalidArgument", err)
	}
	if _, err := book.Attach("user-missing", "device-tablet", "sha256:tablet", 10); !errors.Is(err, impl.ErrAccountNotFound) {
		t.Fatalf("unknown account error = %v, want ErrAccountNotFound", err)
	}
	if got := len(book.Bindings("user-alice")); got != 1 {
		t.Fatalf("len(Bindings()) after rejections = %d, want 1", got)
	}
}

func TestCommitRejectsUnknownAndRepeatedUnbind(t *testing.T) {
	book := newTestBook()
	openAccount(t, book, "user-alice", 1, 200)
	attachDevice(t, book, "user-alice", "device-phone", "sha256:phone", 20)
	attachDevice(t, book, "user-alice", "device-tablet", "sha256:tablet", 20)
	if _, err := book.Commit("user-alice", 2, 1, "device-phone"); !errors.Is(err, impl.ErrStaleGeneration) {
		t.Fatalf("stale generation error = %v, want ErrStaleGeneration", err)
	}
	if _, err := book.Commit("user-alice", 1, 1, "device-missing"); !errors.Is(err, impl.ErrBindingNotFound) {
		t.Fatalf("unknown device error = %v, want ErrBindingNotFound", err)
	}
	commitUnbind(t, book, "user-alice", 1, 1, "device-phone")
	if _, err := book.Commit("user-alice", 1, 1, "device-tablet"); !errors.Is(err, impl.ErrTombstoneExists) {
		t.Fatalf("duplicate sequence error = %v, want ErrTombstoneExists", err)
	}
	if _, err := book.Commit("user-alice", 1, 2, "device-phone"); !errors.Is(err, impl.ErrBindingNotFound) {
		t.Fatalf("repeated unbind error = %v, want ErrBindingNotFound", err)
	}
	if got := book.Bound("user-alice"); got != 1 {
		t.Fatalf("Bound() after rejections = %d, want 1", got)
	}
	if stats := book.Stats(); stats.Rejected == 0 || stats.Unbound != 1 {
		t.Fatalf("stats = %+v, want one release and recorded rejections", stats)
	}
}

// Quotas.

func TestBindingAndByteQuotaRejectsExtra(t *testing.T) {
	limits := testLimits()
	limits.MaxBindingsPerAccount = 2
	limits.MaxBytesPerAccount = 25
	book := impl.NewDeviceBindingBook(limits)
	openAccount(t, book, "user-alice", 1, 100)
	attachDevice(t, book, "user-alice", "device-phone", "sha256:phone", 10)
	attachDevice(t, book, "user-alice", "device-tablet", "sha256:tablet", 10)
	if _, err := book.Attach("user-alice", "device-laptop", "sha256:laptop", 5); !errors.Is(err, impl.ErrBindingCap) {
		t.Fatalf("binding over capacity error = %v, want ErrBindingCap", err)
	}
	openAccount(t, book, "user-audit", 1, 100)
	attachDevice(t, book, "user-audit", "device-phone", "sha256:phone", 10)
	if _, err := book.Attach("user-audit", "device-tablet", "sha256:tablet", 20); !errors.Is(err, impl.ErrQuotaExhausted) {
		t.Fatalf("byte quota error = %v, want ErrQuotaExhausted", err)
	}
	commitUnbind(t, book, "user-alice", 1, 1, "device-phone")
	attachDevice(t, book, "user-alice", "device-laptop", "sha256:laptop", 5)
	if got := book.Bound("user-alice"); got != 2 {
		t.Fatalf("Bound() after release and attach = %d, want 2", got)
	}
}

func TestTombstoneQuotaRejectsExtraUnbind(t *testing.T) {
	limits := testLimits()
	limits.MaxTombstones = 1
	book := impl.NewDeviceBindingBook(limits)
	openAccount(t, book, "user-alice", 1, 100)
	attachDevice(t, book, "user-alice", "device-phone", "sha256:phone", 10)
	attachDevice(t, book, "user-alice", "device-tablet", "sha256:tablet", 10)
	commitUnbind(t, book, "user-alice", 1, 1, "device-phone")
	if _, err := book.Commit("user-alice", 1, 2, "device-tablet"); !errors.Is(err, impl.ErrTombstoneCap) {
		t.Fatalf("tombstone over capacity error = %v, want ErrTombstoneCap", err)
	}
	if got := book.Bound("user-alice"); got != 1 {
		t.Fatalf("Bound() after rejected release = %d, want 1", got)
	}
	if got := book.PruneTombstones(0); got != 1 {
		t.Fatalf("PruneTombstones(0) = %d, want 1", got)
	}
	commitUnbind(t, book, "user-alice", 1, 2, "device-tablet")
	if got := book.Bound("user-alice"); got != 0 {
		t.Fatalf("Bound() after the retried release = %d, want 0", got)
	}
}

// Export and load.

func TestExportLoadRoundTripRestoresBook(t *testing.T) {
	book := newTestBook()
	openAccount(t, book, "user-alice", 1, 300)
	attachDevice(t, book, "user-alice", "device-phone", "sha256:phone", 40)
	commitUnbind(t, book, "user-alice", 1, 1, "device-phone")
	openAccount(t, book, "user-bob", 1, 100)
	attachDevice(t, book, "user-bob", "device-tablet", "sha256:tablet", 30)
	snapshot, err := book.ExportLedger()
	if err != nil {
		t.Fatalf("ExportLedger failed: %v", err)
	}
	if got := book.EncodedSize(); got <= 0 {
		t.Fatalf("EncodedSize() = %d, want a positive byte count", got)
	}
	if got := book.CachedBytes(); got <= 0 {
		t.Fatalf("CachedBytes() = %d, want a positive byte count", got)
	}
	restored := impl.NewDeviceBindingBook(testLimits())
	if err := restored.LoadLedger(snapshot); err != nil {
		t.Fatalf("LoadLedger failed: %v", err)
	}
	if got := restored.Limits(); got != testLimits() {
		t.Fatalf("restored Limits() = %+v, want %+v", got, testLimits())
	}
	alice, ok := restored.Account("user-alice")
	if !ok || alice.Generation != 1 || alice.Capacity != 300 || alice.Used != 0 || alice.Bindings != 0 || alice.Tombstones != 1 {
		t.Fatalf("restored Account() = %+v/%v, want a released binding and one tombstone", alice, ok)
	}
	if binding, ok := restored.Binding("user-alice", "device-phone"); ok || binding.Bound {
		t.Fatalf("restored Binding() = %+v/%v, want no active binding", binding, ok)
	}
	if tombstone, ok := restored.Tombstone("user-alice", 1); !ok || tombstone.Device != "device-phone" || tombstone.Fingerprint != "sha256:phone" || tombstone.Bytes != 40 || tombstone.Generation != 1 {
		t.Fatalf("restored Tombstone() = %+v/%v, want the phone release", tombstone, ok)
	}
	if binding, ok := restored.Binding("user-bob", "device-tablet"); !ok || !binding.Bound || binding.Bytes != 30 {
		t.Fatalf("restored Binding() = %+v/%v, want the bound tablet", binding, ok)
	}
	if got := len(restored.Tombstones()); got != 1 {
		t.Fatalf("len(Tombstones()) = %d, want 1", got)
	}
	if stats := restored.Stats(); stats.Accounts != 2 || stats.Bindings != 1 || stats.Bytes != 30 || stats.Unbound != 1 || stats.Tombstones != 1 {
		t.Fatalf("restored stats = %+v, want two accounts and one tombstone", stats)
	}
	attachDevice(t, restored, "user-alice", "device-laptop", "sha256:laptop", 20)
	if got := restored.Bound("user-alice"); got != 1 {
		t.Fatalf("Bound() after restore and attach = %d, want 1", got)
	}
	if err := restored.Rollback("user-alice", 1); err != nil {
		t.Fatalf("Rollback after restore failed: %v", err)
	}
	if got := restored.Bound("user-alice"); got != 2 {
		t.Fatalf("Bound() after restore and rollback = %d, want 2", got)
	}
}

func TestLoadLedgerRejectsMalformedAndKeepsState(t *testing.T) {
	book := newTestBook()
	openAccount(t, book, "user-alice", 1, 100)
	attachDevice(t, book, "user-alice", "device-phone", "sha256:phone", 25)
	if err := book.LoadLedger(impl.BindingSnapshot{}); !errors.Is(err, impl.ErrBadSnapshot) {
		t.Fatalf("empty snapshot error = %v, want ErrBadSnapshot", err)
	}
	if binding, ok := book.Binding("user-alice", "device-phone"); !ok || !binding.Bound {
		t.Fatalf("Binding() after rejected load = %+v/%v, want the bound device", binding, ok)
	}
	if view, ok := book.Account("user-alice"); !ok || view.Used != 25 || view.Bindings != 1 {
		t.Fatalf("Account() after rejected load = %+v/%v, want the bound device holding twenty-five bytes", view, ok)
	}
	if got := len(book.AccountIDs()); got != 1 {
		t.Fatalf("len(AccountIDs()) after rejected load = %d, want 1", got)
	}
}

// Generation, retirement and concurrency.

func TestOpenNextGenerationClearsBindingsAndTombstones(t *testing.T) {
	book := newTestBook()
	openAccount(t, book, "user-alice", 1, 200)
	attachDevice(t, book, "user-alice", "device-phone", "sha256:phone", 30)
	commitUnbind(t, book, "user-alice", 1, 1, "device-phone")
	next := openAccount(t, book, "user-alice", 2, 120)
	if next.Generation != 2 || next.Capacity != 120 || next.Used != 0 || next.Bindings != 0 || next.Tombstones != 0 {
		t.Fatalf("account view = %+v, want a clean generation 2 with a capacity of 120", next)
	}
	if _, ok := book.Binding("user-alice", "device-phone"); ok {
		t.Fatalf("Binding() still reports a device of the old generation")
	}
	if got := len(book.Tombstones()); got != 0 {
		t.Fatalf("len(Tombstones()) after the switch = %d, want 0", got)
	}
	if _, err := book.Commit("user-alice", 1, 2, "device-tablet"); !errors.Is(err, impl.ErrStaleGeneration) {
		t.Fatalf("release on the old generation error = %v, want ErrStaleGeneration", err)
	}
	attachDevice(t, book, "user-alice", "device-tablet", "sha256:tablet", 20)
	commitUnbind(t, book, "user-alice", 2, 2, "device-tablet")
	if view, ok := book.Account("user-alice"); !ok || view.Used != 0 || view.Bindings != 0 || view.Tombstones != 1 {
		t.Fatalf("Account() = %+v/%v, want one release in generation 2", view, ok)
	}
	if stats := book.Stats(); stats.Bindings != 0 || stats.Bytes != 0 || stats.Unbound != 2 {
		t.Fatalf("stats = %+v, want two releases without held bytes", stats)
	}
}

func TestRetireRequiresCleanBindingsAndPrune(t *testing.T) {
	book := newTestBook()
	if err := book.Retire("user-missing"); !errors.Is(err, impl.ErrAccountNotFound) {
		t.Fatalf("unknown retire error = %v, want ErrAccountNotFound", err)
	}
	openAccount(t, book, "user-alice", 1, 200)
	attachDevice(t, book, "user-alice", "device-phone", "sha256:phone", 10)
	if err := book.Retire("user-alice"); !errors.Is(err, impl.ErrAccountBusy) {
		t.Fatalf("retire with a bound device error = %v, want ErrAccountBusy", err)
	}
	commitUnbind(t, book, "user-alice", 1, 1, "device-phone")
	attachDevice(t, book, "user-alice", "device-tablet", "sha256:tablet", 10)
	commitUnbind(t, book, "user-alice", 1, 2, "device-tablet")
	if got := len(book.Tombstones()); got != 2 {
		t.Fatalf("len(Tombstones()) = %d, want 2", got)
	}
	if got := book.PruneTombstones(1); got != 1 {
		t.Fatalf("PruneTombstones(1) = %d, want 1", got)
	}
	if got := len(book.Tombstones()); got != 1 {
		t.Fatalf("len(Tombstones()) = %d, want 1", got)
	}
	if err := book.Retire("user-alice"); err != nil {
		t.Fatalf("Retire failed: %v", err)
	}
	if !book.Retired("user-alice") {
		t.Fatalf("Retired() = false, want true")
	}
	if view, ok := book.Account("user-alice"); !ok || !view.Retired || view.Used != 0 || view.Bindings != 0 || view.Tombstones != 0 {
		t.Fatalf("Account() = %+v/%v, want a clean retired account", view, ok)
	}
	if got := len(book.Tombstones()); got != 0 {
		t.Fatalf("len(Tombstones()) after retire = %d, want 0", got)
	}
	if _, err := book.Commit("user-alice", 1, 3, "device-laptop"); !errors.Is(err, impl.ErrAccountRetired) {
		t.Fatalf("release after retire error = %v, want ErrAccountRetired", err)
	}
	if _, err := book.Attach("user-alice", "device-laptop", "sha256:laptop", 10); !errors.Is(err, impl.ErrAccountRetired) {
		t.Fatalf("attach after retire error = %v, want ErrAccountRetired", err)
	}
	if err := book.Retire("user-alice"); !errors.Is(err, impl.ErrAccountRetired) {
		t.Fatalf("repeated retire error = %v, want ErrAccountRetired", err)
	}
	for _, account := range []string{"user-b", "user-c"} {
		openAccount(t, book, account, 1, 20)
		if err := book.Retire(account); err != nil {
			t.Fatalf("Retire(%q) failed: %v", account, err)
		}
	}
	if got := len(book.AccountIDs()); got != 2 {
		t.Fatalf("len(AccountIDs()) = %d, want 2 active accounts", got)
	}
}

func TestConcurrentCommitDifferentDevices(t *testing.T) {
	limits := testLimits()
	limits.MaxBindingsPerAccount = 8
	limits.MaxBytesPerAccount = 1000
	limits.MaxTombstones = 8
	book := impl.NewDeviceBindingBook(limits)
	openAccount(t, book, "user-alice", 1, 800)
	const workers = 8
	for i := 0; i < workers; i++ {
		attachDevice(t, book, "user-alice", deviceID(i), fingerprintID(i), 10)
	}
	var wg sync.WaitGroup
	errs := make([]error, workers)
	wg.Add(workers)
	for i := 0; i < workers; i++ {
		go func(i int) {
			defer wg.Done()
			_, errs[i] = book.Commit("user-alice", 1, uint64(i+1), deviceID(i))
		}(i)
	}
	wg.Wait()
	for i, err := range errs {
		if err != nil {
			t.Fatalf("release %d failed: %v", i+1, err)
		}
	}
	if got := book.Bound("user-alice"); got != 0 {
		t.Fatalf("Bound() = %d, want 0", got)
	}
	if got := len(book.Tombstones()); got != workers {
		t.Fatalf("len(Tombstones()) = %d, want %d", got, workers)
	}
	if view, ok := book.Account("user-alice"); !ok || view.Used != 0 || view.Bindings != 0 || view.Tombstones != workers {
		t.Fatalf("Account() = %+v/%v, want %d tombstones without held bytes", view, ok, workers)
	}
	for i := 0; i < workers; i++ {
		if tombstone, ok := book.Tombstone("user-alice", uint64(i+1)); !ok || tombstone.Device != deviceID(i) || tombstone.Bytes != 10 {
			t.Fatalf("tombstone %d = %+v/%v, want the released device", i+1, tombstone, ok)
		}
	}
	if stats := book.Stats(); stats.Unbound != workers || stats.Rejected != 0 {
		t.Fatalf("stats = %+v, want %d releases", stats, workers)
	}
}

func deviceID(i int) string {
	return "device-" + string(rune('a'+i))
}

func fingerprintID(i int) string {
	return "sha256:" + string(rune('a'+i))
}
