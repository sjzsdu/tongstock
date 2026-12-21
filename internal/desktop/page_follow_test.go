package desktop

import (
	"testing"

	"github.com/egoist/mygo/ui"
	"github.com/sjzsdu/tongstock/internal/desktop/shell"
)

// TestThePageReadsItsRowsAgainWhenTheShellHeardTheDataChanged checks what
// took the place of the刷新 button in the head of every page: the shell's
// data version moving reads the page's rows again. The page itself, what
// it has open and what the user typed in it are not touched.
func TestThePageReadsItsRowsAgainWhenTheShellHeardTheDataChanged(t *testing.T) {
	svc := &fakePages{page: samplePage()}
	sh := shell.New(shell.Options{})
	MountListPages(sh, svc)

	previous := dataVersion
	t.Cleanup(func() { dataVersion = previous })
	FollowShellData(sh)

	tt := ui.NewTester(sh.View(), 1280, 800)
	settle(tt)
	sh.Navigate(shell.RouteMethods)
	settle(tt)
	first := svc.calls.Load()
	if first == 0 {
		t.Fatal("the page never read its rows")
	}

	sh.Refresh()
	settle(tt)
	if got := svc.calls.Load(); got <= first {
		t.Fatalf("the page read its rows %d times after the shell heard the data changed, want more than %d", got, first)
	}
}

// TestAPageWithoutAShellLoadsOnce checks that a page built where no shell
// runs — a page a test builds on its own — loads its rows and waits for
// nobody: the follow is a no-op there, not a panic.
func TestAPageWithoutAShellLoadsOnce(t *testing.T) {
	previous := dataVersion
	t.Cleanup(func() { dataVersion = previous })
	dataVersion = ui.NewSignal(0)

	svc := &fakePages{page: samplePage()}
	tt := ui.NewTester(listPageView(ListPage(svc, PageMethods, nil)), 1280, 800)
	settle(tt)

	first := svc.calls.Load()
	if first == 0 {
		t.Fatal("the page never read its rows")
	}
	if !tt.HasText("我的选股方法") {
		t.Fatalf("the page does not show its rows; texts %q", tt.Texts())
	}
}
