package desktop

import (
	"context"
	"errors"
	"fmt"
	"os"
	"strings"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/sjzsdu/tongstock/internal/desktop/shell"
	"github.com/sjzsdu/tongstock/pkg/config"
)

// StockExtraService is what the tabs beside 概览 read. It is optional: the
// detail page shows 概览 alone when the service does not offer them.
type StockExtraService interface {
	Finance(code string) (FinanceView, error)
	Xdxr(code string) ([]XdxrRow, error)
	Company(code string) ([]CompanyCategory, error)
	CompanyContent(code, block string) (string, error)
	StockNews(ctx context.Context, code string) (NewsView, error)
	Indicators(ctx context.Context, code, period string) (IndicatorView, error)
	Auction(code string) ([]AuctionRow, error)
	BlocksOfStock(code string) ([]BlockMemberRow, error)
}

type stockOfflineService interface {
	IsOffline() bool
}

func stockIsOffline(svc any) bool {
	if f, ok := svc.(*Facade); ok {
		return f.offline || f.engine == nil || f.engine.Data == nil
	}
	if o, ok := svc.(stockOfflineService); ok {
		return o.IsOffline()
	}
	return false
}

// stockReadError is the one wording of a failed read. Offline says that only
// the local cache is available, so an empty panel is not mistaken for no data.
func stockReadError(name string, err error, offline bool) string {
	if offline {
		return "离线模式：" + name + "无法读取（仅显示本地缓存）；" + err.Error()
	}
	return name + "读取失败：" + err.Error()
}

const (
	tabOverview = iota
	tabFinance
	tabXdxr
	tabCompany
	tabNews
	tabIndicators
	tabAuction
	tabBlocks
)

var stockTabLabels = []string{"概览", "财务", "除权除息", "F10 公司", "资讯", "技术指标", "集合竞价", "板块归属"}

// stockTabSources are the reactive keys of the page-scoped Asyncs. A gate is
// empty until its tab is opened the first time, so a hidden tab never asks
// the service for anything.
type stockTabSources struct {
	code          string
	tab           *ui.Signal[int]
	gates         []*ui.Signal[string]
	periodIndex   *ui.Signal[int]
	companySearch *ui.Signal[string]
	block         *ui.Signal[string]
	newsFilter    *ui.Signal[int]
	selectedNews  *ui.Signal[int]
}

func newStockTabSources(code string) *stockTabSources {
	gates := make([]*ui.Signal[string], len(stockTabLabels))
	for i := range gates {
		gates[i] = ui.NewSignal("")
	}
	return &stockTabSources{
		code: code, tab: ui.NewSignal(0), gates: gates,
		periodIndex: ui.NewSignal(0), companySearch: ui.NewSignal(""),
		block: ui.NewSignal(""), newsFilter: ui.NewSignal(0),
		selectedNews: ui.NewSignal(0),
	}
}

func (s *stockTabSources) gateKey(i int) string {
	if i < 0 || i >= len(s.gates) {
		return ""
	}
	return s.gates[i].Peek()
}

func (s *stockTabSources) gate(i int) string {
	if i < 0 || i >= len(s.gates) {
		return ""
	}
	return s.gates[i].Get()
}

func (s *stockTabSources) arm(i int) {
	if i < 0 || i >= len(s.gates) {
		return
	}
	if s.gates[i].Peek() == "" {
		s.gates[i].Set(s.code)
	}
	// 概览 shows the finance summary as well; it owns the one finance read.
	if i == tabOverview && s.gates[tabFinance].Peek() == "" {
		s.gates[tabFinance].Set(s.code)
	}
}

var indicatorPeriods = []string{"day", "week", "month", "60m", "30m", "15m", "5m"}

var indicatorPeriodLabels = []string{"日K", "周K", "月K", "60分", "30分", "15分", "5分"}

func (s *stockTabSources) period() string {
	i := s.periodIndex.Get()
	if i < 0 || i >= len(indicatorPeriods) {
		return "day"
	}
	return indicatorPeriods[i]
}

func (s *stockTabSources) indicatorKey() string {
	return s.gate(tabIndicators) + "|" + s.period()
}

func (s *stockTabSources) companyKey() string {
	return s.gate(tabCompany) + "|" + s.block.Get()
}

