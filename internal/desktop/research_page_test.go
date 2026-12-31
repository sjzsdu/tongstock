package desktop

import (
	"context"
	"fmt"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"
	"github.com/sjzsdu/tongstock/internal/app/stockdata"
	"github.com/sjzsdu/tongstock/internal/methodresearch"
	"github.com/sjzsdu/tongstock/pkg/config"
)

// fakeResearch is the workbench's service in memory: it answers the gate, the
// history and one saved result, and hands the page a channel the test drives.
type fakeResearch struct {
	cfg       ResearchConfig
	history   []ResearchSummary
	details   map[string]*methodresearch.ResearchResult
	listErr   error
	detailErr error
	runErr    error
	progress  chan ResearchProgress
	inputs    []ResearchInput
	runs      int
	cancels   int
	opened    []string
}

func (f *fakeResearch) ResearchConfig() ResearchConfig { return f.cfg }

func (f *fakeResearch) RunResearch(_ context.Context, in ResearchInput) (<-chan ResearchProgress, error) {
	if f.runErr != nil {
		return nil, f.runErr
	}
	f.runs++
	f.inputs = append(f.inputs, in)
	if f.progress == nil {
		f.progress = make(chan ResearchProgress, 8)
	}
	return f.progress, nil
}

func (f *fakeResearch) CancelResearch() { f.cancels++ }

func (f *fakeResearch) ListResearch(context.Context) ([]ResearchSummary, error) {
	return f.history, f.listErr
}

func (f *fakeResearch) ResearchDetail(_ context.Context, id string) (*methodresearch.ResearchResult, error) {
	if f.detailErr != nil {
		return nil, f.detailErr
	}
	result, ok := f.details[id]
	if !ok {
		return nil, fmt.Errorf("研究 %s 不存在", id)
	}
	return result, nil
}

func (f *fakeResearch) OpenResearchSource(url string) error {
	f.opened = append(f.opened, url)
	return nil
}

func availableResearchConfig() ResearchConfig {
	return ResearchConfig{
		Available: true, Provider: "deepseek", Model: "deepseek-chat",
		Timeout: "1m30s", APIKeyEnv: "DEEPSEEK_API_KEY", KeyPresent: true,
	}
}

// sampleResearchResult is one complete, fully cited result, shaped like the
// turtle case of the domain tests.
func sampleResearchResult() *methodresearch.ResearchResult {
	result := &methodresearch.ResearchResult{
		ResearchID: "method-research-1",
		FamilyID:   "method-family-turtle",
		Input:      methodresearch.ResearchInput{Kind: methodresearch.InputName, Value: "海龟交易法", StockCode: "600519"},
		MethodName: "海龟交易法 System 1",
		Status:     methodresearch.StatusComplete,
		CreatedAt:  time.Date(2026, 8, 2, 9, 30, 0, 0, time.UTC),
		Sources: []methodresearch.SourceDocument{
			{ID: "turtletrader", URL: "https://www.turtletrader.com/rules/", Title: "The Original Turtle Trading Rules", Publisher: "TurtleTrader", RetrievedAt: time.Date(2026, 8, 2, 9, 0, 0, 0, time.UTC), Tier: methodresearch.TierSecondary},
			{ID: "followingtrend", URL: "https://www.followingthetrend.com/rules", Title: "Original Turtle Rules", Publisher: "Following the Trend", RetrievedAt: time.Date(2026, 8, 2, 9, 1, 0, 0, time.UTC), Tier: methodresearch.TierSecondary},
		},
		Citations: []methodresearch.Citation{{ID: "c-entry", SourceID: "turtletrader", Locator: "The Rules / System One", Excerpt: "突破此前20日最高价"}},
		Compilations: []methodresearch.CompilationReport{{
			FamilyID: "method-family-turtle", VariantID: "system-1-long", Executable: true,
		}},
		ValidationJobs: []methodresearch.ValidationHandoff{{
			JobID: "method-research-1:system-1-long", FamilyID: "method-family-turtle",
			VariantID: "system-1-long", MethodHash: "method-hash", StockCode: "600519",
			Scope: "single_stock", Status: "queued",
		}},
	}
	result.ResultHash = result.ComputeHash()
	return result
}

