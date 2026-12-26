package desktop

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"sync"
	"testing"

	"github.com/egoist/mygo/ui"
	"github.com/sjzsdu/tongstock/internal/methodregistry"
)

// errScreenFailed is the failure of the screen in the tests.
var errScreenFailed = errors.New("屏幕读取失败")

// fakeScreenCall is one call of the batch screen.
type fakeScreenCall struct {
	codes  []string
	period string
	kinds  []string
}

// fakeScreener is the batch screen of the 信号筛选 page: it records what
// it was asked and answers with the rows it was given.
type fakeScreener struct {
	mu    sync.Mutex
	calls []fakeScreenCall
	// rows are the rows of the screen, by the signal asked for; the
	// rows of a multi-signal screen are keyed by the signals joined
	// with a plus.
	rows map[string][]ScreenRow
	// err is the failure of the screen, by the signal asked for.
	err map[string]error
	// added records the codes passed to the one-click review/watchlist add,
	// and addedNotes the automatic source note passed with them.
	added      [][]string
	addedNotes []string
	addResult  ScreenAddResult
	addErr     error
}

func (f *fakeScreener) AddHitsToReview(_ context.Context, codes []string, note string) (ScreenAddResult, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.added = append(f.added, append([]string(nil), codes...))
	f.addedNotes = append(f.addedNotes, note)
	if f.addErr != nil {
		return ScreenAddResult{}, f.addErr
	}
	out := f.addResult
	if out.Message == "" {
		out.Message = fmt.Sprintf("已加入复盘 %d 只", len(codes))
	}
	return out, nil
}

func (f *fakeScreener) AddHitsToWatchlist(_ context.Context, codes []string, note string) (ScreenAddResult, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.added = append(f.added, append([]string(nil), codes...))
	f.addedNotes = append(f.addedNotes, note)
	if f.addErr != nil {
		return ScreenAddResult{}, f.addErr
	}
	out := f.addResult
	if out.Message == "" {
		out.Message = fmt.Sprintf("已加入自选 %d 只", len(codes))
	}
	return out, nil
}

func (f *fakeScreener) addedCalls() [][]string {
	f.mu.Lock()
	defer f.mu.Unlock()
	return append([][]string(nil), f.added...)
}

func (f *fakeScreener) Screen(_ context.Context, codes []string, period, kind string) ([]ScreenRow, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.calls = append(f.calls, fakeScreenCall{codes: codes, period: period, kinds: []string{kind}})
	if err := f.err[kind]; err != nil {
		return nil, err
	}
	return f.rows[kind], nil
}

func (f *fakeScreener) ScreenMulti(_ context.Context, codes []string, period string, kinds []string) ([]ScreenRow, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.calls = append(f.calls, fakeScreenCall{codes: codes, period: period, kinds: kinds})
	key := strings.Join(kinds, "+")
	if err := f.err[key]; err != nil {
		return nil, err
	}
	return f.rows[key], nil
}

// screenCalls are the calls the screen was asked for so far.
func (f *fakeScreener) screenCalls() []fakeScreenCall {
	f.mu.Lock()
	defer f.mu.Unlock()
	return append([]fakeScreenCall(nil), f.calls...)
}

// settleUntil lays out and paints the tester until cond holds, or gives
// up after a few rounds: the screen runs in a goroutine of its own, and
// its answer reaches the window a frame later.
func settleUntil(tt *ui.Tester, cond func() bool) {
	for i := 0; i < 20 && !cond(); i++ {
		settle(tt)
	}
}

