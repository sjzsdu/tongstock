package desktop

import (
	"context"
	"errors"
	"testing"

	"github.com/egoist/mygo/ui"
)

type fakePages struct {
	page     PageData
	klines   KlineSeries
	pageErr  error
	klineErr error
}

func (f *fakePages) Page(context.Context, string) (PageData, error) { return f.page, f.pageErr }
func (f *fakePages) DailyKlines(context.Context, string) (KlineSeries, error) {
	return f.klines, f.klineErr
}

func samplePage() PageData {
	return PageData{
		Title:    "我的选股方法",
		Columns:  []PageColumn{{"id", "ID"}, {"name", "名称"}, {"status", "状态"}},
		DataDate: "2026-12-16",
		Rows: []PageRow{
			{Cells: map[string]string{"id": "m1", "name": "均线突破", "status": "verified"}},
			{Cells: map[string]string{"id": "m2", "name": "放量回踩", "status": "observing"}},
		},
	}
}

func TestPageViewShowsColumnsRowsAndDataDate(t *testing.T) {
	svc := &fakePages{page: samplePage()}
	tt := ui.NewTester(PageView(svc, PageMethods), 960, 680)
	settle(tt)

	for _, want := range []string{"我的选股方法", "数据日期 2026-12-16", "ID", "均线突破", "verified", "放量回踩"} {
		if !tt.HasText(want) {
			t.Fatalf("missing %q; texts %q", want, tt.Texts())
		}
	}
}

func TestPageViewShowsEmptyStateNote(t *testing.T) {
	svc := &fakePages{page: PageData{Title: "自选股", Columns: []PageColumn{{"code", "代码"}}, Note: "自选股为空"}}
	tt := ui.NewTester(PageView(svc, PageWatchlist), 960, 680)
	settle(tt)
	if !tt.HasText("自选股为空") {
		t.Fatalf("empty note missing; texts %q", tt.Texts())
	}
}

func TestPageViewShowsErrorState(t *testing.T) {
	svc := &fakePages{pageErr: errors.New("内核不可用")}
	tt := ui.NewTester(PageView(svc, PageMethods), 960, 680)
	settle(tt)
	if !tt.HasText("加载失败") {
		t.Fatalf("error state missing; texts %q", tt.Texts())
	}
}

func TestKlineViewShowsBarsAndFreshness(t *testing.T) {
	svc := &fakePages{klines: KlineSeries{
		Code: "000001", DataDate: "2026-12-16", Freshness: "fresh",
		Points: []KlinePoint{
			{Time: "2026-12-15", Open: 10, High: 11, Low: 9.5, Close: 10.5, Volume: 100},
			{Time: "2026-12-16", Open: 10.5, High: 12, Low: 10, Close: 11.5, Volume: 120},
		},
	}}
	tt := ui.NewTester(KlineView(svc), 960, 680)
	settle(tt)
	for _, want := range []string{"K 线与指标图", "数据日期 2026-12-16", "2 根日K", "新鲜度 fresh"} {
		if !tt.HasText(want) {
			t.Fatalf("missing %q; texts %q", want, tt.Texts())
		}
	}
}

func TestKlineViewShowsErrorState(t *testing.T) {
	svc := &fakePages{klineErr: errors.New("无网络")}
	tt := ui.NewTester(KlineView(svc), 960, 680)
	settle(tt)
	if !tt.HasText("加载失败") {
		t.Fatalf("error state missing; texts %q", tt.Texts())
	}
}
