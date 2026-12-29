package desktop

import (
	"context"
	"slices"
	"testing"

	"github.com/egoist/mygo/ui"
	"github.com/sjzsdu/tongstock/internal/desktop/shell"
)

// fakeOps is the service of the 质量与验收 page: it holds the gates, the
// acceptance and the diagnosis, and says what the page ran.
type fakeOps struct {
	gates         []GateRow
	acceptance    []AcceptanceRow
	diagnostics   DiagnosticsView
	verifyCalls   int
	acceptCalls   int
	unlocked      []string
	automations   int
	newsFetches   int
	newsReindexes int
}

func (f *fakeOps) QualityVerify(context.Context) ([]GateRow, error) {
	f.verifyCalls++
	return f.gates, nil
}

func (f *fakeOps) Acceptance(context.Context) ([]AcceptanceRow, error) {
	f.acceptCalls++
	return f.acceptance, nil
}

func (f *fakeOps) Diagnostics(context.Context) (DiagnosticsView, error) {
	return f.diagnostics, nil
}

func (f *fakeOps) RunAutomation(context.Context) (ActionResult, error) {
	f.automations++
	return ActionResult{Title: "每日闭环完成", Summary: "任务 1 状态 done"}, nil
}

func (f *fakeOps) UnlockAutomation(_ context.Context, id string) (ActionResult, error) {
	f.unlocked = append(f.unlocked, id)
	return ActionResult{Title: "已解锁", Summary: "快照 " + id + " 的任务锁已释放"}, nil
}

func (f *fakeOps) FetchNews(context.Context) (ActionResult, error) {
	f.newsFetches++
	return ActionResult{Title: "抓取完成", Summary: "新增 3 条快讯"}, nil
}

func (f *fakeOps) ReindexNews(context.Context) (ActionResult, error) {
	f.newsReindexes++
	return ActionResult{Title: "重建完成", Summary: "关联 12 条"}, nil
}

// sampleDiagnostics is what the diagnosis of the system says.
func sampleDiagnostics() DiagnosticsView {
	return DiagnosticsView{
		LatestKlineDate:  "2026-12-18",
		SnapshotID:       "snap-1",
		SnapshotStatus:   "ready",
		SnapshotCoverage: "99.50%",
		MethodCount:      12,
		WatchlistCount:   5,
		PoolCount:        2,
		Alerts: []AlertRow{
			{Time: "2026-12-18 09:30", Title: "范式 p1 贵州茅台 buy", Detail: "MA5 上穿 MA10", Severity: "high"},
		},
		Tasks: []TaskRow{
			{Name: "observation", Kind: "调度器", Running: true, StartedAt: "2026-12-18 09:00:00"},
			{Name: "desktop-sync", Kind: "手动任务", Running: false, LastEnded: "2026-12-18 09:10:00", LastError: "同步超时"},
		},
	}
}

// expandGroup opens one group of cards of the page: the page opens on the
// diagnosis, and the other four groups wait for the click that asks for
// them.
func expandGroup(t *testing.T, tt *ui.Tester, name string, height float32) {
	t.Helper()
	clickAfterScroll(t, tt, "展开"+name, height)
}

// clickAfterScroll scrolls the body of a page until the label's centre is
// in the window, the way a pointer would reach it, then clicks it.
func clickAfterScroll(t *testing.T, tt *ui.Tester, label string, height float32) {
	t.Helper()
	for i := 0; i < 40; i++ {
		if r, ok := tt.Find(label); ok {
			c := r.Y + r.H/2
			if c >= 0 && c < height {
				if err := tt.Click(label); err != nil {
					t.Fatalf("cannot click %q: %v", label, err)
				}
				settle(tt)
				return
			}
			if c < 0 {
				tt.Scroll(ui.Point{X: 480, Y: height / 2}, 0, -400)
				settle(tt)
				continue
			}
		}
		tt.Scroll(ui.Point{X: 480, Y: height / 2}, 0, 400)
		settle(tt)
	}
	t.Fatalf("cannot reach %q in the window", label)
}

// TestTheOpsPageShowsTheDiagnosis checks the diagnosis section: the
// watermarks, the counts, the paradigm alerts and the background tasks.
func TestTheOpsPageShowsTheDiagnosis(t *testing.T) {
	svc := &fakeOps{diagnostics: sampleDiagnostics()}
	tt := ui.NewTester(func() { OpsPage(svc, nil)("") }, 1280, 1800)
	settle(tt)

	for _, want := range []string{
		"最新日线", "2026-12-18", "snap-1", "可用", "99.50%",
		"方法数量", "自选股数量", "股票池数量",
		"范式 p1 贵州茅台 buy", "MA5 上穿 MA10",
		"observation", "调度器", "desktop-sync", "手动任务", "同步超时",
	} {
		if !tt.HasText(want) {
			t.Errorf("the page does not show %q; texts %q", want, tt.Texts())
		}
	}
}

