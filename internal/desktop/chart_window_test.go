package desktop

import "github.com/egoist/mygo"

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

// fakeChartWindow is a window that only counts how often it is shown.
type fakeChartWindow struct {
	factory   *fakeWindowFactory
	destroyed bool
}

func (w *fakeChartWindow) Show() { w.factory.shown++ }

func (w *fakeChartWindow) IsDestroyed() bool { return w.destroyed }
