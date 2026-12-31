package desktop

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"
	"github.com/sjzsdu/tongstock/pkg/watchlist"
)

// countingStockExtra is the extra service behind the tab tests. Every read
// is counted, so a switch back to an opened tab must not ask again.
type countingStockExtra struct {
	*quoteCountingStock
	mu     sync.Mutex
	counts map[string]int
	errs   map[string]error
	// saved keeps the beautifications which were made, the way the store
	// keeps them on the disk.
	saved    map[string]F10BeautifySaved
	offline  bool
	finance  FinanceView
	xdxr     []XdxrRow
	cats     []CompanyCategory
	contents map[string]string
	news     NewsView
	indics   IndicatorView
	auction  []AuctionRow
	minute   MinuteView
	blocks   []BlockMemberRow
}

func newCountingStockExtra(offline bool) *countingStockExtra {
	return &countingStockExtra{
		quoteCountingStock: &quoteCountingStock{fakeStock: sampleStock()},
		counts:             map[string]int{},
		errs:               map[string]error{},
		offline:            offline,
		finance: FinanceView{
			Code: "600519", Source: financeSourceSnapshot, DataDate: "2026-09-30",
			ZongGuBen: 125619.78, LiuTongGuBen: 125619.78,
			ZongZiChan: 300000000, JingZiChan: 200000000, JingLiRun: 8000000,
			MeiGuJingZiChan: 20.5, GuDongRenShu: 180000, UpdatedDate: "2026-09-30",
		},
		xdxr: []XdxrRow{
			{Date: "2026-06-20", Category: "分红", FenHong: 2.5},
			{Date: "2025-06-18", Category: "分红送转", FenHong: 1.5, SongZhuanGu: 2},
		},
		cats: []CompanyCategory{
			{Name: "公司概况", Filename: "000001.txt"},
			{Name: "股东研究", Filename: "000002.txt"},
		},
		contents: map[string]string{
			"公司概况": "【1.基本资料】\n" +
				"┌───────┬───────────────┐\n" +
				"│公司名称│中远海能         │\n" +
				"├───────┼───────────────┤\n" +
				"│证券简称│600026         │\n" +
				"└───────┴───────────────┘\n" +
				"【2.最新财报】\n" +
				"┌──────────┬──────┬──────┐\n" +
				"│财务指标   │2026-09-30│2025-12-31│\n" +
				"├──────────┼──────┼──────┤\n" +
				"│每股收益   │ 1.3514│ 0.8262│\n" +
				"│净利润     │738910.70│403731.09│\n" +
				"└──────────┴──────┴──────┘\n",
			"股东研究": "股东研究正文\n\n户数下降。",
		},
		news: NewsView{Code: "600519", Status: "ok", Rows: []NewsRow{
			{Time: "2026-12-18 09:00", Source: "eastmoney", Type: "news", Title: "龙头公告", Summary: "强关联摘要", URL: "https://example.com/a", Match: "原生"},
			{Time: "2026-12-18 10:00", Source: "sina", Type: "news", Title: "正文提及", Summary: "弱关联摘要", URL: "https://example.com/b", Match: "名称命中"},
			{Time: "2026-12-18 11:00", Source: "eastmoney", Type: "notice", Title: "代码命中公告", Summary: "另一个强关联摘要", URL: "https://example.com/c", Match: "代码命中"},
		}},
		indics: IndicatorView{Code: "600519", Period: "day", DataDate: "2026-12-18", Rows: []IndicatorRow{
			{Date: "2026-12-17", Close: 1438, MA5: 1430, DIF: 0.2, K: 55},
			{Date: "2026-12-18", Close: 1452, MA5: 1440, DIF: 0.5, MACD: 0.2, K: 60, J: 70, Signals: "MACD金叉"},
		}},
		auction: []AuctionRow{
			{Time: "09:20:00", Price: 1430, Match: 200, Side: "买"},
			{Time: "09:25:00", Price: 1440, Match: 100, Unmatched: 20, Side: "卖"},
		},
		minute: MinuteView{
			Code: "600519", Date: "2026-12-18", Realtime: true,
			Points: []MinutePoint{
				{Time: "09:31", Price: 1424.00, Volume: 1200},
				{Time: "09:32", Price: 1426.50, Volume: 900},
				{Time: "10:00", Price: 1430.00, Volume: 2400},
				{Time: "11:30", Price: 1428.00, Volume: 800},
				{Time: "13:01", Price: 1427.50, Volume: 700},
				{Time: "14:00", Price: 1435.00, Volume: 1800},
				{Time: "15:00", Price: 1432.00, Volume: 1500},
			},
			AvgPrice: []float64{1424.00, 1425.07, 1427.70, 1427.75, 1427.72, 1429.48, 1430.08},
		},
		blocks: []BlockMemberRow{
			{Block: "白酒", Code: "600519", Name: "贵州茅台", File: "block_gn.dat"},
			{Block: "沪股通", Code: "600519", Name: "贵州茅台", File: "block_fg.dat"},
			{Block: "上证50", Code: "600519", Name: "贵州茅台", File: "block_zs.dat"},
		},
	}
}