// The screen card screens the codes by the signals the user picked: the
// signals reach the service, and the period and the codes keep their
// value.
func TestTheScreenCardScreensByTheSignalsTheUserPicked(t *testing.T) {
	svc := &fakeScreener{
		rows: map[string][]ScreenRow{
			"golden_cross+overbought": {{Code: "600519", Date: "2026-12-18", Close: 1452}},
		},
	}
	tt := ui.NewTester(func() { screenCard(svc) }, 1280, 800)
	settle(tt)

	if err := tt.Focus("股票代码"); err != nil {
		t.Fatalf("the card has no code field: %v", err)
	}
	tt.Type("600519,000001")
	if err := tt.Click("金叉"); err != nil {
		t.Fatalf("the card has no 金叉 checkbox: %v", err)
	}
	if err := tt.Click("超买"); err != nil {
		t.Fatalf("the card has no 超买 checkbox: %v", err)
	}
	if err := tt.Click("筛选"); err != nil {
		t.Fatalf("the card has no 筛选 button: %v", err)
	}
	settleUntil(tt, func() bool { return tt.HasText("筛选完成") })

	calls := svc.screenCalls()
	if len(calls) != 1 {
		t.Fatalf("the screen was asked %d times, want 1", len(calls))
	}
	if len(calls[0].kinds) != 2 || calls[0].kinds[0] != "golden_cross" || calls[0].kinds[1] != "overbought" {
		t.Fatalf("the screen was asked for %v, want the two picked signals", calls[0].kinds)
	}
	if calls[0].period != "day" {
		t.Fatalf("the screen was asked for the period %q, want %q", calls[0].period, "day")
	}
	if len(calls[0].codes) != 2 {
		t.Fatalf("the screen was asked for %v, want the two codes", calls[0].codes)
	}
	if !tt.HasText("筛选完成：1 只") {
		t.Errorf("the card does not say how many stocks it kept; texts %q", tt.Texts())
	}
	if !tt.HasText("600519") {
		t.Errorf("the card does not show the stock it kept; texts %q", tt.Texts())
	}
}

// The card says that several signals mean that the stock must satisfy all
// of them.
func TestTheScreenCardSaysWhatSeveralSignalsMean(t *testing.T) {
	svc := &fakeScreener{rows: map[string][]ScreenRow{}}
	tt := ui.NewTester(func() { screenCard(svc) }, 1280, 800)
	settle(tt)

	if !tt.HasText("多选表示同时满足") {
		t.Fatalf("the card does not say what several signals mean; texts %q", tt.Texts())
	}
}

// A failure of the screen is told to the user, with the reason.
func TestTheScreenCardSaysWhyTheScreenFailed(t *testing.T) {
	svc := &fakeScreener{
		rows: map[string][]ScreenRow{},
		err:  map[string]error{"golden_cross+overbought": errScreenFailed},
	}
	tt := ui.NewTester(func() { screenCard(svc) }, 1280, 800)
	settle(tt)

	if err := tt.Focus("股票代码"); err != nil {
		t.Fatalf("the card has no code field: %v", err)
	}
	tt.Type("600519")
	if err := tt.Click("金叉"); err != nil {
		t.Fatalf("the card has no 金叉 checkbox: %v", err)
	}
	if err := tt.Click("超买"); err != nil {
		t.Fatalf("the card has no 超买 checkbox: %v", err)
	}
	if err := tt.Click("筛选"); err != nil {
		t.Fatalf("the card has no 筛选 button: %v", err)
	}
	settleUntil(tt, func() bool { return tt.HasText("筛选失败") })

	if !tt.HasText("筛选失败：" + errScreenFailed.Error()) {
		t.Fatalf("the card does not say why the screen failed; texts %q", tt.Texts())
	}
}

// One signal keeps the behaviour of the single screen: the service is
// asked for that signal alone.
func TestTheScreenCardAsksForOneSignalAlone(t *testing.T) {
	svc := &fakeScreener{
		rows: map[string][]ScreenRow{"golden_cross": {{Code: "600519"}}},
	}
	tt := ui.NewTester(func() { screenCard(svc) }, 1280, 800)
	settle(tt)

	if err := tt.Focus("股票代码"); err != nil {
		t.Fatalf("the card has no code field: %v", err)
	}
	tt.Type("600519")
	if err := tt.Click("金叉"); err != nil {
		t.Fatalf("the card has no 金叉 checkbox: %v", err)
	}
	if err := tt.Click("筛选"); err != nil {
		t.Fatalf("the card has no 筛选 button: %v", err)
	}
	settleUntil(tt, func() bool { return len(svc.screenCalls()) > 0 })

	calls := svc.screenCalls()
	if len(calls) != 1 {
		t.Fatalf("the screen was asked %d times, want 1", len(calls))
	}
	if len(calls[0].kinds) != 1 || calls[0].kinds[0] != "golden_cross" {
		t.Fatalf("the screen was asked for %v, want the one picked signal", calls[0].kinds)
	}
}

