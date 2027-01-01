package desktop

import (
	"context"
	"strings"
	"sync"
	"time"

	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/sjzsdu/tongstock/internal/desktop/shell"
)

// paletteDebounce is how long the input waits before it asks the local
// search. Typing fast therefore asks once, not once per keystroke.
const paletteDebounce = 150 * time.Millisecond

// PaletteItem is one row of the command palette.
type PaletteItem struct {
	Group  string
	Title  string
	Detail string
	Route  string
	Code   string
	Kind   string
}

// PaletteGroup is a titled list of rows.
type PaletteGroup struct {
	Title string
	Items []PaletteItem
}

// commandPalette is the dialog's state. The dialog is built with the
// shell's view; opening it only sets signals.
type commandPalette struct {
	open     *ui.Signal[bool]
	query    *ui.Signal[string]
	deferred *ui.Signal[string]
	selected *ui.Signal[int]
	stocks   *ui.Async[[]shell.StockResult]
	timer    *time.Timer
	// ctx is the window the palette belongs to. MyGo's signals are not
	// safe to write from another goroutine, so what the palette writes
	// from outside the window's thread is posted to it.
	ctx *ui.Context
}

var (
	// activePalette is the palette of the window that is open. It is
	// written where the window is built and read from wherever the
	// palette is opened, so it is kept under a lock.
	activePaletteMu sync.RWMutex
	activePalette   *commandPalette
)

// setActivePalette makes p the palette the shell opens.
func setActivePalette(p *commandPalette) {
	activePaletteMu.Lock()
	activePalette = p
	activePaletteMu.Unlock()
}

// activePaletteInstance returns the palette the shell opens, nil when no
// window has built one yet.
func activePaletteInstance() *commandPalette {
	activePaletteMu.RLock()
	defer activePaletteMu.RUnlock()
	return activePalette
}

func init() {
	shell.SetPaletteBuilder(buildCommandPalette)
	shell.SetPaletteOpener(openCommandPalette)
}

// openCommandPalette opens the active dialog with query prefilled.
func openCommandPalette(query string) {
	if p := activePaletteInstance(); p != nil {
		p.openWith(query)
	}
}

// buildCommandPalette makes the dialog once, inside the shell's view.
func buildCommandPalette() {
	p := &commandPalette{
		open:     ui.NewSignal(false),
		query:    ui.NewSignal(""),
		deferred: ui.NewSignal(""),
		selected: ui.NewSignal(0),
		ctx:      currentContext(),
	}
	p.stocks = ui.NewAsync(func() string { return p.deferred.Get() }, func(ctx context.Context, query string) ([]shell.StockResult, error) {
		searcher := shell.ActiveStockSearcher()
		if searcher == nil || strings.TrimSpace(query) == "" {
			return nil, nil
		}
		return searcher.SearchStocks(ctx, query)
	})
	setActivePalette(p)

	ui.Dialog(p.open, func(panel ui.Element) {
		panel.Style(style.Of(
			style.Width(680),
			style.MaxWidth(style.Fill),
			style.Background(shell.Surface),
			style.BorderColor(shell.Border),
			style.BorderWidth(1),
			style.Radius(shell.Radius12),
			style.Padding(shell.Space16),
			style.Gap(shell.Space12),
		))
		ui.Column().Style(style.Of(style.Width(style.Fill), style.Gap(shell.Space12))).Children(func() {
			input := ui.TextInput(p.query).Label("搜索命令、股票或页面")
			input.OnChange(p.scheduleSearch)
			input.OnKey(p.paletteKey)
			ui.Text("↑/↓ 选择 · Enter 打开 · Esc 关闭").Style(style.Of(
				style.FontSize(shell.FontMuted),
				style.TextColor(shell.TextMuted),
			))

			ui.ScrollView().Style(style.Of(
				style.Width(style.Fill),
				style.MaxHeight(420),
			)).Children(func() {
				ui.Errored(func(err error, reset func()) {
					ui.Text("股票搜索失败：" + err.Error()).Style(style.Of(
						style.FontSize(shell.FontBody),
						style.TextColor(shell.StatusBlocked),
					))
					ui.Button("重试").OnClick(reset)
				}, func() {
					ui.Loading(func() {
						ui.Text("正在搜索股票…").Style(paletteMutedStyle)
					}, func() {
						ui.Show(func() bool { return len(p.stockItems(p.stocks.Get())) > 0 }, func() {
							p.renderGroup("股票", p.stockItems(p.stocks.Get()))
						})
					})
				})
				ui.For(
					func() []PaletteGroup { return p.groups() },
					func(g PaletteGroup) string { return g.Title },
					func(g PaletteGroup) { p.renderGroup(g.Title, g.Items) },
				)
			})
		})
	})
}

