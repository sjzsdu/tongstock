package desktop

import (
	"context"
	"errors"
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

// TestTheMarketPageSnapshotsTheDateBeforeTheRun types a date, starts the
// build and edits the field while the run is held open: the run keeps the
// value it was started with, and the list is refreshed when it ends.
func TestTheMarketPageSnapshotsTheDateBeforeTheRun(t *testing.T) {
	svc := &fakeMarketRun{started: make(chan string, 1), release: make(chan struct{})}
	tt := ui.NewTester(func() { MarketPage(svc)("") }, 1280, 800)
	settle(tt)

	if err := tt.Focus("日期"); err != nil {
		t.Fatal(err)
	}
	tt.Type("2026-12-01")
	if err := tt.Click("构建并冻结"); err != nil {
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
	svc := &fakeMarketRun{started: make(chan string, 1), release: make(chan struct{})}
	tt := ui.NewTester(func() { MarketPage(svc)("") }, 1280, 800)
	settle(tt)

	if err := tt.Click("构建并冻结"); err != nil {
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

	for _, label := range []string{"构建并冻结", "冻结", "构建特征"} {
		info, ok := tt.AccessNamed(label)
		if !ok {
			t.Fatalf("the page has no %q button; texts %q", label, tt.Texts())
		}
		if !info.Disabled {
			t.Errorf("%q is enabled while the build runs", label)
		}
	}
	if !tt.HasText("正在构建并冻结快照…") {
		t.Fatalf("the page does not show the run; texts %q", tt.Texts())
	}

	close(svc.release)
	settle(tt)
	if info, ok := tt.AccessNamed("构建并冻结"); !ok || info.Disabled {
		t.Fatalf("the button stays disabled after the run (found=%v disabled=%v)", ok, info.Disabled)
	}
}

// TestTheMarketPageReportsAFailedBuild keeps the error of a failed run on
// the page and leaves the buttons usable.
func TestTheMarketPageReportsAFailedBuild(t *testing.T) {
	svc := &fakeMarketRun{buildErr: errors.New("快照日期没有日线")}
	tt := ui.NewTester(func() { MarketPage(svc)("") }, 1280, 800)
	settle(tt)

	if err := tt.Click("构建并冻结"); err != nil {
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
	if info, ok := tt.AccessNamed("构建并冻结"); !ok || info.Disabled {
		t.Fatalf("the button stays disabled after a failure (found=%v disabled=%v)", ok, info.Disabled)
	}
}
