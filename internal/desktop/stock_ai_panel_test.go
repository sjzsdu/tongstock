package desktop

import (
	"context"
	"errors"
	"fmt"
	"runtime"
	"strings"
	"sync"
	"testing"

	"github.com/egoist/mygo/ui"
	"github.com/sjzsdu/tongstock/internal/aisession"
)

// fakeInterpreter is the assistant of the tests: it answers with the
// text the test wants and keeps what it was asked to read.
type fakeInterpreter struct {
	mu      sync.Mutex
	title   string
	subject string
	ask     string
	answer  string
	err     error
	asked   int
	session string
}

func (f *fakeInterpreter) AIInterpret(_ context.Context, title, subject, instruction string) (aisession.Interpretation, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.asked++
	f.title = title
	f.subject = subject
	f.ask = instruction
	if f.err != nil {
		return aisession.Interpretation{}, f.err
	}
	return aisession.Interpretation{
		Text:      f.answer,
		Model:     "fake-model",
		SessionID: f.session,
	}, nil
}

func (f *fakeInterpreter) calls() int {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.asked
}

// TestTheAuctionSubjectCarriesTheNumbersTheReaderSees: the reading is
// about the figures on the page, not about something else.
func TestTheAuctionSubjectCarriesTheNumbersTheReaderSees(t *testing.T) {
	rows := []AuctionRow{
		{Time: "09:20:00", Price: 1440.0, Match: 100, Unmatched: 5000, Side: "买"},
		{Time: "09:25:00", Price: 1442.5, Match: 300, Unmatched: 1200, Side: "卖"},
	}
	subject := auctionSubject(rows, 1435.0)
	if subject == "" {
		t.Fatal("竞价素材不应为空")
	}
	for _, want := range []string{"1440", "1442", "09:25:00", "5000", "1200", "1435"} {
		if !strings.Contains(subject, want) {
			t.Fatalf("竞价素材应含 %s，实际 %q", want, subject)
		}
	}
	if !strings.Contains(subject, "买方占优") {
		t.Fatalf("竞价素材应说明占优方，实际 %q", subject)
	}
}

// TestAnEmptyAuctionHasNothingToRead: a tab with no data offers no
// reading, rather than asking the model about nothing.
func TestAnEmptyAuctionHasNothingToRead(t *testing.T) {
	if subject := auctionSubject(nil, 1435.0); subject != "" {
		t.Fatalf("没有竞价记录时素材应为空，实际 %q", subject)
	}
}

// TestTheOtherSubjectsCarryTheirOwnFigures: each tab hands the model its
// own numbers.
func TestTheOtherSubjectsCarryTheirOwnFigures(t *testing.T) {
	finance := financeSubject(FinanceView{
		Code: "600519", ZongZiChan: 2000, JingLiRun: 500, MeiGuJingZiChan: 30.5,
	})
	if !strings.Contains(finance, "600519") || !strings.Contains(finance, "2000") {
		t.Fatalf("财务素材应含代码与净资产，实际 %q", finance)
	}
	if financeSubject(FinanceView{}) != "" {
		t.Fatal("没有财务数据时素材应为空")
	}

	indicators := indicatorSubject(IndicatorView{
		Code: "600519", Period: "day", DataDate: "2026-12-26",
		Rows: []IndicatorRow{{Date: "2026-12-26", Close: 1442.5, MA5: 1440, MACD: 0.12, Signals: "金叉"}},
	})
	if !strings.Contains(indicators, "1442") || !strings.Contains(indicators, "金叉") {
		t.Fatalf("指标素材应含价格与信号，实际 %q", indicators)
	}

	news := newsSubject(NewsView{Code: "600519", Rows: []NewsRow{
		{Time: "10:00", Source: "证券时报", Title: "公司公告", Summary: "业绩说明"},
	}})
	if !strings.Contains(news, "公司公告") {
		t.Fatalf("资讯素材应含标题，实际 %q", news)
	}

	blocks := blocksSubject("600519", []BlockMemberRow{{Block: "白酒", Code: "600519"}})
	if !strings.Contains(blocks, "白酒") {
		t.Fatalf("板块素材应含板块名，实际 %q", blocks)
	}

	overview := overviewSubject(StockDetail{Code: "600519", Name: "贵州茅台", Price: 1442.5, ChangePct: 1.2})
	if !strings.Contains(overview, "贵州茅台") || !strings.Contains(overview, "1442") {
		t.Fatalf("概览素材应含名称与价格，实际 %q", overview)
	}

	xdxr := xdxrSubject([]XdxrRow{{Date: "2026-06-20", FenHong: 1.5, SongZhuanGu: 0.5}})
	if !strings.Contains(xdxr, "送红股") {
		t.Fatalf("除权素材应说明送股，实际 %q", xdxr)
	}
}