// openWith opens the dialog with query prefilled. A prefilled query from a
// shortcut or a search box does not need the typing debounce.
//
// The signals are written on the window's thread: the search that opens
// the palette may run off it, and MyGo's signals are not safe to write
// from another goroutine.
func (p *commandPalette) openWith(query string) {
	q := strings.TrimSpace(query)
	p.onWindow(func() {
		if p.timer != nil {
			p.timer.Stop()
		}
		p.query.Set(q)
		p.deferred.Set(q)
		p.selected.Set(0)
		p.open.Set(true)
	})
}

// onWindow runs fn on the window's thread, where MyGo's signals may be
// written. Without a window, fn runs where it is called.
func (p *commandPalette) onWindow(fn func()) {
	if p.ctx == nil {
		fn()
		return
	}
	p.ctx.Post(fn)
}

// scheduleSearch starts the 150ms debounce for typed input.
func (p *commandPalette) scheduleSearch() {
	q := strings.TrimSpace(p.query.Peek())
	if p.timer != nil {
		p.timer.Stop()
	}
	if q == "" {
		p.onWindow(func() { p.deferred.Set("") })
		return
	}
	p.timer = time.AfterFunc(paletteDebounce, func() {
		p.onWindow(func() { p.deferred.Set(q) })
	})
}

// paletteKey moves the selection and opens the chosen row.
func (p *commandPalette) paletteKey(k ui.KeyEvent) bool {
	items := p.flatItems()
	if len(items) == 0 {
		return false
	}
	switch k.Key {
	case ui.KeyDown:
		p.selected.Set((p.selected.Peek() + 1) % len(items))
		return true
	case ui.KeyUp:
		at := p.selected.Peek() - 1
		if at < 0 {
			at = len(items) - 1
		}
		p.selected.Set(at)
		return true
	case ui.KeyEnter:
		at := p.selected.Peek()
		if at < 0 || at >= len(items) {
			at = 0
		}
		p.activate(items[at])
		return true
	}
	return false
}

// activate opens a stock or a route, then closes the dialog.
func (p *commandPalette) activate(item PaletteItem) {
	p.open.Set(false)
	if item.Kind == "stock" && item.Code != "" {
		shell.NavigateActive(shell.StockPath(item.Code))
		return
	}
	if item.Route != "" {
		shell.NavigateActive(item.Route)
	}
}

// groups returns the route and recent groups. The stock group is rendered
// separately so a pending stock search never holds the route list back.
func (p *commandPalette) groups() []PaletteGroup {
	if strings.TrimSpace(p.query.Get()) == "" {
		return []PaletteGroup{
			{Title: "最近访问", Items: p.recentItems()},
			{Title: "前往", Items: p.routeItems()},
		}
	}
	return []PaletteGroup{
		{Title: "前往", Items: p.routeItems()},
		{Title: "最近访问", Items: p.recentItems()},
	}
}

// flatItems is the keyboard's list in display order.
func (p *commandPalette) flatItems() []PaletteItem {
	q := strings.TrimSpace(p.query.Peek())
	if q == "" {
		return append(p.recentItems(), p.routeItems()...)
	}
	items := p.stockItems(p.stocks.Peek())
	items = append(items, p.routeItems()...)
	return append(items, p.recentItems()...)
}

// stockItems turns the local search results into palette rows.
func (p *commandPalette) stockItems(results []shell.StockResult) []PaletteItem {
	q := strings.TrimSpace(p.query.Get())
	if q == "" || len(results) == 0 {
		return nil
	}
	items := make([]PaletteItem, 0, len(results))
	for _, result := range results {
		detail := strings.TrimSpace(result.Meta)
		items = append(items, PaletteItem{
			Group:  "股票",
			Title:  result.Name + " · " + result.Code,
			Detail: detail,
			Code:   result.Code,
			Kind:   "stock",
		})
	}
	return filterPaletteItems(items, q)
}

// routeItems are the sidebar routes. An empty query shows the common
// routes; a typed query searches all of them.
func (p *commandPalette) routeItems() []PaletteItem {
	q := strings.TrimSpace(p.query.Get())
	navs := shell.NavItems()
	if q == "" {
		navs = commonRoutes(navs)
	}
	items := make([]PaletteItem, 0, len(navs))
	for _, nav := range navs {
		items = append(items, PaletteItem{
			Group:  "前往",
			Title:  nav.Title,
			Detail: nav.Path,
			Route:  nav.Path,
			Kind:   "route",
		})
	}
	return filterPaletteItems(items, q)
}