// stockTabData owns every Async of the detail page. Panels only read it;
// they never create their own fetch, so switching tabs reuses the answer.
type stockTabData struct {
	extra      StockExtraService
	offline    bool
	sources    *stockTabSources
	detail     *ui.Async[StockDetail]
	bars       *ui.Async[KlineSeries]
	finance    *ui.Async[FinanceView]
	xdxr       *ui.Async[[]XdxrRow]
	company    *ui.Async[CompanyView]
	news       *ui.Async[NewsView]
	indicators *ui.Async[IndicatorView]
	auction    *ui.Async[[]AuctionRow]
	blocks     *ui.Async[[]BlockMemberRow]

	companyCatalog companyCatalogCache
}

func newStockTabData(extra StockExtraService, sources *stockTabSources, detail *ui.Async[StockDetail], bars *ui.Async[KlineSeries]) *stockTabData {
	d := &stockTabData{
		extra: extra, offline: stockIsOffline(extra), sources: sources,
		detail: detail, bars: bars,
	}
	d.finance = ui.NewAsync(func() string { return sources.gate(tabFinance) },
		func(ctx context.Context, key string) (FinanceView, error) {
			if key == "" || extra == nil {
				return FinanceView{}, nil
			}
			view, err := extra.Finance(key)
			if err != nil {
				return FinanceView{}, errors.New(stockReadError("财务数据", err, d.offline))
			}
			return view, nil
		})
	d.xdxr = ui.NewAsync(func() string { return sources.gate(tabXdxr) },
		func(ctx context.Context, key string) ([]XdxrRow, error) {
			if key == "" || extra == nil {
				return nil, nil
			}
			rows, err := extra.Xdxr(key)
			if err != nil {
				return nil, errors.New(stockReadError("除权除息", err, d.offline))
			}
			return rows, nil
		})
	d.company = ui.NewAsync(sources.companyKey,
		func(ctx context.Context, key string) (CompanyView, error) {
			gate, block, _ := strings.Cut(key, "|")
			if gate == "" || extra == nil {
				return CompanyView{}, nil
			}
			return d.loadCompany(gate, block, extra)
		})
	d.news = ui.NewAsync(func() string { return sources.gate(tabNews) },
		func(ctx context.Context, key string) (NewsView, error) {
			if key == "" || extra == nil {
				return NewsView{}, nil
			}
			view, err := extra.StockNews(ctx, key)
			if err != nil {
				return NewsView{}, errors.New(stockReadError("资讯", err, d.offline))
			}
			return view, nil
		})
	d.indicators = ui.NewAsync(sources.indicatorKey,
		func(ctx context.Context, key string) (IndicatorView, error) {
			gate, period, _ := strings.Cut(key, "|")
			if gate == "" || extra == nil {
				return IndicatorView{}, nil
			}
			view, err := extra.Indicators(ctx, sources.code, period)
			if err != nil {
				return IndicatorView{}, errors.New(stockReadError("技术指标", err, d.offline))
			}
			return view, nil
		})
	d.auction = ui.NewAsync(func() string { return sources.gate(tabAuction) },
		func(ctx context.Context, key string) ([]AuctionRow, error) {
			if key == "" || extra == nil {
				return nil, nil
			}
			rows, err := extra.Auction(key)
			if err != nil {
				return nil, errors.New(stockReadError("集合竞价", err, d.offline))
			}
			return rows, nil
		})
	d.blocks = ui.NewAsync(func() string { return sources.gate(tabBlocks) },
		func(ctx context.Context, key string) ([]BlockMemberRow, error) {
			if key == "" || extra == nil {
				return nil, nil
			}
			rows, err := extra.BlocksOfStock(key)
			if err != nil {
				return nil, errors.New(stockReadError("板块归属", err, d.offline))
			}
			return rows, nil
		})
	return d
}

// refresh reloads only the source of the tab that is showing. The overview
// owns the detail, the chart and the one shared finance read.
func (d *stockTabData) refresh(i int) {
	switch i {
	case tabOverview:
		ui.Refresh(d.detail)
		ui.Refresh(d.bars)
		ui.Refresh(d.finance)
	case tabFinance:
		ui.Refresh(d.finance)
	case tabXdxr:
		ui.Refresh(d.xdxr)
	case tabCompany:
		d.companyCatalog.clear()
		ui.Refresh(d.company)
	case tabNews:
		ui.Refresh(d.news)
	case tabIndicators:
		ui.Refresh(d.indicators)
	case tabAuction:
		ui.Refresh(d.auction)
	case tabBlocks:
		ui.Refresh(d.blocks)
	}
}

