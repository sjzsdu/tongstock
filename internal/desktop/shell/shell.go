package shell

import (
	"context"

	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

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
	// StartPath is the route the shell opens at. Empty means /today.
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
	// navElements are the sidebar's items, by their route, so that the
	// keyboard can move the focus from one to the next.
	navElements map[string]ui.Element
	// navIndex is the item the keyboard is on.
	navIndex int
	// status is the data state the chrome shows, fetched off the main
	// thread.
	status *ui.Async[Status]
	// onSearch is what the search box does when the user presses Enter.
	onSearch func(code string)
}

// New makes the shell and the router behind it.
func New(opts Options) *Shell {
	backend := opts.Backend
	if backend == nil {
		backend = newNopBackend()
	}
	start := opts.StartPath
	if start == "" {
		start = RouteToday
	}
	return &Shell{
		backend:     backend,
		router:      ui.NewRouter(start),
		pages:       map[string]Page{},
		revision:    ui.NewSignal(0),
		search:      ui.NewSignal(""),
		searchError: ui.NewSignal(""),
		navElements: map[string]ui.Element{},
	}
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
	c.SetTheme(shellTheme())
	s.followMotionPreference(c)
	s.status = ui.NewAsync(func() int { return s.revision.Get() }, func(ctx context.Context, _ int) (Status, error) {
		return s.backend.Status(ctx)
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
	case r.Match(RouteToday):
		s.show(r, RouteToday, "")
	case r.Match(RoutePositions):
		s.show(r, RoutePositions, "")
	case r.Match(RouteMethods):
		s.show(r, RouteMethods, "")
	case r.Match(RouteParadigms):
		s.show(r, RouteParadigms, "")
	case r.Match(RouteSelection):
		s.show(r, RouteSelection, "")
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
	case r.Match(RouteResearchDetail):
		s.show(r, RouteResearch, r.Param("id"))
	case r.Match(RouteHoldings):
		s.show(r, RouteHoldings, "")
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
		style.Padding(20),
		style.Gap(12),
	)).Children(func() {
		ui.Column().Style(style.Of(
			style.Width(style.Fill),
			style.Background(colorSurface),
			style.BorderColor(colorBorder),
			style.BorderWidth(1),
			style.Radius(10),
			style.Padding(20),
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
