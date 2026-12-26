package desktop

import (
	"context"
	"sync"
	"testing"

	"github.com/egoist/mygo/ui"
	"github.com/sjzsdu/tongstock/internal/desktop/shell"
	"github.com/sjzsdu/tongstock/internal/methodregistry"
	"github.com/sjzsdu/tongstock/internal/methods"
)

// fakeMethodLibraryService 是方法库页面与详情页的替身：它给出两个分区
// 的数据，并记下向导提交上来的草稿。
type fakeMethodLibraryService struct {
	fakeActionService

	mu          sync.Mutex
	created     []methods.Draft
	revalidated []string
	updatedIDs  []string
	updated     []methods.Draft
	deleted     []string
}

func (f *fakeMethodLibraryService) MethodLibrary(context.Context) (MethodLibraryView, error) {
	return f.library, nil
}

func (f *fakeMethodLibraryService) MethodDetail(context.Context, string) (*MethodDetailView, error) {
	detail := f.detail
	return &detail, nil
}

func (f *fakeMethodLibraryService) CreateMethod(_ context.Context, draft methods.Draft) (<-chan SyncProgress, error) {
	f.mu.Lock()
	f.created = append(f.created, draft)
	f.mu.Unlock()
	ch := make(chan SyncProgress, 2)
	ch <- SyncProgress{Message: "「测试方法」验证完成，状态：未通过验证"}
	ch <- SyncProgress{Ended: true, Message: "「测试方法」验证完成，状态：未通过验证"}
	close(ch)
	return ch, nil
}

func (f *fakeMethodLibraryService) UpdateMethodRules(_ context.Context, id string, draft methods.Draft) (<-chan SyncProgress, error) {
	f.mu.Lock()
	f.revalidated = append(f.revalidated, id)
	f.updatedIDs = append(f.updatedIDs, id)
	f.updated = append(f.updated, draft)
	f.mu.Unlock()
	ch := make(chan SyncProgress, 1)
	ch <- SyncProgress{Ended: true, Message: "重跑完成"}
	close(ch)
	return ch, nil
}

func (f *fakeMethodLibraryService) RevalidateMethod(_ context.Context, id string) (<-chan SyncProgress, error) {
	f.mu.Lock()
	f.revalidated = append(f.revalidated, id)
	f.mu.Unlock()
	ch := make(chan SyncProgress, 1)
	ch <- SyncProgress{Ended: true, Message: "重跑完成"}
	close(ch)
	return ch, nil
}

func (f *fakeMethodLibraryService) DeleteMethod(_ context.Context, id string) error {
	f.mu.Lock()
	f.deleted = append(f.deleted, id)
	f.mu.Unlock()
	return nil
}

func (f *fakeMethodLibraryService) createdDrafts() []methods.Draft {
	f.mu.Lock()
	defer f.mu.Unlock()
	return append([]methods.Draft(nil), f.created...)
}

func (f *fakeMethodLibraryService) revalidatedIDs() []string {
	f.mu.Lock()
	defer f.mu.Unlock()
	return append([]string(nil), f.revalidated...)
}

func (f *fakeMethodLibraryService) updatedDrafts() ([]string, []methods.Draft) {
	f.mu.Lock()
	defer f.mu.Unlock()
	return append([]string(nil), f.updatedIDs...), append([]methods.Draft(nil), f.updated...)
}

func (f *fakeMethodLibraryService) deletedIDs() []string {
	f.mu.Lock()
	defer f.mu.Unlock()
	return append([]string(nil), f.deleted...)
}