// stockDetailTabs renders the tabs of the detail page over the page-scoped
// data. The gate is armed when a tab first becomes current.
func stockDetailTabs(data *stockTabData, actions stockHeaderActions) {
	if data.extra == nil {
		stockOverviewPanel(data, actions)
		return
	}
	ui.Watch(func() int { return data.sources.tab.Get() }, func(i, _ int) {
		data.sources.arm(i)
	})
	ui.Row().Style(style.Of(
		style.Width(style.Fill), style.Align(style.Center), style.Gap(8),
	)).Children(func() {
		ui.Tabs(data.sources.tab, stockTabLabels...)
		ui.Spacer()
		ui.Button("刷新").OnClick(func() { data.refresh(data.sources.tab.Peek()) })
	})
	ui.TabPanels(data.sources.tab,
		func() { stockOverviewPanel(data, actions) },
		func() { stockFinancePanel(data) },
		func() { stockXdxrPanel(data) },
		func() { stockCompanyPanel(data) },
		func() { stockNewsPanel(data) },
		func() { stockIndicatorPanel(data) },
		func() { stockAuctionPanel(data) },
		func() { stockBlocksPanel(data, actions.navigate) },
	)
}

// tabColumn is the content of one tab: full width, the rest of the window
// under the tab strip, with a little air under the strip.
func tabColumn(fn func()) {
	ui.Column().Style(style.Of(
		style.Width(style.Fill),
		style.Grow(1),
		style.MinWidth(0),
		style.MinHeight(0),
		style.PaddingTop(8),
		style.Gap(12),
	)).Children(fn)
}

// miniStat is one compact figure with a fixed value.
func miniStat(label, value string) {
	miniStatDyn(label, func() string { return value })
}

// miniStatDyn follows an Async after its value lands.
func miniStatDyn(label string, value func() string) {
	ui.Column().Style(style.Of(
		style.Grow(1),
		style.MinWidth(120),
		style.Background(shell.Surface),
		style.BorderColor(shell.Border),
		style.BorderWidth(1),
		style.Radius(8),
		style.Padding(8, 12),
		style.Gap(4),
	)).Children(func() {
		ui.Text(label).Style(style.Of(
			style.FontSize(shell.FontLabel),
			style.TextColor(shell.TextMuted),
		))
		ui.Text(value).Style(shellMonoText)
	})
}

func stockNeedsDataNote(d StockDetail) bool {
	reason := strings.TrimSpace(d.Reason)
	if reason == "" {
		return false
	}
	switch d.Freshness {
	case "", "fresh":
		return strings.Contains(reason, "降级") || strings.Contains(reason, "回退") || strings.Contains(reason, "缓存")
	default:
		return true
	}
}

// stockOverviewPanel keeps the quote, the six cells and the small chart.
func stockOverviewPanel(data *stockTabData, actions stockHeaderActions) {
	tabColumn(func() {
		stockQuoteHeader(data.detail, data.sources.code, actions)
		stockSubDataError(data.detail)
		stockQuoteGrid(data.detail)
		stockDailyChart(data.detail, data.bars)
		stockFinanceSummary(data)
		ui.Show(func() bool { return stockNeedsDataNote(data.detail.Get()) }, func() {
			ui.Text(func() string { return "数据说明：" + data.detail.Get().Reason }).Style(shellMutedText)
		})
	})
}

