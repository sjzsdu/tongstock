package desktop

import (
	"context"
	"slices"
	"testing"

	"github.com/egoist/mygo/ui"
)

// fakeOps is the service of the 质量与验收 page: it holds the gates, the
// acceptance and the diagnosis, and says what the page ran.
type fakeOps struct {
	gates       []GateRow
	acceptance  []AcceptanceRow
	diagnostics DiagnosticsView
	verifyCalls int
	acceptCalls int
	unlocked    []string
	automations int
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

// TestTheOpsPageShowsTheDiagnosis checks the diagnosis section: the
// watermarks, the counts, the paradigm alerts and the background tasks.
func TestTheOpsPageShowsTheDiagnosis(t *testing.T) {
	svc := &fakeOps{diagnostics: sampleDiagnostics()}
	tt := ui.NewTester(func() { OpsPage(svc)("") }, 1280, 1800)
	settle(tt)

	for _, want := range []string{
		"最新日线", "2026-12-18", "snap-1", "ready", "99.50%",
		"方法数量", "自选股数量", "股票池数量",
		"范式 p1 贵州茅台 buy", "MA5 上穿 MA10",
		"observation", "调度器", "desktop-sync", "手动任务", "同步超时",
	} {
		if !tt.HasText(want) {
			t.Errorf("the page does not show %q; texts %q", want, tt.Texts())
		}
	}
}

// TestTheOpsPageAsksBeforeItUnlocksTheTaskLock checks that the unlock of a
// stuck job asks first.
func TestTheOpsPageAsksBeforeItUnlocksTheTaskLock(t *testing.T) {
	svc := &fakeOps{diagnostics: sampleDiagnostics()}
	tt := ui.NewTester(func() { OpsPage(svc)("") }, 1280, 1800)
	settle(tt)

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
	tt := ui.NewTester(func() { OpsPage(svc)("") }, 1280, 1800)
	settle(tt)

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
	tt := ui.NewTester(func() { OpsPage(svc)("") }, 1280, 1800)
	settle(tt)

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