// Without a signal the card asks for every stock.
func TestTheScreenCardAsksForEveryStockWithoutASignal(t *testing.T) {
	svc := &fakeScreener{rows: map[string][]ScreenRow{"": {{Code: "600519"}}}}
	tt := ui.NewTester(func() { screenCard(svc) }, 1280, 800)
	settle(tt)

	if err := tt.Focus("股票代码"); err != nil {
		t.Fatalf("the card has no code field: %v", err)
	}
	tt.Type("600519")
	if err := tt.Click("筛选"); err != nil {
		t.Fatalf("the card has no 筛选 button: %v", err)
	}
	settleUntil(tt, func() bool { return len(svc.screenCalls()) > 0 })

	calls := svc.screenCalls()
	if len(calls) != 1 {
		t.Fatalf("the screen was asked %d times, want 1", len(calls))
	}
	if len(calls[0].kinds) != 0 {
		t.Fatalf("the screen was asked for %v, want no signal", calls[0].kinds)
	}
}

// The card asks for the codes it was given, and keeps them when the user
// picks a signal afterwards.
func TestTheScreenCardKeepsTheCodesWhenTheSignalsChange(t *testing.T) {
	svc := &fakeScreener{rows: map[string][]ScreenRow{}}
	tt := ui.NewTester(func() { screenCard(svc) }, 1280, 800)
	settle(tt)

	if err := tt.Focus("股票代码"); err != nil {
		t.Fatalf("the card has no code field: %v", err)
	}
	tt.Type("600519,000001")
	if err := tt.Click("金叉"); err != nil {
		t.Fatalf("the card has no 金叉 checkbox: %v", err)
	}
	if err := tt.Click("死叉"); err != nil {
		t.Fatalf("the card has no 死叉 checkbox: %v", err)
	}
	if err := tt.Click("筛选"); err != nil {
		t.Fatalf("the card has no 筛选 button: %v", err)
	}
	settleUntil(tt, func() bool { return len(svc.screenCalls()) > 0 })

	calls := svc.screenCalls()
	if len(calls) != 1 {
		t.Fatalf("the screen was asked %d times, want 1", len(calls))
	}
	if len(calls[0].codes) != 2 {
		t.Fatalf("the screen was asked for %v, want the two codes", calls[0].codes)
	}
	if calls[0].period != "day" {
		t.Fatalf("picking the signals changed the period to %q", calls[0].period)
	}
}

// The one-click add passes only the hit codes, never the rows that failed
// to read, and shows what the write did.
func TestTheScreenCardAddsOnlyHitsToReview(t *testing.T) {
	svc := &fakeScreener{
		rows: map[string][]ScreenRow{
			"": {
				{Code: "600519", Date: "2026-12-24", Close: 1452},
				{Code: "600883", Err: "upstream_unavailable: 数据长度不足"},
			},
		},
		addResult: ScreenAddResult{Message: "已加入复盘 1 只"},
	}
	tt := ui.NewTester(func() { screenCard(svc) }, 1280, 800)
	settle(tt)

	if err := tt.Focus("股票代码"); err != nil {
		t.Fatalf("the card has no code field: %v", err)
	}
	tt.Type("600519,600883")
	if err := tt.Click("筛选"); err != nil {
		t.Fatalf("the card has no 筛选 button: %v", err)
	}
	settleUntil(tt, func() bool { return tt.HasText("筛选完成：1 只") })

	if err := tt.Click("加复盘"); err != nil {
		t.Fatalf("the card has no 加复盘 button: %v", err)
	}
	settleUntil(tt, func() bool { return tt.HasText("已加入复盘 1 只") })

	calls := svc.addedCalls()
	if len(calls) != 1 || len(calls[0]) != 1 || calls[0][0] != "600519" {
		t.Fatalf("add to review passed %v, want only the hit 600519", calls)
	}
	if len(svc.addedNotes) != 1 || svc.addedNotes[0] != "按代码筛选（日线）" {
		t.Fatalf("add to review passed note %v, want the automatic screen source", svc.addedNotes)
	}
}