func (f *countingStockExtra) IsOffline() bool { return f.offline }

func (f *countingStockExtra) inc(name string) {
	f.mu.Lock()
	f.counts[name]++
	f.mu.Unlock()
}

func (f *countingStockExtra) count(name string) int {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.counts[name]
}

func (f *countingStockExtra) setErr(name string, err error) {
	f.mu.Lock()
	f.errs[name] = err
	f.mu.Unlock()
}

func (f *countingStockExtra) readErr(name string) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.errs[name]
}

func (f *countingStockExtra) Finance(string) (FinanceView, error) {
	f.inc("finance")
	if err := f.readErr("finance"); err != nil {
		return FinanceView{}, err
	}
	return f.finance, nil
}

func (f *countingStockExtra) Xdxr(string) ([]XdxrRow, error) {
	f.inc("xdxr")
	if err := f.readErr("xdxr"); err != nil {
		return nil, err
	}
	return f.xdxr, nil
}

func (f *countingStockExtra) Company(string) ([]CompanyCategory, error) {
	f.inc("company")
	if err := f.readErr("company"); err != nil {
		return nil, err
	}
	return f.cats, nil
}

func (f *countingStockExtra) CompanyContent(_ string, block string) (CompanyContentView, error) {
	f.inc("company_content")
	if err := f.readErr("company_content"); err != nil {
		return CompanyContentView{}, err
	}
	content := f.contents[block]
	return CompanyContentView{Text: content, Sections: companySections(content)}, nil
}

func (f *countingStockExtra) StockNews(ctx context.Context, _ string) (NewsView, error) {
	f.inc("news")
	if err := f.readErr("news"); err != nil {
		return NewsView{}, err
	}
	return f.news, nil
}

func (f *countingStockExtra) Indicators(ctx context.Context, _, _ string) (IndicatorView, error) {
	f.inc("indicators")
	if err := f.readErr("indicators"); err != nil {
		return IndicatorView{}, err
	}
	return f.indics, nil
}

func (f *countingStockExtra) Auction(string) ([]AuctionRow, error) {
	f.inc("auction")
	if err := f.readErr("auction"); err != nil {
		return nil, err
	}
	return f.auction, nil
}

func (f *countingStockExtra) Minute(string) (MinuteView, error) {
	f.inc("minute")
	if err := f.readErr("minute"); err != nil {
		return MinuteView{}, err
	}
	return f.minute, nil
}

func (f *countingStockExtra) BlocksOfStock(string) ([]BlockMemberRow, error) {
	f.inc("blocks")
	if err := f.readErr("blocks"); err != nil {
		return nil, err
	}
	return f.blocks, nil
}

// F10Beautify answers the beautification of a column with the plan the
// test wants, so that the panel can be checked without a model. The plan is
// kept, the way the facade keeps it on the disk.
func (f *countingStockExtra) F10Beautify(_ context.Context, code, block string, content CompanyContentView) (F10BeautifyResult, error) {
	f.inc("beautify")
	if err := f.readErr("beautify"); err != nil {
		return F10BeautifyResult{}, err
	}
	result := F10BeautifyResult{
		View: F10BeautifyView{
			Block:   block,
			Summary: "这是 AI 写的摘要",
			Metrics: []F10BeautifyMetric{{Label: "每股收益", Value: "1.3514"}},
		},
		SourceHash: f10SourceHash(content.Text),
		Model:      "fake",
	}
	f.mu.Lock()
	if f.saved == nil {
		f.saved = map[string]F10BeautifySaved{}
	}
	f.saved[code+"/"+block] = F10BeautifySaved{Result: result, Saved: true, CreatedAt: time.Now()}
	f.mu.Unlock()
	return result, nil
}

// F10BeautifySaved reads back the plan which was kept for a column.
func (f *countingStockExtra) F10BeautifySaved(code, block string) (F10BeautifySaved, error) {
	f.inc("beautifySaved")
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.saved[code+"/"+block], nil
}

func (f *countingStockExtra) AddWatchlist(code, name, group, note string) (watchlist.WatchlistStock, error) {
	f.inc("watchlist")
	return watchlist.WatchlistStock{Code: code, Name: name, Group: group, Note: note}, nil
}

type fakeChartOpener struct{ codes []string }

func (f *fakeChartOpener) OpenChart(code string) { f.codes = append(f.codes, code) }