// sampleConflictResult keeps two source values of one key apart, the way a
// real source conflict does.
func sampleConflictResult() *methodresearch.ResearchResult {
	result := &methodresearch.ResearchResult{
		ResearchID: "method-research-2",
		FamilyID:   "method-family-overnight",
		Input:      methodresearch.ResearchInput{Kind: methodresearch.InputName, Value: "隔夜套利法"},
		MethodName: "隔夜套利法",
		Status:     methodresearch.StatusConflict,
		CreatedAt:  time.Date(2026, 8, 3, 10, 0, 0, 0, time.UTC),
		Sources: []methodresearch.SourceDocument{
			{ID: "sina-laohe", URL: "https://www.sina.cn/news/detail/5319853612204726.html", Title: "隔夜套利法", Publisher: "长红持筹者老何", RetrievedAt: time.Date(2026, 8, 3, 9, 0, 0, 0, time.UTC), Tier: methodresearch.TierSecondary},
			{ID: "sina-caijiajia", URL: "https://www.sina.cn/news/detail/5290792584480386.html", Title: "隔夜持股法步骤解析", Publisher: "财佳佳V", RetrievedAt: time.Date(2026, 8, 3, 9, 1, 0, 0, time.UTC), Tier: methodresearch.TierSecondary},
		},
		Conflicts: []methodresearch.Conflict{{
			Key: "market.max_cap_cny", ClaimIDs: []string{"cap-200", "cap-300"}, Values: []string{"200亿元", "300亿元"},
		}},
		Compilations: []methodresearch.CompilationReport{{
			FamilyID: "method-family-overnight", VariantID: "secondary-cap-200", Executable: false,
			Blockers: []string{"variant must choose exactly one value for conflict market.max_cap_cny"},
		}},
	}
	result.ResultHash = result.ComputeHash()
	return result
}

// openNewResearch opens the dialog the workbench starts a run in.
func openNewResearch(t *testing.T, tt *ui.Tester) {
	t.Helper()
	if err := tt.Click("新建研究"); err != nil {
		t.Fatal(err)
	}
	settle(tt)
}

// TestResearchPageNeedsAConfiguredModel is the configuration gate: the reason,
// the way to the settings page, and a start button that takes no click.
func TestResearchPageNeedsAConfiguredModel(t *testing.T) {
	cfg := ResearchConfig{
		Provider: "deepseek", Model: "deepseek-chat", Timeout: "1m30s", APIKeyEnv: "DEEPSEEK_API_KEY",
		Reason: "需要先配置模型：环境变量 DEEPSEEK_API_KEY 未设置或为空",
	}
	svc := &fakeResearch{cfg: cfg}
	var routes []string
	page := researchPage(svc, func(path string) { routes = append(routes, path) })
	tt := ui.NewTester(func() { page("") }, 1280, 900)
	settle(tt)

	if !tt.HasText("需要先配置模型") || !tt.HasText(cfg.Reason) {
		t.Fatalf("the gate does not explain itself; texts %q", tt.Texts())
	}
	openNewResearch(t, tt)
	// Opening the dialog resets the page to /research, which the shell
	// ignores as the page it is already on; the recorder here does not.
	routes = nil
	info, ok := tt.AccessNamed("开始研究")
	if !ok {
		t.Fatalf("the form has no start button; texts %q", tt.Texts())
	}
	if !info.Disabled {
		t.Fatalf("the start button is enabled without a model")
	}
	if err := tt.Click("开始研究"); err == nil {
		// A click that lands must not start anything either.
		if svc.runs != 0 {
			t.Fatalf("a run started without a configured model")
		}
	}
	if err := tt.Click("取消"); err != nil {
		t.Fatal(err)
	}
	settle(tt)

	if err := tt.Click("去配置"); err != nil {
		t.Fatal(err)
	}
	if len(routes) != 1 || routes[0] != "/settings" {
		t.Fatalf("去配置 went to %v, want /settings", routes)
	}
}

