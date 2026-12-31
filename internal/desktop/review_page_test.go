package desktop

import (
	"context"
	"math"
	"strings"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"
	"github.com/sjzsdu/tongstock/pkg/storage"
)

func seedReviewKlines(s *storage.Storage) {
	_, _ = s.DB().Exec(`INSERT INTO kline(code,ktype,date,open,high,low,close,volume,amount) VALUES
		('000001',9,'20261215',10,10,10,10,1000,10000),
		('000001',9,'20261216',10,12,9.5,11,1000,11000),
		('000001',9,'20261217',11,12.5,10,12,1000,12000),
		('000001',9,'20261218',12,13,11.5,13,1000,13000),
		('000001',9,'20261219',13,14,12.5,14,1000,14000)`)
}

func reviewApprox(t *testing.T, name string, got *float64, want float64) {
	t.Helper()
	if got == nil {
		t.Fatalf("%s is nil, want %.4f", name, want)
	}
	if math.Abs(*got-want) > 0.001 {
		t.Fatalf("%s = %.4f, want %.4f", name, *got, want)
	}
}

func TestReviewRecordEvaluatesAddedStocks(t *testing.T) {
	facade := newCacheOnlyFacade(t, seedReviewKlines)
	ctx := context.Background()

	stock, err := facade.AddReviewStock(ctx, "2026-12-15", "000001", 0, "突破买入")
	if err != nil {
		t.Fatal(err)
	}
	if math.Abs(stock.AddedPrice-10) > 0.001 {
		t.Fatalf("added price = %.2f, want the close 10.00 of the record day", stock.AddedPrice)
	}
	if stock.Note != "突破买入" {
		t.Fatalf("note = %q, want the note the caller passed", stock.Note)
	}
	if _, err := facade.AddReviewStock(ctx, "2026-12-15", "000001", 0, ""); err == nil {
		t.Fatal("adding the same stock twice must say it is already in the record")
	}

	view, err := facade.ReviewRecord(ctx, "2026-12-15")
	if err != nil {
		t.Fatal(err)
	}
	if len(view.Rows) != 1 || view.Rows[0].Code != "000001" || view.Rows[0].Note != "突破买入" {
		t.Fatalf("rows = %+v", view.Rows)
	}
	row := view.Rows[0]
	reviewApprox(t, "d1", row.Returns[1], 10)
	reviewApprox(t, "d3", row.Returns[3], 30)
	if row.Returns[5] != nil || row.Returns[10] != nil || row.Returns[20] != nil {
		t.Fatalf("horizons without bars must stay nil: %+v", row.Returns)
	}
	reviewApprox(t, "max gain", row.MaxGain, 40)
	reviewApprox(t, "max drawdown", row.MaxDrawdown, -5)
	reviewApprox(t, "avg latest", view.Summary.AvgLatest, 40)
	if view.Summary.Up != 1 || view.Summary.Count != 1 {
		t.Fatalf("summary = %+v", view.Summary)
	}
	if len(view.Dates) != 1 || view.Dates[0].Date != "2026-12-15" || view.Dates[0].StockCount != 1 {
		t.Fatalf("record dates = %+v", view.Dates)
	}

	// A manual price overrides the close of the record day.
	if _, err := facade.AddReviewStock(ctx, "2026-12-16", "000001", 22, ""); err != nil {
		t.Fatal(err)
	}
	manual, err := facade.ReviewRecord(ctx, "2026-12-16")
	if err != nil {
		t.Fatal(err)
	}
	if math.Abs(manual.Rows[0].AddedPrice-22) > 0.001 {
		t.Fatalf("manual price = %.2f, want 22", manual.Rows[0].AddedPrice)
	}
	reviewApprox(t, "manual latest", manual.Rows[0].LatestReturn, (14.0-22.0)/22.0*100)

	if err := facade.RemoveReviewStock(ctx, "2026-12-15", "000001"); err != nil {
		t.Fatal(err)
	}
	empty, err := facade.ReviewRecord(ctx, "2026-12-15")
	if err != nil {
		t.Fatal(err)
	}
	if len(empty.Rows) != 0 || !strings.Contains(empty.Note, "还没有股票") {
		t.Fatalf("empty record rows = %d, note = %q", len(empty.Rows), empty.Note)
	}
}