// sampleMethodLibrary 是方法库的两个分区：两个在用的方法，一个没通过验证
// 的实验。
func sampleMethodLibrary() MethodLibraryView {
	sharpe := 0.62
	winRate := 0.542
	pct := 0.10
	stopLoss := -0.07
	takeProfit := 0.20
	entry := &methods.Expr{
		Type: methods.NodeAnd,
		Children: []*methods.Expr{
			{Type: methods.NodeCompare, Op: methods.CmpGT, Left: &methods.Expr{Type: methods.NodeIndicator, Indicator: "ma5"}, Right: &methods.Expr{Type: methods.NodeIndicator, Indicator: "ma10"}},
			{Type: methods.NodeCompare, Op: methods.CmpGT, Left: &methods.Expr{Type: methods.NodeIndicator, Indicator: "close"}, Right: &methods.Expr{Type: methods.NodeIndicator, Indicator: "ma20"}},
		},
	}
	reversal := &methods.Expr{Type: methods.NodeCompare, Op: methods.CmpLT, Left: &methods.Expr{Type: methods.NodeIndicator, Indicator: "bias20"}, Right: &methods.Expr{Type: methods.NodeConstant, Value: floatPtr(-0.12)}}
	return MethodLibraryView{
		Note:        methodLibraryNote,
		DataDate:    "2026-12-21",
		Counts:      MethodCounts{InUse: 1, Observing: 1, Failed: 1, Total: 3},
		EmptyReason: "1 个实验都登记在库里，但没有一个通过机器验证门槛 —— 所以今天选不出票。",
		Active: []MethodSummary{
			{
				ID: "m1", Name: "均线多头排列", FamilyID: "seed-ma_alignment",
				Status: "verified", StatusLabel: "在用", StatusTone: "ok",
				RuleLine:   "MA5>MA10>MA20 且收盘站上 MA20 时买入；跌破 MA10 离场",
				Universe:   "全市场可用股",
				UniverseID: "universe_usable",
				Holding:    "3-20个交易日",
				HitsToday:  3,
				UpdatedAt:  "2026-12-21",
				Scope:      methods.Scope{Universe: "universe_usable", ExcludeST: true, MaxPositions: 10},
				Rules: &methodregistry.CardRules{
					EntryRule: entry,
					Position:  &methods.PosRule{Mode: "pct_equity", PctEquity: &pct},
					Holding:   &methods.HoldingRule{MinDays: 3, MaxDays: 20, StopLoss: &stopLoss, TakeProfit: &takeProfit},
				},
				Outcome: methods.OutcomeRule{HorizonDays: 10, PriceBasis: "close", Success: "price_gte_target"},
				Evidence: MethodEvidenceView{
					OOSTrades: 1137, WinRate: &winRate, Return: 0.082, Sharpe: &sharpe,
					Verdict: "已通过验证，参与今天的选股",
				},
			},
			{
				ID: "m2", Name: "放量回踩", FamilyID: "seed-vol_dryup_pullback",
				Status: "observing", StatusLabel: "观察中", StatusTone: "attention",
				RuleLine:  "站上 20 日线且回踩 5 日线、5 日量比低于 0.6 时买入",
				Universe:  "全市场可用股",
				Holding:   "3-20个交易日",
				UpdatedAt: "2026-12-20",
				Evidence:  MethodEvidenceView{OOSTrades: 397, Return: -0.001, Verdict: "已通过验证，正在积累前向样本"},
			},
		},
		Experiments: []MethodSummary{
			{
				ID: "m3", Name: "超跌反弹", FamilyID: "seed-bias20_reversal",
				Status: "rejected", StatusLabel: "未通过验证", StatusTone: "muted",
				RuleLine:   "20 日乖离率低于 -12% 且当日收在振幅高位时买入",
				Universe:   "全市场可用股",
				UniverseID: "universe_usable",
				UpdatedAt:  "2026-12-19",
				Scope:      methods.Scope{Universe: "universe_usable", ExcludeST: true},
				Rules: &methodregistry.CardRules{
					EntryRule: reversal,
					Position:  &methods.PosRule{Mode: "pct_equity", PctEquity: &pct},
					Holding:   &methods.HoldingRule{MinDays: 3, MaxDays: 20, StopLoss: &stopLoss, TakeProfit: &takeProfit},
				},
				Outcome: methods.OutcomeRule{HorizonDays: 10},
				Evidence: MethodEvidenceView{
					OOSTrades: 162, Return: 0.0008,
					Verdict: "样本外夏普 0.25，未达 样本外夏普 ≥ 0.50",
					Gates: []methodregistry.GateResult{
						{Name: "样本外交易", Threshold: "≥ 8 笔", Actual: "162 笔", Passed: true, Known: true, Severity: "hard"},
						{Name: "样本外夏普", Threshold: "≥ 0.50", Actual: "0.25", Passed: false, Known: true, Severity: "hard"},
					},
					Advice: []string{"样本外夏普 0.25 未达 0.50：可尝试放宽持有期到 20 日以上，再验证一次。"},
				},
			},
		},
	}
}