// stockXdxrPanel is 除权除息: a scrolling table with the latest dividend
// highlighted and cumulative figures in the footer.
func stockXdxrPanel(data *stockTabData) {
	type xdxrTotals struct {
		dividend, bonus float64
		lastExDate      string
	}
	summary := func(rows []XdxrRow) xdxrTotals {
		out := xdxrTotals{}
		for _, row := range rows {
			out.dividend += row.FenHong
			out.bonus += row.SongZhuanGu
			if row.FenHong > 0 && row.Date > out.lastExDate {
				out.lastExDate = row.Date
			}
		}
		return out
	}
	latest := func(rows []XdxrRow) XdxrRow {
		var best XdxrRow
		for _, row := range rows {
			if row.FenHong > 0 && row.Date >= best.Date {
				best = row
			}
		}
		return best
	}
	tabColumn(func() {
		ui.Errored(func(err error, reset func()) {
			ui.Text(err.Error()).Style(shellErrorText)
			ui.Button("重试").OnClick(reset)
		}, func() {
			ui.Loading(func() { ui.Text("正在读取除权除息…").Style(shellMutedText) }, func() {
				ui.Text(func() string {
					return fmt.Sprintf("共 %d 条除权除息记录 · 最近分红 %s",
						len(data.xdxr.Get()), orDash(latest(data.xdxr.Get()).Date))
				}).Style(shellMutedText)
				ui.Show(func() bool { return len(data.xdxr.Get()) > 0 }, func() {
					ui.Column().Style(style.Of(style.Width(style.Fill), style.Grow(1), style.MinHeight(0), shellCardStyle)).Children(func() {
						ui.Row().Style(style.Of(style.Width(style.Fill), style.Gap(10), style.Padding(0, 8))).Children(func() {
							for _, label := range []string{"日期", "类型", "分红(元/股)", "送转(股/10股)", "配股(股/10股)", "配股价(元)"} {
								ui.Text(label).Style(style.Of(
									style.Width(130), style.FontSize(shell.FontLabel),
									style.FontWeight(style.Bold), style.TextColor(shell.TextMuted),
								))
							}
						})
						ui.ScrollView().Style(style.Of(style.Width(style.Fill), style.Grow(1))).Children(func() {
							mark := latest(data.xdxr.Get())
							ui.For(func() []XdxrRow { return data.xdxr.Get() },
								func(row XdxrRow) string { return row.Date + "/" + row.Category },
								func(row XdxrRow) {
									bg := style.Transparent
									if row.Date == mark.Date && row.Category == mark.Category && row.FenHong > 0 {
										bg = style.Palette.SurfaceHover
									}
									ui.Row().Style(style.Of(
										style.Width(style.Fill), style.Gap(10), style.Padding(4, 8), style.Background(bg),
									)).Children(func() {
										for _, cell := range []string{
											row.Date, row.Category,
											fmt.Sprintf("%.4f", row.FenHong),
											fmt.Sprintf("%.2f", row.SongZhuanGu),
											fmt.Sprintf("%.2f", row.PeiGu),
											fmt.Sprintf("%.2f", row.PeiGuJia),
										} {
											ui.Text(cell).Style(style.Of(style.Width(130), style.FontSize(shell.FontBody), style.TextColor(shell.Text), style.Font(monoFont)))
										}
									})
								})
						})
					})
				})
				ui.Show(func() bool { return len(data.xdxr.Get()) == 0 }, func() { noteCard("没有除权除息记录。") })
				ui.Row().Style(style.Of(style.Width(style.Fill), style.Gap(10))).Children(func() {
					miniStatDyn("累计分红", func() string {
						return fmt.Sprintf("%.4f 元/股", summary(data.xdxr.Get()).dividend)
					})
					miniStatDyn("累计送转", func() string {
						return fmt.Sprintf("%.2f 股/10股", summary(data.xdxr.Get()).bonus)
					})
					miniStatDyn("最近除权日", func() string {
						return orDash(summary(data.xdxr.Get()).lastExDate)
					})
				})
			})
		})
	})
}