func TestTheStockDetailTabsShowEachFunction(t *testing.T) {
	stock := newCountingStockExtra(false)
	tt := ui.NewTester(stockView(StockDetailPage(stock, nil), "600519"), 1280, 800)
	settle(tt)

	for _, want := range []string{"贵州茅台", "迷你日 K", "财务摘要", "来源：本地快照"} {
		if !tt.HasText(want) {
			t.Errorf("overview does not show %q; texts %q", want, tt.Texts())
		}
	}
	cases := []struct {
		tab  string
		want []string
	}{
		{"财务", []string{"财务摘要", "总股本", "125619.78 万股", "来源：本地快照"}},
		{"除权除息", []string{"2026-06-20", "分红", "最近除权日", "4.0000 元/股"}},
		{"F10 公司", []string{"点一个栏目查看公司资料。", "公司概况", "搜索栏目"}},
		{"资讯", []string{"龙头公告", "名称命中", "强关联摘要", "仅强关联", "打开原文"}},
		{"技术指标", []string{"1452.00", "MACD金叉", "参数来源：", "日K", "趋势", "动能", "均线交织", "近期信号"}},
		{"集合竞价", []string{"09:25:00", "1440.000", "竞价成交价", "高开", "卖方占优", "竞价轨迹", "开盘竞价 09:20–09:25"}},
		{"板块归属", []string{"白酒", "沪股通", "600519", "概念板块", "行业板块", "指数板块", "共 3 个板块"}},
	}
	for _, c := range cases {
		if err := tt.Click(c.tab); err != nil {
			t.Fatalf("click %q: %v", c.tab, err)
		}
		settle(tt)
		for _, want := range c.want {
			if !tt.HasText(want) {
				t.Errorf("tab %q does not show %q; texts %q", c.tab, want, tt.Texts())
			}
		}
	}
}

// TestTheF10PanelShowsATableAsCells is the promise of the F10 panel: the
// tables TDX draws as text are read as tables, not as the frame TDX draws
// them with.
func TestTheF10PanelShowsATableAsCells(t *testing.T) {
	stock := newCountingStockExtra(false)
	tt := ui.NewTester(stockView(StockDetailPage(stock, nil), "600519"), 1280, 800)
	settle(tt)

	if err := tt.Click("F10 公司"); err != nil {
		t.Fatal(err)
	}
	settle(tt)
	if err := tt.Click("公司概况"); err != nil {
		t.Fatal(err)
	}
	settle(tt)

	for _, want := range []string{
		"1.基本资料", "公司名称", "中远海能", "证券简称", "600026",
		"2.最新财报", "财务指标", "2026-09-30", "每股收益", "1.3514", "净利润", "738910.70",
	} {
		if !tt.HasText(want) {
			t.Errorf("the F10 panel does not show %q; texts %q", want, tt.Texts())
		}
	}
	for _, frame := range []string{"│", "┌", "─"} {
		for _, text := range tt.Texts() {
			if strings.Contains(text, frame) {
				t.Errorf("the F10 panel still shows the frame of TDX in %q", text)
			}
		}
	}
}

// TestTheF10PanelStandsOnOneLineAndScrollsItsBody is the layout of the F10
// panel: the catalogue and the body of a block stand side by side with
// their tops on one line, and a block that is longer than the panel
// scrolls in the body instead of running out of the window.
func TestTheF10PanelStandsOnOneLineAndScrollsItsBody(t *testing.T) {
	stock := newCountingStockExtra(false)
	tt := ui.NewTester(stockView(StockDetailPage(stock, nil), "600519"), 1280, 800)
	settle(tt)
	if err := tt.Click("F10 公司"); err != nil {
		t.Fatal(err)
	}
	settle(tt)

	catalogue, ok := tt.Find("F10 栏目")
	if !ok {
		t.Fatal("the panel has no catalogue")
	}
	body, ok := tt.Find("公司资料")
	if !ok {
		t.Fatal("the panel has no body")
	}
	if catalogue.Y != body.Y {
		t.Errorf("the cards do not stand on one line: the catalogue at %v, the body at %v", catalogue.Y, body.Y)
	}

	// A block longer than the panel: its last row has to be reachable.
	var block strings.Builder
	block.WriteString("【1.最新财报】\n")
	block.WriteString("┌──────────┬──────┐\n│财务指标   │2026-09-30│\n├──────────┼──────┤\n")
	for i := 0; i < 60; i++ {
		block.WriteString(fmt.Sprintf("│指标%d      │ %8.2f│\n", i, float64(i)))
	}
	block.WriteString("└──────────┴──────┘\n")
	stock.contents["公司概况"] = block.String()
	if err := tt.Click("公司概况"); err != nil {
		t.Fatal(err)
	}
	settle(tt)
	if _, ok := tt.Find("指标0"); !ok {
		t.Fatalf("the block is not shown; texts %q", tt.Texts())
	}
	for i := 0; i < 40; i++ {
		if last, ok := tt.Find("指标59"); ok && last.Y > 0 && last.Y < 800 {
			return
		}
		tt.Scroll(ui.Point{X: 700, Y: 500}, 0, 400)
		settle(tt)
	}
	t.Error("the body cannot scroll to the last row of the block")
}