// TestTheOpsPageOpensTheMarketSnapshot checks that the diagnosis leads to
// the snapshot page: the page is not an entry of the sidebar any more, so
// this is where it is entered from.
func TestTheOpsPageOpensTheMarketSnapshot(t *testing.T) {
	svc := &fakeOps{diagnostics: sampleDiagnostics()}
	var opened string
	tt := ui.NewTester(func() { OpsPage(svc, func(path string) { opened = path })("") }, 1280, 1800)
	settle(tt)

	if !tt.HasText("查看快照详情") {
		t.Fatalf("the page does not offer the snapshot page; texts %q", tt.Texts())
	}
	if err := tt.Click("查看快照详情"); err != nil {
		t.Fatal(err)
	}
	settle(tt)
	if opened != shell.RouteMarket {
		t.Fatalf("the page opened %q, want %q", opened, shell.RouteMarket)
	}
}

// TestTheOpsPageAsksBeforeItUnlocksTheTaskLock checks that the unlock of a
// stuck job asks first.
func TestTheOpsPageAsksBeforeItUnlocksTheTaskLock(t *testing.T) {
	svc := &fakeOps{diagnostics: sampleDiagnostics()}
	tt := ui.NewTester(func() { OpsPage(svc, nil)("") }, 1280, 1800)
	settle(tt)

	// The unlock lives in the group of automation, which the page keeps
	// closed until it is asked for.
	expandGroup(t, tt, "自动化", 1800)
	if err := tt.Focus("快照 ID"); err != nil {
		t.Fatal(err)
	}
	tt.Type("snap-1")
	if err := tt.Click("解锁任务锁"); err != nil {
		t.Fatal(err)
	}
	settle(tt)

	if !tt.HasText("解锁任务锁") {
		t.Fatalf("the confirmation is missing; texts %q", tt.Texts())
	}
	if len(svc.unlocked) != 0 {
		t.Fatalf("the page unlocked %v before the confirmation", svc.unlocked)
	}
	if err := tt.Click("确认"); err != nil {
		t.Fatal(err)
	}
	settle(tt)
	if len(svc.unlocked) != 1 || svc.unlocked[0] != "snap-1" {
		t.Fatalf("the page unlocked %v, want the snapshot the user named", svc.unlocked)
	}
}

// TestTheOpsPageAsksBeforeItRerunsTheAcceptance checks that the acceptance
// asks first.
func TestTheOpsPageAsksBeforeItRerunsTheAcceptance(t *testing.T) {
	svc := &fakeOps{diagnostics: sampleDiagnostics()}
	tt := ui.NewTester(func() { OpsPage(svc, nil)("") }, 1280, 1800)
	settle(tt)

	// The rerun lives in the group of data quality, which the page keeps
	// closed until it is asked for.
	expandGroup(t, tt, "数据质量", 1800)
	before := svc.acceptCalls
	if err := tt.Click("重跑验收"); err != nil {
		t.Fatal(err)
	}
	settle(tt)

	if !tt.HasText("重跑验收") {
		t.Fatalf("the confirmation is missing; texts %q", tt.Texts())
	}
	if svc.acceptCalls != before {
		t.Fatalf("the acceptance ran %d times before the confirmation", svc.acceptCalls-before)
	}
	if err := tt.Click("确认"); err != nil {
		t.Fatal(err)
	}
	settle(tt)
	if svc.acceptCalls != before+1 {
		t.Fatalf("the acceptance ran %d times, want one more", svc.acceptCalls-before)
	}
}

// TestTheOpsPageKeepsTheQuickVerification checks that the quick
// verification still runs and says what it found.
func TestTheOpsPageKeepsTheQuickVerification(t *testing.T) {
	svc := &fakeOps{
		diagnostics: sampleDiagnostics(),
		gates: []GateRow{
			{Name: "数据质量门", Status: "passed", Score: 100, Message: "数据完整"},
			{Name: "回测黄金集门", Status: "failed", Score: 60, Message: "黄金集偏离"},
		},
	}
	tt := ui.NewTester(func() { OpsPage(svc, nil)("") }, 1280, 1800)
	settle(tt)

	// The quick verification lives in the group of data quality, which
	// the page keeps closed until it is asked for.
	expandGroup(t, tt, "数据质量", 1800)
	if err := tt.Click("运行快速验证"); err != nil {
		t.Fatal(err)
	}
	settle(tt)

	if svc.verifyCalls != 1 {
		t.Fatalf("the page verified %d times, want one", svc.verifyCalls)
	}
	if !tt.HasText("黄金集偏离") {
		t.Fatalf("the page does not show what the verification found; texts %q", tt.Texts())
	}
}