func TestReviewHorizonsAreConfigurable(t *testing.T) {
	facade := newCacheOnlyFacade(t, seedReviewKlines)
	ctx := context.Background()
	if _, err := facade.AddReviewStock(ctx, "2026-12-15", "000001", 0, ""); err != nil {
		t.Fatal(err)
	}
	if err := facade.SetReviewHorizons(ctx, "1,2"); err != nil {
		t.Fatal(err)
	}
	view, err := facade.ReviewRecord(ctx, "2026-12-15")
	if err != nil {
		t.Fatal(err)
	}
	if len(view.Horizons) != 2 || view.Horizons[0] != 1 || view.Horizons[1] != 2 {
		t.Fatalf("horizons = %v, want [1 2]", view.Horizons)
	}
	if len(view.Summary.Horizons) != 2 {
		t.Fatalf("horizon stats = %d, want 2", len(view.Summary.Horizons))
	}
	if err := facade.SetReviewHorizons(ctx, "0"); err == nil {
		t.Fatal("an invalid horizon must fail")
	}
}

func TestReviewImportsTheDaySelectionCandidates(t *testing.T) {
	facade := newCacheOnlyFacade(t, func(s *storage.Storage) {
		seedReviewKlines(s)
		seedSelectionRunWithCandidates(s)
	})
	ctx := context.Background()

	result, err := facade.ImportReviewCandidates(ctx, "2026-12-16")
	if err != nil {
		t.Fatal(err)
	}
	if result.Imported != 1 || result.Skipped != 0 || result.Missing != 0 {
		t.Fatalf("import result = %+v", result)
	}
	view, err := facade.ReviewRecord(ctx, "2026-12-16")
	if err != nil {
		t.Fatal(err)
	}
	if len(view.Rows) != 1 || view.Rows[0].Code != "000001" {
		t.Fatalf("rows = %+v", view.Rows)
	}
	if view.Rows[0].Source != "selection" {
		t.Fatalf("source = %q, want selection", view.Rows[0].Source)
	}
	if view.Rows[0].Note != "选股导入" {
		t.Fatalf("note = %q, want the automatic source note", view.Rows[0].Note)
	}
	if math.Abs(view.Rows[0].AddedPrice-11) > 0.001 {
		t.Fatalf("added price = %.2f, want close 11.00", view.Rows[0].AddedPrice)
	}

	again, err := facade.ImportReviewCandidates(ctx, "2026-12-16")
	if err != nil {
		t.Fatal(err)
	}
	if again.Imported != 0 || again.Skipped != 1 {
		t.Fatalf("second import = %+v", again)
	}

	none, err := facade.ImportReviewCandidates(ctx, "2026-12-15")
	if err != nil {
		t.Fatal(err)
	}
	if none.Imported != 0 || !strings.Contains(none.Message, "还没有选股运行") {
		t.Fatalf("import without a run = %+v", none)
	}
}

func TestReviewRecordOfTheNewestTradingDayShowsTheLatestBar(t *testing.T) {
	facade := newCacheOnlyFacade(t, seedReviewKlines)
	ctx := context.Background()
	if _, err := facade.AddReviewStock(ctx, "2026-12-19", "000001", 0, ""); err != nil {
		t.Fatal(err)
	}
	view, err := facade.ReviewRecord(ctx, "2026-12-19")
	if err != nil {
		t.Fatal(err)
	}
	row := view.Rows[0]
	reviewApprox(t, "latest price", row.LatestPrice, 14)
	reviewApprox(t, "latest return", row.LatestReturn, 0)
	reviewApprox(t, "max gain", row.MaxGain, 0)
	reviewApprox(t, "max drawdown", row.MaxDrawdown, 0)
	if row.Returns[1] != nil {
		t.Fatalf("d1 = %+v, want nil without a forward bar", row.Returns[1])
	}
	approxSummary := view.Summary
	if approxSummary.WithData != 1 || approxSummary.Flat != 1 {
		t.Fatalf("summary = %+v", approxSummary)
	}
	if approxSummary.Quality != nil {
		t.Fatalf("quality = %+v, want nil without forward data", approxSummary.Quality)
	}
	if !strings.Contains(view.Note, "还没有后续行情") {
		t.Fatalf("note = %q", view.Note)
	}
}

