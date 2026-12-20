package desktop

import (
	"context"
	"errors"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"
)

// fakeMarketRun is the market service whose actions can be held open, so a
// test can look at the page while an action runs. Every call is recorded with
// the arguments the page handed the goroutine.
type fakeMarketRun struct {
	mu       sync.Mutex
	rows     []MarketSnapshotRow
	listCall int
	builds   []string
	freezes  []string
	features []string

	started  chan string
	release  chan struct{}
	buildErr error
}

func (f *fakeMarketRun) MarketSnapshots(context.Context, string) ([]MarketSnapshotRow, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.listCall++
	return f.rows, nil
}

func (f *fakeMarketRun) BuildSnapshot(_ context.Context, date string) (SnapshotResult, error) {
	f.mu.Lock()
	f.builds = append(f.builds, date)
	f.mu.Unlock()
	if f.started != nil {
		f.started <- date
	}
	if f.release != nil {
		<-f.release
	}
	if f.buildErr != nil {
		return SnapshotResult{}, f.buildErr
	}
	return SnapshotResult{ID: "snap-new", Date: date, Status: "ready", Frozen: true}, nil
}

func (f *fakeMarketRun) FreezeSnapshot(_ context.Context, id string) (SnapshotResult, error) {
	f.mu.Lock()
	f.freezes = append(f.freezes, id)
	f.mu.Unlock()
	return SnapshotResult{ID: id, Status: "ready", Frozen: true}, nil
}

func (f *fakeMarketRun) BuildFeatures(_ context.Context, id string) (ActionResult, error) {
	f.mu.Lock()
	f.features = append(f.features, id)
	f.mu.Unlock()
	return ActionResult{Summary: "构建了 1 个特征"}, nil
}

func (f *fakeMarketRun) listed() int {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.listCall
}

func (f *fakeMarketRun) builtDates() []string {
	f.mu.Lock()
	defer f.mu.Unlock()
	return append([]string(nil), f.builds...)
}

// marketRowsForStates is one snapshot per state the kernel stores, with the
// flags each of them carries.
func marketRowsForStates() []MarketSnapshotRow {
	return []MarketSnapshotRow{
		{ID: "snap-ready", Date: "2026-12-18", Universe: "A股", Status: "ready", Coverage: 100, Ready: 5000, Expected: 5000, Reason: ""},
		{ID: "snap-sealed", Date: "2026-12-17", Universe: "A股", Status: "ready", Frozen: true, Coverage: 99.5, Ready: 4975, Expected: 5000, Scannable: true},
		{ID: "snap-partial", Date: "2026-12-16", Universe: "A股", Status: "partial", Coverage: 71.2, Ready: 3560, Expected: 5000, Reason: "日线覆盖不足：1440 只股票缺少当日日线，先同步行情再构建"},
		{ID: "snap-failed", Date: "2026-12-15", Universe: "A股", Status: "failed", Coverage: 0, Ready: 0, Expected: 5000, Reason: "当日没有日线数据"},
		{ID: "snap-building", Date: "2026-12-14", Universe: "A股", Status: "building", Coverage: 12.4, Ready: 620, Expected: 5000},
	}
}

// TestTheMarketFilterOffersTheStatesTheKernelStores checks the filter
// against the states a snapshot really takes: blocked is not one of them,
// partial, failed and building are.
func TestTheMarketFilterOffersTheStatesTheKernelStores(t *testing.T) {
	want := []string{"", "ready", "partial", "failed", "building"}
	if strings.Join(marketStatusChoices, ",") != strings.Join(want, ",") {
		t.Fatalf("the filter offers %q, want %q", marketStatusChoices, want)
	}
	for _, choice := range marketStatusChoices {
		if choice == "blocked" {
			t.Fatalf("the filter still offers blocked, which no snapshot ever takes")
		}
		if _, ok := deskSnapshotStatusLabels[choice]; choice != "" && !ok {
			t.Fatalf("the filter offers %q, which the kernel does not store", choice)
		}
	}
	if got := marketStatusLabel(""); got != "全部" {
		t.Fatalf("the empty choice reads %q, want 全部", got)
	}
	for _, state := range want[1:] {
		label, _ := deskSnapshotStatus(state)
		if label == state || label == "" {
			t.Fatalf("the choice %q reads %q, want its Chinese name", state, label)
		}
		if got := marketStatusLabel(state); got != label {
			t.Fatalf("the choice %q reads %q, want %q", state, got, label)
		}
	}
}