// TestTheF10BlockIsOneDocument is the promise of the body of a block: it is
// one document that scrolls, not a table that scrolls inside a body that
// scrolls as well. A long table therefore takes the height it needs, and
// the reader scrolls the body to reach its last row.
func TestTheF10BlockIsOneDocument(t *testing.T) {
	stock := newCountingStockExtra(false)
	var block strings.Builder
	block.WriteString("【1.最新财报】\n")
	block.WriteString("┌──────────┬──────┬──────┐\n│财务指标   │2026-09-30│2025-12-31│\n├──────────┼──────┼──────┤\n")
	for i := 0; i < 60; i++ {
		block.WriteString(fmt.Sprintf("│指标%d      │ %8.2f│ %8.2f│\n", i, float64(i), float64(i)))
	}
	block.WriteString("└──────────┴──────┴──────┘\n")
	stock.contents["公司概况"] = block.String()

	tt := ui.NewTester(stockView(StockDetailPage(stock, nil), "600519"), 1280, 800)
	settle(tt)
	if err := tt.Click("F10 公司"); err != nil {
		t.Fatal(err)
	}
	settle(tt)
	if err := tt.Click("公司概况"); err != nil {
		t.Fatal(err)
	}
	settle(tt)

	// The table is laid out whole: it does not scroll in a box of its own.
	if _, ok := tt.Find("指标59"); !ok {
		t.Fatalf("the table scrolls on its own; texts %q", tt.Texts())
	}
	var tableHeight, bodyHeight float64
	for _, node := range tt.Access().Nodes {
		switch node.Role {
		case ui.RoleTable:
			tableHeight = node.Bounds.H
		case ui.RoleScroll:
			if node.Bounds.X > 300 {
				bodyHeight = node.Bounds.H
			}
		}
	}
	if tableHeight <= bodyHeight {
		t.Errorf("the table is %v high in a body of %v: it has a scroll bar of its own", tableHeight, bodyHeight)
	}

	// The block is one document: scrolling the body takes the head of the
	// table with its rows, instead of moving the rows alone.
	head, _ := tt.Find("财务指标")
	row, _ := tt.Find("指标0")
	tt.Scroll(ui.Point{X: 700, Y: 500}, 0, 300)
	settle(tt)
	headAfter, _ := tt.Find("财务指标")
	rowAfter, _ := tt.Find("指标0")
	if headAfter.Y >= head.Y || rowAfter.Y >= row.Y {
		t.Errorf("the block did not scroll as one: the head at %v -> %v, the row at %v -> %v",
			head.Y, headAfter.Y, row.Y, rowAfter.Y)
	}
}

// longCompanyBlock is a block of figures long enough to scroll. Its table
// has three columns, so it is shown as a table and not as a listing.
func longCompanyBlock(title string) string {
	var block strings.Builder
	block.WriteString("【1." + title + "】\n")
	block.WriteString("┌──────────┬──────┬──────┐\n│财务指标   │2026-09-30│2025-12-31│\n├──────────┼──────┼──────┤\n")
	for i := 0; i < 60; i++ {
		block.WriteString(fmt.Sprintf("│指标%d      │ %8.2f│ %8.2f│\n", i, float64(i), float64(i)))
	}
	block.WriteString("└──────────┴──────┴──────┘\n")
	return block.String()
}

// TestEveryF10ColumnScrollsOnItsOwn is the promise of the body of a block:
// every column of the catalogue scrolls on its own, so one column does not
// move the other, and a column comes back to the place it was left in.
func TestEveryF10ColumnScrollsOnItsOwn(t *testing.T) {
	stock := newCountingStockExtra(false)
	stock.contents["公司概况"] = longCompanyBlock("公司概况")
	stock.contents["股东研究"] = longCompanyBlock("股东研究")

	tt := ui.NewTester(stockView(StockDetailPage(stock, nil), "600519"), 1280, 800)
	settle(tt)
	if err := tt.Click("F10 公司"); err != nil {
		t.Fatal(err)
	}
	settle(tt)
	if err := tt.Click("公司概况"); err != nil {
		t.Fatal(err)
	}
	settle(tt)

	top, ok := tt.Find("指标0")
	if !ok {
		t.Fatalf("the block is not shown; texts %q", tt.Texts())
	}
	tt.Scroll(ui.Point{X: 700, Y: 500}, 0, 300)
	settle(tt)
	scrolled, _ := tt.Find("指标0")
	if scrolled.Y >= top.Y {
		t.Fatalf("the block did not scroll: %v -> %v", top.Y, scrolled.Y)
	}

	// Another column opens at its own top, not where the last one was left.
	if err := tt.Click("股东研究"); err != nil {
		t.Fatal(err)
	}
	settle(tt)
	other, ok := tt.Find("指标0")
	if !ok {
		t.Fatalf("the other block is not shown; texts %q", tt.Texts())
	}
	if other.Y <= scrolled.Y {
		t.Errorf("the other column kept the place of the last one: %v, want about %v", other.Y, top.Y)
	}

	// The first column comes back to the place it was left in.
	if err := tt.Click("公司概况"); err != nil {
		t.Fatal(err)
	}
	settle(tt)
	back, _ := tt.Find("指标0")
	if back.Y != scrolled.Y {
		t.Errorf("the column came back at %v, want the %v it was left in", back.Y, scrolled.Y)
	}
}

