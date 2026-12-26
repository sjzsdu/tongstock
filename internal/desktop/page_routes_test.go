package desktop

import (
	"testing"

	"github.com/egoist/mygo/ui"
)

// The 股票池 page shows the form of a pool and the table of the pools.
func TestThePoolPageShowsItsFormAndItsTable(t *testing.T) {
	svc := &fakeExtra{fakeDashboardService: &fakeDashboardService{
		fakeShellService: &fakeShellService{stock: sampleStock(), pages: &fakePages{page: samplePage()}},
	}}
	tt := ui.NewTester(func() { PoolPage(svc, nil)("") }, 1280, 800)
	settle(tt)

	for _, want := range []string{"股票池", "新建股票池"} {
		if !tt.HasText(want) {
			t.Errorf("the pools page does not show %q; texts %q", want, tt.Texts())
		}
	}
}

// The 信号筛选 page offers the run of the selection.
func TestTheSelectionPageOffersTheRun(t *testing.T) {
	svc := &fakeExtra{fakeDashboardService: &fakeDashboardService{
		fakeShellService: &fakeShellService{stock: sampleStock(), pages: &fakePages{page: samplePage()}},
	}}
	tt := ui.NewTester(func() { SelectionPage(svc)("") }, 1280, 800)
	settle(tt)

	if !tt.HasText("运行选股") {
		t.Errorf("the selection page does not offer the run; texts %q", tt.Texts())
	}
}

// The 我的选股方法 page offers the seed of the built-in methods.
func TestTheMethodsPageOffersTheSeed(t *testing.T) {
	svc := &fakeExtra{fakeDashboardService: &fakeDashboardService{
		fakeShellService: &fakeShellService{stock: sampleStock(), pages: &fakePages{page: samplePage()}},
	}}
	tt := ui.NewTester(func() { MethodsPage(svc)("") }, 1280, 800)
	settle(tt)

	if !tt.HasText("载入内置方法") {
		t.Errorf("the methods page does not offer the seed; texts %q", tt.Texts())
	}
}
