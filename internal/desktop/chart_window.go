package desktop

import (
	"context"
	"strings"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"
)

// ChartWindowOpener opens the K-line page in a window of its own.
type ChartWindowOpener interface {
	// OpenChart opens the auxiliary window for the code, or brings the one
	// that is open to the front: at most one at a time (desktop-shell
	// flow.md).
	OpenChart(code string)
}

// ChartWindow is the window of the K-line page.
type ChartWindow interface {
	// Show brings the window to the front.
	Show()
	// IsDestroyed tells whether the window is gone.
	IsDestroyed() bool
	// SetTitle renames the window.
	SetTitle(title string)
}

// AuxChartWindow is the auxiliary window of the K-line page. It keeps the
// window it made, so that a second request brings that one to the front
// instead of opening another.
type AuxChartWindow struct {
	svc  ChartService
	code *ui.Signal[string]
	win  ChartWindow
	main *mygo.Window
	open func(title string, content mygo.Content, parent *mygo.Window) ChartWindow
}

// NewAuxChartWindow makes the auxiliary window of the K-line page.
func NewAuxChartWindow(svc ChartService) *AuxChartWindow {
	return newAuxChartWindow(svc, openMyGoChartWindow)
}

// newAuxChartWindow makes the auxiliary window with the way it opens its
// window: a test makes a window of its own.
func newAuxChartWindow(svc ChartService, open func(string, mygo.Content, *mygo.Window) ChartWindow) *AuxChartWindow {
	return &AuxChartWindow{svc: svc, code: ui.NewSignal(""), open: open}
}

// SetMainWindow makes the main window the parent of the auxiliary one, so
// that the auxiliary window closes with it: the main window is the only
// window that stays (desktop-shell flow.md).
func (w *AuxChartWindow) SetMainWindow(main *mygo.Window) { w.main = main }

// OpenChart opens the window of the code, or brings the one that is open
// to the front. An empty code — the menu bar's 「在独立窗口打开 K 线」
// asks with one — takes the code the K-line page last showed, and a
// window with neither says where the code comes from.
func (w *AuxChartWindow) OpenChart(code string) {
	code = strings.TrimSpace(code)
	if code == "" {
		code = strings.TrimSpace(lastChartCode)
	}
	if code != "" {
		w.code.Set(code)
	}
	if w.win != nil && !w.win.IsDestroyed() {
		w.win.SetTitle(w.chartTitle())
		w.win.Show()
		return
	}
	w.win = w.open(w.chartTitle(), ui.View(func() {
		chartWindowContent(w.svc, w.code)
	}), w.main)
}

// chartTitle is the title of the auxiliary window: it names the code the
// window shows, and follows it as the code changes (review round 1,
// suggestion 1). Before a code was picked it names no code.
func (w *AuxChartWindow) chartTitle() string {
	if code := strings.TrimSpace(w.code.Get()); code != "" {
		return "TongStock · K 线 " + code
	}
	return "TongStock · K 线"
}

// openMyGoChartWindow makes the window of the K-line page: it is made
// without showing it and shown at once, so that no blank window shows in
// front of the user.
func openMyGoChartWindow(title string, content mygo.Content, parent *mygo.Window) ChartWindow {
	opts := mygo.WindowOptions{
		Title: title, Width: 960, Height: 640,
		Hidden:  true,
		Content: content,
	}
	if parent != nil {
		opts.Parent = parent
	}
	w := mygo.NewWindow(opts)
	w.Show()
	w.Focus()
	return w
}

// chartWindowHeight is how tall the chart of the window is: the window
// is 640 DIPs and holds the toolbar, the chart and the sub chart.
const chartWindowHeight = 320

// chartWindowContent is what the auxiliary window shows: the chart of the
// code, with the same toolbar and the same window of bars the page has.
// Before a code was picked, it says where the code comes from instead of
// asking the service for an empty one.
func chartWindowContent(svc ChartService, code *ui.Signal[string]) {
	empty := func() bool { return strings.TrimSpace(code.Get()) == "" }
	ui.Column().Style(shellPageStyle).Children(func() {
		ui.Text(func() string {
			return "K 线 · " + strings.TrimSpace(code.Get())
		}).Style(shellSectionTitle)
		ui.Show(func() bool { return !empty() }, func() {
			period := chartPeriodSignal
			// The window shares the period, the sub chart and the window
			// of bars with the page of the same code and period.
			zoom := func() *chartZoom {
				return chartZoomFor(strings.TrimSpace(code.Get()), period.Get())
			}
			zoomNow := func() *chartZoom {
				return chartZoomFor(strings.TrimSpace(code.Peek()), period.Peek())
			}
			bars := ui.NewAsync(func() string {
				return strings.TrimSpace(code.Get()) + "|" + period.Get()
			}, func(ctx context.Context, key string) (KlineSeries, error) {
				parts := strings.SplitN(key, "|", 2)
				return klineSeriesFor(ctx, svc, parts[0], parts[1])
			})
			klineToolbar(zoom)
			ui.Errored(func(err error, reset func()) {
				ui.Text("读取 K 线失败：" + err.Error()).Style(shellErrorText)
				ui.Button("重试").OnClick(reset)
				klineInfoBar(bars.Peek, zoom, period)
				klineChart(func() KlineSeries { return bars.Peek() }, zoomNow, chartWindowHeight, true)
			}, func() {
				ui.Loading(func() {
					ui.Text(func() string { return "正在读取" + periodLabel(period.Peek()) + "…" }).Style(shellMutedText)
				}, func() {
					klineInfoBar(bars.Get, zoom, period)
					klineSeriesChart(bars, zoomNow, chartWindowHeight, true)
				})
			})
		})
		ui.Show(empty, func() {
			ui.Text("在「K 线与指标」页输入代码后，可在这里独立查看。").Style(shellMutedText)
		})
	})
}
