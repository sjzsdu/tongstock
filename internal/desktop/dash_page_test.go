package desktop

import (
	"context"
	"fmt"
	"testing"

	"github.com/egoist/mygo/ui"
	"github.com/sjzsdu/tongstock/internal/dashboard"
	"github.com/sjzsdu/tongstock/internal/desktop/shell"
	"github.com/sjzsdu/tongstock/internal/positiondecision"
)

// fakeDashboardService is what the 决策 pages of the shell read, beside
// what the shell's other pages read: the day's dashboard read model and
// the decisions of the last run.
type fakeDashboardService struct {
	*fakeShellService
	today *dashboard.Today
	queue SellQueue
}

func (f *fakeDashboardService) Today(context.Context) (*dashboard.Today, error) {
	return f.today, nil
}

func (f *fakeDashboardService) SellQueue(context.Context) (SellQueue, error) { return f.queue, nil }

// sampleQueue is the decisions the 持仓卖出 page reads.
func sampleQueue() SellQueue {
	return SellQueue{Run: positiondecision.Run{
		ID: "run-1", RunHash: "hash-1", EngineVersion: "v4", SnapshotDate: "2026-12-16",
		Decisions: []SellDecision{{
			Code: "600519", Name: "贵州茅台", Action: "reduce", Priority: "high",
			Quantity: 100, Cost: 1400, CurrentPrice: 1500, ReturnPct: 12.5,
			Inferred: true, SnapshotID: "snap-1", MethodID: "m-1",
			Facts:           []positiondecision.Fact{{Detail: "跌破 20 日线"}},
			CounterEvidence: []string{"量能未放大"},
			Explanation:     "减仓一半，跌破 20 日线且量能未放大。",
		}},
	}, Note: "最新一次持仓决策运行"}
}

// fullyMountedShell mounts every page the desktop mounts, the way main.go does:
// the routes of the sidebar are all real pages, none a placeholder.
func fullyMountedShell(t *testing.T) (*shell.Shell, *ui.Tester) {
	t.Helper()
	svc := &fakeDashboardService{
		fakeShellService: &fakeShellService{stock: sampleStock(), pages: &fakePages{page: samplePage()}},
		today:            sampleToday(),
		queue:            sampleQueue(),
	}
	sh := shell.New(shell.Options{})
	MountShellPages(sh, svc, &fakeOpener{})
	MountListPages(sh, svc)
	MountDashboardPages(sh, svc, &fakeSync{})
	tt := ui.NewTester(sh.View(), 1280, 800)
	settle(tt)
	return sh, tt
}

// TestEverySidebarRouteShowsARealPage walks the sidebar's nine entries and
// the routes the tray and the 前往 menu point at: none may land on the
// placeholder the shell shows for a route no page is mounted on (review
// round 1, B1).
func TestEverySidebarRouteShowsARealPage(t *testing.T) {
	sh, tt := fullyMountedShell(t)

	for _, nav := range shell.NavItems() {
		sh.Navigate(nav.Path)
		settle(tt)
		if tt.HasText("页面内容尚未接入。") {
			t.Errorf("%s (%s) 仍是占位页；texts %q", nav.Title, nav.Path, tt.Texts())
		}
	}
}

// TestTheDefaultRouteIsTheTodayPage pins what the shell opens on.
func TestTheDefaultRouteIsTheTodayPage(t *testing.T) {
	sh, tt := fullyMountedShell(t)

	if got := sh.Router().Path(); got != shell.RouteToday {
		t.Fatalf("the shell opens on %q, want %q", got, shell.RouteToday)
	}
	if !tt.HasText("今日决策") {
		t.Fatalf("the shell does not open on the today page; texts %q", tt.Texts())
	}
}

func TestTheTodayPageShowsTheSummaryCardsAndTheCandidates(t *testing.T) {
	tt := ui.NewTester(func() { TodayPage(&fakeData{today: sampleToday()}, &fakeSync{}, nil)("") }, 1280, 800)
	settle(tt)

	for _, want := range []string{
		"方法健康", "验证 3 · 观察 2 · 系统健康 ok",
		"持仓概览", "选股概览",
		"排名", "代码", "动作", "得分", "买入窗口", "仓位上限", "数据日期",
		"#1", "000001", "buy",
	} {
		if !tt.HasText(want) {
			t.Errorf("the today page does not show %q; texts %q", want, tt.Texts())
		}
	}
}