// TestTheMarketPageShowsStatesInChinese renders one snapshot per state and
// looks at the status column: it says the Chinese name, never the enum.
func TestTheMarketPageShowsStatesInChinese(t *testing.T) {
	svc := &fakeMarketRun{rows: marketRowsForStates()}
	tt := ui.NewTester(func() { MarketPage(svc)("") }, 1280, 800)
	settle(tt)

	for _, state := range []string{"ready", "partial", "failed", "building"} {
		label, _ := deskSnapshotStatus(state)
		if !tt.HasText(label) {
			t.Fatalf("the page does not show the state %q in Chinese; texts %q", state, tt.Texts())
		}
		if tt.HasExactText(state) {
			t.Fatalf("the page still shows the raw enum %q", state)
		}
	}
}

// TestTheMarketPageCutsTheReasonAndShowsItWholeOnHover keeps the reason to
// the forty characters of the column, and the whole of it on hover.
func TestTheMarketPageCutsTheReasonAndShowsItWholeOnHover(t *testing.T) {
	long := strings.Repeat("日线覆盖不足，", 10)
	rows := []MarketSnapshotRow{{
		ID: "snap-long", Date: "2026-12-16", Universe: "A股", Status: "partial",
		Coverage: 40, Ready: 2000, Expected: 5000, Reason: long,
	}}
	svc := &fakeMarketRun{rows: rows}
	tt := ui.NewTester(func() { MarketPage(svc)("") }, 1280, 800)
	settle(tt)

	cut := marketTruncate(long, marketReasonLimit)
	if len([]rune(cut)) != marketReasonLimit+1 {
		t.Fatalf("the reason is cut to %q, want %d characters and the mark", cut, marketReasonLimit)
	}
	if !tt.HasText(cut) {
		t.Fatalf("the page does not show the cut reason %q; texts %q", cut, tt.Texts())
	}
	if tt.HasText(long) {
		t.Fatalf("the page shows the whole reason before the hover")
	}
	if err := tt.Hover(cut); err != nil {
		t.Fatal(err)
	}
	tt.Advance(2 * time.Second)
	settle(tt)
	if got := countText(tt.Texts(), long); got != 1 {
		t.Fatalf("the hover shows the whole reason %d times, want its tooltip", got)
	}
}

// TestTheMarketPageHoldsItsButtonsUntilTheirPreconditions chooses one
// snapshot after another and looks at the buttons that have a precondition:
// freeze needs a ready snapshot that is not sealed yet, features need one
// that is sealed and ready, and each says why it is disabled.
func TestTheMarketPageHoldsItsButtonsUntilTheirPreconditions(t *testing.T) {
	svc := &fakeMarketRun{rows: marketRowsForStates()}
	tt := ui.NewTester(func() { MarketPage(svc)("") }, 1280, 800)
	settle(tt)

	disabled := func(label string) bool {
		t.Helper()
		info, ok := tt.AccessNamed(label)
		if !ok {
			t.Fatalf("the page has no %q button; texts %q", label, tt.Texts())
		}
		return info.Disabled
	}

	// Nothing chosen: neither action may run, and both say so.
	if !disabled("封存") || !disabled("构建特征") {
		t.Fatalf("the actions run with no snapshot chosen (texts %q)", tt.Texts())
	}
	if !tt.HasText("先在下方列表选中一行") {
		t.Fatalf("the page does not say why the actions are disabled; texts %q", tt.Texts())
	}
	if tt.HasText("复制快照 ID") {
		t.Fatalf("the page offers to copy an ID with nothing chosen")
	}

	// A ready snapshot that is not sealed: it may be frozen, not built.
	if err := tt.Click("snap-ready"); err != nil {
		t.Fatal(err)
	}
	settle(tt)
	if disabled("封存") {
		t.Fatalf("封存 is disabled for a ready snapshot that is not sealed; texts %q", tt.Texts())
	}
	if !disabled("构建特征") {
		t.Fatalf("构建特征 is enabled before the snapshot is sealed")
	}
	if !tt.HasText("先封存该快照，再构建特征") {
		t.Fatalf("the page does not say why 构建特征 is disabled; texts %q", tt.Texts())
	}
	if !tt.HasText("复制快照 ID") {
		t.Fatalf("the page does not offer to copy the chosen ID")
	}

	// A ready snapshot already sealed: features may run, freezing may not.
	if err := tt.Click("snap-sealed"); err != nil {
		t.Fatal(err)
	}
	settle(tt)
	if !disabled("封存") {
		t.Fatalf("封存 is enabled for a snapshot that is already sealed")
	}
	if !tt.HasText("该快照已封存") {
		t.Fatalf("the page does not say the snapshot is already sealed; texts %q", tt.Texts())
	}
	if disabled("构建特征") {
		t.Fatalf("构建特征 is disabled for a sealed, ready snapshot; texts %q", tt.Texts())
	}

	// A partial snapshot: neither action may run, and the reason names
	// the state in Chinese.
	if err := tt.Click("snap-partial"); err != nil {
		t.Fatal(err)
	}
	settle(tt)
	if !disabled("封存") || !disabled("构建特征") {
		t.Fatalf("an action runs on a partial snapshot (texts %q)", tt.Texts())
	}
	if !tt.HasText("当前是「部分可用」") {
		t.Fatalf("the page does not name the state of the chosen snapshot; texts %q", tt.Texts())
	}

	// The chosen row copies its ID.
	if err := tt.Click("复制快照 ID"); err != nil {
		t.Fatal(err)
	}
	settle(tt)
	if got := tt.Clipboard(); got != "snap-partial" {
		t.Fatalf("the clipboard holds %q, want the chosen snapshot ID", got)
	}
}