// TestTheReadingPanelAsksTheModelAboutThePage: the button starts a
// reading, and the reading is about what the tab shows.
func TestTheReadingPanelAsksTheModelAboutThePage(t *testing.T) {
	svc := &fakeInterpreter{answer: "这次竞价买盘更强，开盘大概率高开。"}
	states := &aiReadStates{}
	subject := func() string { return "竞价过程数据" }

	state := states.of("集合竞价")
	startAIRead(svc, aiReadRequest{
		Tab:         "集合竞价",
		Label:       "解读这次竞价",
		Title:       func() string { return aiReadSessionTitle("600519", "集合竞价") },
		Subject:     subject,
		Instruction: func() string { return "说明什么" },
	}, state)

	// The reading runs on its own goroutine: wait for it to land.
	for i := 0; i < 200 && !readEnded(state); i++ {
		runtime.Gosched()
	}
	reading := state.snapshot()
	if reading.status != "done" {
		t.Fatalf("解读应完成，实际状态 %q", reading.status)
	}
	if !strings.Contains(reading.text, "买盘更强") {
		t.Fatalf("解读应是模型的答复，实际 %q", reading.text)
	}
	if svc.calls() != 1 {
		t.Fatalf("模型应被问 1 次，实际 %d 次", svc.calls())
	}
	if !strings.Contains(svc.subject, "竞价过程数据") {
		t.Fatalf("模型应读到页面的数据，实际 %q", svc.subject)
	}
	if !strings.Contains(svc.ask, "说明什么") {
		t.Fatalf("模型应读到用户的问题，实际 %q", svc.ask)
	}
	if !strings.Contains(svc.title, "600519") {
		t.Fatalf("会话名应说明是哪只股票，实际 %q", svc.title)
	}
}

// TestAFailedReadingSaysWhy: a reading that could not be made says so,
// and the page keeps working.
func TestAFailedReadingSaysWhy(t *testing.T) {
	svc := &fakeInterpreter{err: errors.New("模型不可用")}
	states := &aiReadStates{}
	state := states.of("集合竞价")
	startAIRead(svc, aiReadRequest{
		Tab:     "集合竞价",
		Subject: func() string { return "数据" },
	}, state)
	for i := 0; i < 200 && !readEnded(state); i++ {
		runtime.Gosched()
	}
	reading := state.snapshot()
	if reading.status != "failed" {
		t.Fatalf("失败的解读状态应是 failed，实际 %q", reading.status)
	}
	if !strings.Contains(reading.errText, "模型不可用") {
		t.Fatalf("失败原因应保留模型的话，实际 %q", reading.errText)
	}
}

// TestAnEmptyPageIsNotAskedAbout: a tab with nothing to read does not
// reach the model.
func TestAnEmptyPageIsNotAskedAbout(t *testing.T) {
	svc := &fakeInterpreter{answer: "不该被问到"}
	states := &aiReadStates{}
	state := states.of("集合竞价")
	startAIRead(svc, aiReadRequest{
		Tab:     "集合竞价",
		Subject: func() string { return "" },
	}, state)
	for i := 0; i < 50; i++ {
		runtime.Gosched()
	}
	if svc.calls() != 0 {
		t.Fatalf("没有内容时不应问模型，实际问了 %d 次", svc.calls())
	}
}

// TestEachTabKeepsItsOwnReading: reading one tab does not disturb
// another.
func TestEachTabKeepsItsOwnReading(t *testing.T) {
	states := &aiReadStates{}
	auction := states.of("集合竞价")
	finance := states.of("财务")
	if auction == finance {
		t.Fatal("不同 tab 的解读状态应是各自的")
	}
	if states.of("集合竞价") != auction {
		t.Fatal("同一 tab 的解读状态应是同一个")
	}
}