// TestTheDiagnosticsAlwaysListTheFourSchedulers checks that the four
// background schedulers are listed even when they did not start, so that a
// missing one is visible.
func TestTheDiagnosticsAlwaysListTheFourSchedulers(t *testing.T) {
	facade := newCacheOnlyFacade(t, nil)

	view, err := facade.Diagnostics(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	names := make([]string, 0, len(view.Tasks))
	for _, task := range view.Tasks {
		names = append(names, task.Name)
	}
	for _, want := range []string{"observation", "automation", "method-health", "paradigm-alert"} {
		if !slices.Contains(names, want) {
			t.Fatalf("the diagnosis does not list the %s scheduler: %v", want, names)
		}
	}
	for _, task := range view.Tasks {
		if task.Kind != "调度器" && task.Kind != "手动任务" {
			t.Fatalf("the task %s has the kind %q", task.Name, task.Kind)
		}
	}
}

// TestTheOpsPageOpensOnTheDiagnosisOnly checks the grouping of the page:
// five groups of cards, the diagnosis of the system open and the other
// four waiting for the click that asks for them.
func TestTheOpsPageOpensOnTheDiagnosisOnly(t *testing.T) {
	svc := &fakeOps{diagnostics: sampleDiagnostics()}
	tt := ui.NewTester(func() { OpsPage(svc, nil)("") }, 1280, 1800)
	settle(tt)

	if !tt.HasText("收起运行诊断") {
		t.Fatalf("the diagnosis does not open with the page; texts %q", tt.Texts())
	}
	for _, name := range []string{"数据质量", "验收", "自动化", "资讯维护"} {
		if !tt.HasText("展开" + name) {
			t.Errorf("the group %s is not on the page as a closed group; texts %q", name, tt.Texts())
		}
	}
	for _, label := range []string{"运行快速验证", "重跑验收", "快照 ID", "抓取最新资讯", "重建关联"} {
		if tt.HasText(label) {
			t.Errorf("the page shows %q before its group is opened; texts %q", label, tt.Texts())
		}
	}
}

// TestTheOpsPageOpensTheNewsGroupForItsOwnWork checks that the group of
// news maintenance opens on its own button and runs the work it holds.
func TestTheOpsPageOpensTheNewsGroupForItsOwnWork(t *testing.T) {
	svc := &fakeOps{diagnostics: sampleDiagnostics()}
	tt := ui.NewTester(func() { OpsPage(svc, nil)("") }, 1280, 1800)
	settle(tt)

	expandGroup(t, tt, "资讯维护", 1800)
	if err := tt.Click("抓取最新资讯"); err != nil {
		t.Fatal(err)
	}
	settle(tt)

	if svc.newsFetches != 1 {
		t.Fatalf("the page fetched the news %d times, want one", svc.newsFetches)
	}
	if !tt.HasText("新增 3 条快讯") {
		t.Fatalf("the page does not say what the fetch found; texts %q", tt.Texts())
	}
}

// TestTheOpsPageScrollsAtNarrowHeight checks that the header of the page
// stays put and the groups of cards under it scroll at 960x640, so that
// the last group is reachable in a short window.
func TestTheOpsPageScrollsAtNarrowHeight(t *testing.T) {
	svc := &fakeOps{diagnostics: sampleDiagnostics()}
	tt := ui.NewTester(func() { OpsPage(svc, nil)("") }, 960, 640)
	settle(tt)

	headerBefore, ok := tt.Find("质量与验收")
	if !ok {
		t.Fatal("the header is not on the page")
	}
	lastBefore, ok := tt.Find("展开资讯维护")
	if !ok {
		t.Fatalf("the last group is not on the page; texts %q", tt.Texts())
	}
	// The body scrolls until the last group of cards is under the
	// pointer, the way a user reaches it in a short window.
	clickAfterScrollProbe(t, tt, "展开资讯维护", 640)

	headerAfter, ok := tt.Find("质量与验收")
	if !ok || headerAfter != headerBefore {
		t.Fatalf("the header scrolled with the body: before %v after %v (found=%v)", headerBefore, headerAfter, ok)
	}
	lastAfter, ok := tt.Find("展开资讯维护")
	if !ok || lastAfter.Y >= lastBefore.Y {
		t.Fatalf("the body did not scroll: last before %v after %v (found=%v)", lastBefore, lastAfter, ok)
	}
}

// clickAfterScrollProbe scrolls the body of a page until the label's
// centre is in the window, and leaves it there without clicking: it is
// how a test checks that an element below the fold can be reached.
func clickAfterScrollProbe(t *testing.T, tt *ui.Tester, label string, height float32) {
	t.Helper()
	for i := 0; i < 40; i++ {
		if r, ok := tt.Find(label); ok {
			c := r.Y + r.H/2
			if c >= 0 && c < height {
				return
			}
			if c < 0 {
				tt.Scroll(ui.Point{X: 480, Y: height / 2}, 0, -400)
				settle(tt)
				continue
			}
		}
		tt.Scroll(ui.Point{X: 480, Y: height / 2}, 0, 400)
		settle(tt)
	}
	t.Fatalf("cannot reach %q in the window", label)
}