// TestResearchPageShowsTheRunAndRefusesADoubleSubmit is the running state: the
// stage, the timer, the cancel button and one submission at a time.
func TestResearchPageShowsTheRunAndRefusesADoubleSubmit(t *testing.T) {
	svc := &fakeResearch{cfg: availableResearchConfig(), progress: make(chan ResearchProgress, 8)}
	page := researchPage(svc, nil)
	tt := ui.NewTester(func() { page("") }, 1280, 900)
	settle(tt)

	openNewResearch(t, tt)
	if err := tt.Focus("研究输入"); err != nil {
		t.Fatal(err)
	}
	tt.Type("海龟交易法")
	if err := tt.Click("开始研究"); err != nil {
		t.Fatal(err)
	}
	settle(tt)

	if svc.runs != 1 {
		t.Fatalf("runs=%d, want 1", svc.runs)
	}
	if got := svc.inputs[0]; got.Kind != methodresearch.InputName || got.Value != "海龟交易法" {
		t.Fatalf("input=%+v", got)
	}
	for _, want := range []string{"研究进行中", "阶段：准备", "取消研究", "已用时"} {
		if !tt.HasText(want) {
			t.Errorf("the running card does not show %q; texts %q", want, tt.Texts())
		}
	}
	// The dialog the run was started in opens again, and it offers no
	// second run while the first is going.
	if err := tt.Click("新建研究"); err != nil {
		t.Fatal(err)
	}
	settle(tt)
	info, ok := tt.AccessNamed("开始研究")
	if !ok || !info.Disabled {
		t.Fatalf("the start button is not disabled while running (found=%v disabled=%v)", ok, info.Disabled)
	}
	if err := tt.Click("取消"); err != nil {
		t.Fatal(err)
	}
	settle(tt)

	svc.progress <- ResearchProgress{Stage: ResearchStageRetrieve, Message: "AI 正在检索来源并抓取正文", Elapsed: 2 * time.Second}
	settle(tt)
	if !tt.HasText("阶段：检索来源") {
		t.Fatalf("the stage did not advance; texts %q", tt.Texts())
	}

	if err := tt.Click("开始研究"); err == nil && svc.runs != 1 {
		t.Fatalf("a second run started while one was running")
	}
	if err := tt.Click("取消研究"); err != nil {
		t.Fatal(err)
	}
	if svc.cancels != 1 {
		t.Fatalf("cancels=%d, want 1", svc.cancels)
	}

	close(svc.progress)
	settle(tt)
	if tt.HasText("研究进行中") {
		t.Fatalf("the running card stays after the channel closed")
	}
}

