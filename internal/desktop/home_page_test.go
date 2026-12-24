package desktop

import (
	"context"
	"fmt"
	"testing"

	"github.com/egoist/mygo/ui"
	"github.com/sjzsdu/tongstock/internal/desktop/shell"
)

// fakeHomeService is the home page's service: one index board, one detail
// and a news page with a few hot items and hot stocks.
type fakeHomeService struct {
	board     IndexBoard
	detail    IndexDetail
	news      NewsPageView
	err       error
	detailErr error
}

func (f *fakeHomeService) MarketIndices(context.Context) (IndexBoard, error) {
	return f.board, f.err
}

func (f *fakeHomeService) IndexDetail(_ context.Context, code string) (IndexDetail, error) {
	if f.detailErr != nil {
		return IndexDetail{}, f.detailErr
	}
	d := f.detail
	if d.Quote.Code == "" {
		d.Quote.Code = code
	}
	return d, nil
}

func (f *fakeHomeService) NewsPage(context.Context, NewsFeedQuery) (NewsPageView, error) {
	return f.news, f.err
}

func sampleIndexBoard() IndexBoard {
	return IndexBoard{
		DataDate:  "2026-12-23",
		UpdatedAt: "15:00",
		Indices: []MarketIndexQuote{
			{
				Code: "000001", Name: "上证指数", Date: "2026-12-23",
				Open: 3425, High: 3462, Low: 3420, Close: 3456.78, PrevClose: 3421.50,
				Change: 35.28, ChangePct: 1.03, Volume: 520000, Amount: 5.2e11,
				UpCount: 1300, DownCount: 900,
			},
			{
				Code: "399001", Name: "深证成指", Date: "2026-12-23",
				Open: 11280, High: 11300, Low: 11200, Close: 11234.56, PrevClose: 11281.56,
				Change: -47, ChangePct: -0.42,
			},
		},
	}
}

func sampleIndexDetail() IndexDetail {
	bars := []IndexBarPoint{
		{Date: "2026-12-22", Open: 3400, High: 3425, Low: 3395, Close: 3421.50, ChangePct: 0.63, Volume: 480000, Amount: 4.8e11, UpCount: 1200, DownCount: 1000},
		{Date: "2026-12-23", Open: 3425, High: 3462, Low: 3420, Close: 3456.78, ChangePct: 1.03, Volume: 520000, Amount: 5.2e11, UpCount: 1300, DownCount: 900},
	}
	series := KlineSeries{Code: "000001", Period: "day", DataDate: "2026-12-23", Freshness: "fresh"}
	for _, b := range bars {
		series.Points = append(series.Points, KlinePoint{
			Time: b.Date, Open: b.Open, High: b.High, Low: b.Low, Close: b.Close, Volume: b.Volume,
		})
	}
	return IndexDetail{
		Quote: MarketIndexQuote{
			Code: "000001", Name: "上证指数", Date: "2026-12-23",
			Open: 3425, High: 3462, Low: 3420, Close: 3456.78, PrevClose: 3421.50,
			Change: 35.28, ChangePct: 1.03, Volume: 520000, Amount: 5.2e11,
			UpCount: 1300, DownCount: 900,
		},
		History: bars,
		Series:  series,
	}
}

func sampleHomeNews() NewsPageView {
	return NewsPageView{
		UpdatedAt: "2026-12-24 10:30",
		Feed: NewsFeedView{
			Rows: []FeedRow{
				{Time: "2026-12-24 10:20", Source: "财联社", Title: "央行开展逆回购操作", Hot: 980, Stocks: []string{"000001"}, StockNames: map[string]string{"000001": "平安银行"}, URL: "https://example.com/a"},
				{Time: "2026-12-24 10:05", Source: "证券时报", Title: "半导体板块午前走强", Hot: 760, Stocks: []string{"600519"}, URL: "https://example.com/b"},
			},
			Total: 2,
		},
		Topics: TopicView{
			TradingDate: "2026-12-24",
			Rows: []TopicRow{
				{Rank: 1, Code: "600519", Name: "贵州茅台", Mentions: 12, HotScore: 950},
				{Rank: 2, Code: "000001", Name: "平安银行", Mentions: 8, HotScore: 730},
			},
		},
	}
}

