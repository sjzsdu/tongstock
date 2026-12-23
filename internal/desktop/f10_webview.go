package desktop

import (
	"fmt"
	"strings"
	"sync"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/sjzsdu/tongstock/internal/desktop/f10html"
	"github.com/sjzsdu/tongstock/internal/desktop/shell"
)

// The HTML view of an F10 column.
//
// The beautified face of a column is a document: HTML, CSS and the charts
// the program draws out of the cells of the column. It is shown in a web
// view inside the window, so that the reader sees it where the other
// pages are — beside the column, not in another program.
//
// The web view is made once for the window and kept: the column that shows
// is the one the page loads, so that reading one column after another does
// not make a web view every time. When the window cannot make a web view,
// the page falls back to the native card: the reader sees the column
// either way.

// f10HTMLHost keeps the web view of the F10 columns and the document it
// shows.
type f10HTMLHost struct {
	mu sync.Mutex
	// win is the window the web view lives in.
	win *mygo.Window
	// view is the web view of the columns.
	view *mygo.WebView
	// key is what the page shows now: the column, the plan it was made
	// for and the text it was made from.
	key string
	// docKey and doc are the document the last call made, kept so that
	// the same column does not make the same document twice.
	docKey string
	doc    string
}

// f10HTML is the host of the HTML view. The app has one window, and the
// window has one web view for the F10 columns.
var f10HTML = &f10HTMLHost{}

// SetF10HTMLWindow gives the host the window its web view lives in. The
// desktop app calls it once the window is made.
func SetF10HTMLWindow(win *mygo.Window) {
	f10HTML.mu.Lock()
	defer f10HTML.mu.Unlock()
	f10HTML.win = win
}

// ensure is the web view of the columns, made when the window has one.
func (h *f10HTMLHost) ensure() *mygo.WebView {
	h.mu.Lock()
	defer h.mu.Unlock()
	return h.ensureLocked()
}

// ensureLocked is ensure for the caller that holds the lock.
func (h *f10HTMLHost) ensureLocked() *mygo.WebView {
	if h.view != nil && !h.view.IsDestroyed() {
		return h.view
	}
	h.view = nil
	h.key = ""
	if h.win == nil {
		return nil
	}
	// The page of the column is a document of its own: it fills the
	// window with the colour of the app, so that nothing of it shows
	// through while the page paints.
	view, err := h.win.NewWebView(mygo.WebViewOptions{BackgroundColor: "#0b1220"})
	if err != nil {
		return nil
	}
	h.view = view
	return view
}

// show puts the document on the page, and tells whether it is there.
//
// The document is loaded when it is a new one: the page of a column that
// did not change stays as it is, and the reader keeps the place they
// scrolled to.
func (h *f10HTMLHost) show(key, html string) bool {
	h.mu.Lock()
	defer h.mu.Unlock()
	view := h.ensureLocked()
	if view == nil {
		return false
	}
	if h.key != key {
		view.Page().LoadHTML(html, "")
		h.key = key
	}
	return true
}

// document is the document of a column: the same key gives the document
// that was made, and a new key makes a new one.
func (h *f10HTMLHost) document(key string, build func() string) string {
	h.mu.Lock()
	defer h.mu.Unlock()
	if h.docKey == key && h.doc != "" {
		return h.doc
	}
	doc := build()
	h.docKey, h.doc = key, doc
	return doc
}

// f10HTMLKey is what the page shows: the column, the plan of the model
// and the text the plan was made from. When one of them changes, the
// document is made again.
//
// The key is read where the page watches it, so that a plan that arrives
// later makes the document of the plan that arrived.
func f10HTMLKey(data *stockTabData) string {
	view := data.company.Get()
	_, _, hasPlan := f10BeautifyPlan(data)
	return strings.Join([]string{
		data.sources.code,
		view.Block,
		f10BeautifyVersion(data),
		f10SourceHash(view.Content.Text),
		fmt.Sprintf("%t", hasPlan),
	}, "|")
}

// f10HTMLView shows the beautified face of the column: the document of
// the column, with the plan of the model in it when there is one.
//
// The document is always there — the column is drawn richly even before
// the model has had a say — and the notices of the state of the plan sit
// above it.
func f10HTMLView(data *stockTabData) {
	ui.DynamicOn(func() string { return f10HTMLKey(data) }, func(key string) {
		// 这一段是随着 key 重新画的，不自己跟着变化：值在这里读一次，
		// 变化由 key 带着来。
		view := data.company.Peek()
		plan, _, hasPlan := f10BeautifyPlanPeek(data)
		html := f10HTML.document(key, func() string {
			return f10html.Render(F10HTMLDocument(
				data.sources.code, data.detail.Peek().Name, view.Block, view.Content, plan, hasPlan,
			))
		})
		if f10HTML.show(key, html) {
			ui.WebView(f10HTML.ensure()).Style(style.Of(
				style.Grow(1), style.MinHeight(0), style.MinWidth(0),
				style.Radius(shell.Radius10),
			))
			return
		}
		// 没有 web view 的窗口：退回原来的卡片，读者一样看得到这一栏。
		f10BeautifyCard(plan)
	})
}