// TestResearchPageRendersAVerifiedResult draws the result tables and copies
// the JSON: every value comes from the result the service returned.
func TestResearchPageRendersAVerifiedResult(t *testing.T) {
	result := sampleResearchResult()
	svc := &fakeResearch{cfg: availableResearchConfig(), progress: make(chan ResearchProgress, 8)}
	page := researchPage(svc, nil)
	tt := ui.NewTester(func() { page("") }, 1280, 900)
	settle(tt)

	openNewResearch(t, tt)
	if err := tt.Focus("研究输入"); err != nil {
		t.Fatal(err)
	}
	tt.Type("海龟交易法")
	if err := tt.Click("开始研究"); err != nil {
		t.Fatal(err)
	}
	settle(tt)
	svc.progress <- ResearchProgress{Stage: ResearchStageDone, Message: "完成：complete", Done: true, Result: result}
	settle(tt)

	for _, want := range []string{
		"海龟交易法 System 1", "已完成",
		"The Original Turtle Trading Rules", "TurtleTrader", "secondary",
		"https://www.turtletrader.com/rules/", "来源", "声明", "冲突", "变体", "验证任务",
		"结果哈希", result.ResultHash, "复制 JSON",
	} {
		if !tt.HasText(want) {
			t.Errorf("the result does not show %q; texts %q", want, tt.Texts())
		}
	}

	// The sections of a result are tabs: each one is opened and read.
	if err := tt.Click("变体"); err != nil {
		t.Fatal(err)
	}
	settle(tt)
	for _, want := range []string{"system-1-long", "可执行"} {
		if !tt.HasText(want) {
			t.Errorf("the variant tab does not show %q; texts %q", want, tt.Texts())
		}
	}
	if err := tt.Click("验证任务"); err != nil {
		t.Fatal(err)
	}
	settle(tt)
	if !tt.HasText("已入队") {
		t.Errorf("the job tab does not show the queued job; texts %q", tt.Texts())
	}
	if err := tt.Click("来源"); err != nil {
		t.Fatal(err)
	}
	settle(tt)

	if err := tt.Click("https://www.turtletrader.com/rules/"); err != nil {
		t.Fatal(err)
	}
	if len(svc.opened) != 1 || svc.opened[0] != "https://www.turtletrader.com/rules/" {
		t.Fatalf("opened=%v", svc.opened)
	}

	if err := tt.Click("复制 JSON"); err != nil {
		t.Fatal(err)
	}
	if clipboard := tt.Clipboard(); !strings.Contains(clipboard, result.ResultHash) || !strings.Contains(clipboard, result.ResearchID) {
		t.Fatalf("the clipboard does not hold the result JSON: %q", clipboard)
	}
	if !tt.HasText("已复制结果 JSON") {
		t.Fatalf("the page does not confirm the copy; texts %q", tt.Texts())
	}
}

// TestResearchPageShowsTheConflictOfASavedResult opens a saved conflict result
// from its route: the badge and the conflict table come from the stored run.
func TestResearchPageShowsTheConflictOfASavedResult(t *testing.T) {
	result := sampleConflictResult()
	svc := &fakeResearch{cfg: availableResearchConfig(), details: map[string]*methodresearch.ResearchResult{result.ResearchID: result}}
	page := researchPage(svc, nil)
	tt := ui.NewTester(func() { page(result.ResearchID) }, 1280, 900)
	settle(tt)

	for _, want := range []string{"隔夜套利法", "有冲突"} {
		if !tt.HasText(want) {
			t.Errorf("the saved result does not show %q; texts %q", want, tt.Texts())
		}
	}

	if err := tt.Click("冲突"); err != nil {
		t.Fatal(err)
	}
	settle(tt)
	for _, want := range []string{"market.max_cap_cny", "200亿元 / 300亿元", "cap-200, cap-300"} {
		if !tt.HasText(want) {
			t.Errorf("the conflict tab does not show %q; texts %q", want, tt.Texts())
		}
	}

	if err := tt.Click("变体"); err != nil {
		t.Fatal(err)
	}
	settle(tt)
	for _, want := range []string{
		"secondary-cap-200", "不可执行",
		"variant must choose exactly one value for conflict market.max_cap_cny",
	} {
		if !tt.HasText(want) {
			t.Errorf("the variant tab does not show %q; texts %q", want, tt.Texts())
		}
	}
	if got := svc.opened; len(got) != 0 {
		t.Fatalf("opened URLs without a click: %v", got)
	}
}