// floatPtr 是一个浮点数的地址，写测试数据里的常量用。
func floatPtr(v float64) *float64 { return &v }

// sampleMethodDetail 是详情页的数据：一个没通过验证的方法。
func sampleMethodDetail() MethodDetailView {
	library := sampleMethodLibrary()
	detail := MethodDetailView{
		MethodSummary: library.Experiments[0],
		Versions: []MethodVersionView{
			{Version: 1, CreatedAt: "2026-12-19", Verdict: "验证未通过", Reason: "样本外夏普低于 0.5"},
		},
	}
	return detail
}

// The library page shows the methods that take part in today's selection as
// cards: what the method does, what its evidence says and what it selected.
func TestTheMethodsPageShowsTheMethodsThatTakePartInTodaysSelection(t *testing.T) {
	svc := &fakeMethodLibraryService{fakeActionService: fakeActionService{pages: map[string]PageData{}, library: sampleMethodLibrary()}}
	tt := ui.NewTester(func() { MethodsPage(svc)("") }, 1280, 800)
	settle(tt)

	for _, want := range []string{
		"我的方法（参与今日选股）",
		"均线多头排列",
		"MA5>MA10>MA20 且收盘站上 MA20 时买入；跌破 MA10 离场",
		"样本外 1137 笔",
		"今天命中 3 只",
		"放量回踩",
	} {
		if !tt.HasText(want) {
			t.Errorf("the page does not show %q; texts %q", want, tt.Texts())
		}
	}
}

// The experiments — the methods that did not pass validation — are folded
// away: a wall of rejections is not what the user came to see.
func TestTheMethodsPageFoldsTheExperimentsAway(t *testing.T) {
	svc := &fakeMethodLibraryService{fakeActionService: fakeActionService{pages: map[string]PageData{}, library: sampleMethodLibrary()}}
	tt := ui.NewTester(func() { MethodsPage(svc)("") }, 1280, 800)
	settle(tt)

	if !tt.HasText("实验与未通过验证（1）") {
		t.Fatalf("the page does not offer the experiments; texts %q", tt.Texts())
	}
	if tt.HasText("超跌反弹") {
		t.Fatalf("the experiment is shown before it is asked for; texts %q", tt.Texts())
	}
	if err := tt.Click("展开实验与未通过验证（1）"); err != nil {
		t.Fatalf("the experiments cannot be opened: %v", err)
	}
	settle(tt)
	if !tt.HasText("超跌反弹") {
		t.Fatalf("the experiment is still hidden; texts %q", tt.Texts())
	}
	if !tt.HasText("未通过验证") {
		t.Fatalf("the experiment does not say that it did not pass validation; texts %q", tt.Texts())
	}
}

// Clicking a method opens its own page: the detail is a route of its own,
// not a card that appears inside the list.
func TestTheMethodsPageOpensTheDetailPageOfAMethod(t *testing.T) {
	svc := &fakeMethodLibraryService{fakeActionService: fakeActionService{pages: map[string]PageData{}, library: sampleMethodLibrary()}}
	var routes []string
	navigate := func(path string) { routes = append(routes, path) }
	tt := ui.NewTester(func() { MethodsPageWithNavigate(svc, navigate)("") }, 1280, 800)
	settle(tt)

	if err := tt.Click("查看详情 →"); err != nil {
		t.Fatalf("the card has no button to the detail page: %v", err)
	}
	settle(tt)
	if len(routes) != 1 || routes[0] != "/methods/m1" {
		t.Fatalf("the page went to %v, want [/methods/m1]", routes)
	}
}