// recentItems are the persisted recent visits, newest first, at most
// paletteRecentMax of them.
func (p *commandPalette) recentItems() []PaletteItem {
	visits := recentVisits()
	if len(visits) > paletteRecentMax {
		visits = visits[:paletteRecentMax]
	}
	items := make([]PaletteItem, 0, len(visits))
	for _, visit := range visits {
		route := strings.TrimSpace(visit.Route)
		if route == "" {
			continue
		}
		code := strings.TrimSpace(visit.Code)
		items = append(items, PaletteItem{
			Group:  "最近访问",
			Title:  paletteRouteTitle(route, code),
			Detail: visit.At.Format("2006-01-02 15:04"),
			Route:  route,
			Code:   code,
			Kind:   "recent",
		})
	}
	return filterPaletteItems(items, p.query.Get())
}

// renderGroup makes one titled list of rows.
func (p *commandPalette) renderGroup(title string, items []PaletteItem) {
	ui.Show(func() bool { return len(items) > 0 }, func() {
		ui.Column().Style(style.Of(style.Width(style.Fill), style.Gap(4))).Children(func() {
			ui.Text(title).Style(style.Of(
				style.FontSize(shell.FontLabel),
				style.TextColor(shell.TextMuted),
				style.Padding(4, 4, 0, 4),
			))
			ui.For(
				func() []PaletteItem { return items },
				func(item PaletteItem) string {
					return item.Kind + "|" + item.Route + "|" + item.Code + "|" + item.Title
				},
				func(item PaletteItem) {
					index := p.indexOf(item)
					row := ui.Row().Style(style.Of(
						style.Width(style.Fill),
						style.Padding(6, 8),
						style.Radius(shell.Radius6),
						style.Gap(shell.Space8),
						style.Align(style.Center),
						style.Cursor(style.CursorPointer),
						style.Background(func() style.Color {
							if p.selected.Get() == index {
								return shell.Primary
							}
							return style.Transparent
						}),
					)).OnClick(func() { p.activate(item) })
					row.Children(func() {
						ui.Text(item.Title).Style(style.Of(
							style.FontSize(shell.FontBody),
							style.TextColor(shell.Text),
						))
						ui.Spacer()
						ui.Show(func() bool { return item.Detail != "" }, func() {
							ui.Text(item.Detail).Style(paletteMutedStyle)
						})
					})
				},
			)
		})
	})
}

// indexOf is the row's place in the keyboard's flat list.
func (p *commandPalette) indexOf(item PaletteItem) int {
	for i, other := range p.flatItems() {
		if other.Kind == item.Kind && other.Route == item.Route && other.Code == item.Code && other.Title == item.Title {
			return i
		}
	}
	return -1
}

// filterPaletteItems keeps rows whose title, detail, code or route
// contains the query, case-insensitively. It is also the unit-test seam
// for the palette's filtering.
func filterPaletteItems(items []PaletteItem, query string) []PaletteItem {
	q := strings.TrimSpace(strings.ToLower(query))
	if q == "" {
		return items
	}
	out := make([]PaletteItem, 0, len(items))
	for _, item := range items {
		hay := strings.ToLower(strings.Join([]string{item.Title, item.Detail, item.Code, item.Route}, " "))
		if strings.Contains(hay, q) {
			out = append(out, item)
		}
	}
	return out
}

// commonRoutes are the shortcuts offered when the input is empty.
func commonRoutes(navs []shell.NavItem) []shell.NavItem {
	paths := map[string]bool{
		shell.RouteHome:      true,
		shell.RouteToday:     true,
		shell.RoutePositions: true,
		shell.RouteSim:       true,
		shell.RouteWatchlist: true,
		shell.RouteHistory:   true,
		shell.RouteSettings:  true,
	}
	out := make([]shell.NavItem, 0, len(paths))
	for _, nav := range navs {
		if paths[nav.Path] {
			out = append(out, nav)
		}
	}
	return out
}

// paletteRouteTitle is the label of a visited route in the palette.
func paletteRouteTitle(route, code string) string {
	for _, nav := range shell.NavItems() {
		if nav.Path == route {
			return nav.Title
		}
	}
	switch {
	case strings.HasPrefix(route, "/stock/"):
		return "个股详情 · " + code
	case strings.HasPrefix(route, "/chart/"):
		return "K 线与指标 · " + code
	case route == shell.RouteStock:
		return "个股详情 · " + code
	default:
		return route
	}
}

var paletteMutedStyle = style.Of(
	style.FontSize(shell.FontMuted),
	style.TextColor(shell.TextMuted),
)