// TestTheMarketPageScrollsItsBodyInAShortWindow checks the page at 960×640:
// the header stays where it is, the card that explains the states is there,
// and the last row is reached by scrolling the body.
func TestTheMarketPageScrollsItsBodyInAShortWindow(t *testing.T) {
	rows := make([]MarketSnapshotRow, 0, 14)
	for i := 0; i < 14; i++ {
		rows = append(rows, MarketSnapshotRow{
			ID: "snap-" + string(rune('a'+i)), Date: "2026-12-" + pad2(20-i),
			Universe: "A股", Status: "ready", Coverage: 100, Ready: 5000, Expected: 5000,
		})
	}
	last := rows[len(rows)-1]
	svc := &fakeMarketRun{rows: rows}
	tt := ui.NewTester(func() { MarketPage(svc)("") }, 960, 640)
	settle(tt)

	header, ok := tt.Find("市场快照")
	if !ok {
		t.Fatalf("the page has no header; texts %q", tt.Texts())
	}
	intro, ok := tt.Find("这是什么？")
	if !ok {
		t.Fatalf("the page has no card that explains the states; texts %q", tt.Texts())
	}
	if intro.Y+intro.H > 640 {
		t.Fatalf("the card that explains the states is below the fold: %+v", intro)
	}

	if r, ok := tt.Find(last.Date); ok && r.Y+r.H <= 640 {
		t.Fatalf("the last row shows without scrolling at 960×640: %+v", r)
	}
	// Scroll the body: the header stays, the last row comes into view.
	tt.Scroll(ui.Point{X: 480, Y: 300}, 0, 900)
	settle(tt)

	after, ok := tt.Find("市场快照")
	if !ok || after.Y != header.Y {
		t.Fatalf("the header moved with the scroll: %+v before, %+v after", header, after)
	}
	r, ok := tt.Find(last.Date)
	if !ok {
		t.Fatalf("the last row never shows, even scrolled; texts %q", tt.Texts())
	}
	if r.Y+r.H > 640 {
		t.Fatalf("the last row is still below the fold after the scroll: %+v", r)
	}
	if !tt.HasText("共 14 个快照") {
		t.Fatalf("the page does not count the snapshots; texts %q", tt.Texts())
	}
}

func pad2(n int) string {
	if n < 10 {
		return "0" + string(rune('0'+n))
	}
	return string(rune('0'+n/10)) + string(rune('0'+n%10))
}