// 向导第 2 步的每个控件都要有看得见的标签：只写占位符，用户不知道
// 「例如 50」是市值下限还是别的。
func TestTheWizardScopeStepShowsVisibleLabels(t *testing.T) {
	svc := &fakeMethodLibraryService{fakeActionService: fakeActionService{library: sampleMethodLibrary()}}
	tt := ui.NewTester(func() { MethodsPage(svc)("") }, 1280, 800)
	settle(tt)

	if err := tt.Click("新增方法"); err != nil {
		t.Fatalf("the page has no add button: %v", err)
	}
	settle(tt)
	if err := tt.Click("下一步"); err != nil {
		t.Fatalf("the wizard has no next button: %v", err)
	}
	settle(tt)

	for _, want := range []string{"市场状态", "市值下限（亿元）", "市值上限（亿元）", "最多同时持有几只"} {
		if !tt.HasText(want) {
			t.Errorf("the scope step does not show the label %q; texts %q", want, tt.Texts())
		}
	}
}

// 方法详情的路由真的挂上了：从方法库点「查看详情 →」会离开方法库，落到
// 这个方法自己的页面，而不是占位页。
func TestTheMountedMethodsRouteOpensTheDetailPage(t *testing.T) {
	svc := &fakeMethodLibraryService{fakeActionService: fakeActionService{
		library: sampleMethodLibrary(), detail: sampleMethodDetail(),
	}}
	sh := shell.New(shell.Options{})
	MountActionPages(sh, svc)
	tt := ui.NewTester(sh.View(), 1280, 800)
	settle(tt)

	sh.Navigate(shell.RouteMethods)
	settle(tt)
	if err := tt.Click("查看详情 →"); err != nil {
		t.Fatalf("the card has no way to the detail page: %v", err)
	}
	settle(tt)
	if got := sh.Router().Path(); got != "/methods/m1" {
		t.Fatalf("the page went to %q, want %q", got, "/methods/m1")
	}
	if tt.HasText("页面内容尚未接入。") {
		t.Fatalf("the detail route is not mounted; texts %q", tt.Texts())
	}
	if !tt.HasText("证据（样本外）") {
		t.Fatalf("the detail page did not show; texts %q", tt.Texts())
	}
}

// When no method has passed validation, the page says so plainly and says
// what to do next.
func TestTheMethodsPageSaysThatNoMethodHasPassedValidation(t *testing.T) {
	library := sampleMethodLibrary()
	library.Active = nil
	library.Counts = MethodCounts{Failed: 1, Total: 1}
	svc := &fakeMethodLibraryService{fakeActionService: fakeActionService{pages: map[string]PageData{}, library: library}}
	tt := ui.NewTester(func() { MethodsPage(svc)("") }, 1280, 800)
	settle(tt)

	if !tt.HasText("还没有在用的方法") {
		t.Fatalf("the page does not say that no method is in use; texts %q", tt.Texts())
	}
	if !tt.HasText("没有一个通过机器验证门槛") {
		t.Fatalf("the page does not say why there is no method; texts %q", tt.Texts())
	}
}