// stockNewsPanel is 资讯: a filter, a scrolling list and a detail pane. A
// wide window shows them side by side, a narrow one stacks them.
func stockNewsPanel(data *stockTabData) {
	filter := func() bool { return data.sources.newsFilter.Get() == 1 }
	rowsOf := func() []NewsRow { return filteredNews(data.news.Get().Rows, filter()) }
	tabColumn(func() {
		ui.Errored(func(err error, reset func()) {
			ui.Text(err.Error()).Style(shellErrorText)
			ui.Button("重试").OnClick(reset)
		}, func() {
			ui.Loading(func() { ui.Text("正在读取资讯…").Style(shellMutedText) }, func() {
				ui.Row().Style(style.Of(style.Width(style.Fill), style.Align(style.Center), style.Gap(10))).Children(func() {
					ui.Text(func() string {
						v := data.news.Get()
						line := fmt.Sprintf("共 %d 条 · 状态 %s", len(rowsOf()), orDash(v.Status))
						if v.Message != "" {
							line += " · " + v.Message
						}
						if v.WeakCount > 0 {
							line += fmt.Sprintf(" · 另有 %d 条名称提及未纳入", v.WeakCount)
						}
						return line
					}).Style(shellMutedText)
					ui.Spacer()
					ui.Segmented(data.sources.newsFilter, "全部", "仅强关联")
				})
				ui.Show(func() bool { return newsUsesVerticalLayout(windowWidth()) }, func() {
					ui.Column().Style(style.Of(style.Width(style.Fill), style.Grow(1), style.MinHeight(0), style.Gap(10))).Children(func() {
						newsListCard(data, rowsOf)
						newsDetailCard(data, rowsOf)
					})
				})
				ui.Show(func() bool { return !newsUsesVerticalLayout(windowWidth()) }, func() {
					ui.Row().Style(style.Of(style.Width(style.Fill), style.Grow(1), style.MinHeight(0), style.Gap(10))).Children(func() {
						newsListCard(data, rowsOf)
						newsDetailCard(data, rowsOf)
					})
				})
			})
		})
	})
}

func newsUsesVerticalLayout(width float32) bool {
	return width < shell.NarrowWidth
}

func newsIsStrong(row NewsRow) bool {
	switch row.Match {
	case "原生", "代码命中":
		return true
	default:
		return false
	}
}

func filteredNews(rows []NewsRow, strongOnly bool) []NewsRow {
	if !strongOnly {
		return rows
	}
	out := make([]NewsRow, 0, len(rows))
	for _, row := range rows {
		if newsIsStrong(row) {
			out = append(out, row)
		}
	}
	return out
}

func newsListCard(data *stockTabData, rows func() []NewsRow) {
	ui.Column().Style(style.Of(style.Width(style.Fill), style.Grow(1), style.MinWidth(0), style.MinHeight(0), shellCardStyle)).Children(func() {
		ui.Text("资讯列表").Style(shellSectionTitle)
		ui.ScrollView().Style(style.Of(style.Width(style.Fill), style.Grow(1))).Children(func() {
			ui.For(rows, func(row NewsRow) string { return row.Time + "/" + row.Title }, func(row NewsRow) {
				idx := indexOfNews(rows(), row)
				ui.Column().Style(style.Of(
					style.Width(style.Fill), style.Padding(6, 8), style.Gap(2), style.Radius(6),
					style.Cursor(style.CursorPointer),
					style.Background(func() style.Color {
						if newsSelected(rows(), data.sources.selectedNews.Get()) == idx {
							return style.Palette.SurfaceHover
						}
						return style.Transparent
					}),
				)).OnClick(func() { data.sources.selectedNews.Set(idx) }).Children(func() {
					ui.Text(row.Title).Style(style.Of(
						style.FontSize(shell.FontBody), style.FontWeight(style.Bold), style.TextColor(shell.Text),
					))
					ui.Text(fmt.Sprintf("%s · %s · %s · 关联 %s", row.Time, row.Source, row.Type, orDash(row.Match))).Style(shellMutedText)
				})
			})
		})
		ui.Show(func() bool { return len(rows()) == 0 }, func() { noteCard("这个过滤条件下没有资讯。") })
	})
}

func newsSelected(rows []NewsRow, idx int) int {
	if len(rows) == 0 {
		return -1
	}
	if idx < 0 || idx >= len(rows) {
		return 0
	}
	return idx
}

func newsDetailCard(data *stockTabData, rows func() []NewsRow) {
	ui.Column().Style(style.Of(style.Width(style.Fill), style.Grow(1), style.MinWidth(0), style.MinHeight(0), shellCardStyle)).Children(func() {
		ui.Text(func() string {
			selected := newsSelected(rows(), data.sources.selectedNews.Get())
			if selected < 0 {
				return "资讯详情"
			}
			return rows()[selected].Title
		}).Style(shellSectionTitle)
		ui.Text(func() string {
			selected := newsSelected(rows(), data.sources.selectedNews.Get())
			if selected < 0 {
				return "选择一条资讯查看摘要和原文。"
			}
			row := rows()[selected]
			return fmt.Sprintf("来源 %s · 时间 %s · 关联 %s", orDash(row.Source), orDash(row.Time), orDash(row.Match))
		}).Style(shellMutedText)
		ui.ScrollView().Style(style.Of(style.Width(style.Fill), style.Grow(1))).Children(func() {
			ui.Text(func() string {
				selected := newsSelected(rows(), data.sources.selectedNews.Get())
				if selected < 0 {
					return ""
				}
				summary := strings.TrimSpace(rows()[selected].Summary)
				if summary == "" {
					return "（这条资讯没有摘要，请打开原文。）"
				}
				return summary
			}).Style(shellBodyText)
		})
		ui.Show(func() bool {
			selected := newsSelected(rows(), data.sources.selectedNews.Get())
			return selected >= 0 && strings.TrimSpace(rows()[selected].URL) != ""
		}, func() {
			ui.Button("打开原文").OnClick(func() {
				selected := newsSelected(rows(), data.sources.selectedNews.Get())
				if selected >= 0 {
					_ = mygo.Shell.OpenExternal(rows()[selected].URL)
				}
			})
		})
	})
}