// TestResearchPageListsHistoryAndOpensAResult keeps the list order the service
// returns and goes to a row's route: newest first is the repository's order.
func TestResearchPageListsHistoryAndOpensAResult(t *testing.T) {
	svc := &fakeResearch{
		cfg: availableResearchConfig(),
		history: []ResearchSummary{
			{ID: "method-research-2", Status: ResearchStatusConflict, MethodName: "隔夜套利法", FamilyID: "method-family-overnight", CreatedAt: time.Date(2026, 8, 3, 10, 0, 0, 0, time.UTC)},
			{ID: "method-research-1", Status: ResearchStatusComplete, MethodName: "海龟交易法 System 1", FamilyID: "method-family-turtle", CreatedAt: time.Date(2026, 8, 2, 9, 30, 0, 0, time.UTC)},
		},
		details: map[string]*methodresearch.ResearchResult{"method-research-2": sampleConflictResult()},
	}
	var routes []string
	page := researchPage(svc, func(path string) { routes = append(routes, path) })
	tt := ui.NewTester(func() { page("") }, 1280, 900)
	settle(tt)

	if !tt.HasText("隔夜套利法") || !tt.HasText("海龟交易法 System 1") {
		t.Fatalf("the history is empty; texts %q", tt.Texts())
	}
	positions := map[string]int{}
	for i, text := range tt.Texts() {
		for _, name := range []string{"隔夜套利法", "海龟交易法 System 1"} {
			if text == name {
				if _, seen := positions[name]; !seen {
					positions[name] = i
				}
			}
		}
	}
	if positions["隔夜套利法"] > positions["海龟交易法 System 1"] {
		t.Fatalf("the history is not newest first: %v", positions)
	}

	if err := tt.Click("隔夜套利法"); err != nil {
		t.Fatal(err)
	}
	if len(routes) != 1 || routes[0] != "/research/method-research-2" {
		t.Fatalf("the row went to %v", routes)
	}
}

// TestResearchPageLeavesTheRunningStateWhenTheChannelClosesWithoutDone is the
// run the kernel dropped: the channel closes without a Done event, and the
// page must leave the running state and say why instead of waiting forever.
func TestResearchPageLeavesTheRunningStateWhenTheChannelClosesWithoutDone(t *testing.T) {
	svc := &fakeResearch{cfg: availableResearchConfig(), progress: make(chan ResearchProgress, 8)}
	page := researchPage(svc, nil)
	tt := ui.NewTester(func() { page("") }, 1280, 900)
	settle(tt)

	openNewResearch(t, tt)
	if err := tt.Focus("研究输入"); err != nil {
		t.Fatal(err)
	}
	tt.Type("海龟交易法")
	if err := tt.Click("开始研究"); err != nil {
		t.Fatal(err)
	}
	settle(tt)
	svc.progress <- ResearchProgress{Stage: ResearchStageRetrieve, Message: "AI 正在检索来源"}
	settle(tt)
	close(svc.progress)
	settle(tt)

	if tt.HasText("研究进行中") {
		t.Fatalf("the running card stays after a channel without a Done event; texts %q", tt.Texts())
	}
	if !tt.HasText(researchEndedText(ResearchStageRetrieve)) {
		t.Fatalf("the page does not say why the run ended; texts %q", tt.Texts())
	}
	openNewResearch(t, tt)
	info, ok := tt.AccessNamed("开始研究")
	if !ok || info.Disabled {
		t.Fatalf("the start button stays disabled after the run ended (found=%v disabled=%v)", ok, info.Disabled)
	}
}

// newResearchFacade builds a facade whose agent section is usable, so that a
// research run reaches the kernel's TaskRunner instead of the config gate.
func newResearchFacade(t *testing.T) *Facade {
	t.Helper()
	cfg := config.DefaultConfig()
	cfg.Database.Driver = "sqlite3"
	cfg.Database.DSN = filepath.Join(t.TempDir(), "desktop-research-test.db")
	cfg.Agent.Enabled = true
	cfg.Agent.Provider = "deepseek"
	cfg.Agent.BaseURL = "https://api.deepseek.com/v1"
	cfg.Agent.Model = "deepseek-chat"
	cfg.Agent.APIKeyEnv = "TONGSTOCK_RESEARCH_TEST_KEY"
	cfg.Agent.Timeout = "1s"
	t.Setenv("TONGSTOCK_RESEARCH_TEST_KEY", "research-secret")
	facade, err := NewFacade(cfg, stockdata.CacheOnly)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = facade.Close() })
	return facade
}

