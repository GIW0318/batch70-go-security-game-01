package task

import (
	"errors"
	"sync"
	"testing"

	impl "gsb/batch70-go-security-kernel-module-tombstone"
)

func testLimits() impl.ModuleLimits {
	return impl.ModuleLimits{
		MaxModules:          8,
		MaxSymbolsPerModule: 4,
		MaxResidentBytes:    1000,
		MaxPinnedBatch:      16,
		MaxTombstones:       8,
	}
}

func newTestBook() *impl.KernelModuleBook {
	return impl.NewKernelModuleBook(testLimits())
}

func openModule(t *testing.T, book *impl.KernelModuleBook, module string, generation uint64, capacity int) impl.ModuleView {
	t.Helper()
	view, err := book.Open(module, generation, capacity)
	if err != nil {
		t.Fatalf("Open(%q, %d, %d) failed: %v", module, generation, capacity, err)
	}
	return view
}

func attachSymbol(t *testing.T, book *impl.KernelModuleBook, module, symbol string, bytes int) impl.SymbolView {
	t.Helper()
	view, err := book.Attach(module, symbol, bytes)
	if err != nil {
		t.Fatalf("Attach(%q, %q, %d) failed: %v", module, symbol, bytes, err)
	}
	return view
}

func commitBatch(t *testing.T, book *impl.KernelModuleBook, module string, generation uint64, batch uint64, bytes int) impl.PinView {
	t.Helper()
	pin, err := book.Commit(module, generation, batch, bytes)
	if err != nil {
		t.Fatalf("Commit(%q, %d, %d, %d) failed: %v", module, generation, batch, bytes, err)
	}
	return pin
}

// Construction and limits.

func TestNewBookStartsEmptyAndOpensModule(t *testing.T) {
	book := newTestBook()
	if got := len(book.ModuleIDs()); got != 0 {
		t.Fatalf("len(ModuleIDs()) = %d, want 0", got)
	}
	if got := book.Limits(); got != testLimits() {
		t.Fatalf("Limits() = %+v, want %+v", got, testLimits())
	}
	view := openModule(t, book, "kmod-netfilter", 1, 400)
	if view.ID != "kmod-netfilter" || view.Generation != 1 || view.Capacity != 400 || view.Resident != 0 || view.Symbols != 0 || view.Pinned != 0 || view.Retired {
		t.Fatalf("module view = %+v, want generation 1 with a capacity of 400", view)
	}
	if got := book.Remaining("kmod-netfilter"); got != 400 {
		t.Fatalf("Remaining() = %d, want 400", got)
	}
	if stats := book.Stats(); stats.Modules != 1 || stats.Symbols != 0 || stats.Resident != 0 || stats.Pinned != 0 {
		t.Fatalf("stats = %+v, want one module without symbols or pins", stats)
	}
}