// indexOfNews finds a row's place in the list, -1 when it is not there.
func indexOfNews(rows []NewsRow, row NewsRow) int {
	for i := range rows {
		if rows[i].Time == row.Time && rows[i].Title == row.Title {
			return i
		}
	}
	return -1
}

const indicatorConfigLabel = "~/.tongstock/indicator.yaml"

func indicatorParamSource() string {
	if _, err := os.Stat(config.IndicatorConfigPath()); err == nil {
		return indicatorConfigLabel
	}
	return "默认值（未找到 " + indicatorConfigLabel + "）"
}

// stockIndicatorPanel is 技术指标: period chips, StatTiles, signal badges
// and the scrolling detail table.
func stockIndicatorPanel(data *stockTabData) {
	tabColumn(func() {
		ui.Segmented(data.sources.periodIndex, indicatorPeriodLabels...)
		ui.Errored(func(err error, reset func()) {
			ui.Text(err.Error()).Style(shellErrorText)
			ui.Button("重试").OnClick(reset)
		}, func() {
			ui.Loading(func() { ui.Text("正在计算技术指标…").Style(shellMutedText) }, func() {
				ui.Text(func() string {
					v := data.indicators.Get()
					return fmt.Sprintf("数据日期 %s · %d 个交易日", orDash(v.DataDate), len(v.Rows))
				}).Style(shellMutedText)
				ui.Dynamic(func() {
					v := data.indicators.Get()
					ui.Row().Style(style.Of(style.Width(style.Fill), style.Gap(8), style.Wrap(true))).Children(func() {
						for _, stat := range latestIndicatorStats(v) {
							StatTile(stat.label, stat.value, nil)
						}
					})
				})
				ui.Dynamic(func() {
					signals := signalList(data.indicators.Get())
					ui.Show(func() bool { return len(signals) > 0 }, func() {
						ui.Column().Style(shellCardStyle).Children(func() {
							ui.Text("最近信号").Style(shellSectionTitle)
							ui.Row().Style(style.Of(style.Width(style.Fill), style.Gap(6), style.Wrap(true))).Children(func() {
								for _, sig := range signals {
									ui.Badge(sig).Style(style.Of(style.FontSize(shell.FontLabel), style.TextColor(shell.Text)))
								}
							})
						})
					})
				})
				ui.Text("参数来源：" + indicatorParamSource()).Style(shellMutedText)
				pageTableFill(
					[]PageColumn{
						{"date", "日期"}, {"close", "收盘"}, {"ma5", "MA5"}, {"ma10", "MA10"},
						{"ma20", "MA20"}, {"ma60", "MA60"}, {"dif", "DIF"}, {"dea", "DEA"},
						{"macd", "MACD"}, {"k", "K"}, {"d", "D"}, {"j", "J"}, {"rsi6", "RSI6"},
					},
					func() []PageRow { return indicatorPageRows(data.indicators.Get()) }, "", nil)
			})
		})
	})
}