func TestStockDetailTabsDoNotRefetchWhenSwitching(t *testing.T) {
	stock := newCountingStockExtra(false)
	tt := ui.NewTester(stockView(StockDetailPage(stock, nil), "600519"), 1280, 800)
	settle(tt)

	if stock.quote != 1 || stock.detail != 0 || stock.bars != 1 || stock.count("finance") != 1 {
		t.Fatalf("overview reads quote=%d detail=%d bars=%d finance=%d, want 1/0/1/1",
			stock.quote, stock.detail, stock.bars, stock.count("finance"))
	}
	for _, name := range []string{"xdxr", "company", "company_content", "news", "indicators", "auction", "blocks"} {
		if got := stock.count(name); got != 0 {
			t.Errorf("unopened tab %s was read %d times", name, got)
		}
	}

	for _, tab := range []string{"财务", "除权除息", "F10 公司", "资讯", "技术指标", "集合竞价", "板块归属"} {
		if err := tt.Click(tab); err != nil {
			t.Fatalf("click %q: %v", tab, err)
		}
		settle(tt)
	}
	for name, want := range map[string]int{
		"finance": 1, "xdxr": 1, "company": 1, "company_content": 0,
		"news": 1, "indicators": 1, "auction": 1, "blocks": 1,
	} {
		if got := stock.count(name); got != want {
			t.Errorf("%s read %d times, want %d", name, got, want)
		}
	}

	if err := tt.Click("概览"); err != nil {
		t.Fatal(err)
	}
	settle(tt)
	if stock.count("finance") != 1 || stock.count("xdxr") != 1 || stock.count("news") != 1 {
		t.Fatalf("switching back refetched: finance=%d xdxr=%d news=%d",
			stock.count("finance"), stock.count("xdxr"), stock.count("news"))
	}
}

// TestTheStockDetailPageHasNoRefreshButton: the page does not reload by
// hand any more. The shell reloads the data of the page when the data
// changes, so the tab strip keeps the tabs alone.
func TestTheStockDetailPageHasNoRefreshButton(t *testing.T) {
	stock := newCountingStockExtra(false)
	tt := ui.NewTester(stockView(StockDetailPage(stock, nil), "600519"), 1280, 800)
	settle(tt)

	if _, ok := tt.Find("刷新"); ok {
		t.Fatalf("the page still has a 刷新 button; texts %q", tt.Texts())
	}
	if err := tt.Click("刷新"); err == nil {
		t.Fatal("the page still answers a click on 刷新")
	}
}

// TestTheBasicInfoStaysVisibleWhenTheTabChanges is the promise of the basic
// information of the stock: it stands above the tabs, so the reader keeps it
// in view whichever tab is open.
func TestTheBasicInfoStaysVisibleWhenTheTabChanges(t *testing.T) {
	stock := newCountingStockExtra(false)
	tt := ui.NewTester(stockView(StockDetailPage(stock, nil), "600519"), 1280, 800)
	settle(tt)

	basic := []string{
		"贵州茅台", "1452.00", "+1.86%", "今开", "1436.00", "最高", "1458.80",
		"最低", "1430.20", "昨收", "1425.50", "成交量", "数据日期", "2026-12-18",
	}
	price, ok := tt.Find("1452.00")
	if !ok {
		t.Fatalf("the page does not show the quote; texts %q", tt.Texts())
	}
	strip, ok := tt.Find("财务")
	if !ok {
		t.Fatalf("the page has no tab strip; texts %q", tt.Texts())
	}
	if price.Y >= strip.Y {
		t.Errorf("the basic information is not above the tabs: the price at %v, the strip at %v", price.Y, strip.Y)
	}

	for _, tab := range []string{"财务", "除权除息", "F10 公司", "资讯", "技术指标", "集合竞价", "板块归属"} {
		if err := tt.Click(tab); err != nil {
			t.Fatalf("click %q: %v", tab, err)
		}
		settle(tt)
		for _, want := range basic {
			if !tt.HasText(want) {
				t.Errorf("tab %q hides the basic information %q; texts %q", tab, want, tt.Texts())
			}
		}
		cell, ok := tt.Find("今开")
		if !ok || cell.Y > 800 {
			t.Errorf("tab %q puts the basic information out of sight: %v", tab, cell)
		}
	}
}