// The securities master keeps today's quote while the daily K-line still ends
// on an older day: the record shows the live price, not that older close.
func TestReviewRecordTakesTodaysLiveQuote(t *testing.T) {
	facade := newCacheOnlyFacade(t, func(s *storage.Storage) {
		_, _ = s.DB().Exec(`INSERT INTO kline(code,ktype,date,open,high,low,close,volume,amount) VALUES
			('000001',9,'20200115',10,10,10,10,1000,10000),
			('000001',9,'20200116',10,12,9.5,11,1000,11000),
			('000001',9,'20200117',11,12.5,10,12,1000,12000)`)
		_, _ = s.DB().Exec(`INSERT INTO stockinfo(code,name,exchange,price,open,high,low,last_close,updated_at)
			VALUES ('000001','平安银行','sz',15.5,12.5,15.8,12.2,14,?)`, time.Now().Unix())
	})
	ctx := context.Background()
	if _, err := facade.AddReviewStock(ctx, "2020-01-15", "000001", 0, ""); err != nil {
		t.Fatal(err)
	}
	view, err := facade.ReviewRecord(ctx, "2020-01-15")
	if err != nil {
		t.Fatal(err)
	}
	row := view.Rows[0]
	reviewApprox(t, "latest price", row.LatestPrice, 15.5)
	reviewApprox(t, "latest return", row.LatestReturn, 55)
	reviewApprox(t, "max gain", row.MaxGain, 58)
	reviewApprox(t, "max drawdown", row.MaxDrawdown, -5)
	if row.ForwardDays != 2 {
		t.Fatalf("forward days = %d, want the 2 daily bars; the live quote is not a forward day", row.ForwardDays)
	}
	if row.Returns[3] != nil {
		t.Fatalf("d3 = %+v, want nil: the live quote must not count as a forward bar", row.Returns[3])
	}
}

func TestReviewRecordTakesTodaysQuoteSnapshot(t *testing.T) {
	facade := newCacheOnlyFacade(t, func(s *storage.Storage) {
		_, _ = s.DB().Exec(`INSERT INTO kline(code,ktype,date,open,high,low,close,volume,amount) VALUES
			('000001',9,'20200115',10,10,10,10,1000,10000),
			('000001',9,'20200116',10,12,9.5,11,1000,11000),
			('000001',9,'20200117',11,12.5,10,12,1000,12000)`)
	})
	ctx := context.Background()
	if _, err := facade.AddReviewStock(ctx, "2020-01-15", "000001", 0, ""); err != nil {
		t.Fatal(err)
	}
	seedQuote(t, facade, "000001", map[string]any{
		"Code": "000001", "Price": 15.5, "Open": 12.5, "High": 15.8, "Low": 12.2, "LastClose": 14,
	}, time.Now())

	view, err := facade.ReviewRecord(ctx, "2020-01-15")
	if err != nil {
		t.Fatal(err)
	}
	row := view.Rows[0]
	reviewApprox(t, "latest price from quote snapshot", row.LatestPrice, 15.5)
	reviewApprox(t, "latest return from quote snapshot", row.LatestReturn, 55)
	reviewApprox(t, "max gain from quote snapshot", row.MaxGain, 58)
	reviewApprox(t, "max drawdown from quote snapshot", row.MaxDrawdown, -5)
}

func TestAddHitsToReview(t *testing.T) {
	facade := newCacheOnlyFacade(t, seedReviewKlines)
	ctx := context.Background()

	result, err := facade.AddHitsToReview(ctx, []string{"000001", "600519", "bad", "sh000001"}, "按代码筛选：金叉（日线）")
	if err != nil {
		t.Fatal(err)
	}
	if result.Date != "2026-12-19" || result.ReviewAdded != 1 || result.ReviewMissing != 1 {
		t.Fatalf("result = %+v", result)
	}
	if !strings.Contains(result.Message, "复盘 1 只") || !strings.Contains(result.Message, "缺少加入价") {
		t.Fatalf("message = %q", result.Message)
	}
	view, err := facade.ReviewRecord(ctx, "")
	if err != nil {
		t.Fatal(err)
	}
	if len(view.Rows) != 1 || view.Rows[0].Code != "000001" ||
		view.Rows[0].Source != "selection" || view.Rows[0].Note != "按代码筛选：金叉（日线）" ||
		math.Abs(view.Rows[0].AddedPrice-14) > 0.001 {
		t.Fatalf("review rows = %+v", view.Rows)
	}

	again, err := facade.AddHitsToReview(ctx, []string{"000001", "600519"}, "全市场选股")
	if err != nil {
		t.Fatal(err)
	}
	if again.ReviewAdded != 0 || again.ReviewSkipped != 1 || again.ReviewMissing != 1 {
		t.Fatalf("second add = %+v", again)
	}
}