// readEnded says whether the reading has landed: the reading runs on a
// goroutine of its own, and the test waits for it.
func readEnded(state *aiReadState) bool {
	status := state.snapshot().status
	return status == "done" || status == "failed"
}

// TestTheReadingShowsOnThePageWhenTheButtonIsPressed: the reader presses
// the button, and the answer lands on the page — the reading is not
// only in the state, it is shown.
func TestTheReadingShowsOnThePageWhenTheButtonIsPressed(t *testing.T) {
	svc := &fakeInterpreter{answer: "这次竞价买盘明显更主动，开盘大概率高开。"}
	tt := ui.NewTester(func() {
		sources := newStockTabSources("600519")
		sources.tab.Set(6)
		sources.arm(6)
		detail := ui.NewAsync(func() string { return "600519" }, func(ctx context.Context, c string) (StockDetail, error) {
			return StockDetail{Code: "600519", Name: "贵州茅台", Price: 1442.5, LastClose: 1435.0}, nil
		})
		extra := newCountingStockExtra(false)
		extra.auction = []AuctionRow{
			{Time: "09:20:00", Price: 1440.0, Match: 100, Unmatched: 5000, Side: "买"},
			{Time: "09:25:00", Price: 1442.5, Match: 300, Unmatched: 1200, Side: "卖"},
		}
		data := newStockTabData(extra, nil, sources, detail, nil)
		data.interpreter = svc
		stockAuctionPanel(data)
	}, 1280, 800)
	settle(tt)

	if !tt.HasText("解读这次竞价") {
		t.Fatalf("集合竞价页应有解读按钮；texts %q", tt.Texts())
	}
	if err := tt.Click("解读这次竞价"); err != nil {
		t.Fatalf("点击解读按钮失败: %v", err)
	}
	settle(tt)
	if !tt.HasText("买盘明显更主动") {
		t.Fatalf("解读应显示模型的答复；texts %q", tt.Texts())
	}
	if !tt.HasText("AI 解读") {
		t.Fatalf("解读应有自己的标题；texts %q", tt.Texts())
	}
}

// longReading is a reading long enough to fill a window several
// times over: the answer of a model that has much to say.
func longReading() string {
	var b strings.Builder
	for i := 0; i < 40; i++ {
		b.WriteString(fmt.Sprintf("第 %d 行解读，用来把页面撑开。\n\n", i))
	}
	return b.String()
}

// namedRect finds what the window shows of the first element whose
// accessible name holds the given text.
func namedRect(tt *ui.Tester, text string) (ui.Rect, bool) {
	for _, a := range tt.AccessAll() {
		if strings.Contains(a.Name, text) {
			return a.Bounds, true
		}
	}
	return ui.Rect{}, false
}

// readingBox is the room the reading is read in: the smallest scroll box
// that holds its first line.
func readingBox(tt *ui.Tester, first string) (ui.Rect, bool) {
	line, ok := namedRect(tt, first)
	if !ok {
		return ui.Rect{}, false
	}
	best := ui.Rect{}
	found := false
	for _, a := range tt.AccessAll() {
		if a.Role != ui.RoleScroll {
			continue
		}
		if a.Bounds.Y > line.Y || line.Y > a.Bounds.Y+a.Bounds.H {
			continue
		}
		if !found || a.Bounds.W*a.Bounds.H < best.W*best.H {
			best, found = a.Bounds, true
		}
	}
	return best, found
}