// A method is created through the wizard: the user fills the steps, and
// the draft — not a JSON blob — reaches the service.
func TestTheMethodsPageAddsAMethodThroughTheWizard(t *testing.T) {
	svc := &fakeMethodLibraryService{fakeActionService: fakeActionService{pages: map[string]PageData{}, library: sampleMethodLibrary()}}
	tt := ui.NewTester(func() { MethodsPage(svc)("") }, 1280, 800)
	settle(tt)

	if err := tt.Click("新增方法"); err != nil {
		t.Fatalf("the page has no add button: %v", err)
	}
	settle(tt)
	if !tt.HasText("第 1 步 · 起名与说明") {
		t.Fatalf("the wizard did not open; texts %q", tt.Texts())
	}
	if err := tt.Focus("方法名称输入"); err != nil {
		t.Fatalf("the wizard has no name field: %v", err)
	}
	tt.Type("测试方法")
	settle(tt)

	for i := 0; i < 5; i++ {
		if err := tt.Click("下一步"); err != nil {
			t.Fatalf("the wizard has no next button on step %d: %v", i, err)
		}
		settle(tt)
	}
	if !tt.HasText("第 6 步 · 怎么算成功") {
		t.Fatalf("the wizard did not reach the last step; texts %q", tt.Texts())
	}
	if err := tt.Click("编译检查"); err != nil {
		t.Fatalf("the wizard has no compile check: %v", err)
	}
	settle(tt)
	if !tt.HasText("编译检查与验证") {
		t.Fatalf("the wizard did not show the compile check; texts %q", tt.Texts())
	}
	if err := tt.Click("开始真实回测验证"); err != nil {
		t.Fatalf("the wizard has no verify button: %v", err)
	}
	settleUntil(tt, func() bool { return len(svc.createdDrafts()) > 0 })

	drafts := svc.createdDrafts()
	if len(drafts) != 1 {
		t.Fatalf("the wizard sent %d drafts, want 1", len(drafts))
	}
	if drafts[0].Name != "测试方法" {
		t.Fatalf("the draft carries the name %q, want the typed one", drafts[0].Name)
	}
	if drafts[0].Entry == nil {
		t.Fatal("the draft carries no entry rule")
	}
	if drafts[0].PositionPct == nil || *drafts[0].PositionPct <= 0 || *drafts[0].PositionPct > 1 {
		t.Fatalf("the draft carries the position %v, want a fraction of the equity", drafts[0].PositionPct)
	}
}

// The detail page shows the gates one by one: the threshold, the value the
// method actually reached, and whether it passed.
func TestTheMethodDetailPageShowsTheGatesAndTheAdvice(t *testing.T) {
	svc := &fakeMethodLibraryService{fakeActionService: fakeActionService{pages: map[string]PageData{}, library: sampleMethodLibrary(), detail: sampleMethodDetail()}}
	tt := ui.NewTester(func() { MethodDetailPage(svc, nil)("m3") }, 1280, 800)
	settle(tt)

	for _, want := range []string{
		"门槛对照",
		"样本外夏普",
		"≥ 0.50",
		"0.25",
		"下一步",
		"放宽持有期",
	} {
		if !tt.HasText(want) {
			t.Errorf("the detail page does not show %q; texts %q", want, tt.Texts())
		}
	}
}

// 每个方法都带着三个操作：重新验证、编辑、删除。按钮在卡片上和实验表格
// 的「操作」列里都有，无障碍标签带上方法名，读屏也知道动的是哪一个。
func TestTheMethodsPageOffersTheOperationsOfAMethod(t *testing.T) {
	svc := &fakeMethodLibraryService{fakeActionService: fakeActionService{pages: map[string]PageData{}, library: sampleMethodLibrary()}}
	tt := ui.NewTester(func() { MethodsPage(svc)("") }, 1280, 800)
	settle(tt)

	for _, want := range []string{"重新验证 均线多头排列", "编辑 均线多头排列", "删除 均线多头排列"} {
		if _, ok := tt.AccessNamed(want); !ok {
			t.Errorf("the card has no %q; texts %q", want, tt.Texts())
		}
	}

	if err := tt.Click("重新验证 均线多头排列"); err != nil {
		t.Fatalf("the card cannot revalidate its method: %v", err)
	}
	settleUntil(tt, func() bool { return len(svc.revalidatedIDs()) > 0 })
	if got := svc.revalidatedIDs(); len(got) != 1 || got[0] != "m1" {
		t.Fatalf("the page revalidated %q, want [m1]", got)
	}

	if err := tt.Click("展开实验与未通过验证（1）"); err != nil {
		t.Fatalf("the experiments cannot be opened: %v", err)
	}
	settle(tt)
	if !tt.HasText("操作") {
		t.Fatalf("the experiments table has no operation column; texts %q", tt.Texts())
	}
	for _, want := range []string{"重新验证 超跌反弹", "编辑 超跌反弹", "删除 超跌反弹"} {
		if _, ok := tt.AccessNamed(want); !ok {
			t.Errorf("the table row has no %q; texts %q", want, tt.Texts())
		}
	}
}

