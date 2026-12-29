package desktop

// The AI reading of the decision pages: 自选股, 每日复盘 and 今日决策 hand
// the model the page's own data, and show what it said.

import (
	"context"
	"strings"
	"testing"

	"github.com/egoist/mygo/ui"
	"github.com/sjzsdu/tongstock/internal/aisession"
	"github.com/sjzsdu/tongstock/internal/dailyreview"
	"github.com/sjzsdu/tongstock/internal/dashboard"
	"github.com/sjzsdu/tongstock/pkg/watchlist"
)

// readingWatchlist is the 自选股 page's service with a model behind it.
type readingWatchlist struct {
	fakePages
	answer string
}

func (r *readingWatchlist) AIInterpret(context.Context, string, string, string) (aisession.Interpretation, error) {
	return aisession.Interpretation{Text: r.answer, Model: "fake-model"}, nil
}

func (r *readingWatchlist) AddWatchlist(code, name, group, note string) (watchlist.WatchlistStock, error) {
	return watchlist.WatchlistStock{Code: code, Name: name, Group: group, Note: note}, nil
}

func (r *readingWatchlist) RemoveWatchlist(string) error             { return nil }
func (r *readingWatchlist) UpdateWatchlistNote(string, string) error { return nil }
func (r *readingWatchlist) UpdateWatchlistGroup(string, string) error {
	return nil
}
func (r *readingWatchlist) AddWatchlistGroup(string) error            { return nil }
func (r *readingWatchlist) RenameWatchlistGroup(string, string) error { return nil }
func (r *readingWatchlist) DeleteWatchlistGroup(string) (int, error)  { return 0, nil }

// readingReview is the 每日复盘 page's service with a model behind it.
type readingReview struct {
	view   ReviewView
	answer string
}

func (r *readingReview) AIInterpret(context.Context, string, string, string) (aisession.Interpretation, error) {
	return aisession.Interpretation{Text: r.answer, Model: "fake-model"}, nil
}

func (r *readingReview) ReviewRecord(context.Context, string) (ReviewView, error) {
	return r.view, nil
}

func (r *readingReview) AddReviewStock(_ context.Context, date, code string, price float64, note string) (dailyreview.Stock, error) {
	return dailyreview.Stock{Date: date, Code: code, AddedPrice: price, Note: note}, nil
}

func (r *readingReview) RemoveReviewStock(context.Context, string, string) error { return nil }

func (r *readingReview) ImportReviewCandidates(context.Context, string) (ReviewImportResult, error) {
	return ReviewImportResult{}, nil
}

func (r *readingReview) SetReviewHorizons(context.Context, string) error { return nil }

// readingToday is the 今日决策 page's service with a model behind it.
type readingToday struct {
	today  *dashboard.Today
	answer string
}

func (r *readingToday) AIInterpret(context.Context, string, string, string) (aisession.Interpretation, error) {
	return aisession.Interpretation{Text: r.answer, Model: "fake-model"}, nil
}

func (r *readingToday) Today(context.Context) (*dashboard.Today, error) { return r.today, nil }

func (r *readingToday) SellQueue(context.Context) (SellQueue, error) { return SellQueue{}, nil }

func (r *readingToday) Page(context.Context, string) (PageData, error) { return PageData{}, nil }

// TestTheWatchlistPageOffersAReadingOfTheList: the reader asks about the
// stocks the page shows, and the answer lands on the page.
func TestTheWatchlistPageOffersAReadingOfTheList(t *testing.T) {
	svc := &readingWatchlist{answer: "你的自选股集中在白酒，重仓过度。"}
	svc.page = PageData{
		Title:    "自选股",
		DataDate: "2026-12-26",
		Rows: []PageRow{
			{Cells: map[string]string{"code": "600519", "name": "贵州茅台", "price": "1688.50", "change": "+1.25%", "group": "核心池"}},
		},
	}
	tt := ui.NewTester(func() { WatchlistPageWithNavigate(svc, nil)("") }, 1280, 800)
	settle(tt)

	if !tt.HasText("解读我的自选股") {
		t.Fatalf("自选股页应有解读按钮；texts %q", tt.Texts())
	}
	if err := tt.Click("解读我的自选股"); err != nil {
		t.Fatalf("点击解读按钮失败: %v", err)
	}
	settle(tt)
	if !tt.HasText("你的自选股集中在白酒") {
		t.Fatalf("解读应显示模型的答复；texts %q", tt.Texts())
	}
}