func TestTheScreenCardAddsOnlyHitsToWatchlist(t *testing.T) {
	svc := &fakeScreener{
		rows: map[string][]ScreenRow{
			"": {
				{Code: "600519", Date: "2026-12-24", Close: 1452},
				{Code: "600883", Err: "upstream_unavailable: 数据长度不足"},
			},
		},
		addResult: ScreenAddResult{Message: "已加入自选 1 只"},
	}
	tt := ui.NewTester(func() { screenCard(svc) }, 1280, 800)
	settle(tt)

	if err := tt.Focus("股票代码"); err != nil {
		t.Fatalf("the card has no code field: %v", err)
	}
	tt.Type("600519,600883")
	if err := tt.Click("筛选"); err != nil {
		t.Fatalf("the card has no 筛选 button: %v", err)
	}
	settleUntil(tt, func() bool { return tt.HasText("筛选完成：1 只") })

	if err := tt.Click("加自选"); err != nil {
		t.Fatalf("the card has no 加自选 button: %v", err)
	}
	settleUntil(tt, func() bool { return tt.HasText("已加入自选 1 只") })

	calls := svc.addedCalls()
	if len(calls) != 1 || len(calls[0]) != 1 || calls[0][0] != "600519" {
		t.Fatalf("add to watchlist passed %v, want only the hit 600519", calls)
	}
	if len(svc.addedNotes) != 1 || svc.addedNotes[0] != "按代码筛选（日线）" {
		t.Fatalf("add to watchlist passed note %v, want the automatic screen source", svc.addedNotes)
	}
}

// A failed add says why it failed on the results card.
func TestTheScreenCardSaysWhyTheAddFailed(t *testing.T) {
	svc := &fakeScreener{
		rows:   map[string][]ScreenRow{"": {{Code: "600519"}}},
		addErr: errors.New("数据文件被占用"),
	}
	tt := ui.NewTester(func() { screenCard(svc) }, 1280, 800)
	settle(tt)

	if err := tt.Focus("股票代码"); err != nil {
		t.Fatal(err)
	}
	tt.Type("600519")
	if err := tt.Click("筛选"); err != nil {
		t.Fatal(err)
	}
	settleUntil(tt, func() bool { return tt.HasText("筛选完成：1 只") })
	if err := tt.Click("加复盘"); err != nil {
		t.Fatal(err)
	}
	settleUntil(tt, func() bool { return tt.HasText("添加失败：数据文件被占用") })
}

// fakeSignalPageService serves the whole 信号筛选 page: the read models of
// the run that took part in it, and the batch screen.
type fakeSignalPageService struct {
	*fakeSelectionService
	*fakeScreener
}

// The page opens on the code screen when the service supports it: the
// whole-market run is the other tab, not a card over the code screen.
func TestTheSelectionPageOpensOnTheCodeScreen(t *testing.T) {
	svc := &fakeSignalPageService{
		fakeSelectionService: &fakeSelectionService{
			fakeActionService: &fakeActionService{pages: map[string]PageData{PageSelection: selectionResultsModel()}},
			view:              SelectionMethodsView{RunID: "selection-1", RunDate: "2026-12-21"},
		},
		fakeScreener: &fakeScreener{rows: map[string][]ScreenRow{}},
	}
	page := SelectionPageWithNavigate(svc, func(string) {})
	tt := ui.NewTester(func() { page("") }, 1280, 800)
	settle(tt)

	for _, want := range []string{"按代码筛选", "全市场选股", "批量检查代码或股票池", "筛选结果"} {
		if !tt.HasText(want) {
			t.Errorf("the page does not show %q; texts %q", want, tt.Texts())
		}
	}
	if tt.HasText("运行选股") {
		t.Errorf("the full-market run shows on the code tab; texts %q", tt.Texts())
	}
}