// 表格里的删除先问一次：确认之后才真的删掉，取消什么也不做。
func TestTheMethodsPageDeletesOneMethodAfterConfirmation(t *testing.T) {
	svc := &fakeMethodLibraryService{fakeActionService: fakeActionService{pages: map[string]PageData{}, library: sampleMethodLibrary()}}
	tt := ui.NewTester(func() { MethodsPage(svc)("") }, 1280, 800)
	settle(tt)

	if err := tt.Click("展开实验与未通过验证（1）"); err != nil {
		t.Fatalf("the experiments cannot be opened: %v", err)
	}
	settle(tt)
	// 折叠区在卡片下面：先滚到表格，再点行里的删除。
	tt.Scroll(ui.Point{X: 480, Y: 600}, 0, 800)
	settle(tt)
	if err := tt.Click("删除 超跌反弹"); err != nil {
		t.Fatalf("the table row has no delete: %v", err)
	}
	settle(tt)
	if !tt.HasText("将删除「超跌反弹」及其版本记录") {
		t.Fatalf("the confirmation does not name the method; texts %q", tt.Texts())
	}
	if len(svc.deletedIDs()) != 0 {
		t.Fatalf("the page deleted %q before the confirmation", svc.deletedIDs())
	}
	if err := tt.Click("确认"); err != nil {
		t.Fatalf("the confirmation cannot be accepted: %v", err)
	}
	settleUntil(tt, func() bool { return len(svc.deletedIDs()) > 0 })
	if got := svc.deletedIDs(); len(got) != 1 || got[0] != "m3" {
		t.Fatalf("the page deleted %q, want [m3]", got)
	}
}

// 编辑把方法当前的规则反解到表单：名字、股票池、仓位和证据口径都在，
// 保存走的是「改规则重验」，新草稿里不会丢掉表单没展示的字段。
func TestTheMethodsPageEditsAMethodFromItsOwnRules(t *testing.T) {
	svc := &fakeMethodLibraryService{fakeActionService: fakeActionService{pages: map[string]PageData{}, library: sampleMethodLibrary()}}
	tt := ui.NewTester(func() { MethodsPage(svc)("") }, 1280, 800)
	settle(tt)

	if err := tt.Click("编辑 均线多头排列"); err != nil {
		t.Fatalf("the card has no edit button: %v", err)
	}
	settle(tt)
	if !tt.HasText("编辑方法") {
		t.Fatalf("the edit form did not open; texts %q", tt.Texts())
	}
	if err := tt.Focus("编辑方法名称"); err != nil {
		t.Fatalf("the edit form has no name field: %v", err)
	}
	tt.Type("改")
	settle(tt)
	if err := tt.Click("保存并重新验证"); err != nil {
		t.Fatalf("the edit form has no save button: %v", err)
	}
	settleUntil(tt, func() bool {
		ids, _ := svc.updatedDrafts()
		return len(ids) > 0
	})

	ids, drafts := svc.updatedDrafts()
	if len(ids) != 1 || ids[0] != "m1" {
		t.Fatalf("the page updated %q, want [m1]", ids)
	}
	d := drafts[0]
	if d.Name != "均线多头排列改" {
		t.Fatalf("the draft carries the name %q, want the edited one", d.Name)
	}
	if d.Universe != "universe_usable" {
		t.Fatalf("the draft lost the stock pool: %q", d.Universe)
	}
	if d.Entry == nil {
		t.Fatal("the draft lost the entry rule")
	}
	if d.Outcome.HorizonDays != 10 {
		t.Fatalf("the draft lost the outcome label: %+v", d.Outcome)
	}
	if d.PositionPct == nil || *d.PositionPct != 0.10 {
		t.Fatalf("the draft lost the position: %v", d.PositionPct)
	}
	if d.StopLossPct == nil || *d.StopLossPct != -0.07 {
		t.Fatalf("the draft lost the stop loss: %v", d.StopLossPct)
	}
	if d.HoldingMaxDays != 20 {
		t.Fatalf("the draft lost the holding period: %d", d.HoldingMaxDays)
	}
}

