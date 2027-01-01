package desktop

import (
	"testing"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"
)

// fakeWindowFactory counts the windows the auxiliary window of the K-line
// page makes.
type fakeWindowFactory struct {
	made  int
	shown int
}

func (f *fakeWindowFactory) open(string, mygo.Content, *mygo.Window) ChartWindow {
	f.made++
	w := &fakeChartWindow{factory: f}
	w.Show()
	return w
}

// fakeChartWindow is a window that only counts how often it is shown and
// what it was last named.
type fakeChartWindow struct {
	factory   *fakeWindowFactory
	title     string
	destroyed bool
}

func (w *fakeChartWindow) Show() { w.factory.shown++ }

func (w *fakeChartWindow) IsDestroyed() bool { return w.destroyed }

func (w *fakeChartWindow) SetTitle(title string) { w.title = title }

func TestAuxChartWindowOpensOneWindowOnly(t *testing.T) {
	factory := &fakeWindowFactory{}
	w := newAuxChartWindow(sampleStock(), factory.open)

	w.OpenChart("600519")
	w.OpenChart("600036")

	if factory.made != 1 {
		t.Fatalf("辅助窗口最多 1 扇，实际创建了 %d 扇", factory.made)
	}
	if w.code.Get() != "600036" {
		t.Errorf("再次打开应换成新的代码，实际 %q", w.code.Get())
	}
	if w.win.(*fakeChartWindow).title != "TongStock · K 线 600036" {
		t.Errorf("标题应跟随代码，实际 %q", w.win.(*fakeChartWindow).title)
	}
}

func TestAuxChartWindowOpensAgainAfterItIsClosed(t *testing.T) {
	factory := &fakeWindowFactory{}
	w := newAuxChartWindow(sampleStock(), factory.open)

	w.OpenChart("600519")
	w.OpenChart("600519")
	if factory.made != 1 {
		t.Fatalf("辅助窗口最多 1 扇，实际创建了 %d 扇", factory.made)
	}

	w.win.(*fakeChartWindow).destroyed = true
	w.OpenChart("600519")

	if factory.made != 2 {
		t.Fatalf("窗口关掉后再打开应是第 2 扇，实际创建了 %d 扇", factory.made)
	}
}

func TestAuxChartWindowWithoutACodeKeepsWhatItShows(t *testing.T) {
	// The menu bar opens the window before any code was picked; the window
	// keeps what it shows instead of asking the service for an empty one.
	w := newAuxChartWindow(sampleStock(), (&fakeWindowFactory{}).open)
	w.OpenChart("600519")
	w.OpenChart("")

	if w.code.Get() != "600519" {
		t.Errorf("空代码不应换掉窗口里已有的代码，实际 %q", w.code.Get())
	}
}

func TestTheChartWindowWithoutACodeSaysWhereTheCodeComesFrom(t *testing.T) {
	code := ui.NewSignal("")
	tt := ui.NewTester(func() { chartWindowContent(sampleStock(), code) }, 960, 640)
	settle(tt)

	const hint = "在个股详情页点「查看 K 线」或「独立窗口」，这里就显示它的走势。"
	if !tt.HasText(hint) {
		t.Fatalf("没有代码时窗口不提示代码从哪里来；texts %q", tt.Texts())
	}

	code.Set("600519")
	settle(tt)

	if tt.HasText(hint) {
		t.Errorf("有了代码后窗口仍显示提示；texts %q", tt.Texts())
	}
	if !tt.HasText("K 线 · 600519") {
		t.Errorf("窗口没有显示代码；texts %q", tt.Texts())
	}
}