// fakeExtra 也实现首页的指数与热点读数，供整套挂载的 shell 测试使用。
func (f *fakeExtra) MarketIndices(context.Context) (IndexBoard, error) {
	return sampleIndexBoard(), nil
}

func (f *fakeExtra) IndexDetail(_ context.Context, code string) (IndexDetail, error) {
	d := sampleIndexDetail()
	d.Quote.Code = code
	return d, nil
}

func newFakeHomeService() *fakeHomeService {
	return &fakeHomeService{
		board:  sampleIndexBoard(),
		detail: sampleIndexDetail(),
		news:   sampleHomeNews(),
	}
}

func TestHomePageShowsIndicesNewsAndHotStocks(t *testing.T) {
	svc := newFakeHomeService()
	tt := ui.NewTester(func() { HomePage(svc, nil)("") }, 1280, 800)
	settle(tt)

	for _, want := range []string{
		"首页", "主要指数",
		"上证指数", "3456.78", "+1.03%", "涨 1300 · 跌 900",
		"深证成指", "-0.42%",
		"新闻热点", "央行开展逆回购操作", "半导体板块午前走强",
		"000001 平安银行", "600519",
		"热点股票", "贵州茅台", "平安银行",
		"今日决策", "信号筛选", "每日复盘",
	} {
		if !tt.HasText(want) {
			t.Errorf("the home page does not show %q; texts %q", want, tt.Texts())
		}
	}
}

func TestHomePageShowsTheIndexNoteWhenNoIndexLoads(t *testing.T) {
	svc := newFakeHomeService()
	svc.board = IndexBoard{Note: "暂时无法获取指数行情；联网后点右上角「刷新数据」重试。"}
	tt := ui.NewTester(func() { HomePage(svc, nil)("") }, 1280, 800)
	settle(tt)

	if !tt.HasText("暂时无法获取指数行情") {
		t.Fatalf("the home page shows no note for the empty index board; texts %q", tt.Texts())
	}
}

func TestHomeIndexCardOpensTheIndexDetail(t *testing.T) {
	svc := newFakeHomeService()
	sh := shell.New(shell.Options{Backend: searchableBackend{}})
	MountHomePages(sh, svc)
	tt := ui.NewTester(sh.View(), 1280, 800)
	settle(tt)

	if err := tt.Click("查看指数 上证指数"); err != nil {
		t.Fatalf("the index card cannot be clicked: %v", err)
	}
	settle(tt)
	if got := sh.Router().Path(); got != "/index/000001" {
		t.Fatalf("the router shows %q, want /index/000001", got)
	}
	for _, want := range []string{"指数详情", "最新点位", "3456.78", "涨跌幅", "+1.03%", "上涨 / 下跌", "1300 / 900"} {
		if !tt.HasText(want) {
			t.Errorf("the index detail does not show %q; texts %q", want, tt.Texts())
		}
	}
}

func TestIndexDetailPageShowsHistoryAndChart(t *testing.T) {
	svc := newFakeHomeService()
	tt := ui.NewTester(func() { IndexDetailPage(svc, nil)("000001") }, 1280, 800)
	settle(tt)

	for _, want := range []string{
		"上证指数", "000001", "数据日期 2026-12-23",
		"最新点位", "3456.78", "涨跌额", "+35.28",
		"日线走势", "最近 2 个交易日",
		"2026-12-22", "3421.50", "2026-12-23",
	} {
		if !tt.HasText(want) {
			t.Errorf("the index detail does not show %q; texts %q", want, tt.Texts())
		}
	}
}

func TestIndexDetailPageShowsTheError(t *testing.T) {
	svc := newFakeHomeService()
	svc.detailErr = fmt.Errorf("读取指数 上证指数 行情失败：网络不可用")
	tt := ui.NewTester(func() { IndexDetailPage(svc, nil)("000001") }, 1280, 800)
	settle(tt)

	if !tt.HasText("网络不可用") {
		t.Fatalf("the index detail does not show the error; texts %q", tt.Texts())
	}
}