// Switching tabs shows the other job and hides the first one, and coming
// back keeps the codes, the signals and the rows the user left there.
func TestTheSelectionPageKeepsTheCodeScreenWhenTheTabChanges(t *testing.T) {
	svc := &fakeSignalPageService{
		fakeSelectionService: &fakeSelectionService{
			fakeActionService: &fakeActionService{pages: map[string]PageData{PageSelection: selectionResultsModel()}},
			view:              SelectionMethodsView{RunID: "selection-1", RunDate: "2026-12-21"},
		},
		fakeScreener: &fakeScreener{rows: map[string][]ScreenRow{
			"golden_cross": {{Code: "600519", Date: "2026-12-18", Close: 1452}},
		}},
	}
	page := SelectionPageWithNavigate(svc, func(string) {})
	tt := ui.NewTester(func() { page("") }, 1280, 800)
	settle(tt)

	if err := tt.Focus("股票代码"); err != nil {
		t.Fatalf("the page has no code field: %v", err)
	}
	tt.Type("600519")
	if err := tt.Click("金叉"); err != nil {
		t.Fatalf("the page has no 金叉 checkbox: %v", err)
	}
	if err := tt.Click("筛选"); err != nil {
		t.Fatalf("the page has no 筛选 button: %v", err)
	}
	settleUntil(tt, func() bool { return tt.HasText("筛选完成") })

	if err := tt.Click("全市场选股"); err != nil {
		t.Fatalf("the page has no 全市场选股 tab: %v", err)
	}
	settle(tt)
	if !tt.HasText("运行选股") || !tt.HasText("选股结果") {
		t.Errorf("the full-market tab does not show the run and its results; texts %q", tt.Texts())
	}
	if tt.HasText("批量检查代码或股票池") {
		t.Errorf("the code screen still shows on the full-market tab; texts %q", tt.Texts())
	}

	if err := tt.Click("按代码筛选"); err != nil {
		t.Fatalf("the page has no 按代码筛选 tab: %v", err)
	}
	settle(tt)
	if !tt.HasText("筛选完成：1 只") || !tt.HasText("600519") {
		t.Errorf("the code screen lost its rows when the tab changed; texts %q", tt.Texts())
	}
}

// A row of the code screen opens the stock it names.
func TestTheScreenCardOpensTheStockOfAHit(t *testing.T) {
	svc := &fakeScreener{rows: map[string][]ScreenRow{
		"golden_cross": {{Code: "600519", Date: "2026-12-18", Close: 1452}},
	}}
	var opened string
	tt := ui.NewTester(func() { screenCardWithNavigate(svc, func(path string) { opened = path }) }, 1280, 800)
	settle(tt)

	if err := tt.Focus("股票代码"); err != nil {
		t.Fatalf("the card has no code field: %v", err)
	}
	tt.Type("600519")
	if err := tt.Click("金叉"); err != nil {
		t.Fatalf("the card has no 金叉 checkbox: %v", err)
	}
	if err := tt.Click("筛选"); err != nil {
		t.Fatalf("the card has no 筛选 button: %v", err)
	}
	settleUntil(tt, func() bool { return tt.HasText("2026-12-18") })

	if err := tt.Click("2026-12-18"); err != nil {
		t.Fatalf("the row cannot be clicked: %v", err)
	}
	settle(tt)
	if opened != "/stock/600519" {
		t.Fatalf("the row opened %q, want /stock/600519", opened)
	}
}

// fakeActionService is the action service of the pages of the tests: it
// answers the read models it was given and does nothing else.
type fakeActionService struct {
	pages map[string]PageData
	// library 与 detail 是方法库页和详情页读的数据。
	library MethodLibraryView
	detail  MethodDetailView
}

// MethodLibrary 与 MethodDetail 让这个替身也能服务方法库页面。
func (f *fakeActionService) MethodLibrary(context.Context) (MethodLibraryView, error) {
	return f.library, nil
}