func indicatorPageRows(v IndicatorView) []PageRow {
	out := make([]PageRow, 0, len(v.Rows))
	for _, row := range v.Rows {
		out = append(out, pageRow(map[string]string{
			"date": row.Date, "close": fmt.Sprintf("%.2f", row.Close),
			"ma5": fmt.Sprintf("%.2f", row.MA5), "ma10": fmt.Sprintf("%.2f", row.MA10),
			"ma20": fmt.Sprintf("%.2f", row.MA20), "ma60": fmt.Sprintf("%.2f", row.MA60),
			"dif": fmt.Sprintf("%.3f", row.DIF), "dea": fmt.Sprintf("%.3f", row.DEA),
			"macd": fmt.Sprintf("%.3f", row.MACD), "k": fmt.Sprintf("%.1f", row.K),
			"d": fmt.Sprintf("%.1f", row.D), "j": fmt.Sprintf("%.1f", row.J),
			"rsi6": fmt.Sprintf("%.1f", row.RSI6),
		}))
	}
	return out
}

// latestIndicatorStats are the figures of the newest bar.
func latestIndicatorStats(v IndicatorView) []financeStat {
	if len(v.Rows) == 0 {
		return nil
	}
	last := v.Rows[len(v.Rows)-1]
	return []financeStat{
		{"收盘", fmt.Sprintf("%.2f", last.Close)},
		{"MA5", fmt.Sprintf("%.2f", last.MA5)},
		{"MA10", fmt.Sprintf("%.2f", last.MA10)},
		{"MA20", fmt.Sprintf("%.2f", last.MA20)},
		{"MA60", fmt.Sprintf("%.2f", last.MA60)},
		{"DIF", fmt.Sprintf("%.3f", last.DIF)},
		{"DEA", fmt.Sprintf("%.3f", last.DEA)},
		{"MACD", fmt.Sprintf("%.3f", last.MACD)},
		{"K", fmt.Sprintf("%.1f", last.K)},
		{"D", fmt.Sprintf("%.1f", last.D)},
		{"J", fmt.Sprintf("%.1f", last.J)},
		{"RSI6", fmt.Sprintf("%.1f", last.RSI6)},
	}
}

func signalList(v IndicatorView) []string {
	var parts []string
	for i := len(v.Rows) - 1; i >= 0 && len(parts) < 6; i-- {
		if strings.TrimSpace(v.Rows[i].Signals) == "" {
			continue
		}
		parts = append(parts, v.Rows[i].Date+" "+v.Rows[i].Signals)
	}
	return parts
}

func latestSignals(v IndicatorView) string {
	return strings.Join(signalList(v), "；")
}

type auctionSummary struct {
	price, bias      string
	match, unmatched int64
}

func summarizeAuction(rows []AuctionRow) auctionSummary {
	out := auctionSummary{price: "0.000", bias: "均衡"}
	var buy, sell int64
	for _, row := range rows {
		out.price = fmt.Sprintf("%.3f", row.Price)
		out.match += row.Match
		out.unmatched += row.Unmatched
		switch row.Side {
		case "买":
			buy += row.Match + row.Unmatched
		case "卖":
			sell += row.Match + row.Unmatched
		}
	}
	switch {
	case buy > sell:
		out.bias = "偏买"
	case sell > buy:
		out.bias = "偏卖"
	}
	return out
}

// stockAuctionPanel is 集合竞价: the summary above, the prints below, with
// price and direction in 涨红跌绿.
func stockAuctionPanel(data *stockTabData) {
	tabColumn(func() {
		ui.Errored(func(err error, reset func()) {
			ui.Text(err.Error()).Style(shellErrorText)
			ui.Button("重试").OnClick(reset)
		}, func() {
			ui.Loading(func() { ui.Text("正在读取集合竞价…").Style(shellMutedText) }, func() {
				ui.Row().Style(style.Of(style.Width(style.Fill), style.Gap(8), style.Wrap(true))).Children(func() {
					miniStatDyn("开盘参考价", func() string { return summarizeAuction(data.auction.Get()).price })
					miniStatDyn("匹配量", func() string {
						return fmt.Sprintf("%d", summarizeAuction(data.auction.Get()).match)
					})
					miniStatDyn("未匹配量", func() string {
						return fmt.Sprintf("%d", summarizeAuction(data.auction.Get()).unmatched)
					})
					miniStatDyn("买卖方向偏向", func() string { return summarizeAuction(data.auction.Get()).bias })
				})
				ui.Show(func() bool { return len(data.auction.Get()) > 0 }, func() {
					ui.Column().Style(style.Of(style.Width(style.Fill), style.Grow(1), style.MinHeight(0), shellCardStyle)).Children(func() {
						auctionHeader()
						ui.ScrollView().Style(style.Of(style.Width(style.Fill), style.Grow(1))).Children(func() {
							lastClose := data.detail.Get().LastClose
							ui.For(func() []AuctionRow { return data.auction.Get() },
								func(row AuctionRow) string {
									return fmt.Sprintf("%s/%.3f/%s", row.Time, row.Price, row.Side)
								},
								func(row AuctionRow) { auctionRow(row, lastClose) })
						})
					})
				})
				ui.Show(func() bool { return len(data.auction.Get()) == 0 }, func() { noteCard("没有集合竞价记录。") })
			})
		})
	})
}