// fakeMethodHitAdder is the method library service plus the write path of
// 今天选出了什么: it records every add the detail page sends to 每日复盘 and
// 自选股.
type fakeMethodHitAdder struct {
	fakeMethodLibraryService
	addMu sync.Mutex
	codes [][]string
	notes []string
}

func (f *fakeMethodHitAdder) AddHitsToReview(_ context.Context, codes []string, note string) (ScreenAddResult, error) {
	f.addMu.Lock()
	f.codes = append(f.codes, append([]string(nil), codes...))
	f.notes = append(f.notes, note)
	f.addMu.Unlock()
	return ScreenAddResult{Message: "已加入复盘"}, nil
}

func (f *fakeMethodHitAdder) AddHitsToWatchlist(_ context.Context, codes []string, note string) (ScreenAddResult, error) {
	f.addMu.Lock()
	f.codes = append(f.codes, append([]string(nil), codes...))
	f.notes = append(f.notes, note)
	f.addMu.Unlock()
	return ScreenAddResult{Message: "已加入自选"}, nil
}

func (f *fakeMethodHitAdder) added() ([][]string, []string) {
	f.addMu.Lock()
	defer f.addMu.Unlock()
	return append([][]string(nil), f.codes...), append([]string(nil), f.notes...)
}

// newFakeMethodHitAdder 是带今日命中的方法详情替身：命中落在最近一次选股的
// 数据日期上。
func newFakeMethodHitAdder(hits ...MethodHit) *fakeMethodHitAdder {
	detail := sampleMethodDetail()
	detail.DataDate = "2026-12-16"
	detail.TodayHits = hits
	return &fakeMethodHitAdder{
		fakeMethodLibraryService: fakeMethodLibraryService{
			fakeActionService: fakeActionService{pages: map[string]PageData{}, detail: detail},
		},
	}
}

// 今天选出了什么 的每一只都能单独加入复盘，来源自动写成方法名和数据
// 日期，不用用户手填。
func TestTheMethodDetailPageAddsOneHitToReview(t *testing.T) {
	svc := newFakeMethodHitAdder(MethodHit{Rank: 1, Code: "000001", Action: "buy"})
	tt := ui.NewTester(func() { MethodDetailPage(svc, nil)("m1") }, 1280, 800)
	settle(tt)

	if !tt.HasText("今天选出了什么 · 1 只") {
		t.Fatalf("the page does not show today's hit; texts %q", tt.Texts())
	}
	// 这张卡在长页的底部：滚到它那里，行才排得出来。
	tt.Scroll(ui.Point{X: 480, Y: 600}, 0, 900)
	settle(tt)
	if err := tt.Click("加复盘 000001"); err != nil {
		t.Fatalf("the hit row has no add button: %v", err)
	}
	settleUntil(tt, func() bool { return tt.HasText("已加入复盘") })

	codes, notes := svc.added()
	if len(codes) != 1 || len(codes[0]) != 1 || codes[0][0] != "000001" {
		t.Fatalf("the row add sent %v, want 000001", codes)
	}
	want := "方法选出：" + svc.detail.Name + "（2026-12-16）"
	if len(notes) != 1 || notes[0] != want {
		t.Fatalf("the row add sent note %v, want %q", notes, want)
	}
}

// 今天选出了什么 的每一只都能单独加入自选，来源自动写成方法名和数据
// 日期，不用用户手填。
func TestTheMethodDetailPageAddsOneHitToWatchlist(t *testing.T) {
	svc := newFakeMethodHitAdder(MethodHit{Rank: 1, Code: "000001", Action: "buy"})
	tt := ui.NewTester(func() { MethodDetailPage(svc, nil)("m1") }, 1280, 800)
	settle(tt)

	if !tt.HasText("今天选出了什么 · 1 只") {
		t.Fatalf("the page does not show today's hit; texts %q", tt.Texts())
	}
	// 这张卡在长页的底部：滚到它那里，行才排得出来。
	tt.Scroll(ui.Point{X: 480, Y: 600}, 0, 900)
	settle(tt)
	if err := tt.Click("加自选 000001"); err != nil {
		t.Fatalf("the hit row has no add button: %v", err)
	}
	settleUntil(tt, func() bool { return tt.HasText("已加入自选") })

	codes, notes := svc.added()
	if len(codes) != 1 || len(codes[0]) != 1 || codes[0][0] != "000001" {
		t.Fatalf("the row add sent %v, want 000001", codes)
	}
	want := "方法选出：" + svc.detail.Name + "（2026-12-16）"
	if len(notes) != 1 || notes[0] != want {
		t.Fatalf("the row add sent note %v, want %q", notes, want)
	}
}