// TestTheF10PanelOffersTheAIBeautification is the button of the panel: it
// asks for a plan of the column and shows it. The column itself is one
// click away, so that the reader can compare the two.
func TestTheF10PanelOffersTheAIBeautification(t *testing.T) {
	stock := newCountingStockExtra(false)
	tt := ui.NewTester(stockView(StockDetailPage(stock, nil), "600519"), 1280, 800)
	settle(tt)
	if err := tt.Click("F10 公司"); err != nil {
		t.Fatal(err)
	}
	settle(tt)
	if err := tt.Click("公司概况"); err != nil {
		t.Fatal(err)
	}
	settle(tt)

	if err := tt.Click("AI美化"); err != nil {
		t.Fatalf("the panel has no AI美化 button: %v", err)
	}
	settleUntil(tt, func() bool { return stock.count("beautify") == 1 })
	settle(tt)

	for _, want := range []string{"AI 美化", "这是 AI 写的摘要", "每股收益", "1.3514"} {
		if !tt.HasText(want) {
			t.Errorf("the beautification does not show %q; texts %q", want, tt.Texts())
		}
	}
	if tt.HasText("1.基本资料") {
		t.Error("the column itself is shown beside the plan; the two are two faces of one column")
	}
	if err := tt.Click("源数据"); err != nil {
		t.Fatalf("the panel has no 源数据 button: %v", err)
	}
	settle(tt)
	if !tt.HasText("1.基本资料") {
		t.Errorf("the column is not shown on the source face; texts %q", tt.Texts())
	}
	if tt.HasText("这是 AI 写的摘要") {
		t.Error("the plan is shown on the source face")
	}
	if err := tt.Click("美化后"); err != nil {
		t.Fatalf("the panel has no 美化后 button: %v", err)
	}
	settle(tt)
	if !tt.HasText("这是 AI 写的摘要") {
		t.Errorf("the plan is not shown on the beautified face; texts %q", tt.Texts())
	}
}

// TestTheKeptBeautificationIsThereAfterARestart is what keeping the plan
// means: the reader finds it again after the app is closed, and the model is
// not asked a second time.
func TestTheKeptBeautificationIsThereAfterARestart(t *testing.T) {
	stock := newCountingStockExtra(false)
	tt := ui.NewTester(stockView(StockDetailPage(stock, nil), "600519"), 1280, 800)
	settle(tt)
	if err := tt.Click("F10 公司"); err != nil {
		t.Fatal(err)
	}
	settle(tt)
	if err := tt.Click("公司概况"); err != nil {
		t.Fatal(err)
	}
	settle(tt)
	if err := tt.Click("AI美化"); err != nil {
		t.Fatalf("the panel has no AI美化 button: %v", err)
	}
	settleUntil(tt, func() bool { return stock.count("beautify") == 1 })
	settle(tt)

	// 重启：新的页面，同一个本地存储。
	again := ui.NewTester(stockView(StockDetailPage(stock, nil), "600519"), 1280, 800)
	settle(again)
	if err := again.Click("F10 公司"); err != nil {
		t.Fatal(err)
	}
	settle(again)
	if err := again.Click("公司概况"); err != nil {
		t.Fatal(err)
	}
	settle(again)

	if stock.count("beautify") != 1 {
		t.Errorf("the model was asked again for a plan which was kept: %d times", stock.count("beautify"))
	}
	if err := again.Click("美化后"); err != nil {
		t.Fatalf("the panel has no 美化后 button: %v", err)
	}
	settle(again)
	if !again.HasText("这是 AI 写的摘要") {
		t.Errorf("the kept plan is not shown after the restart; texts %q", again.Texts())
	}
}