// TestTheMarketPageSnapshotsTheDateBeforeTheRun types a date, starts the
// build and edits the field while the run is held open: the run keeps the
// value it was started with, and the list is refreshed when it ends.
func TestTheMarketPageSnapshotsTheDateBeforeTheRun(t *testing.T) {
	svc := &fakeMarketRun{rows: marketRowsForStates(), started: make(chan string, 1), release: make(chan struct{})}
	tt := ui.NewTester(func() { MarketPage(svc)("") }, 1280, 800)
	settle(tt)

	if err := tt.Focus("日期"); err != nil {
		t.Fatal(err)
	}
	tt.Type("2026-12-01")
	if err := tt.Click("构建新快照并封存"); err != nil {
		t.Fatal(err)
	}
	settle(tt)
	if err := tt.Click("确认"); err != nil {
		t.Fatal(err)
	}

	select {
	case got := <-svc.started:
		if got != "2026-12-01" {
			t.Fatalf("the run got date %q, want the snapshot 2026-12-01", got)
		}
	case <-time.After(2 * time.Second):
		t.Fatal("the build never reached the service")
	}

	// Edit the field while the run is still in flight: a run that read the
	// signal late would pick this up.
	if err := tt.Focus("日期"); err != nil {
		t.Fatal(err)
	}
	tt.Type("9")
	tt.Frame()

	before := svc.listed()
	close(svc.release)
	settle(tt)

	dates := svc.builtDates()
	if len(dates) != 1 || dates[0] != "2026-12-01" {
		t.Fatalf("the runs got dates %v, want the snapshot 2026-12-01", dates)
	}
	if !tt.HasText("快照 snap-new") {
		t.Fatalf("the page does not show the result; texts %q", tt.Texts())
	}
	if svc.listed() <= before {
		t.Fatalf("the list was not refreshed: %d reads before, %d after", before, svc.listed())
	}
}

// TestTheMarketPageDisablesItsButtonsWhileAnActionRuns holds the build open
// and looks at the three buttons: none of them takes a click until it ends.
func TestTheMarketPageDisablesItsButtonsWhileAnActionRuns(t *testing.T) {
	svc := &fakeMarketRun{rows: marketRowsForStates(), started: make(chan string, 1), release: make(chan struct{})}
	tt := ui.NewTester(func() { MarketPage(svc)("") }, 1280, 800)
	settle(tt)

	// Freezing a sealed snapshot is allowed otherwise: this one is
	// ready and not sealed.
	if err := tt.Click("snap-ready"); err != nil {
		t.Fatal(err)
	}
	settle(tt)

	if err := tt.Click("构建新快照并封存"); err != nil {
		t.Fatal(err)
	}
	settle(tt)
	if err := tt.Click("确认"); err != nil {
		t.Fatal(err)
	}
	select {
	case <-svc.started:
	case <-time.After(2 * time.Second):
		t.Fatal("the build never reached the service")
	}
	tt.Frame()

	for _, label := range []string{"构建新快照并封存", "封存", "构建特征"} {
		info, ok := tt.AccessNamed(label)
		if !ok {
			t.Fatalf("the page has no %q button; texts %q", label, tt.Texts())
		}
		if !info.Disabled {
			t.Errorf("%q is enabled while the build runs", label)
		}
	}
	if !tt.HasText("正在构建并封存快照…") {
		t.Fatalf("the page does not show the run; texts %q", tt.Texts())
	}

	close(svc.release)
	settle(tt)
	if info, ok := tt.AccessNamed("构建新快照并封存"); !ok || info.Disabled {
		t.Fatalf("the button stays disabled after the run (found=%v disabled=%v)", ok, info.Disabled)
	}
}

// TestTheMarketPageReportsAFailedBuild keeps the error of a failed run on
// the page and leaves the buttons usable.
func TestTheMarketPageReportsAFailedBuild(t *testing.T) {
	svc := &fakeMarketRun{rows: marketRowsForStates(), buildErr: errors.New("快照日期没有日线")}
	tt := ui.NewTester(func() { MarketPage(svc)("") }, 1280, 800)
	settle(tt)

	if err := tt.Click("构建新快照并封存"); err != nil {
		t.Fatal(err)
	}
	settle(tt)
	if err := tt.Click("确认"); err != nil {
		t.Fatal(err)
	}
	settle(tt)

	if !tt.HasText("快照日期没有日线") {
		t.Fatalf("the page does not show the error; texts %q", tt.Texts())
	}
	if info, ok := tt.AccessNamed("构建新快照并封存"); !ok || info.Disabled {
		t.Fatalf("the button stays disabled after a failure (found=%v disabled=%v)", ok, info.Disabled)
	}
}