// 选中的多只命中可以一次批量加入复盘。
func TestTheMethodDetailPageBatchAddsChosenHitsToReview(t *testing.T) {
	svc := newFakeMethodHitAdder(
		MethodHit{Rank: 1, Code: "000001", Action: "buy"},
		MethodHit{Rank: 2, Code: "600519", Action: "watch"},
	)
	tt := ui.NewTester(func() { MethodDetailPage(svc, nil)("m1") }, 1280, 800)
	settle(tt)
	tt.Scroll(ui.Point{X: 480, Y: 600}, 0, 900)
	settle(tt)

	if err := tt.Click("#1"); err != nil {
		t.Fatal(err)
	}
	settle(tt)
	tt.HoldModifiers(ui.Cmd)
	if err := tt.Click("#2"); err != nil {
		t.Fatal(err)
	}
	tt.HoldModifiers(0)
	settle(tt)
	if !tt.HasText("批量加复盘 (2)") {
		t.Fatalf("the two hits were not chosen; texts %q", tt.Texts())
	}
	if err := tt.Click("批量加复盘 (2)"); err != nil {
		t.Fatal(err)
	}
	settleUntil(tt, func() bool { return tt.HasText("已加入复盘") })

	codes, notes := svc.added()
	if len(codes) != 1 || len(codes[0]) != 2 || codes[0][0] != "000001" || codes[0][1] != "600519" {
		t.Fatalf("the batch add sent %v, want both chosen codes", codes)
	}
	want := "方法选出：" + svc.detail.Name + "（2026-12-16）"
	if len(notes) != 1 || notes[0] != want {
		t.Fatalf("the batch add sent note %v, want %q", notes, want)
	}
}

// 选中的多只命中可以一次批量加入自选。
func TestTheMethodDetailPageBatchAddsChosenHitsToWatchlist(t *testing.T) {
	svc := newFakeMethodHitAdder(
		MethodHit{Rank: 1, Code: "000001", Action: "buy"},
		MethodHit{Rank: 2, Code: "600519", Action: "watch"},
	)
	tt := ui.NewTester(func() { MethodDetailPage(svc, nil)("m1") }, 1280, 800)
	settle(tt)
	tt.Scroll(ui.Point{X: 480, Y: 600}, 0, 900)
	settle(tt)

	if err := tt.Click("#1"); err != nil {
		t.Fatal(err)
	}
	settle(tt)
	tt.HoldModifiers(ui.Cmd)
	if err := tt.Click("#2"); err != nil {
		t.Fatal(err)
	}
	tt.HoldModifiers(0)
	settle(tt)
	if !tt.HasText("批量加自选 (2)") {
		t.Fatalf("the two hits were not chosen; texts %q", tt.Texts())
	}
	if err := tt.Click("批量加自选 (2)"); err != nil {
		t.Fatal(err)
	}
	settleUntil(tt, func() bool { return tt.HasText("已加入自选") })

	codes, notes := svc.added()
	if len(codes) != 1 || len(codes[0]) != 2 || codes[0][0] != "000001" || codes[0][1] != "600519" {
		t.Fatalf("the batch add sent %v, want both chosen codes", codes)
	}
	want := "方法选出：" + svc.detail.Name + "（2026-12-16）"
	if len(notes) != 1 || notes[0] != want {
		t.Fatalf("the batch add sent note %v, want %q", notes, want)
	}
}