// TestTheReviewPageOffersAReadingOfTheRecord: the reader asks about the
// stocks the record kept.
func TestTheReviewPageOffersAReadingOfTheRecord(t *testing.T) {
	price := 1680.0
	returns := map[int]*float64{3: &price}
	svc := &readingReview{
		answer: "这次选股抓住了金叉，但回撤偏大。",
		view: ReviewView{
			Date:     "2026-12-26",
			Horizons: []int{3},
			Rows: []dailyreview.Row{{
				Stock:        dailyreview.Stock{Date: "2026-12-26", Code: "600519", Name: "贵州茅台", AddedPrice: 1680},
				LatestPrice:  &price,
				LatestReturn: &price,
				Returns:      returns,
				ForwardDays:  3,
			}},
			Summary: dailyreview.Summary{Count: 1, WithData: 1, Up: 1},
		},
	}
	tt := ui.NewTester(func() { ReviewPage(svc, nil)("") }, 1280, 800)
	settle(tt)

	if !tt.HasText("解读这次复盘") {
		t.Fatalf("复盘页应有解读按钮；texts %q", tt.Texts())
	}
	if err := tt.Click("解读这次复盘"); err != nil {
		t.Fatalf("点击解读按钮失败: %v", err)
	}
	settle(tt)
	if !tt.HasText("这次选股抓住了金叉") {
		t.Fatalf("解读应显示模型的答复；texts %q", tt.Texts())
	}
}

// TestTheTodayPageOffersAReadingOfTheDay: the reader asks what the day
// means.
func TestTheTodayPageOffersAReadingOfTheDay(t *testing.T) {
	svc := &readingToday{
		answer: "今天只有一只可买，建议只买这一只。",
		today:  sampleToday(),
	}
	tt := ui.NewTester(func() { todayPage(svc, &fakeSync{}, nil, nil)("") }, 1280, 800)
	settle(tt)

	if !tt.HasText("解读今天的决策") {
		t.Fatalf("今日决策页应有解读按钮；texts %q", tt.Texts())
	}
	if err := tt.Click("解读今天的决策"); err != nil {
		t.Fatalf("点击解读按钮失败: %v", err)
	}
	settle(tt)
	if !tt.HasText("今天只有一只可买") {
		t.Fatalf("解读应显示模型的答复；texts %q", tt.Texts())
	}
}

// TestThePageSubjectsCarryTheirOwnFigures: each page hands the model its
// own numbers.
func TestThePageSubjectsCarryTheirOwnFigures(t *testing.T) {
	rows := []PageRow{
		{Cells: map[string]string{"code": "600519", "name": "贵州茅台", "price": "1688.50", "change": "+1.25%", "group": "核心池", "note": "金叉"}},
	}
	watchlistText := watchlistSubject(rows, "2026-12-26")
	for _, want := range []string{"600519", "贵州茅台", "1688.50", "+1.25%", "核心池", "2026-12-26"} {
		if !strings.Contains(watchlistText, want) {
			t.Fatalf("自选股素材应含 %s，实际 %q", want, watchlistText)
		}
	}
	if watchlistSubject(nil, "2026-12-26") != "" {
		t.Fatal("没有自选股时素材应为空")
	}

	price := 1680.0
	review := ReviewView{
		Date:     "2026-12-26",
		Horizons: []int{3},
		Rows: []dailyreview.Row{{
			Stock:        dailyreview.Stock{Code: "600519", Name: "贵州茅台", AddedPrice: 1680, Note: "金叉突破"},
			LatestPrice:  &price,
			LatestReturn: &price,
			Returns:      map[int]*float64{3: &price},
		}},
		Summary: dailyreview.Summary{Count: 1, WithData: 1, Up: 1},
	}
	reviewText := reviewSubject(review)
	for _, want := range []string{"2026-12-26", "600519", "贵州茅台", "1680.00", "金叉突破"} {
		if !strings.Contains(reviewText, want) {
			t.Fatalf("复盘素材应含 %s，实际 %q", want, reviewText)
		}
	}
	if reviewSubject(ReviewView{}) != "" {
		t.Fatal("没有记录时素材应为空")
	}

	today := sampleToday()
	todayText := todaySubject(today)
	for _, want := range []string{"000001", "候选", "结论"} {
		if !strings.Contains(todayText, want) {
			t.Fatalf("今日决策素材应含 %s，实际 %q", want, todayText)
		}
	}
	if todaySubject(nil) != "" {
		t.Fatal("没有今日数据时素材应为空")
	}
}