// TestTheReadingKeepsThePageItLandsOn: the reading shows on the page, and
// the page is still there — its own content still shows in the window,
// and it still scrolls.
//
// The reading is a wall of words. Left without a room of its own it
// grows as long as it likes, and the column it sits in squeezes the
// page's own scrolling out of the window: then the reader has neither
// the reading nor the page.
func TestTheReadingKeepsThePageItLandsOn(t *testing.T) {
	const windowHeight = 800
	for _, c := range []struct {
		name   string
		tab    int
		button string
		marker string
	}{
		{"概览", 0, "解读这只股票", "财务摘要"},
		{"财务", 1, "解读这些财务数据", "财务摘要"},
		{"资讯", 4, "解读这些资讯", "龙头公告"},
		{"技术指标", 5, "解读这些指标", "根 K 线"},
		{"集合竞价", 6, "解读这次竞价", "竞价轨迹"},
		{"分时", 7, "解读这条分时", "分时走势"},
		{"板块归属", 8, "解读板块归属", "概念板块"},
	} {
		t.Run(c.name, func(t *testing.T) {
			svc := &fakeInterpreter{answer: longReading()}
			tt := ui.NewTester(func() {
				sources := newStockTabSources("600519")
				sources.tab.Set(c.tab)
				sources.arm(c.tab)
				detail := ui.NewAsync(func() string { return "600519" }, func(ctx context.Context, code string) (StockDetail, error) {
					return StockDetail{Code: "600519", Name: "贵州茅台", Price: 1442.5, LastClose: 1435.0}, nil
				})
				extra := newCountingStockExtra(false)
				data := newStockTabData(extra, nil, sources, detail, nil)
				data.interpreter = svc
				stockTabPanels(data, stockHeaderActions{})
			}, 1280, windowHeight)
			settle(tt)

			if err := tt.Click(c.button); err != nil {
				t.Fatalf("点击解读按钮失败: %v", err)
			}
			settle(tt)
			if !tt.HasText("AI 解读") {
				t.Fatalf("解读应显示在页面上；texts %q", tt.Texts())
			}

			// The reading is read in a room of its own, and that room is
			// bounded: a long answer does not grow the page.
			box, ok := readingBox(tt, "第 0 行解读")
			if !ok {
				t.Fatal("解读应有自己的一屏")
			}
			if box.H <= 0 {
				t.Fatalf("解读的滚动区塌陷成 %v", box)
			}
			if box.H > aiReadHeightCeiling {
				t.Fatalf("解读的滚动区高 %v，超过上限 %v", box.H, aiReadHeightCeiling)
			}

			// The page's own content is still in the window.
			marker, ok := namedRect(tt, c.marker)
			if !ok {
				t.Fatalf("页面应有 %q；texts %q", c.marker, tt.Texts())
			}
			if marker.H <= 0 || marker.Y >= windowHeight || marker.Y+marker.H <= 0 {
				t.Fatalf("解读落地后页面自己的内容被挤出窗口：%v", marker)
			}
			t.Logf("[%s] 解读区 %v，页面内容 %q 在 %v", c.name, box, c.marker, marker)
		})
	}
}

// TestAReadingIsNotOfferedWithoutAModel: without a model the page says
// why, instead of offering a button that cannot work.
func TestAReadingIsNotOfferedWithoutAModel(t *testing.T) {
	tt := ui.NewTester(func() {
		sources := newStockTabSources("600519")
		sources.tab.Set(6)
		sources.arm(6)
		detail := ui.NewAsync(func() string { return "600519" }, func(ctx context.Context, c string) (StockDetail, error) {
			return StockDetail{Code: "600519", Name: "贵州茅台", Price: 1442.5, LastClose: 1435.0}, nil
		})
		extra := newCountingStockExtra(false)
		extra.auction = []AuctionRow{{Time: "09:25:00", Price: 1442.5, Match: 300, Unmatched: 1200, Side: "卖"}}
		data := newStockTabData(extra, nil, sources, detail, nil)
		data.interpreter = &unreadyInterpreter{}
		stockAuctionPanel(data)
	}, 1280, 800)
	settle(tt)

	if tt.HasText("解读这次竞价") {
		t.Fatalf("没有模型时不应给出解读按钮；texts %q", tt.Texts())
	}
	if !tt.HasText("AI 解读暂不可用") {
		t.Fatalf("没有模型时页面应说明原因；texts %q", tt.Texts())
	}
}

// unreadyInterpreter is an assistant with no model behind it.
type unreadyInterpreter struct{}

func (u *unreadyInterpreter) AIInterpret(_ context.Context, _, _, _ string) (aisession.Interpretation, error) {
	return aisession.Interpretation{}, errors.New("没有模型")
}

func (u *unreadyInterpreter) AIConfig() AIConfig {
	return AIConfig{Available: false, Reason: "尚未配置模型"}
}