func TestApplyLimitsReplacesAndRejectsInvalid(t *testing.T) {
	book := newTestBook()
	limits := impl.ModuleLimits{
		MaxModules:          3,
		MaxSymbolsPerModule: 2,
		MaxResidentBytes:    500,
		MaxPinnedBatch:      4,
		MaxTombstones:       2,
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
	cases := []impl.ModuleLimits{
		{MaxModules: 0, MaxSymbolsPerModule: 2, MaxResidentBytes: 500, MaxPinnedBatch: 4, MaxTombstones: 2},
		{MaxModules: 3, MaxSymbolsPerModule: 0, MaxResidentBytes: 500, MaxPinnedBatch: 4, MaxTombstones: 2},
		{MaxModules: 3, MaxSymbolsPerModule: 2, MaxResidentBytes: 0, MaxPinnedBatch: 4, MaxTombstones: 2},
		{MaxModules: 3, MaxSymbolsPerModule: 2, MaxResidentBytes: 500, MaxPinnedBatch: 0, MaxTombstones: 2},
		{MaxModules: 3, MaxSymbolsPerModule: 2, MaxResidentBytes: 500, MaxPinnedBatch: 4, MaxTombstones: 0},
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

func TestOpenRegistersModuleGeneration(t *testing.T) {
	book := newTestBook()
	view := openModule(t, book, "kmod-netfilter", 2, 300)
	if view.ID != "kmod-netfilter" || view.Generation != 2 || view.Capacity != 300 || view.Resident != 0 || view.Symbols != 0 || view.Pinned != 0 || view.Retired {
		t.Fatalf("module view = %+v, want generation 2 with a capacity of 300", view)
	}
	if stored, ok := book.Module("kmod-netfilter"); !ok || stored.Capacity != 300 || stored.Generation != 2 {
		t.Fatalf("Module() = %+v/%v, want the registered module", stored, ok)
	}
	if got := book.Generation("kmod-netfilter"); got != 2 {
		t.Fatalf("Generation() = %d, want 2", got)
	}
	if ids := book.ModuleIDs(); len(ids) != 1 || ids[0] != "kmod-netfilter" {
		t.Fatalf("ModuleIDs() = %+v, want [kmod-netfilter]", ids)
	}
	if stats := book.Stats(); stats.Modules != 1 || stats.Symbols != 0 {
		t.Fatalf("stats = %+v, want one module without symbols", stats)
	}
}

func TestAttachRegistersSymbol(t *testing.T) {
	book := newTestBook()
	openModule(t, book, "kmod-netfilter", 1, 400)
	symbol := attachSymbol(t, book, "kmod-netfilter", "nf_tables", 120)
	if symbol.Module != "kmod-netfilter" || symbol.Symbol != "nf_tables" || symbol.Bytes != 120 || symbol.Generation != 1 {
		t.Fatalf("symbol = %+v, want nf_tables holding 120 bytes", symbol)
	}
	if stored, ok := book.Symbol("kmod-netfilter", "nf_tables"); !ok || stored.Bytes != 120 {
		t.Fatalf("Symbol() = %+v/%v, want the attached symbol", stored, ok)
	}
	if symbols := book.Symbols("kmod-netfilter"); len(symbols) != 1 || symbols[0].Symbol != "nf_tables" {
		t.Fatalf("Symbols() = %+v, want one symbol", symbols)
	}
	if got := book.Resident("kmod-netfilter"); got != 120 {
		t.Fatalf("Resident() = %d, want 120", got)
	}
	if got := book.Remaining("kmod-netfilter"); got != 280 {
		t.Fatalf("Remaining() = %d, want 280", got)
	}
	if stats := book.Stats(); stats.Symbols != 1 || stats.Resident != 120 {
		t.Fatalf("stats = %+v, want one symbol holding 120 bytes", stats)
	}
}

func TestCommitPinsBatchAndRollbackReleases(t *testing.T) {
	book := newTestBook()
	openModule(t, book, "kmod-netfilter", 1, 400)
	attachSymbol(t, book, "kmod-netfilter", "nf_tables", 80)
	pin := commitBatch(t, book, "kmod-netfilter", 1, 7, 160)
	if pin.Module != "kmod-netfilter" || pin.Batch != 7 || pin.Bytes != 160 || pin.Generation != 1 {
		t.Fatalf("pin = %+v, want batch 7 holding 160 bytes", pin)
	}
	if stored, ok := book.Pin("kmod-netfilter", 7); !ok || stored.Bytes != 160 {
		t.Fatalf("Pin() = %+v/%v, want the sealed batch", stored, ok)
	}
	if got := book.Resident("kmod-netfilter"); got != 240 {
		t.Fatalf("Resident() = %d, want 240", got)
	}
	if got := book.Remaining("kmod-netfilter"); got != 160 {
		t.Fatalf("Remaining() = %d, want 160", got)
	}
	if got := book.Outstanding("kmod-netfilter"); got != 1 {
		t.Fatalf("Outstanding() = %d, want 1", got)
	}
	if err := book.Rollback("kmod-netfilter", 7); err != nil {
		t.Fatalf("Rollback failed: %v", err)
	}
	if _, ok := book.Pin("kmod-netfilter", 7); ok {
		t.Fatalf("Pin() still reports the rolled back batch")
	}
	if got := book.Resident("kmod-netfilter"); got != 80 {
		t.Fatalf("Resident() after rollback = %d, want 80", got)
	}
	if got := book.Outstanding("kmod-netfilter"); got != 0 {
		t.Fatalf("Outstanding() after rollback = %d, want 0", got)
	}
	if stats := book.Stats(); stats.RolledBack != 1 || stats.Pinned != 1 || stats.Resident != 80 {
		t.Fatalf("stats = %+v, want one rollback after one pin", stats)
	}
}

// Rejections.

func TestOpenRejectsStaleAndDuplicateGeneration(t *testing.T) {
	book := newTestBook()
	openModule(t, book, "kmod-netfilter", 1, 100)
	if _, err := book.Open("kmod-netfilter", 1, 100); !errors.Is(err, impl.ErrModuleExists) {
		t.Fatalf("duplicate generation error = %v, want ErrModuleExists", err)
	}
	if _, err := book.Open("kmod-netfilter", 0, 100); !errors.Is(err, impl.ErrInvalidArgument) {
		t.Fatalf("zero generation error = %v, want ErrInvalidArgument", err)
	}
	next := openModule(t, book, "kmod-netfilter", 2, 120)
	if next.Generation != 2 || next.Capacity != 120 {
		t.Fatalf("next generation = %+v, want generation 2 with a capacity of 120", next)
	}
	if _, err := book.Open("kmod-netfilter", 1, 100); !errors.Is(err, impl.ErrStaleGeneration) {
		t.Fatalf("stale generation error = %v, want ErrStaleGeneration", err)
	}
}

func TestAttachRejectsDuplicateAndZeroBytes(t *testing.T) {
	book := newTestBook()
	openModule(t, book, "kmod-netfilter", 1, 400)
	attachSymbol(t, book, "kmod-netfilter", "nf_tables", 120)
	if _, err := book.Attach("kmod-netfilter", "nf_tables", 40); !errors.Is(err, impl.ErrSymbolExists) {
		t.Fatalf("duplicate symbol error = %v, want ErrSymbolExists", err)
	}
	if _, err := book.Attach("kmod-netfilter", "ip_set", 0); !errors.Is(err, impl.ErrInvalidArgument) {
		t.Fatalf("zero byte error = %v, want ErrInvalidArgument", err)
	}
	if _, err := book.Attach("kmod-netfilter", "", 10); !errors.Is(err, impl.ErrInvalidArgument) {
		t.Fatalf("empty symbol error = %v, want ErrInvalidArgument", err)
	}
	if _, err := book.Attach("kmod-missing", "ip_set", 10); !errors.Is(err, impl.ErrModuleNotFound) {
		t.Fatalf("unknown module error = %v, want ErrModuleNotFound", err)
	}
	if got := len(book.Symbols("kmod-netfilter")); got != 1 {
		t.Fatalf("len(Symbols()) after rejections = %d, want 1", got)
	}
}

func TestCommitRejectsDuplicateBatchAndExhausted(t *testing.T) {
	book := newTestBook()
	openModule(t, book, "kmod-netfilter", 1, 300)
	attachSymbol(t, book, "kmod-netfilter", "nf_tables", 50)
	commitBatch(t, book, "kmod-netfilter", 1, 1, 250)
	if _, err := book.Commit("kmod-netfilter", 1, 1, 10); !errors.Is(err, impl.ErrBatchExists) {
		t.Fatalf("duplicate batch error = %v, want ErrBatchExists", err)
	}
	if _, err := book.Commit("kmod-netfilter", 2, 2, 10); !errors.Is(err, impl.ErrStaleGeneration) {
		t.Fatalf("stale generation error = %v, want ErrStaleGeneration", err)
	}
	if _, err := book.Commit("kmod-netfilter", 1, 2, 10); !errors.Is(err, impl.ErrResidentExhausted) {
		t.Fatalf("exhausted resident error = %v, want ErrResidentExhausted", err)
	}
	if _, err := book.Commit("kmod-missing", 1, 2, 10); !errors.Is(err, impl.ErrModuleNotFound) {
		t.Fatalf("unknown module error = %v, want ErrModuleNotFound", err)
	}
	if got := book.Resident("kmod-netfilter"); got != 300 {
		t.Fatalf("Resident() after rejections = %d, want 300", got)
	}
	if got := book.Outstanding("kmod-netfilter"); got != 1 {
		t.Fatalf("Outstanding() after rejections = %d, want 1", got)
	}
	if stats := book.Stats(); stats.Pinned != 1 || stats.Rejected == 0 {
		t.Fatalf("stats = %+v, want one pin and recorded rejections", stats)
	}
}

// Retirement and tombstones.

func TestRetireWritesTombstoneAndPrune(t *testing.T) {
	book := newTestBook()
	if err := book.Retire("kmod-missing"); !errors.Is(err, impl.ErrModuleNotFound) {
		t.Fatalf("unknown retire error = %v, want ErrModuleNotFound", err)
	}
	openModule(t, book, "kmod-a", 1, 200)
	attachSymbol(t, book, "kmod-a", "nf_tables", 90)
	commitBatch(t, book, "kmod-a", 1, 1, 50)
	if err := book.Retire("kmod-a"); !errors.Is(err, impl.ErrModuleBusy) {
		t.Fatalf("retire with a sealed batch error = %v, want ErrModuleBusy", err)
	}
	if err := book.Rollback("kmod-a", 1); err != nil {
		t.Fatalf("Rollback failed: %v", err)
	}
	if err := book.Retire("kmod-a"); err != nil {
		t.Fatalf("Retire failed: %v", err)
	}
	if !book.Retired("kmod-a") {
		t.Fatalf("Retired() = false, want true")
	}
	if view, ok := book.Module("kmod-a"); !ok || !view.Retired || view.Resident != 0 || view.Symbols != 0 || view.Pinned != 0 {
		t.Fatalf("Module() = %+v/%v, want a clean retired module", view, ok)
	}
	tombstone, ok := book.Tombstone("kmod-a")
	if !ok || tombstone.Module != "kmod-a" || tombstone.Generation != 1 || tombstone.Symbols != 1 || tombstone.Bytes != 90 || tombstone.Pinned != 1 {
		t.Fatalf("Tombstone() = %+v/%v, want one tombstone holding the unloaded symbol", tombstone, ok)
	}
	if _, err := book.Commit("kmod-a", 1, 2, 10); !errors.Is(err, impl.ErrModuleRetired) {
		t.Fatalf("commit after retire error = %v, want ErrModuleRetired", err)
	}
	if _, err := book.Attach("kmod-a", "ip_set", 10); !errors.Is(err, impl.ErrModuleRetired) {
		t.Fatalf("attach after retire error = %v, want ErrModuleRetired", err)
	}
	for _, module := range []string{"kmod-b", "kmod-c"} {
		openModule(t, book, module, 1, 50)
		if err := book.Retire(module); err != nil {
			t.Fatalf("Retire(%q) failed: %v", module, err)
		}
	}
	if got := book.Stats().Tombstones; got != 3 {
		t.Fatalf("Stats().Tombstones = %d, want 3", got)
	}
	if got := book.PruneTombstones(2); got != 1 {
		t.Fatalf("PruneTombstones(2) = %d, want 1", got)
	}
	if _, ok := book.Tombstone("kmod-a"); ok {
		t.Fatalf("Tombstone() still reports the pruned module")
	}
	if got := book.PruneTombstones(0); got != 2 {
		t.Fatalf("PruneTombstones(0) = %d, want 2", got)
	}
	if got := book.Stats().Tombstones; got != 0 {
		t.Fatalf("Stats().Tombstones = %d, want 0", got)
	}
}

func TestRetireRejectsUnknownAndRepeated(t *testing.T) {
	book := newTestBook()
	if err := book.Retire("kmod-missing"); !errors.Is(err, impl.ErrModuleNotFound) {
		t.Fatalf("unknown retire error = %v, want ErrModuleNotFound", err)
	}
	openModule(t, book, "kmod-a", 1, 50)
	if err := book.Retire("kmod-a"); err != nil {
		t.Fatalf("Retire failed: %v", err)
	}
	if err := book.Retire("kmod-a"); !errors.Is(err, impl.ErrModuleRetired) {
		t.Fatalf("repeated retire error = %v, want ErrModuleRetired", err)
	}
	if got := book.Stats().Tombstones; got != 1 {
		t.Fatalf("Stats().Tombstones = %d, want 1", got)
	}
}

// Quotas.

func TestQuotaRejectsExtraModuleSymbolAndPin(t *testing.T) {
	moduleLimits := testLimits()
	moduleLimits.MaxModules = 2
	book := impl.NewKernelModuleBook(moduleLimits)
	openModule(t, book, "kmod-a", 1, 50)
	openModule(t, book, "kmod-b", 1, 50)
	if _, err := book.Open("kmod-c", 1, 50); !errors.Is(err, impl.ErrModuleCap) {
		t.Fatalf("module over capacity error = %v, want ErrModuleCap", err)
	}
	if err := book.Retire("kmod-a"); err != nil {
		t.Fatalf("Retire failed: %v", err)
	}
	openModule(t, book, "kmod-c", 1, 50)

	symbolLimits := testLimits()
	symbolLimits.MaxSymbolsPerModule = 2
	symbolBook := impl.NewKernelModuleBook(symbolLimits)
	openModule(t, symbolBook, "kmod-a", 1, 100)
	attachSymbol(t, symbolBook, "kmod-a", "s1", 1)
	attachSymbol(t, symbolBook, "kmod-a", "s2", 1)
	if _, err := symbolBook.Attach("kmod-a", "s3", 1); !errors.Is(err, impl.ErrSymbolCap) {
		t.Fatalf("symbol over capacity error = %v, want ErrSymbolCap", err)
	}

	pinLimits := testLimits()
	pinLimits.MaxPinnedBatch = 1
	pinBook := impl.NewKernelModuleBook(pinLimits)
	openModule(t, pinBook, "kmod-a", 1, 100)
	commitBatch(t, pinBook, "kmod-a", 1, 1, 1)
	if _, err := pinBook.Commit("kmod-a", 1, 2, 1); !errors.Is(err, impl.ErrPinCap) {
		t.Fatalf("pin over capacity error = %v, want ErrPinCap", err)
	}
}

func TestOpenNextGenerationClearsSymbolsAndPins(t *testing.T) {
	book := newTestBook()
	openModule(t, book, "kmod-a", 1, 300)
	attachSymbol(t, book, "kmod-a", "nf_tables", 70)
	commitBatch(t, book, "kmod-a", 1, 1, 40)
	next := openModule(t, book, "kmod-a", 2, 220)
	if next.Generation != 2 || next.Capacity != 220 || next.Resident != 0 || next.Symbols != 0 || next.Pinned != 0 {
		t.Fatalf("module view = %+v, want a clean generation 2 with a capacity of 220", next)
	}
	if _, ok := book.Symbol("kmod-a", "nf_tables"); ok {
		t.Fatalf("Symbol() still reports a symbol of the old generation")
	}
	if got := book.Outstanding("kmod-a"); got != 0 {
		t.Fatalf("Outstanding() after the switch = %d, want 0", got)
	}
	if _, err := book.Commit("kmod-a", 1, 2, 10); !errors.Is(err, impl.ErrStaleGeneration) {
		t.Fatalf("commit on the old generation error = %v, want ErrStaleGeneration", err)
	}
	attachSymbol(t, book, "kmod-a", "ip_set", 30)
	commitBatch(t, book, "kmod-a", 2, 2, 50)
	if got := book.Remaining("kmod-a"); got != 140 {
		t.Fatalf("Remaining() = %d, want 140", got)
	}
}

// Export and load.

func TestExportLoadRoundTripRestoresLedger(t *testing.T) {
	book := newTestBook()
	openModule(t, book, "kmod-a", 1, 400)
	attachSymbol(t, book, "kmod-a", "nf_tables", 80)
	commitBatch(t, book, "kmod-a", 1, 5, 120)
	openModule(t, book, "kmod-b", 1, 120)
	attachSymbol(t, book, "kmod-b", "ip_set", 30)
	if err := book.Retire("kmod-b"); err != nil {
		t.Fatalf("Retire failed: %v", err)
	}
	snapshot, err := book.ExportLedger()
	if err != nil {
		t.Fatalf("ExportLedger failed: %v", err)
	}
	restored := impl.NewKernelModuleBook(testLimits())
	if err := restored.LoadLedger(snapshot); err != nil {
		t.Fatalf("LoadLedger failed: %v", err)
	}
	if got := restored.Limits(); got != testLimits() {
		t.Fatalf("restored Limits() = %+v, want %+v", got, testLimits())
	}
	view, ok := restored.Module("kmod-a")
	if !ok || view.Generation != 1 || view.Capacity != 400 || view.Resident != 200 || view.Symbols != 1 || view.Pinned != 1 {
		t.Fatalf("restored Module() = %+v/%v, want one symbol and one pin holding 200 bytes", view, ok)
	}
	if symbol, ok := restored.Symbol("kmod-a", "nf_tables"); !ok || symbol.Bytes != 80 {
		t.Fatalf("restored Symbol() = %+v/%v, want the attached symbol", symbol, ok)
	}
	if pin, ok := restored.Pin("kmod-a", 5); !ok || pin.Bytes != 120 {
		t.Fatalf("restored Pin() = %+v/%v, want the sealed batch", pin, ok)
	}
	if tombstone, ok := restored.Tombstone("kmod-b"); !ok || tombstone.Symbols != 1 || tombstone.Bytes != 30 {
		t.Fatalf("restored Tombstone() = %+v/%v, want the unloaded module", tombstone, ok)
	}
	if stats := restored.Stats(); stats.Modules != 1 || stats.Retired != 1 || stats.Resident != 200 || stats.Pinned != 1 || stats.Tombstones != 1 {
		t.Fatalf("restored stats = %+v, want one active module and one tombstone", stats)
	}
	commitBatch(t, restored, "kmod-a", 1, 6, 20)
	if got := restored.Resident("kmod-a"); got != 220 {
		t.Fatalf("Resident() after restore and commit = %d, want 220", got)
	}
}

func TestLoadLedgerRejectsMalformedAndKeepsState(t *testing.T) {
	book := newTestBook()
	openModule(t, book, "kmod-a", 1, 200)
	attachSymbol(t, book, "kmod-a", "nf_tables", 50)
	commitBatch(t, book, "kmod-a", 1, 1, 25)
	if err := book.LoadLedger(impl.KernelModuleSnapshot{}); !errors.Is(err, impl.ErrBadSnapshot) {
		t.Fatalf("empty snapshot error = %v, want ErrBadSnapshot", err)
	}
	if got := book.Remaining("kmod-a"); got != 125 {
		t.Fatalf("Remaining() after rejected load = %d, want 125", got)
	}
	if pin, ok := book.Pin("kmod-a", 1); !ok || pin.Bytes != 25 {
		t.Fatalf("Pin() after rejected load = %+v/%v, want the sealed batch", pin, ok)
	}
	if got := len(book.ModuleIDs()); got != 1 {
		t.Fatalf("len(ModuleIDs()) after rejected load = %d, want 1", got)
	}
}

// Concurrency.

func TestConcurrentCommitDifferentBatches(t *testing.T) {
	limits := testLimits()
	limits.MaxPinnedBatch = 8
	limits.MaxResidentBytes = 2000
	book := impl.NewKernelModuleBook(limits)
	openModule(t, book, "kmod-a", 1, 2000)
	const workers = 8
	var wg sync.WaitGroup
	errs := make([]error, workers)
	wg.Add(workers)
	for i := 0; i < workers; i++ {
		go func(i int) {
			defer wg.Done()
			_, errs[i] = book.Commit("kmod-a", 1, uint64(i+1), 10)
		}(i)
	}
	wg.Wait()
	for i, err := range errs {
		if err != nil {
			t.Fatalf("batch %d commit failed: %v", i+1, err)
		}
	}
	if got := book.Resident("kmod-a"); got != workers*10 {
		t.Fatalf("Resident() = %d, want %d", got, workers*10)
	}
	if got := book.Outstanding("kmod-a"); got != workers {
		t.Fatalf("Outstanding() = %d, want %d", got, workers)
	}
	for i := 0; i < workers; i++ {
		if pin, ok := book.Pin("kmod-a", uint64(i+1)); !ok || pin.Bytes != 10 {
			t.Fatalf("batch %d = %+v/%v, want the sealed batch", i+1, pin, ok)
		}
	}
	if stats := book.Stats(); stats.Pinned != workers || stats.Rejected != 0 {
		t.Fatalf("stats = %+v, want %d pinned batches", stats, workers)
	}
}
