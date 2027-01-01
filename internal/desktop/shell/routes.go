package shell

import (
	"strings"

	"github.com/egoist/mygo/ui"
)

// The routes of the shell (desktop-shell flow.md). The seventeen navigation
// entries are the sidebar's; /stock/{code} and /chart/{code} are route pages
// reached from the search box, from a list row and from the detail page of a
// stock, not entries of their own.
const (
	// RouteHome is the first page the shell opens on: the market indices,
	// the news hot topics and the hot stocks at one glance.
	RouteHome      = "/home"
	RouteToday     = "/today"
	RoutePositions = "/positions"
	RouteSim       = "/sim"
	RouteMethods   = "/methods"
	// RouteMethodDetail is the route of one method's detail page. It is a
	// route page of its own, so it can be reloaded and shared.
	RouteMethodDetail = "/methods/{id}"
	RouteSelection    = "/selection"
	RouteReview       = "/review"
	RouteWatchlist    = "/watchlist"
	RoutePools        = "/pools"
	// RouteHistory is 个股浏览历史: the stocks the user opened lately, and
	// the search box that opens one of them.
	RouteHistory  = "/history"
	RouteMarket   = "/market"
	RouteBlocks   = "/blocks"
	RouteUniverse = "/universe"
	RouteTopics   = "/topics"
	RouteResearch = "/research"
	// RouteAI is the AI 助手: a conversation in which the assistant
	// acts in the app on the user’s behalf.
	RouteAI = "/ai"
	// RouteAISession is one conversation of the AI 助手, opened by the
	// reader who wants to go on asking about a reading.
	RouteAISession      = "/ai/session/{id}"
	RouteResearchDetail = "/research/{id}"
	RouteOps            = "/ops"
	RouteSettings       = "/settings"

	// RouteIndex is the route of one market index's detail page.
	RouteIndex = "/index/{code}"
	// RouteStock is the route of one stock's detail page.
	RouteStock = "/stock/{code}"
	// RouteChartOf is the route of one stock's K-line page. The chart is
	// reached from the detail page of a stock, not from a sidebar entry.
	RouteChartOf = "/chart/{code}"
)

// NavItem is one entry of the sidebar.
type NavItem struct {
	// Path is the route the entry shows.
	Path string
	// Title is the label of the entry.
	Title string
	// Icon is the entry's icon, drawn in the color of the text.
	Icon *ui.SVG
}

// NavGroup is one group of the sidebar: 今日 / 行情 / 选股 / 交易 / 系统.
type NavGroup struct {
	Title string
	Items []NavItem
}

// navGroups is the sidebar's information architecture (desktop-shell
// flow.md), grouped by the order of the daily workflow: 今日 (看盘、决策、
// 复盘), 行情 (看市场与跟踪标的), 选股 (方法与研究), 交易 (真实持仓与
// 模拟交易) and 系统 (数据、校验与配置), reach seventeen entries. The
// 市场快照 page is not one of them: it is the troubleshooting page of the
// snapshots, and it is entered from 质量与验收.
var navGroups = []NavGroup{
	{Title: "今日", Items: []NavItem{
		{Path: RouteHome, Title: "首页", Icon: iconHome},
		{Path: RouteToday, Title: "今日决策", Icon: iconToday},
		{Path: RouteReview, Title: "每日复盘", Icon: iconReview},
	}},
	{Title: "行情", Items: []NavItem{
		{Path: RouteWatchlist, Title: "自选股", Icon: iconWatchlist},
		{Path: RoutePools, Title: "股票池", Icon: iconPools},
		{Path: RouteHistory, Title: "个股浏览历史", Icon: iconHistory},
		{Path: RouteBlocks, Title: "板块", Icon: iconBlocks},
		{Path: RouteTopics, Title: "新闻热点", Icon: iconTopics},
	}},
	{Title: "选股", Items: []NavItem{
		{Path: RouteMethods, Title: "我的选股方法", Icon: iconMethods},
		{Path: RouteSelection, Title: "信号筛选", Icon: iconSelection},
		{Path: RouteResearch, Title: "AI 研究工作台", Icon: iconResearch},
		{Path: RouteAI, Title: "AI 助手", Icon: iconAI},
	}},
	{Title: "交易", Items: []NavItem{
		{Path: RoutePositions, Title: "持仓卖出", Icon: iconPositions},
		{Path: RouteSim, Title: "模拟炒股", Icon: iconSim},
	}},
	{Title: "系统", Items: []NavItem{
		{Path: RouteUniverse, Title: "证券主数据", Icon: iconUniverse},
		{Path: RouteOps, Title: "质量与验收", Icon: iconOps},
		{Path: RouteSettings, Title: "配置", Icon: iconSettings},
	}},
}