func (f *fakeActionService) MethodDetail(context.Context, string) (*MethodDetailView, error) {
	detail := f.detail
	return &detail, nil
}

func (f *fakeActionService) Page(_ context.Context, id string) (PageData, error) {
	return f.pages[id], nil
}

func (f *fakeActionService) RunSelection(context.Context) (ActionResult, error) {
	return ActionResult{}, nil
}

func (f *fakeActionService) RunPositionDecision(context.Context) (ActionResult, error) {
	return ActionResult{}, nil
}

func (f *fakeActionService) SeedMethods() (<-chan SyncProgress, error) {
	ch := make(chan SyncProgress, 1)
	ch <- SyncProgress{Ended: true, Message: "示例方法已载入"}
	close(ch)
	return ch, nil
}

// methodsReadModel is the read model of 我的选股方法: two methods, in two
// states of the kernel.
func methodsReadModel() PageData {
	return PageData{
		Title: "我的选股方法",
		Columns: []PageColumn{
			{"id", "ID"}, {"name", "名称"}, {"status", "状态"},
			{"version", "版本"}, {"health", "健康分"}, {"updated", "更新时间"},
		},
		DataDate: "2026-12-16",
		Rows: []PageRow{
			{Cells: map[string]string{
				"id": "m1", "name": "均线突破", "status": "verified",
				"version": "1", "health": "88.5", "updated": "2026-12-16",
			}},
			{Cells: map[string]string{
				"id": "m2", "name": "放量回踩", "status": "observing",
				"version": "2", "health": "62.0", "updated": "2026-12-15",
			}},
		},
	}
}

// selectionResultsModel is the read model of 选股结果: the candidates of
// a run, with the state of the run as the kernel wrote it.
func selectionResultsModel() PageData {
	return PageData{
		Title: "信号筛选 / 选股结果",
		Columns: []PageColumn{
			{"rank", "排名"}, {"code", "代码"}, {"action", "动作"},
			{"score", "得分"}, {"date", "数据日期"}, {"status", "状态"},
		},
		DataDate: "2026-12-16",
		Status:   "已完成",
		Rows: []PageRow{
			{Cells: map[string]string{
				"rank": "1", "code": "000001", "action": "buy",
				"score": "88.5", "date": "2026-12-16", "status": "completed",
			}},
		},
	}
}

// The card says what it does behind its help mark: it checks the codes the
// user gave, and says where the whole market is scanned instead.
func TestTheScreenCardSaysThatItChecksOnlyTheCodesTheUserGave(t *testing.T) {
	svc := &fakeScreener{rows: map[string][]ScreenRow{}}
	tt := ui.NewTester(func() { screenCard(svc) }, 1280, 800)
	settle(tt)

	if !tt.HasText("批量检查代码或股票池") {
		t.Fatalf("the card does not say what it does; texts %q", tt.Texts())
	}
	if tt.HasText(signalFormHint) {
		t.Fatalf("the card writes its explanation on the page; texts %q", tt.Texts())
	}
	if err := tt.Hover("!"); err != nil {
		t.Fatal(err)
	}
	settle(tt)
	if !tt.HasText(signalFormHint) {
		t.Fatalf("the help mark does not show the range of the screen; texts %q", tt.Texts())
	}
}

// fakePoolScreener is a screen that also knows stock pools.
type fakePoolScreener struct {
	*fakeScreener
	pools []MethodPoolOption
	codes map[string][]string
	// poolCalls are the pool IDs the screen resolved so far.
	poolCalls []string
}

func (f *fakePoolScreener) MethodPools(context.Context) ([]MethodPoolOption, error) {
	return f.pools, nil
}

func (f *fakePoolScreener) DefaultMethodPool() string { return "universe_usable" }

func (f *fakePoolScreener) ScreenPoolCodes(_ context.Context, poolID string) ([]string, error) {
	f.poolCalls = append(f.poolCalls, poolID)
	return f.codes[poolID], nil
}