// TestTheBeautificationIsOutOfDateWhenTheColumnChanged is what the reader
// wants: the F10 column has changed since the plan was made, the plan says
// so, and a new beautification makes it match the column again.
func TestTheBeautificationIsOutOfDateWhenTheColumnChanged(t *testing.T) {
	stock := newCountingStockExtra(false)
	tt := ui.NewTester(stockView(StockDetailPage(stock, nil), "600519"), 1280, 800)
	settle(tt)
	if err := tt.Click("F10 公司"); err != nil {
		t.Fatal(err)
	}
	settle(tt)
	if err := tt.Click("公司概况"); err != nil {
		t.Fatal(err)
	}
	settle(tt)
	if err := tt.Click("AI美化"); err != nil {
		t.Fatalf("the panel has no AI美化 button: %v", err)
	}
	settleUntil(tt, func() bool { return stock.count("beautify") == 1 })
	settle(tt)

	// 原文变了：公司又发了一次财报。
	stock.mu.Lock()
	stock.contents["公司概况"] = "【1.基本资料】\n公司名称\t中远海能\n【2.最新财报】\n每股收益\t1.5000\n"
	stock.mu.Unlock()

	// 重启之后读到的是新的原文。
	again := ui.NewTester(stockView(StockDetailPage(stock, nil), "600519"), 1280, 800)
	settle(again)
	if err := again.Click("F10 公司"); err != nil {
		t.Fatal(err)
	}
	settle(again)
	if err := again.Click("公司概况"); err != nil {
		t.Fatal(err)
	}
	settle(again)
	if err := again.Click("美化后"); err != nil {
		t.Fatalf("the panel has no 美化后 button: %v", err)
	}
	settle(again)

	if !again.HasText("F10 原文已经更新") {
		t.Errorf("the plan is not marked as out of date; texts %q", again.Texts())
	}
	if err := again.Click("重新美化这一栏"); err != nil {
		t.Fatalf("the panel has no button to beautify again: %v", err)
	}
	settleUntil(again, func() bool { return stock.count("beautify") == 2 })
	settle(again)
	if again.HasText("F10 原文已经更新") {
		t.Errorf("the plan is still marked as out of date after it was made again; texts %q", again.Texts())
	}
}

func TestF10CatalogueSelectionAndCopy(t *testing.T) {
	stock := newCountingStockExtra(false)
	tt := ui.NewTester(stockView(StockDetailPage(stock, nil), "600519"), 1280, 800)
	settle(tt)
	if err := tt.Click("F10 公司"); err != nil {
		t.Fatal(err)
	}
	settle(tt)

	if err := tt.Focus("搜索栏目"); err != nil {
		t.Fatal(err)
	}
	tt.Type("股东")
	settle(tt)
	if !tt.HasText("股东研究") || tt.HasText("公司概况") {
		t.Fatalf("catalogue search did not filter; texts %q", tt.Texts())
	}

	if err := tt.Click("股东研究"); err != nil {
		t.Fatal(err)
	}
	settle(tt)
	for _, want := range []string{"股东研究正文", "户数下降。", "复制全文"} {
		if !tt.HasText(want) {
			t.Errorf("F10 body does not show %q; texts %q", want, tt.Texts())
		}
	}
	if got := stock.count("company"); got != 1 {
		t.Errorf("F10 catalogue read %d times, want 1", got)
	}
	if got := stock.count("company_content"); got != 1 {
		t.Errorf("F10 body read %d times, want 1", got)
	}

	if err := tt.Click("复制全文"); err != nil {
		t.Fatal(err)
	}
	if clipboard := tt.Clipboard(); !strings.Contains(clipboard, "股东研究正文") || !strings.Contains(clipboard, "户数下降。") {
		t.Fatalf("clipboard = %q, want the whole F10 body", clipboard)
	}
}

func TestNewsStrongFilterAndNarrowLayout(t *testing.T) {
	stock := newCountingStockExtra(false)
	tt := ui.NewTester(stockView(StockDetailPage(stock, nil), "600519"), 1280, 800)
	settle(tt)
	if err := tt.Click("资讯"); err != nil {
		t.Fatal(err)
	}
	settle(tt)
	if !tt.HasText("正文提及") {
		t.Fatalf("all news must include the weak match; texts %q", tt.Texts())
	}
	if err := tt.Click("仅强关联"); err != nil {
		t.Fatal(err)
	}
	settle(tt)
	if tt.HasText("正文提及") {
		t.Fatalf("strong-only filter kept a name-only match; texts %q", tt.Texts())
	}
	for _, want := range []string{"龙头公告", "代码命中公告"} {
		if !tt.HasText(want) {
			t.Errorf("strong-only filter dropped %q; texts %q", want, tt.Texts())
		}
	}

	if newsUsesVerticalLayout(800) != true || newsUsesVerticalLayout(1280) != false {
		t.Fatal("news layout must stack below the narrow width")
	}
	narrow := ui.NewTester(stockView(StockDetailPage(newCountingStockExtra(false), nil), "600519"), 800, 800)
	settle(narrow)
	if err := narrow.Click("资讯"); err != nil {
		t.Fatal(err)
	}
	settle(narrow)
	if !narrow.HasText("龙头公告") || !narrow.HasText("强关联摘要") {
		t.Fatalf("narrow layout lost the list or detail; texts %q", narrow.Texts())
	}
}

