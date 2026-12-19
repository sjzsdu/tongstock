package desktop

import (
	"context"
	"testing"

	"github.com/egoist/mygo/ui"
)

// fakeStockExtra is the detail page's service with the extra tabs: each one
// answers with one row, so the test can see that the tab rendered it.
type fakeStockExtra struct{ *fakeStock }

func (f *fakeStockExtra) Finance(string) (FinanceView, error) {
	return FinanceView{Code: "600519", ZongGuBen: 125619.78, LiuTongGuBen: 125619.78,
		ZongZiChan: 300000000, JingZiChan: 200000000, JingLiRun: 8000000,
		MeiGuJingZiChan: 20.5, GuDongRenShu: 180000, UpdatedDate: "2026-09-30"}, nil
}

func (f *fakeStockExtra) Xdxr(string) ([]XdxrRow, error) {
	return []XdxrRow{{Date: "2026-06-20", Category: "分红", FenHong: 2.5}}, nil
}

func (f *fakeStockExtra) Company(string) ([]CompanyCategory, error) {
	return []CompanyCategory{{Name: "公司概况", Filename: "000001.txt"}}, nil
}

func (f *fakeStockExtra) CompanyContent(string, string) (string, error) {
	return "公司概况正文", nil
}

func (f *fakeStockExtra) StockNews(context.Context, string) (NewsView, error) {
	return NewsView{Code: "600519", Status: "ok", Rows: []NewsRow{{Time: "2026-12-18 09:00", Source: "eastmoney", Type: "news", Title: "贵州茅台发布公告", Summary: "新闻摘要正文", URL: "https://example.com/a", Match: "标题命中"}}}, nil
}

func (f *fakeStockExtra) Indicators(context.Context, string, string) (IndicatorView, error) {
	return IndicatorView{Code: "600519", Period: "day", DataDate: "2026-12-18", Rows: []IndicatorRow{
		{Date: "2026-12-18", Close: 1452, MA5: 1440, MA20: 1420, DIF: 0.5, MACD: 0.2, K: 60, J: 70, Signals: "MACD金叉"},
	}}, nil
}

func (f *fakeStockExtra) Auction(string) ([]AuctionRow, error) {
	return []AuctionRow{{Time: "09:25:00", Price: 1440, Match: 100, Unmatched: 20, Side: "买"}}, nil
}

func (f *fakeStockExtra) BlocksOfStock(string) ([]BlockMemberRow, error) {
	return []BlockMemberRow{{Block: "白酒"}}, nil
}

// TestTheStockDetailTabsShowEachFunction walks the tabs of the detail page:
// every tab renders the read model of the function it names.
func TestTheStockDetailTabsShowEachFunction(t *testing.T) {
	stock := &fakeStockExtra{fakeStock: sampleStock()}
	tt := ui.NewTester(stockView(StockDetailPage(stock, nil), "600519"), 1280, 800)
	settle(tt)

	cases := []struct {
		tab  string
		want []string
	}{
		{"财务", []string{"财务摘要", "总股本", "125619.78 万股"}},
		{"除权除息", []string{"2026-06-20", "分红"}},
		{"F10 公司", []string{"点一个栏目查看公司资料。", "公司概况"}},
		{"资讯", []string{"贵州茅台发布公告", "标题命中", "新闻摘要正文"}},
		{"技术指标", []string{"1452.00", "MACD金叉"}},
		{"集合竞价", []string{"09:25:00", "1440.000"}},
		{"板块归属", []string{"白酒"}},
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