// A chosen pool replaces the typed codes: the screen checks every stock of
// the pool on the latest trade date.
func TestTheScreenCardScreensTheStocksOfAChosenPool(t *testing.T) {
	svc := &fakePoolScreener{
		fakeScreener: &fakeScreener{rows: map[string][]ScreenRow{
			"golden_cross": {{Code: "600519", Date: "2026-12-18", Close: 1452}},
		}},
		pools: []MethodPoolOption{{ID: "universe_main", Name: "沪深主板", Size: 100, SizeKnown: true}},
		codes: map[string][]string{"universe_main": {"000001", "600519"}},
	}
	tt := ui.NewTester(func() { screenCard(svc) }, 1280, 800)
	settleUntil(tt, func() bool { return tt.HasText("手动输入代码") })

	if err := tt.Click("手动输入代码"); err != nil {
		t.Fatalf("the card has no pool selector: %v", err)
	}
	settle(tt)
	if err := tt.Click("沪深主板 · 100 只"); err != nil {
		t.Fatalf("the pool selector does not list the pool: %v", err)
	}
	settle(tt)
	if err := tt.Click("金叉"); err != nil {
		t.Fatalf("the card has no 金叉 checkbox: %v", err)
	}
	if err := tt.Click("筛选"); err != nil {
		t.Fatalf("the card has no 筛选 button: %v", err)
	}
	settleUntil(tt, func() bool { return len(svc.screenCalls()) > 0 })

	if len(svc.poolCalls) != 1 || svc.poolCalls[0] != "universe_main" {
		t.Fatalf("the pool was resolved as %v, want [universe_main]", svc.poolCalls)
	}
	calls := svc.screenCalls()
	if len(calls) != 1 {
		t.Fatalf("the screen was asked %d times, want 1", len(calls))
	}
	if len(calls[0].codes) != 2 || calls[0].codes[0] != "000001" || calls[0].codes[1] != "600519" {
		t.Fatalf("the screen was asked for %v, want the two pool codes", calls[0].codes)
	}
	settleUntil(tt, func() bool { return tt.HasText("筛选完成：池内 2 只股票，命中 1 只") })
}

// The period reads in Chinese, and the screen is still asked for the
// period the kernel names.
func TestTheScreenCardReadsThePeriodInChineseAndAsksForTheKernelOne(t *testing.T) {
	svc := &fakeScreener{rows: map[string][]ScreenRow{"": {{Code: "600519"}}}}
	tt := ui.NewTester(func() { screenCard(svc) }, 1280, 800)
	settle(tt)

	if !tt.HasText("日") {
		t.Fatalf("the card does not show the period in Chinese; texts %q", tt.Texts())
	}
	if tt.HasText("day") {
		t.Fatalf("the card shows the period of the kernel; texts %q", tt.Texts())
	}
	if err := tt.Click("日"); err != nil {
		t.Fatalf("the card has no period to pick: %v", err)
	}
	settle(tt)
	if err := tt.Click("周"); err != nil {
		t.Fatalf("the card has no 周 in the period: %v", err)
	}
	settle(tt)

	if err := tt.Focus("股票代码"); err != nil {
		t.Fatalf("the card has no code field: %v", err)
	}
	tt.Type("600519")
	if err := tt.Click("筛选"); err != nil {
		t.Fatalf("the card has no 筛选 button: %v", err)
	}
	settleUntil(tt, func() bool { return len(svc.screenCalls()) > 0 })

	calls := svc.screenCalls()
	if len(calls) != 1 {
		t.Fatalf("the screen was asked %d times, want 1", len(calls))
	}
	if calls[0].period != "week" {
		t.Fatalf("the screen was asked for the period %q, want the kernel's %q", calls[0].period, "week")
	}
}

// The period of the screen reads in Chinese, whatever the kernel calls
// it.
func TestTheScreenPeriodReadsInChinese(t *testing.T) {
	cases := []struct{ in, want string }{
		{"day", "日"}, {"week", "周"}, {"month", "月"},
		{"DAY", "日"}, {"  week  ", "周"},
	}
	for _, c := range cases {
		if got := screenPeriodLabel(c.in); got != c.want {
			t.Errorf("screenPeriodLabel(%q) = %q, want %q", c.in, got, c.want)
		}
	}
}