// TestRunResearchEndsAtOnceWhenTheRunnerIsClosed checks that a run the kernel
// cannot accept says so at once: the progress channel is closed, the gate is
// released and the reason is returned, so the page is not left in the running
// state with a channel nobody writes to.
func TestRunResearchEndsAtOnceWhenTheRunnerIsClosed(t *testing.T) {
	facade := newResearchFacade(t)
	// The kernel shut its runner down: no task starts any more.
	facade.engine.Tasks.Wait()

	in := ResearchInput{Kind: methodresearch.InputName, Value: "海龟交易法"}
	progress, err := facade.RunResearch(context.Background(), in)
	if err == nil {
		t.Fatal("RunResearch accepted a run of a closed runner")
	}
	if !strings.Contains(err.Error(), "内核已关闭") {
		t.Fatalf("the refusal does not say why: %v", err)
	}
	if progress != nil {
		t.Fatalf("RunResearch returned a channel for a run that never started: %v", progress)
	}

	researchGate.Lock()
	running := researchGate.running
	researchGate.Unlock()
	if running {
		t.Fatal("the gate stays running after a refused run")
	}

	// The gate is not stuck on the refusal: a second attempt reaches the
	// runner again and is refused for the same reason.
	if _, err := facade.RunResearch(context.Background(), in); err == nil || strings.Contains(err.Error(), "已有研究在运行") {
		t.Fatalf("the gate did not reset after the refusal: %v", err)
	}
}

// TestResearchPageSaysWhenTheHistoryIsEmpty is the empty state of the list.
func TestResearchPageSaysWhenTheHistoryIsEmpty(t *testing.T) {
	svc := &fakeResearch{cfg: availableResearchConfig()}
	page := researchPage(svc, nil)
	tt := ui.NewTester(func() { page("") }, 1280, 900)
	settle(tt)

	if !tt.HasText("还没有研究记录") {
		t.Fatalf("the history shows no empty state; texts %q", tt.Texts())
	}
	if !tt.HasText("新建研究") {
		t.Fatalf("the page offers no way to start; texts %q", tt.Texts())
	}
}

// TestResearchPageStartCardExplainsTheWorkAndKeepsOneEntry checks the page
// a reader sees before the first run: the workbench says what research is,
// lists the stages it will watch, and offers one way to start — not one in
// the header, one in the empty history and one in the empty result panel.
func TestResearchPageStartCardExplainsTheWorkAndKeepsOneEntry(t *testing.T) {
	svc := &fakeResearch{cfg: availableResearchConfig()}
	page := researchPage(svc, nil)
	tt := ui.NewTester(func() { page("") }, 1280, 900)
	settle(tt)

	for _, want := range []string{
		"从可追溯来源提取规则，核验冲突后编译成可验证的方法变体",
		"研究不是回测", "排队等待真实数据验证", "证据不足", "开始研究",
		"还没有研究记录", "发起研究后，带引用的结果会保存在这里。",
	} {
		if !tt.HasText(want) {
			t.Errorf("the workbench does not say %q; texts %q", want, tt.Texts())
		}
	}
	for _, step := range researchSteps {
		if !tt.HasText(step) {
			t.Errorf("the workbench does not show the step %q; texts %q", step, tt.Texts())
		}
	}
	entries := 0
	for _, a := range tt.AccessAll() {
		if a.Role == ui.RoleButton && a.Name == "新建研究" {
			entries++
		}
	}
	if entries != 1 {
		t.Fatalf("the page offers %d 新建研究 buttons, want 1", entries)
	}
}

