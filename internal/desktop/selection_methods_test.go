package desktop

import (
	"context"
	"testing"

	"github.com/egoist/mygo/ui"
)

// fakeSelectionService serves the selection page and the block that names
// the methods of the last run.
type fakeSelectionService struct {
	*fakeActionService
	view SelectionMethodsView
}

func (f fakeSelectionService) SelectionMethods(context.Context) (SelectionMethodsView, error) {
	return f.view, nil
}

// fakeActivator serves the detail page and remembers the retire/enable
// actions the user asked for.
type fakeActivator struct {
	*fakeMethodLibraryService
	calls []bool
}

func (f *fakeActivator) SetMethodActive(_ context.Context, _ string, active bool) error {
	f.calls = append(f.calls, active)
	return nil
}

// The selection page says which methods took part in the last run: their
// names, how many stocks each of them hit, and the trading day it used.
func TestTheSelectionPageNamesTheMethodsOfTheLastRun(t *testing.T) {
	svc := &fakeSelectionService{
		fakeActionService: &fakeActionService{pages: map[string]PageData{PageSelection: selectionResultsModel()}},
		view: SelectionMethodsView{
			RunID: "selection-1", RunDate: "2026-12-21", ScannedStocks: 5225, Candidates: 3,
			Methods: []SelectionMethodUse{
				{ID: "m1", Name: "均线多头排列", Status: "verified", Hits: 2, Codes: []string{"600519", "000001"}},
				{ID: "m2", Name: "超卖反转", Status: "observing"},
			},
		},
	}
	tt := ui.NewTester(func() { SelectionPageWithNavigate(svc, func(string) {})("") }, 1280, 800)
	settle(tt)

	for _, want := range []string{
		"本次用了哪些方法",
		"均线多头排列",
		"超卖反转",
		"命中 2 只",
		"行情日 2026-12-21",
		"2 个方法参与",
	} {
		if !tt.HasText(want) {
			t.Errorf("the page does not show %q; texts %q", want, tt.Texts())
		}
	}
}

// The name of a method opens the page of that method: the block is the
// way from the selection back to the library.
func TestTheSelectionPageOpensTheMethodOfTheRun(t *testing.T) {
	svc := &fakeSelectionService{
		fakeActionService: &fakeActionService{pages: map[string]PageData{PageSelection: selectionResultsModel()}},
		view: SelectionMethodsView{
			RunID: "selection-1", RunDate: "2026-12-21",
			Methods: []SelectionMethodUse{{ID: "m1", Name: "均线多头排列", Status: "verified", Hits: 1, Codes: []string{"600519"}}},
		},
	}
	var opened string
	tt := ui.NewTester(func() { SelectionPageWithNavigate(svc, func(path string) { opened = path })("") }, 1280, 800)
	settle(tt)

	if err := tt.Click("均线多头排列"); err != nil {
		t.Fatalf("the method name cannot be clicked: %v", err)
	}
	settle(tt)
	if opened != "/methods/m1" {
		t.Fatalf("the method name opened %q, want /methods/m1", opened)
	}
}

// No method took part: the page says so, and says it is a conclusion and
// not a failure.
func TestTheSelectionPageSaysWhenNoMethodTookPart(t *testing.T) {
	svc := &fakeSelectionService{
		fakeActionService: &fakeActionService{pages: map[string]PageData{PageSelection: selectionResultsModel()}},
		view: SelectionMethodsView{
			RunID: "selection-1", RunDate: "2026-12-21",
			Note: "行情日 2026-12-21 的这次选股有 0 个方法通过验证，所以没有候选 —— 原因在方法库，不在行情。去「我的选股方法」载入内置示例方法或重跑验证，再回来运行选股。",
		},
	}
	var opened string
	tt := ui.NewTester(func() { SelectionPageWithNavigate(svc, func(path string) { opened = path })("") }, 1280, 800)
	settle(tt)

	if !tt.HasText("有 0 个方法通过验证") {
		t.Fatalf("the page does not say that no method took part; texts %q", tt.Texts())
	}
	if tt.HasText("命中 2 只") {
		t.Fatalf("the page invents hits for a run without methods; texts %q", tt.Texts())
	}
	if err := tt.Click("去我的选股方法"); err != nil {
		t.Fatalf("the page has no way to the method library: %v", err)
	}
	settle(tt)
	if opened != "/methods" {
		t.Fatalf("the button opened %q, want /methods", opened)
	}
}

// A live method can be retired: the button reaches the service.
func TestTheMethodDetailPageOffersToRetireAMethod(t *testing.T) {
	svc := &fakeActivator{fakeMethodLibraryService: &fakeMethodLibraryService{
		fakeActionService: fakeActionService{
			pages:  map[string]PageData{},
			detail: MethodDetailView{MethodSummary: MethodSummary{ID: "m1", Name: "均线多头排列", Status: "verified"}},
		},
	}}
	tt := ui.NewTester(func() { MethodDetailPage(svc, nil)("m1") }, 1280, 800)
	settle(tt)

	if !tt.HasText("停用方法") {
		t.Fatalf("the page does not offer to retire a live method; texts %q", tt.Texts())
	}
	if err := tt.Click("停用方法"); err != nil {
		t.Fatalf("the retire button cannot be clicked: %v", err)
	}
	settle(tt)
	if len(svc.calls) != 1 || svc.calls[0] {
		t.Fatalf("the retire action did not reach the service: %v", svc.calls)
	}
}

// A retired method can be enabled again.
func TestTheMethodDetailPageOffersToEnableARetiredMethod(t *testing.T) {
	svc := &fakeActivator{fakeMethodLibraryService: &fakeMethodLibraryService{
		fakeActionService: fakeActionService{
			pages:  map[string]PageData{},
			detail: MethodDetailView{MethodSummary: MethodSummary{ID: "m1", Name: "均线多头排列", Status: "retired"}},
		},
	}}
	tt := ui.NewTester(func() { MethodDetailPage(svc, nil)("m1") }, 1280, 800)
	settle(tt)

	if !tt.HasText("启用方法") {
		t.Fatalf("the page does not offer to enable a retired method; texts %q", tt.Texts())
	}
	if err := tt.Click("启用方法"); err != nil {
		t.Fatalf("the enable button cannot be clicked: %v", err)
	}
	settle(tt)
	if len(svc.calls) != 1 || !svc.calls[0] {
		t.Fatalf("the enable action did not reach the service: %v", svc.calls)
	}
}