// navItems are the navigation entries in the order they show.
var navItems = func() []NavItem {
	var items []NavItem
	for _, g := range navGroups {
		items = append(items, g.Items...)
	}
	return items
}()

// NavItems returns the sidebar's navigation entries, in the order they show.
// The app's 前往 menu shows the same entries, so that the menu bar and the
// sidebar never drift apart.
func NavItems() []NavItem {
	items := make([]NavItem, len(navItems))
	copy(items, navItems)
	return items
}

// routeTitles are the titles of the routes, as the top bar shows them.
var routeTitles = map[string]string{
	RouteHome:         "首页",
	RouteIndex:        "指数详情",
	RouteToday:        "今日决策",
	RoutePositions:    "持仓卖出",
	RouteMethods:      "我的选股方法",
	RouteMethodDetail: "方法详情",
	RouteSelection:    "信号筛选",
	RouteReview:       "每日复盘",
	RouteWatchlist:    "自选股",
	RoutePools:        "股票池",
	RouteHistory:      "个股浏览历史",
	RouteChartOf:      "K 线与指标",
	RouteMarket:       "市场快照",
	RouteBlocks:       "板块",
	RouteUniverse:     "证券主数据",
	RouteTopics:       "新闻热点",
	RouteResearch:     "AI 研究工作台",
	RouteAI:           "AI 助手",
	RouteAISession:    "AI 助手",
	RouteSim:          "模拟炒股",
	RouteOps:          "质量与验收",
	RouteSettings:     "配置",
	RouteStock:        "个股详情",
}

// routeTitle returns the title of the route at path, with the code of a
// stock or K-line route beside it.
func routeTitle(path string) string {
	switch {
	case path == RouteStock:
		return routeTitles[RouteStock]
	case path == RouteChartOf:
		return routeTitles[RouteChartOf]
	case strings.HasPrefix(path, "/stock/"):
		return routeTitles[RouteStock] + " · " + codeOf(path, "/stock/")
	case strings.HasPrefix(path, "/index/"):
		code := codeOf(path, "/index/")
		if code == "" {
			return routeTitles[RouteIndex]
		}
		return routeTitles[RouteIndex] + " · " + code
	case strings.HasPrefix(path, "/chart/"):
		return routeTitles[RouteChartOf] + " · " + codeOf(path, "/chart/")
	case strings.HasPrefix(path, "/methods/"):
		return routeTitles[RouteMethods] + " · 方法详情"
	case strings.HasPrefix(path, "/research/"):
		code := codeOf(path, "/research/")
		if code == "" {
			return routeTitles[RouteResearch]
		}
		return routeTitles[RouteResearch] + " · " + code
	case strings.HasPrefix(path, "/ai/session/"):
		return routeTitles[RouteAISession]
	}
	if t, ok := routeTitles[path]; ok {
		return t
	}
	return "TongStock"
}

// codeOf returns the code of a path under prefix, "" when there is none.
func codeOf(path, prefix string) string {
	code := strings.TrimPrefix(path, prefix)
	if code == "" || strings.Contains(code, "/") {
		return ""
	}
	return code
}

// navPathFor returns the navigation entry the route at path belongs to, ""
// when it belongs to none. The K-line page of a stock and the detail page of
// a stock are route pages opened from elsewhere, so they keep no entry
// chosen.
func navPathFor(path string) string {
	for _, it := range navItems {
		if it.Path == path {
			return it.Path
		}
	}
	// The market snapshot page is not an entry of the sidebar: it
	// belongs to 质量与验收, which is where the page is entered from.
	if path == RouteMarket {
		return RouteOps
	}
	if strings.HasPrefix(path, "/index/") {
		return RouteHome
	}
	if strings.HasPrefix(path, "/methods/") {
		return RouteMethods
	}
	if strings.HasPrefix(path, "/research/") {
		return RouteResearch
	}
	if strings.HasPrefix(path, "/ai/session/") {
		return RouteAI
	}
	return ""
}

// methodPath returns the route of one method's detail page.
func methodPath(id string) string {
	return "/methods/" + id
}

// MethodPath returns the route of one method's detail page.
func MethodPath(id string) string { return methodPath(id) }

// AISessionPath returns the route of one conversation of the AI 助手.
func AISessionPath(id string) string { return "/ai/session/" + id }

// stockPath returns the route of one stock's detail page.
func stockPath(code string) string {
	return "/stock/" + code
}

// chartPath returns the route of one stock's K-line page.
func chartPath(code string) string {
	return "/chart/" + code
}

// indexPath returns the route of one market index's detail page.
func indexPath(code string) string {
	return "/index/" + code
}
