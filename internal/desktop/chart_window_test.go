package desktop

import "github.com/egoist/mygo"

// fakeWindowFactory counts the windows the auxiliary window of the K-line
// page makes and keeps the last one it made.
type fakeWindowFactory struct {
	made  int
	shown int
	last  *fakeChartWindow
}

func (f *fakeWindowFactory) open(title string, content mygo.Content, parent *mygo.Window) ChartWindow {
	f.made++
	w := &fakeChartWindow{factory: f}
	w.SetTitle(title)
	w.Show()
	f.last = w
	return w
}

// fakeChartWindow is a window that counts how often it is shown and what
// it was named.
type fakeChartWindow struct {
	factory   *fakeWindowFactory
	destroyed bool
	titles    []string
}

func (w *fakeChartWindow) Show() { w.factory.shown++ }

func (w *fakeChartWindow) SetTitle(title string) { w.titles = append(w.titles, title) }

func (w *fakeChartWindow) IsDestroyed() bool { return w.destroyed }