// The state of a method reads in Chinese, in the table and in the filter:
// the kernel's word never reaches the screen.
func TestTheMethodsPageWritesTheStateInChinese(t *testing.T) {
	svc := &fakeActionService{pages: map[string]PageData{}, library: sampleMethodLibrary()}
	tt := ui.NewTester(func() { MethodsPage(svc)("") }, 1280, 800)
	settle(tt)

	if !tt.HasText("在用") || !tt.HasText("观察中") {
		t.Fatalf("the page does not write the states in Chinese; texts %q", tt.Texts())
	}
	if tt.HasText("verified") || tt.HasText("observing") {
		t.Fatalf("the page shows the states of the kernel; texts %q", tt.Texts())
	}
}

// The filter of the states reads in Chinese and filters by the state the
// kernel names.
func TestTheMethodsPageFiltersByTheStateInChinese(t *testing.T) {
	svc := &fakeActionService{pages: map[string]PageData{}, library: sampleMethodLibrary()}
	tt := ui.NewTester(func() { MethodsPage(svc)("") }, 1280, 800)
	settle(tt)

	if err := tt.Click("状态过滤"); err != nil {
		t.Fatalf("the page has no filter of the states: %v", err)
	}
	settle(tt)
	if err := tt.Click("在用"); err != nil {
		t.Fatalf("the filter has no 在用 among its choices: %v", err)
	}
	settle(tt)

	if !tt.HasText("均线多头排列") {
		t.Fatalf("the page hid the method of the state it filters by; texts %q", tt.Texts())
	}
	if tt.HasText("放量回踩") {
		t.Fatalf("the page kept a method of another state; texts %q", tt.Texts())
	}
}

// The card of a method says how healthy it is, next to what it does.
func TestTheMethodCardSaysHowHealthyTheMethodIs(t *testing.T) {
	library := sampleMethodLibrary()
	library.Active[0].Health = &methodregistry.HealthState{Score: 88.5, ForwardSamples: 20}
	svc := &fakeActionService{pages: map[string]PageData{}, library: library}
	tt := ui.NewTester(func() { MethodsPage(svc)("") }, 1280, 800)
	settle(tt)

	if !tt.HasText("健康 89") || !tt.HasText("前向样本 20") {
		t.Fatalf("the card does not say how healthy the method is; texts %q", tt.Texts())
	}
}

// The empty state of the results says that no candidate is a
// conclusion, not a failure.
func TestTheSelectionResultsSayThatNoCandidateIsAConclusion(t *testing.T) {
	data := selectionResultsModel()
	data.Rows = nil
	data.Note = "没有候选是结论，不是失败：行情日 2026-12-16 的这次选股有 0 个方法通过验证，所以没有股票被选中，原因在方法库，不在行情。先到「我的选股方法」载入内置示例方法或重跑验证。"
	svc := &fakeActionService{pages: map[string]PageData{PageSelection: data}}
	tt := ui.NewTester(func() { SelectionPage(svc)("") }, 1280, 800)
	settle(tt)

	if !tt.HasText("没有候选是结论，不是失败") {
		t.Fatalf("the empty state does not say that no candidate is a conclusion; texts %q", tt.Texts())
	}
}

// The state of the run reads in Chinese in the table of the results.
func TestTheSelectionResultsWriteTheStateInChinese(t *testing.T) {
	svc := &fakeActionService{pages: map[string]PageData{PageSelection: selectionResultsModel()}}
	tt := ui.NewTester(func() { SelectionPage(svc)("") }, 1280, 800)
	settle(tt)

	if !tt.HasText("已完成") {
		t.Fatalf("the page does not write the state of the run in Chinese; texts %q", tt.Texts())
	}
	if tt.HasText("completed") {
		t.Fatalf("the page shows the state of the kernel; texts %q", tt.Texts())
	}
}