func TestTheTodayPageSaysWhyTheListIsEmpty(t *testing.T) {
	today := sampleToday()
	today.Selection = nil
	today.Empty = dashboard.EmptyState{Reason: "no_methods", Title: "还没有选股方法", Message: "方法由自动研究/挖掘生成后在列表中展示。"}
	tt := ui.NewTester(func() { TodayPage(&fakeData{today: today}, &fakeSync{}, nil)("") }, 1280, 800)
	settle(tt)

	if !tt.HasText("还没有选股方法") || !tt.HasText("方法由自动研究/挖掘生成后在列表中展示。") {
		t.Fatalf("the empty-reason card is missing; texts %q", tt.Texts())
	}
}

func TestTheTodayPageCandidateRowGoesToTheDetailPage(t *testing.T) {
	var route string
	tt := ui.NewTester(func() {
		TodayPage(&fakeData{today: sampleToday()}, &fakeSync{}, func(p string) { route = p })("")
	}, 1280, 800)
	settle(tt)

	if err := tt.Click("#1"); err != nil {
		t.Fatal(err)
	}
	settle(tt)

	if route != shell.StockPath("000001") {
		t.Fatalf("the candidate row went to %q, want %q", route, shell.StockPath("000001"))
	}
}

func TestTheTodayPageExpandsTheWorkLogBeyondFiveLines(t *testing.T) {
	today := sampleToday()
	for i := 1; i <= 7; i++ {
		today.WorkLog.Available = true
		today.WorkLog.Lines = append(today.WorkLog.Lines, dashboard.WorkLogLine{
			Key: fmt.Sprintf("log-%d", i), Label: "日志", Detail: fmt.Sprintf("第 %d 条", i), Value: i,
		})
	}
	tt := ui.NewTester(func() { TodayPage(&fakeData{today: today}, &fakeSync{}, nil)("") }, 1280, 800)
	settle(tt)

	if tt.HasText("第 6 条") {
		t.Fatalf("the work log shows more than five lines before it is expanded; texts %q", tt.Texts())
	}
	if err := tt.Click("展开其余 2 条"); err != nil {
		t.Fatal(err)
	}
	settle(tt)

	if !tt.HasText("第 6 条") || !tt.HasText("第 7 条") {
		t.Fatalf("the work log does not expand; texts %q", tt.Texts())
	}
}

func TestTheTodayPageStartsTheSyncAndShowsItsProgress(t *testing.T) {
	data := &fakeData{today: sampleToday()}
	syncSvc := &fakeSync{}
	tt := ui.NewTester(func() { TodayPage(data, syncSvc, nil)("") }, 1280, 800)
	settle(tt)

	if err := tt.Focus("同步代码输入"); err != nil {
		t.Fatal(err)
	}
	tt.Type("000001,600519")
	if err := tt.Click("同步数据"); err != nil {
		t.Fatal(err)
	}
	settle(tt)

	if len(syncSvc.started) != 2 || syncSvc.started[0] != "000001" || syncSvc.started[1] != "600519" {
		t.Fatalf("sync started with %v", syncSvc.started)
	}
	if !tt.HasText("2/2 同步完成") {
		t.Fatalf("progress not shown; texts %q", tt.Texts())
	}
}

func TestTheSellQueuePageShowsTheRunMetaAndTheDecisions(t *testing.T) {
	tt := ui.NewTester(func() { SellQueuePage(&fakeData{queue: sampleQueue()})("") }, 1280, 800)
	settle(tt)

	for _, want := range []string{
		"持仓卖出", "决策运行 run-1", "引擎 v4", "决策 1 条",
		"reduce（推断）", "600519", "贵州茅台", "数量 100", "收益 +12.50%",
		"事实: 跌破 20 日线", "反证: 量能未放大", "减仓一半，跌破 20 日线且量能未放大。",
		"卖出确认…（未来能力占位）",
	} {
		if !tt.HasText(want) {
			t.Errorf("the sell queue page does not show %q; texts %q", want, tt.Texts())
		}
	}
}

func TestTheSellQueuePageShowsTheEmptyNote(t *testing.T) {
	tt := ui.NewTester(func() { SellQueuePage(&fakeData{queue: SellQueue{Note: "还没有持仓决策运行"}})("") }, 1280, 800)
	settle(tt)

	if !tt.HasText("还没有持仓决策运行") {
		t.Fatalf("the empty note is missing; texts %q", tt.Texts())
	}
}