// TestResearchFormLabelsItsFieldsAndAdaptsToTheKind checks that a reader
// sees what each box takes: Element.Label alone is invisible, so the form
// needs visible text and a placeholder that follows the chosen input kind.
func TestResearchFormLabelsItsFieldsAndAdaptsToTheKind(t *testing.T) {
	svc := &fakeResearch{cfg: availableResearchConfig()}
	page := researchPage(svc, nil)
	tt := ui.NewTester(func() { page("") }, 1280, 900)
	settle(tt)
	openNewResearch(t, tt)

	for _, want := range []string{
		"1 · 研究什么", "研究类型", "研究输入（必填）",
		"2 · 验证范围（可选）", "高级设置", "开始研究后会做什么",
		"检索来源 → 抓取正文 → 编写声明 → 核验引用 → 拆分冲突 → 编译变体 → 入队验证",
	} {
		if !tt.HasExactText(want) {
			t.Errorf("the form has no visible label %q; texts %q", want, tt.Texts())
		}
	}
	input, ok := tt.AccessNamed("研究输入")
	if !ok {
		t.Fatalf("the form has no research input; texts %q", tt.Texts())
	}
	if input.Placeholder != researchKindPlaceholder(researchKindNameIndex) {
		t.Fatalf("the name placeholder is %q, want %q", input.Placeholder, researchKindPlaceholder(researchKindNameIndex))
	}

	for _, tc := range []struct {
		label string
		index int
	}{
		{"资料链接", researchKindURLIndex},
		{"自定义描述", researchKindTextIndex},
	} {
		if err := tt.Click(tc.label); err != nil {
			t.Fatal(err)
		}
		settle(tt)
		input, ok := tt.AccessNamed("研究输入")
		if !ok || input.Placeholder != researchKindPlaceholder(tc.index) {
			t.Fatalf("%s: placeholder=%q, want %q", tc.label, input.Placeholder, researchKindPlaceholder(tc.index))
		}
		if err := tt.Click("填入示例"); err != nil {
			t.Fatal(err)
		}
		settle(tt)
		input, _ = tt.AccessNamed("研究输入")
		if input.Value != researchKindExample(tc.index) {
			t.Fatalf("%s: example=%q, want %q", tc.label, input.Value, researchKindExample(tc.index))
		}
	}
}

// TestResearchFormSendsTheChosenKindAndScope checks that the segmented
// control and the optional fields reach the domain input, not just the
// screen: a URL run stays a URL run and a scope stays on its one stock.
func TestResearchFormSendsTheChosenKindAndScope(t *testing.T) {
	svc := &fakeResearch{cfg: availableResearchConfig(), progress: make(chan ResearchProgress, 8)}
	page := researchPage(svc, nil)
	tt := ui.NewTester(func() { page("") }, 1280, 900)
	settle(tt)
	openNewResearch(t, tt)

	if err := tt.Click("资料链接"); err != nil {
		t.Fatal(err)
	}
	settle(tt)
	if err := tt.Focus("研究输入"); err != nil {
		t.Fatal(err)
	}
	tt.Type("https://www.turtletrader.com/rules/")
	if err := tt.Focus("股票代码"); err != nil {
		t.Fatal(err)
	}
	tt.Type("600519")
	if err := tt.Click("展开高级设置"); err != nil {
		t.Fatal(err)
	}
	settle(tt)
	if err := tt.Focus("模型覆盖"); err != nil {
		t.Fatal(err)
	}
	tt.Type("deepseek-reasoner")
	if err := tt.Click("开始研究"); err != nil {
		t.Fatal(err)
	}
	settle(tt)

	if svc.runs != 1 {
		t.Fatalf("runs=%d, want 1", svc.runs)
	}
	want := ResearchInput{
		Kind: methodresearch.InputURL, Value: "https://www.turtletrader.com/rules/",
		StockCode: "600519", Model: "deepseek-reasoner",
	}
	if got := svc.inputs[0]; got != want {
		t.Fatalf("input=%+v, want %+v", got, want)
	}
}
