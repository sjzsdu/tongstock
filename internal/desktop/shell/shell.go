package shell

import (
	"context"
	"sync"
	"time"

	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// StockResult is one stock the command palette offers. The desktop kernel
// supplies these; the shell never searches storage itself.
type StockResult struct {
	Code string
	Name string
	Meta string
}

// StockSearcher is the optional backend capability the command palette
// uses. The shell keeps working without it: the palette then shows only
// routes and recent visits.
type StockSearcher interface {
	SearchStocks(ctx context.Context, query string) ([]StockResult, error)
}

// The desktop supplies the palette and the recent-visit writer. The shell
// calls them through these hooks so it never has to import the desktop
// package, which imports the shell.
var (
	// activeShell is the shell the package-level helpers act on. It is
	// read from the goroutines that fetch data as well, so it is kept
	// under a lock.
	activeShellMu sync.RWMutex
	activeShell   *Shell

	// hooksMu keeps the three hooks below, which the desktop sets once
	// and the shell reads from its own thread and from the goroutines
	// that fetch data.
	hooksMu        sync.RWMutex
	paletteBuilder func()
	paletteOpener  func(string)
	recentRecorder func(route, code string)
)

// setActiveShell makes s the shell the package-level helpers act on.
func setActiveShell(s *Shell) {
	activeShellMu.Lock()
	activeShell = s
	activeShellMu.Unlock()
}

// activeShellInstance returns the shell the package-level helpers act on,
// nil when there is none yet.
func activeShellInstance() *Shell {
	activeShellMu.RLock()
	defer activeShellMu.RUnlock()
	return activeShell
}

// paletteBuilderFn returns the builder of the command palette, nil when
// the desktop has none.
func paletteBuilderFn() func() {
	hooksMu.RLock()
	defer hooksMu.RUnlock()
	return paletteBuilder
}

// paletteOpenerFn returns the opener of the command palette, nil when the
// desktop has none.
func paletteOpenerFn() func(string) {
	hooksMu.RLock()
	defer hooksMu.RUnlock()
	return paletteOpener
}

// recentRecorderFn returns the recorder of the recent visits, nil when
// the desktop has none.
func recentRecorderFn() func(route, code string) {
	hooksMu.RLock()
	defer hooksMu.RUnlock()
	return recentRecorder
}

// Page is the content of a route. The shell calls it when the route shows,
// with the code of a stock or K-line route and "" for the others.
//
// A page builds its elements where the shell calls it, as any view of the
// desktop app does, and reads what it needs through ui.Async.
type Page func(code string)

// Options configures the shell.
type Options struct {
	// Backend gives the shell the facts its chrome shows. A nil backend
	// shows an empty chrome.
	Backend Backend
	// StartPath is the route the shell opens at. Empty means /home.
	StartPath string
}

// Shell is the window's chrome and the router behind it.
type Shell struct {
	backend  Backend
	router   *ui.Router
	pages    map[string]Page
	revision *ui.Signal[int]
	search   *ui.Signal[string]
	// searchError is the message the search box shows beside itself, in
	// place of a dialog.
	searchError *ui.Signal[string]
	// sidebarOpen is whether the reader wants the sidebar open. A narrow
	// window collapses it anyway.
	sidebarOpen *ui.Signal[bool]
	// navElements are the sidebar's items, by their route, so that the
	// keyboard can move the focus from one to the next.
	navElements map[string]ui.Element
	// navIndex is the item the keyboard is on.
	navIndex int
	// status is the data state the chrome shows, fetched off the main
	// thread.
	status *ui.Async[Status]
	// refreshError is what the top bar's refresh was answered with, kept
	// until the next attempt so a failed refresh is said under the bar.
	refreshError *ui.Signal[string]
	// refresh is the newest step of the refresh the bar is following, empty
	// when none runs; refreshDone is what the last finished one said, kept
	// until the next attempt so the bar can tell when it ended.
	refresh     *ui.Signal[Progress]
	refreshDone *ui.Signal[string]
	// mainCtx is the window's main thread, kept so that work started from
	// a goroutine — the periodic sync — can come back to it. The shell's
	// signals may only be written there.
	mainCtxMu sync.RWMutex
	mainCtx   *ui.Context
	// onSearch is what the search box does when the user presses Enter.
	onSearch func(code string)
	// stockSearcher is the backend's optional local search, used by the
	// command palette.
	stockSearcher StockSearcher
	// lastVisitKey avoids writing a recent visit on every render of the
	// same route.
	lastVisitKey string
}

// New makes the shell and the router behind it.
func New(opts Options) *Shell {
	backend := opts.Backend
	if backend == nil {
		backend = newNopBackend()
	}
	start := opts.StartPath
	if start == "" {
		start = RouteHome
	}
	stockSearcher, _ := backend.(StockSearcher)
	s := &Shell{
		backend:       backend,
		router:        ui.NewRouter(start),
		pages:         map[string]Page{},
		revision:      ui.NewSignal(0),
		search:        ui.NewSignal(""),
		searchError:   ui.NewSignal(""),
		sidebarOpen:   ui.NewSignal(true),
		refreshError:  ui.NewSignal(""),
		refresh:       ui.NewSignal(Progress{}),
		refreshDone:   ui.NewSignal(""),
		navElements:   map[string]ui.Element{},
		stockSearcher: stockSearcher,
	}
	setActiveShell(s)
	return s
}

// Register mounts the content of a route. A route with no page shows a
// placeholder, which is what the shell shows until the issue that migrates
// the page mounts it.
func (s *Shell) Register(path string, page Page) {
	if page == nil {
		return
	}
	s.pages[path] = page
}

// OnSearch sets what the sidebar's search box does when the user presses
// Enter: it is called with what was typed. Until it is set, the shell goes
// to the detail page of the code that was typed.
func (s *Shell) OnSearch(fn func(code string)) { s.onSearch = fn }

// SetPaletteBuilder lets the desktop build the command-palette dialog in
// the shell's view. Dialogs must be made while the view is being built.
func SetPaletteBuilder(fn func()) {
	hooksMu.Lock()
	paletteBuilder = fn
	hooksMu.Unlock()
}

// SetPaletteOpener lets the desktop open its palette from the shell's
// shortcut, top bar button and app menu.
func SetPaletteOpener(fn func(string)) {
	hooksMu.Lock()
	paletteOpener = fn
	hooksMu.Unlock()
}

// SetRecentRecorder lets the desktop persist the routes the shell shows.
func SetRecentRecorder(fn func(route, code string)) {
	hooksMu.Lock()
	recentRecorder = fn
	hooksMu.Unlock()
}

// OpenPalette opens the command palette, prefilled with query.
func (s *Shell) OpenPalette(query string) {
	setActiveShell(s)
	if opener := paletteOpenerFn(); opener != nil {
		opener(query)
	}
}

// OpenPalette opens the command palette of the active shell.
func OpenPalette(query string) {
	if s := activeShellInstance(); s != nil {
		s.OpenPalette(query)
		return
	}
	// No shell yet: the desktop's palette is opened anyway, so that a
	// search that finds several stocks can offer the list of them.
	if opener := paletteOpenerFn(); opener != nil {
		opener(query)
	}
}

// ActiveStockSearcher returns the local search of the active shell's
// backend, nil when the backend has none.
func ActiveStockSearcher() StockSearcher {
	s := activeShellInstance()
	if s == nil {
		return nil
	}
	return s.stockSearcher
}

// NavigateActive takes the active shell to path. The palette uses it to
// open a stock or a route after a result is chosen.
func NavigateActive(path string) {
	if s := activeShellInstance(); s != nil {
		s.Navigate(path)
	}
}

// ActivePath is the route the active shell shows.
func ActivePath() string {
	s := activeShellInstance()
	if s == nil {
		return ""
	}
	return s.Router().Path()
}

// Router returns the shell's router, so that the entrypoint can go to a
// route from the menu or the tray without reaching into the window.
func (s *Shell) Router() *ui.Router { return s.router }

// Navigate goes to the route at path.
func (s *Shell) Navigate(path string) {
	if path == "" || s.router.Path() == path {
		return
	}
	s.router.Push(path)
}

// Refresh asks the chrome for the data state again, as a page that wrote
// new data asks.
func (s *Shell) Refresh() {
	s.revision.Update(func(n int) int { return n + 1 })
}

// DataVersion counts the times the chrome has heard that the data may
// have changed: a sync that ended, a page that wrote something new. A
// page watches it to read its rows again, which is what a刷新 button in
// the header of every page used to do by hand.
func (s *Shell) DataVersion() ui.Reader[int] { return s.revision }

// startRefresh asks the backend for the full refresh, follows the progress it
// reports, and keeps what it answered for the top bar to show under itself
// until the next attempt.
func (s *Shell) startRefresh() {
	s.refreshError.Set("")
	s.refreshDone.Set("")
	s.refresh.Set(Progress{Message: "正在同步数据…"})
	ch, err := s.backend.Refresh()
	if err != nil {
		s.refresh.Set(Progress{})
		s.refreshError.Set(err.Error())
		return
	}
	go func() {
		var last Progress
		for p := range ch {
			last = p
			step := p
			s.Post(func() { s.refresh.Set(step) })
		}
		s.Post(func() {
			s.refresh.Set(Progress{})
			// A refresh that ended with an error refreshed nothing: the bar
			// says why, and keeps the date and the time of the last one that
			// really finished.
			if last.Error != "" && last.Error != "canceled" {
				s.refreshError.Set(last.Error)
				return
			}
			done := "刷新完成 " + time.Now().Format("15:04")
			if last.Message != "" {
				done += " · " + last.Message
			}
			s.refreshDone.Set(done)
		})
	}()
}

// setMain remembers the window's main thread, which Post runs work on.
func (s *Shell) setMain(c *ui.Context) {
	s.mainCtxMu.Lock()
	s.mainCtx = c
	s.mainCtxMu.Unlock()
}

// Post runs fn on the window's main thread, from any goroutine: the way
// to write the shell's signals from work the UI did not start. It reports
// false when the window has no main thread yet, so the caller can try
// again on its next tick instead of writing a signal from where it stands.
func (s *Shell) Post(fn func()) bool {
	s.mainCtxMu.RLock()
	c := s.mainCtx
	s.mainCtxMu.RUnlock()
	if c == nil {
		return false
	}
	c.Post(fn)
	return true
}

// Content returns the content of the main window: the top bar, the sidebar
// and the router's pages.
func (s *Shell) Content() *ui.Content {
	return ui.View(s.build)
}

// View returns the function that makes the window's chrome. It is what
// Content wraps, and what a test lays out.
func (s *Shell) View() func() { return s.build }

// build makes the window's chrome, once.
func (s *Shell) build() {
	c := ui.Current()
	s.setMain(c)
	c.SetTheme(shellTheme())
	s.followMotionPreference(c)
	s.status = ui.NewAsync(func() int { return s.revision.Get() }, func(ctx context.Context, _ int) (Status, error) {
		return s.backend.Status(ctx)
	})
	// The chrome asks for the data state again when a sync ends: the top
	// bar's date, badge and last-refresh time are the sync's result.
	ui.Watch(func() bool { return s.backend.Syncing().Get() }, func(now, was bool) {
		if was && !now {
			s.Refresh()
		}
	})

	// The sidebar stands at the left of the window, full height; the top
	// bar and the pages it holds fill the rest of it.
	ui.Row().Style(style.Of(
		style.Width(style.Fill),
		style.Height(style.Fill),
		style.Background(colorPageBg),
		style.Align(style.Stretch),
	)).Children(func() {
		s.sidebar(c)
		ui.Column().Style(style.Of(
			style.Grow(1),
			style.Width(style.Fill),
			style.Background(colorPageBg),
		)).Children(func() {
			s.topBar(c)
			s.contentArea()
		})
	})
	if builder := paletteBuilderFn(); builder != nil {
		builder()
	}
}

// followMotionPreference keeps the router's transition in step with the
// desktop's "reduce motion" setting: the pages then replace each other at
// once, as the design asks, instead of sliding.
func (s *Shell) followMotionPreference(c *ui.Context) {
	ui.Watch(func() bool { return c.Preferences().ReduceMotion }, func(reduced, _ bool) {
		if reduced {
			s.router.Transition = ui.PageNone
			return
		}
		s.router.Transition = ui.PageAuto
	})
}

// contentArea is where the router shows the pages, at the width the design
// gives them.
func (s *Shell) contentArea() {
	ui.Column().Style(style.Of(
		style.Grow(1),
		style.Width(style.Fill),
		style.Background(colorPageBg),
	)).Children(func() {
		ui.Shortcut(ui.Cmd, ui.KeyK, func() { s.OpenPalette("") })
		ui.Row().Style(style.Of(
			style.Width(style.Fill),
			style.Grow(1),
			style.Align(style.Stretch),
			style.Justify(style.Center),
		)).Children(func() {
			ui.Column().Style(style.Of(
				style.Width(style.Fill),
				style.MaxWidth(ContentMaxWidth),
				style.Grow(1),
			)).Children(func() {
				s.router.View(s.page)
			})
		})
	})
}

// page makes the content of the route the router shows.
func (s *Shell) page(r *ui.Route) {
	switch {
	case r.Match(RouteHome):
		s.show(r, RouteHome, "")
	case r.Match(RouteIndex):
		s.show(r, RouteIndex, r.Param("code"))
	case r.Match(RouteToday):
		s.show(r, RouteToday, "")
	case r.Match(RoutePositions):
		s.show(r, RoutePositions, "")
	case r.Match(RouteMethods):
		s.show(r, RouteMethods, "")
	case r.Match(RouteSelection):
		s.show(r, RouteSelection, "")
	case r.Match(RouteReview):
		s.show(r, RouteReview, "")
	case r.Match(RouteWatchlist):
		s.show(r, RouteWatchlist, "")
	case r.Match(RoutePools):
		s.show(r, RoutePools, "")
	case r.Match(RouteChart):
		s.show(r, RouteChart, "")
	case r.Match(RouteMarket):
		s.show(r, RouteMarket, "")
	case r.Match(RouteBlocks):
		s.show(r, RouteBlocks, "")
	case r.Match(RouteUniverse):
		s.show(r, RouteUniverse, "")
	case r.Match(RouteTopics):
		s.show(r, RouteTopics, "")
	case r.Match(RouteResearch):
		s.show(r, RouteResearch, "")
	case r.Match(RouteAI):
		s.show(r, RouteAI, "")
	case r.Match(RouteAISession):
		s.show(r, RouteAISession, r.Param("id"))
	case r.Match(RouteMethodDetail):
		s.show(r, RouteMethodDetail, r.Param("id"))
	case r.Match(RouteResearchDetail):
		s.show(r, RouteResearch, r.Param("id"))
	case r.Match(RouteSim):
		s.show(r, RouteSim, "")
	case r.Match(RouteOps):
		s.show(r, RouteOps, "")
	case r.Match(RouteSettings):
		s.show(r, RouteSettings, "")
	case r.Match(RouteStock):
		s.show(r, RouteStock, r.Param("code"))
	case r.Match(RouteChartOf):
		s.show(r, RouteChartOf, r.Param("code"))
	default:
		r.Title("页面不存在")
		s.placeholder("页面不存在", r.Path())
	}
}

// show mounts the page of the route, or its placeholder.
func (s *Shell) show(r *ui.Route, path, code string) {
	r.Title(routeTitle(r.Path()))
	visitKey := path + "\x00" + code
	if s.lastVisitKey != visitKey {
		s.lastVisitKey = visitKey
		if recorder := recentRecorderFn(); recorder != nil {
			recorder(path, code)
		}
	}
	page, ok := s.pages[path]
	if !ok {
		s.placeholder(routeTitle(path), path)
		return
	}
	page(code)
}

// placeholder is what a route shows until its page is mounted.
func (s *Shell) placeholder(title, path string) {
	ui.Column().Style(style.Of(
		style.Width(style.Fill),
		style.Padding(Space20),
		style.Gap(12),
	)).Children(func() {
		ui.Column().Style(style.Of(
			style.Width(style.Fill),
			style.Background(colorSurface),
			style.BorderColor(colorBorder),
			style.BorderWidth(1),
			style.Radius(Radius10),
			style.Padding(Space20),
			style.Gap(8),
		)).Children(func() {
			ui.Text(title).Style(style.Of(
				style.FontSize(fontSizeHeading),
				style.FontWeight(style.Bold),
				style.TextColor(colorText),
			))
			ui.Text("页面内容尚未接入。").Style(style.Of(
				style.FontSize(fontSizeBody),
				style.TextColor(colorTextMuted),
			))
			ui.Text(path).Style(style.Of(
				style.FontSize(fontSizeMuted),
				style.TextColor(colorTextMuted),
			))
		})
	})
}

// shellTheme is the app's dark single theme, with the tokens of the
// desktop-shell spec §4.
func shellTheme() *ui.Theme {
	t := ui.DarkTheme()
	t.Background = colorPageBg
	t.Surface = colorSurface
	t.SurfaceHover = style.Hex("#1f2937")
	t.SurfacePressed = style.Hex("#263244")
	t.Border = colorBorder
	t.Text = colorText
	t.TextMuted = colorTextMuted
	t.Accent = colorPrimary
	t.AccentHover = style.Hex("#3b8bff")
	t.AccentPressed = style.Hex("#0f5fd8")
	t.Danger = colorStatusBlocked
	t.Warning = colorStatusAttention
	t.Success = colorStatusOK
	return t
}