func TestTabsSayWhyAnOfflineReadFailed(t *testing.T) {
	stock := newCountingStockExtra(true)
	stock.setErr("xdxr", errors.New("无网络"))
	tt := ui.NewTester(stockView(StockDetailPage(stock, nil), "600519"), 1280, 800)
	settle(tt)
	if err := tt.Click("除权除息"); err != nil {
		t.Fatal(err)
	}
	settle(tt)

	for _, want := range []string{"离线模式", "仅显示本地缓存", "无网络"} {
		if !tt.HasText(want) {
			t.Errorf("offline tab does not explain %q; texts %q", want, tt.Texts())
		}
	}
	if tt.HasText("查询失败") {
		t.Fatalf("one failed tab failed the whole page; texts %q", tt.Texts())
	}
}

func TestQuoteHeaderActions(t *testing.T) {
	stock := newCountingStockExtra(false)
	var routes []string
	navigate := func(path string) { routes = append(routes, path) }
	opener := &fakeChartOpener{}
	tt := ui.NewTester(stockView(StockDetailPage(stock, navigate, opener), "600519"), 1280, 800)
	settle(tt)

	for _, want := range []string{"查看 K 线", "独立窗口", "加自选", "复制代码"} {
		if !tt.HasText(want) {
			t.Errorf("header does not show action %q; texts %q", want, tt.Texts())
		}
	}
	for _, action := range []string{"查看 K 线", "独立窗口", "加自选"} {
		if err := tt.Click(action); err != nil {
			t.Fatalf("click %q: %v", action, err)
		}
		settle(tt)
	}
	// 加自选 opens the dialog that picks the group: the add lands when the
	// dialog confirms it.
	if !tt.HasText("添加自选股") {
		t.Fatalf("the add dialog does not show; texts %q", tt.Texts())
	}
	if err := tt.Click("添加"); err != nil {
		t.Fatalf("confirm the add: %v", err)
	}
	settle(tt)
	if err := tt.Click("复制代码"); err != nil {
		t.Fatalf("click %q: %v", "复制代码", err)
	}
	settle(tt)
	if len(routes) != 1 || routes[0] != "/chart/600519" {
		t.Fatalf("navigate routes = %v, want [/chart/600519]", routes)
	}
	if len(opener.codes) != 1 || opener.codes[0] != "600519" {
		t.Fatalf("independent window codes = %v, want [600519]", opener.codes)
	}
	if stock.count("watchlist") != 1 || !tt.HasText("已加入自选") {
		t.Fatalf("watchlist add did not happen; texts %q", tt.Texts())
	}
	if got := tt.Clipboard(); got != "600519" {
		t.Fatalf("clipboard = %q, want 600519", got)
	}
}

// TestTheSourceKeepsItsPlaceWhenTheFacesAreSwitched is that switching
// between the column and its beautified face does not lose the place the
// reader left the column in.
func TestTheSourceKeepsItsPlaceWhenTheFacesAreSwitched(t *testing.T) {
	stock := newCountingStockExtra(false)
	stock.contents["公司概况"] = longCompanyBlock("公司概况")

	tt := ui.NewTester(stockView(StockDetailPage(stock, nil), "600519"), 1280, 800)
	settle(tt)
	if err := tt.Click("F10 公司"); err != nil {
		t.Fatal(err)
	}
	settle(tt)
	if err := tt.Click("公司概况"); err != nil {
		t.Fatal(err)
	}
	settle(tt)

	top, ok := tt.Find("指标0")
	if !ok {
		t.Fatalf("the block is not shown; texts %q", tt.Texts())
	}
	tt.Scroll(ui.Point{X: 700, Y: 500}, 0, 300)
	settle(tt)
	scrolled, ok := tt.Find("指标0")
	if !ok {
		t.Fatalf("the block is not shown after the scroll; texts %q", tt.Texts())
	}
	if scrolled.Y >= top.Y {
		t.Fatalf("the block did not scroll: %v -> %v", top.Y, scrolled.Y)
	}

	// 美化过之后，两个面之间来回切。
	if err := tt.Click("AI美化"); err != nil {
		t.Fatalf("the panel has no AI美化 button: %v", err)
	}
	settleUntil(tt, func() bool { return stock.count("beautify") == 1 })
	settle(tt)
	if err := tt.Click("源数据"); err != nil {
		t.Fatalf("the panel has no 源数据 button: %v", err)
	}
	settle(tt)

	back, ok := tt.Find("指标0")
	if !ok {
		t.Fatalf("the block is not shown after the faces were switched; texts %q", tt.Texts())
	}
	if back.Y != scrolled.Y {
		t.Errorf("the column lost the place it was left in: %v, want %v", back.Y, scrolled.Y)
	}
}