func TestAddHitsToWatchlist(t *testing.T) {
	facade := newCacheOnlyFacade(t, seedReviewKlines)
	ctx := context.Background()
	// An existing watchlist entry keeps its group and note.
	if _, err := facade.AddWatchlist("000001", "", "核心", "老备注"); err != nil {
		t.Fatal(err)
	}

	result, err := facade.AddHitsToWatchlist(ctx, []string{"000001", "600519", "bad", "sh000001"}, "按代码筛选：金叉（日线）")
	if err != nil {
		t.Fatal(err)
	}
	if result.WatchlistAdded != 1 || result.WatchlistSkipped != 1 {
		t.Fatalf("result = %+v", result)
	}
	if !strings.Contains(result.Message, "自选 1 只") {
		t.Fatalf("message = %q", result.Message)
	}
	all, err := facade.watchlist.GetAll()
	if err != nil {
		t.Fatal(err)
	}
	if len(all) != 2 {
		t.Fatalf("watchlist = %+v, want 000001 and 600519", all)
	}
	for _, item := range all {
		if item.Code == "000001" && (item.Group != "核心" || item.Note != "老备注") {
			t.Fatalf("existing watchlist entry was overwritten: %+v", item)
		}
		if item.Code == "600519" && (item.Group != "default" || item.Note != "按代码筛选：金叉（日线）") {
			t.Fatalf("new watchlist entry = %+v, want default group and the automatic source note", item)
		}
	}

	again, err := facade.AddHitsToWatchlist(ctx, []string{"000001", "600519"}, "全市场选股")
	if err != nil {
		t.Fatal(err)
	}
	if again.WatchlistAdded != 0 || again.WatchlistSkipped != 2 {
		t.Fatalf("second add = %+v", again)
	}
}

func TestTheReviewPageShowsTheRecordAndItsStatistics(t *testing.T) {
	facade := newCacheOnlyFacade(t, seedReviewKlines)
	ctx := context.Background()
	if _, err := facade.AddReviewStock(ctx, "2026-12-15", "000001", 0, ""); err != nil {
		t.Fatal(err)
	}

	tt := ui.NewTester(func() { ReviewPage(facade, nil)("") }, 1280, 800)
	settle(tt)
	// The page opens on the newest trading day; switch to the record day.
	if err := tt.Focus("记录日期"); err != nil {
		t.Fatal(err)
	}
	tt.Type("2026-12-15")
	if err := tt.Click("打开记录"); err != nil {
		t.Fatal(err)
	}
	settle(tt)

	for _, want := range []string{
		"每日复盘", "添加股票", "导入当天选股候选", "统计天数",
		"来源 / 备注", "手动添加",
		"记录内统计", "000001", "加入价", "第1日", "10.00", "+10.00%",
		"最高涨幅", "最大回撤", "有行情 1 只 · 上涨 1",
		"选股质量", "优 · 92.5 分（胜率 100.00% · 平均涨跌 +40.00% · 平均最大回撤 -5.00%）",
	} {
		if !tt.HasText(want) {
			t.Errorf("the review page does not show %q; texts %q", want, tt.Texts())
		}
	}
}

type reviewQuoteFacade struct {
	*Facade
	asked chan string
}

func (f *reviewQuoteFacade) RefreshReviewQuotes(context.Context, string) (QuotesRefresh, error) {
	select {
	case f.asked <- "":
	default:
	}
	return QuotesRefresh{Offline: true}, nil
}

func TestTheReviewPageRefreshesQuotesOnEntry(t *testing.T) {
	svc := &reviewQuoteFacade{Facade: newCacheOnlyFacade(t, nil), asked: make(chan string, 1)}
	tt := ui.NewTester(func() { ReviewPage(svc, nil)("") }, 1280, 800)
	t.Cleanup(tt.Close)

	timeout := time.NewTimer(3 * time.Second)
	defer timeout.Stop()
	for {
		select {
		case <-svc.asked:
			settle(tt)
			if !tt.HasText("离线 · 行情取自本地快照") {
				t.Fatalf("the page does not show its quote state; texts %q", tt.Texts())
			}
			return
		case <-timeout.C:
			t.Fatal("entering 每日复盘 did not refresh its quotes")
		default:
			tt.Frame()
			time.Sleep(10 * time.Millisecond)
		}
	}
}