func auctionHeader() {
	ui.Row().Style(style.Of(style.Width(style.Fill), style.Gap(12), style.Padding(0, 8))).Children(func() {
		for _, label := range []string{"时间", "价格", "匹配量", "未匹配量", "方向"} {
			ui.Text(label).Style(style.Of(
				style.Width(120), style.FontSize(shell.FontLabel),
				style.FontWeight(style.Bold), style.TextColor(shell.TextMuted),
			))
		}
	})
}

func auctionRow(row AuctionRow, lastClose float64) {
	sideColor := shell.PriceUp
	if row.Side == "卖" {
		sideColor = shell.PriceDown
	}
	priceColor := shell.PriceFlat
	switch {
	case row.Price > lastClose:
		priceColor = shell.PriceUp
	case row.Price < lastClose:
		priceColor = shell.PriceDown
	}
	ui.Row().Style(style.Of(style.Width(style.Fill), style.Gap(12), style.Padding(4, 8))).Children(func() {
		ui.Text(row.Time).Style(style.Of(style.Width(120), style.FontSize(shell.FontBody), style.TextColor(shell.Text), style.Font(monoFont)))
		ui.Text(fmt.Sprintf("%.3f", row.Price)).Style(style.Of(style.Width(120), style.FontSize(shell.FontBody), style.TextColor(priceColor), style.Font(monoFont)))
		ui.Text(fmt.Sprintf("%d", row.Match)).Style(style.Of(style.Width(120), style.FontSize(shell.FontBody), style.TextColor(shell.Text), style.Font(monoFont)))
		ui.Text(fmt.Sprintf("%d", row.Unmatched)).Style(style.Of(style.Width(120), style.FontSize(shell.FontBody), style.TextColor(shell.Text), style.Font(monoFont)))
		ui.Text(row.Side).Style(style.Of(style.Width(120), style.FontSize(shell.FontBody), style.FontWeight(style.Bold), style.TextColor(sideColor)))
	})
}

// stockBlocksPanel is 板块归属: block chips and the membership table.
func stockBlocksPanel(data *stockTabData, navigate func(string)) {
	tabColumn(func() {
		ui.Errored(func(err error, reset func()) {
			ui.Text(err.Error()).Style(shellErrorText)
			ui.Button("重试").OnClick(reset)
		}, func() {
			ui.Loading(func() { ui.Text("正在读取板块归属…").Style(shellMutedText) }, func() {
				ui.Text(func() string {
					return fmt.Sprintf("共 %d 个板块", len(data.blocks.Get()))
				}).Style(shellMutedText)
				ui.Show(func() bool { return len(data.blocks.Get()) > 0 }, func() {
					ui.Row().Style(style.Of(style.Width(style.Fill), style.Gap(6), style.Wrap(true))).Children(func() {
						ui.For(func() []BlockMemberRow { return data.blocks.Get() },
							func(row BlockMemberRow) string { return row.Block },
							func(row BlockMemberRow) {
								ui.Badge(row.Block).Style(style.Of(
									style.FontSize(shell.FontLabel), style.TextColor(shell.Text),
								))
							})
					})
				})
				pageTableFill(
					[]PageColumn{{"block", "板块"}, {"code", "代码"}, {"name", "名称"}},
					func() []PageRow {
						out := make([]PageRow, 0, len(data.blocks.Get()))
						for _, row := range data.blocks.Get() {
							out = append(out, pageRow(map[string]string{
								"block": row.Block, "code": row.Code, "name": row.Name,
							}))
						}
						return out
					}, "", navigate)
				ui.Show(func() bool { return len(data.blocks.Get()) == 0 }, func() {
					noteCard("该股票不在任何板块文件中；离线时请联网后刷新。")
				})
			})
		})
	})
}
