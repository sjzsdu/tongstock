package desktop

import (
	"context"
	"errors"
	"fmt"
	"os"
	"slices"
	"strconv"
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
	CompanyContent(code, block string) (CompanyContentView, error)
	StockNews(ctx context.Context, code string) (NewsView, error)
	Indicators(ctx context.Context, code, period string) (IndicatorView, error)
	Auction(code string) ([]AuctionRow, error)
	Minute(code string) (MinuteView, error)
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
	tabMinute
	tabBlocks
	tabProjection
	tabFourier
	tabValue
)

var stockTabLabels = []string{"概览", "财务", "除权除息", "F10 公司", "资讯", "技术指标", "集合竞价", "分时", "板块归属", "趋势外推", "周期分析", "价值分析"}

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
	// indicatorSub picks the oscillator under the prices, indicatorView
	// whether the tab shows the chart or the table.
	indicatorSub  *ui.Signal[int]
	indicatorView *ui.Signal[int]
	// projectionWindow is the window of bars the trend line of the
	// projection is fitted over, projectionHorizon how far it reaches.
	projectionWindow  *ui.Signal[int]
	projectionHorizon *ui.Signal[int]
	// projectionShowMAExtrap draws the MA5/10/20 lines carried into the
	// future by their current slope, as dashed lines of their colour.
	projectionShowMAExtrap *ui.Signal[bool]
	// projectionShowMAIntersections marks where two carried MA lines
	// meet in the future, with a conditional name.
	projectionShowMAIntersections *ui.Signal[bool]
	// projectionShowFuture5 marks the price the trend line says for the
	// next five trading days.
	projectionShowFuture5 *ui.Signal[bool]
	// fourierComponents picks how many sinusoidal components the 周期分析
	// tab keeps in its reconstruction.
	fourierComponents *ui.Signal[int]
	// fourierWindow picks how many bars the 周期分析 looks at: the last
	// year, two, three, or the whole history. A window that is too long
	// mixes market regimes that no single cycle describes.
	fourierWindow *ui.Signal[int]
	// fourierShowParts draws each kept component as a curve of its own,
	// so that the reader sees the pieces add up to the reconstruction.
	fourierShowParts *ui.Signal[bool]
	// companyScroll keeps where every F10 column was left: each column
	// scrolls on its own, so one column does not move the other.
	companyScroll companyScrollStates
	// companyBeauty keeps the AI beautification of every F10 column: one
	// column does not disturb another.
	companyBeauty companyBeautyStates
	// companyView keeps which face every F10 column is showing: the column
	// itself or its beautified face, each column a face of its own.
	companyView companyViewModes
	// companyFullscreen shows the F10 column alone, filling the page.
	companyFullscreen *ui.Signal[bool]
	// headerCollapsed hides the tags and the six cells of the basic
	// information, so that the tab under it takes the room.
	headerCollapsed *ui.Signal[bool]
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
		indicatorSub: ui.NewSignal(indicatorSubMACD), indicatorView: ui.NewSignal(indicatorViewChart),
		projectionWindow: ui.NewSignal(1), projectionHorizon: ui.NewSignal(1),
		projectionShowMAExtrap:        ui.NewSignal(true),
		projectionShowMAIntersections: ui.NewSignal(true),
		projectionShowFuture5:         ui.NewSignal(true),
		fourierComponents:             ui.NewSignal(1),
		fourierWindow:                 ui.NewSignal(0),
		fourierShowParts:              ui.NewSignal(true),
		companyFullscreen:             ui.NewSignal(false),
		headerCollapsed:               ui.NewSignal(false),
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
	// 价值分析 reads the finance snapshot and the dividend history, so arm
	// both when the tab is first opened.
	if i == tabValue {
		if s.gates[tabFinance].Peek() == "" {
			s.gates[tabFinance].Set(s.code)
		}
		if s.gates[tabXdxr].Peek() == "" {
			s.gates[tabXdxr].Set(s.code)
		}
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
	beautifier F10BeautifyService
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
	minute     *ui.Async[MinuteView]
	blocks     *ui.Async[[]BlockMemberRow]
	fourier    *ui.Async[FourierView]

	// aiReads keeps the AI reading of every tab: each tab keeps its
	// own, so that reading one does not disturb another.
	aiReads aiReadStates
	// interpreter is what the tabs ask for a reading. It is nil when
	// the app has no model: the tabs then show no button at all.
	interpreter AIInterpretService
	// navigate goes to another page of the app: a reading offers to open
	// its own conversation in the AI 助手.
	navigate func(string)

	companyCatalog companyCatalogCache
	// projectionAccuracy keeps the answer of the walk-forward check of the
	// projection, so that a repaint does not walk the history again.
	projectionAccuracy projectionAccuracyCache
}

func newStockTabData(extra StockExtraService, beautifier F10BeautifyService, sources *stockTabSources, detail *ui.Async[StockDetail], bars *ui.Async[KlineSeries]) *stockTabData {
	d := &stockTabData{
		extra: extra, beautifier: beautifier, offline: stockIsOffline(extra), sources: sources,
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
	d.minute = ui.NewAsync(func() string { return sources.gate(tabMinute) },
		func(ctx context.Context, key string) (MinuteView, error) {
			if key == "" || extra == nil {
				return MinuteView{}, nil
			}
			view, err := extra.Minute(key)
			if err != nil {
				return MinuteView{}, errors.New(stockReadError("分时", err, d.offline))
			}
			return view, nil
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
	d.fourier = ui.NewAsync(func() string {
		return sources.gate(tabFourier) + "|" +
			strconv.Itoa(sources.fourierComponents.Get()) + "|" +
			strconv.Itoa(sources.fourierWindow.Get()) + "|" +
			strconv.Itoa(len(d.bars.Peek().Points))
	}, func(ctx context.Context, key string) (FourierView, error) {
		parts := strings.Split(key, "|")
		gate := ""
		if len(parts) > 0 {
			gate = parts[0]
		}
		if gate == "" {
			return FourierView{}, nil
		}
		idx := 1
		if len(parts) > 1 {
			if v, err := strconv.Atoi(parts[1]); err == nil {
				idx = v
			}
		}
		k := 5
		if idx >= 0 && idx < len(fourierComponentCounts) {
			k = fourierComponentCounts[idx]
		}
		window := 0
		if len(parts) > 2 {
			if v, err := strconv.Atoi(parts[2]); err == nil {
				window = v
			}
		}
		series := d.bars.Peek()
		points := series.Points
		windowLabel := "全部"
		if window >= 0 && window < len(fourierWindowBars) {
			windowLabel = fourierWindowLabels[window]
			bars := fourierWindowBars[window]
			if bars > 0 && len(points) > bars {
				points = points[len(points)-bars:]
			}
		}
		view := computeFourier(points, k)
		view.Window = windowLabel
		// A cycle is worth acting on only if a longer window finds it too:
		// check the kept components against the next longer window.
		if refIdx := fourierReferenceWindow(window); refIdx >= 0 {
			refPoints := series.Points
			if bars := fourierWindowBars[refIdx]; bars > 0 && len(refPoints) > bars {
				refPoints = refPoints[len(refPoints)-bars:]
			}
			if len(refPoints) > len(points) {
				ref := computeFourier(refPoints, k)
				view.MarkConsistency(ref, fourierWindowLabels[refIdx])
			}
		}
		return view, nil
	})
	return d
}

// stockDetailTabs renders the basic information of the stock and the tabs
// of the detail page over the page-scoped data. The gate is armed when a
// tab first becomes current.
func stockDetailTabs(data *stockTabData, actions stockHeaderActions) {
	// A fullscreen F10 column takes the whole page: the quote and the
	// tabs go away until the reader leaves it.
	ui.Show(func() bool { return data.sources.companyFullscreen.Get() }, func() {
		stockCompanyFullscreen(data)
	})
	ui.Show(func() bool { return !data.sources.companyFullscreen.Get() }, func() {
		stockDetailBody(data, actions)
	})
}

// stockDetailBody is the detail page without the fullscreen F10 column:
// the basic information, the tab strip and the panel of the tab.
func stockDetailBody(data *stockTabData, actions stockHeaderActions) {
	// The basic information stands above the tabs: it is what the reader
	// keeps in view while the tab below changes.
	stockBasicInfo(data, actions)
	if data.extra == nil {
		stockOverviewPanel(data)
		return
	}
	ui.Watch(func() int { return data.sources.tab.Get() }, func(i, _ int) {
		data.sources.arm(i)
	})
	ui.Row().Style(style.Of(
		style.Width(style.Fill), style.Align(style.Center), style.Gap(8),
	)).Children(func() {
		ui.Tabs(data.sources.tab, stockTabLabels...)
	})
	stockTabPanels(data, actions)
}

// stockTabPanels is the panel of the tab that is showing.
func stockTabPanels(data *stockTabData, actions stockHeaderActions) {
	ui.TabPanels(data.sources.tab,
		func() { stockOverviewPanel(data) },
		func() { stockFinancePanel(data) },
		func() { stockXdxrPanel(data) },
		func() { stockCompanyPanel(data) },
		func() { stockNewsPanel(data) },
		func() { stockIndicatorPanel(data) },
		func() { stockAuctionPanel(data) },
		func() { stockMinutePanel(data) },
		func() { stockBlocksPanel(data, actions.navigate) },
		func() { stockProjectionPanel(data) },
		func() { stockFourierPanel(data) },
		func() { stockValuePanel(data) },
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
	miniStatColored(label, value, shell.Text)
}

// miniStatColored is miniStat with a value color, for a risk figure.
func miniStatColored(label string, value func() string, color style.Color) {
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
		ui.Text(value).Style(style.Of(shellMonoText, style.TextColor(color)))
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

// stockOverviewPanel keeps the small chart, the finance summary and the
// note about the data. The quote itself stands above the tabs, in the basic
// information of the stock. What is left of the panel scrolls, so the
// summary stays reachable in a window too short for all of it.
func stockOverviewPanel(data *stockTabData) {
	tabColumn(func() {
		ui.ScrollView().Style(style.Of(
			style.Width(style.Fill), style.Grow(1), style.MinHeight(0),
		)).Children(func() {
			ui.Column().Style(style.Of(style.Width(style.Fill), style.Gap(12))).Children(func() {
				stockDailyChart(data.detail, data.bars)
				aiInterpretButton(data.interpreter, aiReadRequest{
					Tab:      "概览",
					Label:    "解读这只股票",
					Title:    func() string { return aiReadSessionTitle(data.sources.code, "概览") },
					Navigate: data.navigate,
					Subject:  func() string { return overviewSubject(data.detail.Get()) },
					Instruction: func() string {
						return "这只股票当前是什么状态？用户最该注意什么？"
					},
				}, &data.aiReads)
				stockFinanceSummary(data)
				ui.Show(func() bool { return stockNeedsDataNote(data.detail.Get()) }, func() {
					ui.Text(func() string { return "数据说明：" + data.detail.Get().Reason }).Style(shellMutedText)
				})
			})
		})
	})
}

// xdxrTotals is what the 除权除息 tab says about the whole history.
type xdxrTotals struct {
	dividend, bonus float64
	count           int
	lastExDate      string
}

func summarizeXdxr(rows []XdxrRow) xdxrTotals {
	out := xdxrTotals{count: len(rows)}
	for _, row := range rows {
		out.dividend += row.FenHong
		out.bonus += row.SongZhuanGu
		if row.FenHong > 0 && row.Date > out.lastExDate {
			out.lastExDate = row.Date
		}
	}
	return out
}

// latestXdxr is the newest record that paid a dividend.
func latestXdxr(rows []XdxrRow) XdxrRow {
	var best XdxrRow
	for _, row := range rows {
		if row.FenHong > 0 && row.Date >= best.Date {
			best = row
		}
	}
	return best
}

// xdxrColumns are the columns of the table: the header, the width and the
// cell of one record.
type xdxrColumn struct {
	header string
	width  float32
	cell   func(row XdxrRow) string
}

func xdxrColumns() []xdxrColumn {
	num := func(v float64, zeros int, empty bool) string {
		if empty && v == 0 {
			return "—"
		}
		return fmt.Sprintf("%.*f", zeros, v)
	}
	return []xdxrColumn{
		{"除权日", 120, func(row XdxrRow) string { return row.Date }},
		{"类型", 130, func(row XdxrRow) string { return orDash(row.Category) }},
		{"分红(元/股)", 130, func(row XdxrRow) string { return num(row.FenHong, 4, true) }},
		{"送转(股/10股)", 140, func(row XdxrRow) string { return num(row.SongZhuanGu, 2, true) }},
		{"配股(股/10股)", 140, func(row XdxrRow) string { return num(row.PeiGu, 2, true) }},
		{"配股价(元)", 120, func(row XdxrRow) string { return num(row.PeiGuJia, 2, true) }},
	}
}

// stockXdxrPanel is 除权除息: the newest dividend as the headline, the
// history as a table with the newest record marked, and the whole history
// summed up under it.
func stockXdxrPanel(data *stockTabData) {
	totals := func() xdxrTotals { return summarizeXdxr(data.xdxr.Get()) }
	hero := func() []financeHeroItem {
		rows := data.xdxr.Get()
		if len(rows) == 0 {
			return nil
		}
		last := latestXdxr(rows)
		latestNote := "尚无分红记录"
		latestValue := "—"
		if last.Date != "" {
			latestValue = fmt.Sprintf("%.4f 元/股", last.FenHong)
			latestNote = "除权日 " + last.Date + " · " + orDash(last.Category)
		}
		return []financeHeroItem{
			{label: "最近一次分红", value: latestValue, note: latestNote},
			{label: "累计分红", value: fmt.Sprintf("%.4f 元/股", totals().dividend), note: "含全部送配记录"},
			{label: "累计送转", value: fmt.Sprintf("%.2f 股/10股", totals().bonus), note: "送股与转增合计"},
			{label: "最近除权日", value: orDash(totals().lastExDate), note: fmt.Sprintf("共 %d 条记录", len(rows))},
		}
	}
	tabColumn(func() {
		ui.Row().Style(style.Of(style.Width(style.Fill), style.Align(style.Center), style.Gap(8))).Children(func() {
			ui.Text("除权除息").Style(shellSectionTitle)
			ui.Spacer()
			ui.Text(func() string {
				return fmt.Sprintf("共 %d 条记录 · 最近除权日 %s", totals().count, orDash(totals().lastExDate))
			}).Style(shellMutedText)
		})
		ui.Errored(func(err error, reset func()) {
			ErrorState(err, reset)
		}, func() {
			ui.Loading(func() { LoadingRows(3) }, func() {
				ui.Dynamic(func() {
					ui.Show(func() bool { return len(data.xdxr.Get()) > 0 }, func() {
						ui.Column().Style(style.Of(style.Width(style.Fill), style.Grow(1), style.MinHeight(0), style.Gap(shell.Space12))).Children(func() {
							financeHero(hero())
							ui.Column().Style(style.Of(style.Width(style.Fill), style.Grow(1), style.MinHeight(0), shellCardStyle)).Children(func() {
								ui.Text("分红送配历史").Style(shellSectionTitle)
								// The header scrolls with the rows, so the columns
								// keep their line in a narrow window.
								ui.ScrollView().Style(style.Of(style.Width(style.Fill), style.Grow(1))).Children(func() {
									columns := xdxrColumns()
									ui.Row().Style(style.Of(style.Width(style.Fill), style.Gap(10), style.Padding(0, 8))).Children(func() {
										for _, col := range columns {
											ui.Text(col.header).Style(style.Of(
												style.Width(col.width), style.FontSize(shell.FontLabel),
												style.FontWeight(style.Bold), style.TextColor(shell.TextMuted),
											))
										}
									})
									ui.For(func() []XdxrRow { return data.xdxr.Get() },
										func(row XdxrRow) string { return row.Date + "/" + row.Category },
										func(row XdxrRow) { xdxrRowView(row, latestXdxr(data.xdxr.Get())) })
								})
							})
						})
					})
					ui.Show(func() bool { return len(data.xdxr.Get()) == 0 }, func() {
						noteCard("没有除权除息记录；离线时请联网后刷新。")
					})
				})
			})
		})
	})
}

// xdxrRowView is one record of the table. The newest dividend is set
// apart by a tinted line and a 最近 mark, so the reader sees it first.
func xdxrRowView(row XdxrRow, latest XdxrRow) {
	isLatest := latest.Date != "" && row.Date == latest.Date && row.Category == latest.Category
	bg := style.Transparent
	if isLatest {
		bg = style.Palette.SurfaceHover
	}
	ui.Row().Style(style.Of(
		style.Width(style.Fill), style.Gap(10), style.Padding(4, 8),
		style.Align(style.Center), style.Background(bg),
	)).Children(func() {
		for _, col := range xdxrColumns() {
			ui.Text(col.cell(row)).Style(style.Of(
				style.Width(col.width), style.FontSize(shell.FontBody),
				style.TextColor(shell.Text), style.Font(monoFont),
			))
		}
		if isLatest {
			ui.Badge("最近").Style(style.Of(
				style.FontSize(shell.FontLabel), style.TextColor(shell.PriceUp),
			))
		}
	})
}

// stockNewsPanel is 资讯: a filter, a scrolling list and a detail pane. A
// wide window shows them side by side, a narrow one stacks them.
func stockNewsPanel(data *stockTabData) {
	filter := func() bool { return data.sources.newsFilter.Get() == 1 }
	rowsOf := func() []NewsRow { return filteredNews(data.news.Get().Rows, filter()) }
	tabColumn(func() {
		ui.Errored(func(err error, reset func()) {
			ErrorState(err, reset)
		}, func() {
			ui.Loading(func() { LoadingRows(3) }, func() {
				ui.Column().Style(style.Of(style.Width(style.Fill), style.Grow(1), style.MinWidth(0), style.MinHeight(0), style.Gap(10))).Children(func() {
					ui.Row().Style(style.Of(style.Width(style.Fill), style.Align(style.Center), style.Gap(10))).Children(func() {
						ui.Text(func() string {
							v := data.news.Get()
							line := fmt.Sprintf("共 %d 条 · 状态 %s", len(rowsOf()), orDash(deskNewsStatusLabel(v.Status)))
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
					aiInterpretButton(data.interpreter, aiReadRequest{
						Tab:      "资讯",
						Label:    "解读这些资讯",
						Title:    func() string { return aiReadSessionTitle(data.sources.code, "资讯") },
						Navigate: data.navigate,
						Subject:  func() string { return newsSubject(data.news.Get()) },
						Instruction: func() string {
							return "这些资讯里有什么值得注意的？哪些可能真的会影响股价？"
						},
					}, &data.aiReads)
					ui.Show(func() bool { return newsUsesVerticalLayout(windowWidth()) }, func() {
						ui.Column().Style(style.Of(style.Width(style.Fill), style.Grow(1), style.MinWidth(0), style.MinHeight(0), style.Gap(10))).Children(func() {
							newsListCard(data, rowsOf)
							newsDetailCard(data, rowsOf)
						})
					})
					ui.Show(func() bool { return !newsUsesVerticalLayout(windowWidth()) }, func() {
						ui.Row().Style(style.Of(style.Width(style.Fill), style.Grow(1), style.MinWidth(0), style.MinHeight(0), style.Gap(10))).Children(func() {
							newsListCard(data, rowsOf)
							newsDetailCard(data, rowsOf)
						})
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
	ui.Column().Style(style.Of(style.Width(style.Fill), style.Grow(1), style.MinWidth(0), style.MinHeight(0),
		style.AlignSelf(style.Stretch), shellCardStyle)).Children(func() {
		ui.Text("资讯列表").Style(shellSectionTitle)
		ui.ScrollView().Style(style.Of(style.Width(style.Fill), style.Grow(1), style.MinHeight(0))).Children(func() {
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
	ui.Column().Style(style.Of(style.Width(style.Fill), style.Grow(1), style.MinWidth(0), style.MinHeight(0),
		style.AlignSelf(style.Stretch), shellCardStyle)).Children(func() {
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
		ui.ScrollView().Style(style.Of(style.Width(style.Fill), style.Grow(1), style.MinHeight(0))).Children(func() {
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

// The two readings of 技术指标: the chart of the indicators, or the table
// of every bar behind it.
const (
	indicatorViewChart = iota
	indicatorViewTable
)

// stockIndicatorPanel is 技术指标: the newest bar read in words, the chart
// of the closes and the averages with an oscillator under it, the three
// readings behind the verdict and the recent signals — or, once 明细 is
// chosen, the whole table.
func stockIndicatorPanel(data *stockTabData) {
	tabColumn(func() {
		ui.Row().Style(style.Of(
			style.Width(style.Fill), style.Gap(shell.Space12),
			style.Align(style.Center), style.Wrap(true),
		)).Children(func() {
			ui.Segmented(data.sources.periodIndex, indicatorPeriodLabels...)
			ui.Spacer()
			ui.Segmented(data.sources.indicatorView, "图表", "明细")
		})
		aiInterpretButton(data.interpreter, aiReadRequest{
			Tab:      "技术指标",
			Label:    "解读这些指标",
			Title:    func() string { return aiReadSessionTitle(data.sources.code, "技术指标") },
			Navigate: data.navigate,
			Subject:  func() string { return indicatorSubject(data.indicators.Get()) },
			Instruction: func() string {
				return "这些技术指标说明什么？当前的趋势和超买超卖状态如何？"
			},
		}, &data.aiReads)
		ui.Errored(func(err error, reset func()) {
			ErrorState(err, reset)
		}, func() {
			ui.Loading(func() { LoadingRows(3) }, func() {
				ui.Show(func() bool { return data.sources.indicatorView.Get() == indicatorViewChart }, func() {
					indicatorChartView(data)
				})
				ui.Show(func() bool { return data.sources.indicatorView.Get() == indicatorViewTable }, func() {
					indicatorTableView(data)
				})
			})
		})
	})
}

// indicatorChartView is what 图表 shows: the verdict, the chart, the three
// readings and the signals, scrolling as one page.
func indicatorChartView(data *stockTabData) {
	ui.Dynamic(func() {
		v := data.indicators.Get()
		ui.ScrollView().Style(style.Of(
			style.Width(style.Fill), style.Grow(1), style.MinHeight(0),
		)).Children(func() {
			ui.Column().Style(style.Of(style.Width(style.Fill), style.Gap(shell.Space12))).Children(func() {
				ui.Text(func() string {
					if len(v.Rows) == 0 {
						return "没有可用的 K 线，指标无法计算。"
					}
					return fmt.Sprintf("%s 至 %s · 数据日期 %s · %d 根 K 线",
						v.Rows[0].Date, v.Rows[len(v.Rows)-1].Date, orDash(v.DataDate), len(v.Rows))
				}).Style(shellMutedText)
				indicatorVerdictStrip(v)
				ui.Show(func() bool { return len(v.Rows) > 0 }, func() {
					indicatorChartCard(v.Rows, data.sources.indicatorSub)
					indicatorReadings(v)
					indicatorSignals(v)
				})
				ui.Show(func() bool { return len(v.Rows) == 0 }, func() { noteCard(v.Note) })
				ui.Text("参数来源：" + indicatorParamSource()).Style(shellMutedText)
			})
		})
	})
}

// indicatorTableView is what 明细 shows: the whole table of bars, which
// takes the rest of the page.
func indicatorTableView(data *stockTabData) {
	ui.Dynamic(func() {
		v := data.indicators.Get()
		pageTableFill(
			[]PageColumn{
				{"date", "日期"}, {"close", "收盘"}, {"ma5", "MA5"}, {"ma10", "MA10"},
				{"ma20", "MA20"}, {"ma60", "MA60"}, {"dif", "DIF"}, {"dea", "DEA"},
				{"macd", "MACD"}, {"k", "K"}, {"d", "D"}, {"j", "J"}, {"rsi6", "RSI6"},
			},
			func() []PageRow { return indicatorPageRows(v) }, "", nil)
	})
}

// indicatorChartCard is the chart of the tab: the key of the price lines
// and the switch of the oscillator above, the price lines over the
// oscillator under them.
func indicatorChartCard(rows []IndicatorRow, sub *ui.Signal[int]) {
	ui.Column().Style(shellCardStyle).Children(func() {
		ui.Row().Style(style.Of(
			style.Width(style.Fill), style.Gap(shell.Space8),
			style.Align(style.Center), style.Wrap(true),
		)).Children(func() {
			indicatorLegend(indicatorPriceSeries)
			ui.Spacer()
			ui.Segmented(sub, indicatorSubLabels...)
		})
		indicatorPlot(rows, indicatorPlotHeight)
		// A line between the price and its oscillator, so that the two
		// scales do not read as one.
		ui.Box().Style(style.Of(style.Width(style.Fill), style.Height(1), style.Background(shell.Border)))
		ui.Dynamic(func() {
			kind := sub.Get()
			indicatorLegend(indicatorSubSeries[kind])
			indicatorSubPlot(rows, kind, indicatorSubPaneHeight)
		})
	})
}

// indicatorVerdictItem is one reading of the strip: what it is called,
// what the newest bar says of it and the color of that.
type indicatorVerdictItem struct {
	label, value string
	color        style.Color
}

// indicatorVerdictStrip is the line a user reads first: the trend of the
// averages, the momentum of the MACD, the heat of the RSI and where the
// close stands against MA20, in words rather than in numbers.
func indicatorVerdictStrip(v IndicatorView) {
	items := indicatorVerdicts(v)
	if len(items) == 0 {
		return
	}
	ui.Row().Style(style.Of(
		style.Width(style.Fill),
		style.Background(shell.Surface),
		style.BorderColor(shell.Border),
		style.BorderWidth(1),
		style.Radius(shell.Radius10),
		style.Padding(10, 14),
		style.Gap(20),
		style.Wrap(true),
	)).Children(func() {
		for _, item := range items {
			ui.Column().Style(style.Of(style.Grow(1), style.MinWidth(150), style.Gap(2))).Children(func() {
				ui.Text(item.label).Style(style.Of(
					style.FontSize(shell.FontLabel), style.TextColor(shell.TextMuted),
				))
				ui.Text(item.value).Style(style.Of(
					style.FontSize(shell.FontSection), style.FontWeight(style.Bold),
					style.TextColor(item.color),
				))
			})
		}
	})
}

// indicatorVerdicts reads the newest bar: the order of the averages, the
// side of the MACD, the heat of the RSI and the close's distance from
// MA20.
func indicatorVerdicts(v IndicatorView) []indicatorVerdictItem {
	if len(v.Rows) == 0 {
		return nil
	}
	last := v.Rows[len(v.Rows)-1]
	out := []indicatorVerdictItem{{label: "趋势"}}
	switch {
	case last.MA5 > 0 && last.MA10 > 0 && last.MA20 > 0 && last.MA60 > 0 &&
		last.MA5 > last.MA10 && last.MA10 > last.MA20 && last.MA20 > last.MA60:
		out[0].value, out[0].color = "多头排列", shell.PriceUp
	case last.MA5 > 0 && last.MA10 > 0 && last.MA20 > 0 && last.MA60 > 0 &&
		last.MA5 < last.MA10 && last.MA10 < last.MA20 && last.MA20 < last.MA60:
		out[0].value, out[0].color = "空头排列", shell.PriceDown
	default:
		out[0].value, out[0].color = "均线交织", shell.PriceFlat
	}
	out = append(out, indicatorVerdictItem{label: "动能"})
	switch {
	case last.DIF > last.DEA && last.MACD > 0:
		out[1].value, out[1].color = "MACD 红柱放大", shell.PriceUp
	case last.DIF > last.DEA:
		out[1].value, out[1].color = "MACD 金叉偏多", shell.PriceUp
	case last.DIF < last.DEA && last.MACD < 0:
		out[1].value, out[1].color = "MACD 绿柱放大", shell.PriceDown
	default:
		out[1].value, out[1].color = "MACD 死叉偏空", shell.PriceDown
	}
	out = append(out, indicatorVerdictItem{label: "超买超卖"})
	switch {
	case last.RSI6 >= 80:
		out[2].value, out[2].color = "RSI 超买", shell.PriceDown
	case last.RSI6 >= 70:
		out[2].value, out[2].color = "RSI 偏热", shell.PriceDown
	case last.RSI6 > 0 && last.RSI6 <= 20:
		out[2].value, out[2].color = "RSI 超卖", shell.PriceUp
	case last.RSI6 > 0 && last.RSI6 <= 30:
		out[2].value, out[2].color = "RSI 偏冷", shell.PriceUp
	default:
		out[2].value, out[2].color = "RSI 中性", shell.PriceFlat
	}
	out = append(out, indicatorVerdictItem{label: "位置"})
	if last.MA20 > 0 && last.Close > 0 {
		pct := (last.Close - last.MA20) / last.MA20 * 100
		word := "站上 MA20"
		if pct < 0 {
			word = "跌破 MA20"
		}
		out[3].value = fmt.Sprintf("%s %+.2f%%", word, pct)
		out[3].color = priceColorOf(pct)
	} else {
		out[3].value, out[3].color = "均线不足", shell.PriceFlat
	}
	return out
}

// indicatorReading is one figure of the reading cards.
type indicatorReading struct {
	label, value string
	color        style.Color
}

// indicatorReadings are the numbers behind the verdict, grouped the way a
// trader reads them: the averages, the MACD, and the two oscillators.
func indicatorReadings(v IndicatorView) {
	if len(v.Rows) == 0 {
		return
	}
	last := v.Rows[len(v.Rows)-1]
	maRow := func(label string, value float64) indicatorReading {
		color := shell.Text
		if value > 0 && last.Close > 0 {
			color = priceColorOf(last.Close - value)
		}
		return indicatorReading{label: label, value: fmt.Sprintf("%.2f", value), color: color}
	}
	ui.Row().Style(style.Of(
		style.Width(style.Fill), style.Gap(shell.Space12),
		style.Wrap(true), style.Align(style.Stretch),
	)).Children(func() {
		indicatorReadingCard("均线", []indicatorReading{
			{label: "收盘", value: fmt.Sprintf("%.2f", last.Close), color: shell.Text},
			maRow("MA5", last.MA5), maRow("MA10", last.MA10),
			maRow("MA20", last.MA20), maRow("MA60", last.MA60),
		}, indicatorReadingsFooter(indicatorVerdicts(v)[0]))
		indicatorReadingCard("MACD", []indicatorReading{
			{label: "DIF", value: fmt.Sprintf("%.3f", last.DIF), color: shell.Text},
			{label: "DEA", value: fmt.Sprintf("%.3f", last.DEA), color: shell.Text},
			{label: "柱", value: fmt.Sprintf("%+.3f", last.MACD), color: priceColorOf(last.MACD)},
		}, indicatorReading{label: "状态", value: macdCrossAge(v.Rows), color: priceColorOf(last.DIF - last.DEA)})
		indicatorReadingCard("KDJ / RSI", []indicatorReading{
			{label: "K", value: fmt.Sprintf("%.1f", last.K), color: shell.Text},
			{label: "D", value: fmt.Sprintf("%.1f", last.D), color: shell.Text},
			{label: "J", value: fmt.Sprintf("%.1f", last.J), color: shell.Text},
			{label: "RSI6", value: fmt.Sprintf("%.1f", last.RSI6), color: shell.Text},
			{label: "RSI12", value: fmt.Sprintf("%.1f", last.RSI12), color: shell.Text},
		}, indicatorReading{label: "状态", value: kdjState(last), color: kdjStateColor(last)})
	})
}

// indicatorReadingsFooter is the status line of the averages card.
func indicatorReadingsFooter(item indicatorVerdictItem) indicatorReading {
	return indicatorReading{label: "排列", value: item.value, color: item.color}
}

// indicatorReadingCard is one group of figures with the status under them.
func indicatorReadingCard(title string, rows []indicatorReading, footer indicatorReading) {
	ui.Column().Style(style.Of(
		style.Grow(1), style.MinWidth(240), style.MaxWidth(560),
		style.Background(shell.Surface),
		style.BorderColor(shell.Border), style.BorderWidth(1),
		style.Radius(shell.Radius10), style.Padding(12), style.Gap(6),
	)).Children(func() {
		ui.Text(title).Style(shellSectionTitle)
		for _, row := range rows {
			indicatorReadingRow(row, false)
		}
		indicatorReadingRow(footer, true)
	})
}

// indicatorReadingRow is one label and its value, the value pushed to the
// end of the line; the footer is set apart by a little air above it.
func indicatorReadingRow(row indicatorReading, footer bool) {
	rowStyle := style.Of(style.Width(style.Fill), style.Gap(shell.Space8), style.Align(style.Center))
	if footer {
		rowStyle = style.Of(
			style.Width(style.Fill), style.Gap(shell.Space8),
			style.Align(style.Center), style.PaddingTop(6),
		)
	}
	ui.Row().Style(rowStyle).Children(func() {
		ui.Text(row.label).Style(shellMutedText)
		ui.Spacer()
		ui.Text(row.value).Style(styleOfReading(row.color))
	})
}

// styleOfReading is the look of a reading's value.
func styleOfReading(color style.Color) style.Attr {
	return style.Of(style.FontSize(shell.FontBody), style.Font(monoFont), style.TextColor(color))
}

// macdCrossAge tells how long the MACD has been on its side: 金叉 after
// the DIF crossed above the DEA, 死叉 after it crossed below.
func macdCrossAge(rows []IndicatorRow) string {
	if len(rows) == 0 {
		return "—"
	}
	n := 1
	up := rows[len(rows)-1].DIF >= rows[len(rows)-1].DEA
	for i := len(rows) - 2; i >= 0; i-- {
		if (rows[i].DIF >= rows[i].DEA) != up {
			break
		}
		n++
	}
	if up {
		return fmt.Sprintf("金叉后 %d 日", n)
	}
	return fmt.Sprintf("死叉后 %d 日", n)
}

// kdjState reads the KDJ of the newest bar.
func kdjState(last IndicatorRow) string {
	switch {
	case last.J >= 100:
		return "J 超买"
	case last.J < 0:
		return "J 超卖"
	case last.K >= 80:
		return "K 偏热"
	case last.K > 0 && last.K <= 20:
		return "K 偏冷"
	}
	return "中性"
}

// kdjStateColor is the color of the KDJ's state.
func kdjStateColor(last IndicatorRow) style.Color {
	switch kdjState(last) {
	case "J 超买", "K 偏热":
		return shell.PriceDown
	case "J 超卖", "K 偏冷":
		return shell.PriceUp
	}
	return shell.PriceFlat
}

// indicatorSignals is the card of the signals of the newest bars, the
// latest first.
func indicatorSignals(v IndicatorView) {
	signals := signalList(v)
	if len(signals) == 0 {
		return
	}
	ui.Column().Style(shellCardStyle).Children(func() {
		ui.Text("近期信号").Style(shellSectionTitle)
		for _, sig := range signals {
			ui.Row().Style(style.Of(
				style.Width(style.Fill), style.Gap(shell.Space8), style.Align(style.Center),
			)).Children(func() {
				ui.Box().Style(style.Of(
					style.Width(6), style.Height(6), style.Radius(3),
					style.Background(signalColor(sig.text)),
				))
				ui.Text(sig.date).Style(style.Of(
					style.Width(96), style.FontSize(shell.FontBody),
					style.TextColor(shell.TextMuted), style.Font(monoFont),
				))
				ui.Text(sig.text).Style(shellBodyText)
			})
		}
	})
}

// signalColor is the color of a signal's dot: red for what points up,
// green for what points down.
func signalColor(text string) style.Color {
	switch {
	case strings.Contains(text, "金叉"), strings.Contains(text, "超卖"),
		strings.Contains(text, "突破上轨"), strings.Contains(text, "多头排列"):
		return shell.PriceUp
	case strings.Contains(text, "死叉"), strings.Contains(text, "超买"),
		strings.Contains(text, "跌破下轨"), strings.Contains(text, "空头排列"):
		return shell.PriceDown
	}
	return shell.TextMuted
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

// indicatorSignal is one signal of a bar: the date it came and what the
// bar said.
type indicatorSignal struct {
	date, text string
}

// signalList are the signals of the newest bars, the latest first.
func signalList(v IndicatorView) []indicatorSignal {
	var parts []indicatorSignal
	for i := len(v.Rows) - 1; i >= 0 && len(parts) < 6; i-- {
		if strings.TrimSpace(v.Rows[i].Signals) == "" {
			continue
		}
		parts = append(parts, indicatorSignal{date: v.Rows[i].Date, text: v.Rows[i].Signals})
	}
	return parts
}

// auctionSummary is the state of the call auction after its last print:
// the price it settled on, how it opened against the last close, the
// volume it matched and the unmatched volume left on each side.
type auctionSummary struct {
	price       float64
	hasPrice    bool
	changePct   float64
	open        string
	openColor   style.Color
	match       int64
	buyUnmatch  int64
	sellUnmatch int64
}

func summarizeAuction(rows []AuctionRow, lastClose float64) auctionSummary {
	out := auctionSummary{open: "—", openColor: shell.PriceFlat}
	for _, row := range rows {
		out.price, out.hasPrice = row.Price, true
		// Match is cumulative at a print, so the last one is the volume
		// the auction matched.
		out.match = row.Match
		switch row.Side {
		case "买":
			out.buyUnmatch = row.Unmatched
		default:
			out.sellUnmatch = row.Unmatched
		}
	}
	if !out.hasPrice {
		return out
	}
	if lastClose > 0 {
		out.changePct = (out.price - lastClose) / lastClose * 100
		out.open, out.openColor = auctionOpen(out.price, lastClose)
	}
	return out
}

// auctionOpen is how the auction opened against the last close: above it,
// below it, or level with it at the last digit a quote keeps.
func auctionOpen(price, lastClose float64) (string, style.Color) {
	switch {
	case price > lastClose+0.0005:
		return "高开", shell.PriceUp
	case price < lastClose-0.0005:
		return "低开", shell.PriceDown
	}
	return "平开", shell.PriceFlat
}

// auctionBias is which side the auction left more orders on.
func auctionBias(sum auctionSummary) (string, style.Color) {
	switch {
	case sum.buyUnmatch > sum.sellUnmatch:
		return "买方占优", shell.PriceUp
	case sum.sellUnmatch > sum.buyUnmatch:
		return "卖方占优", shell.PriceDown
	}
	return "买卖均衡", shell.PriceFlat
}

// stockAuctionPanel is 集合竞价: what the auction settled on, the path it
// took, the orders left on each side and the prints behind them.
func stockAuctionPanel(data *stockTabData) {
	tabColumn(func() {
		ui.Errored(func(err error, reset func()) {
			ErrorState(err, reset)
		}, func() {
			ui.Loading(func() { LoadingRows(3) }, func() {
				ui.Show(func() bool { return len(data.auction.Get()) > 0 }, func() {
					lastClose := data.detail.Get().LastClose
					ui.Dynamic(func() {
						rows := data.auction.Get()
						summary := summarizeAuction(rows, lastClose)
						// The tab scrolls as one page: the reading of the
						// auction is part of the page, so that the page keeps
						// its own room when the reading is there.
						ui.ScrollView().Style(style.Of(
							style.Width(style.Fill), style.Grow(1), style.MinHeight(0),
						)).Children(func() {
							ui.Column().Style(style.Of(style.Width(style.Fill))).Children(func() {
								auctionVerdictCard(summary)
								// The reading of the auction: the reader sees the path
								// and the unmatched orders, and asks what they mean.
								aiInterpretButton(data.interpreter, aiReadRequest{
									Tab:      "集合竞价",
									Label:    "解读这次竞价",
									Title:    func() string { return aiReadSessionTitle(data.sources.code, "集合竞价") },
									Navigate: data.navigate,
									Subject:  func() string { return auctionSubject(rows, lastClose) },
									Instruction: func() string {
										return "这次集合竞价说明什么？开盘的强弱来自哪里，" +
											"买盘还是卖盘更主动，用户最该注意什么？"
									},
								}, &data.aiReads)
								ui.Column().Style(shellCardStyle).Children(func() {
									ui.Row().Style(style.Of(
										style.Width(style.Fill), style.Gap(shell.Space8),
										style.Align(style.Center), style.Wrap(true),
									)).Children(func() {
										ui.Text("竞价轨迹").Style(shellSectionTitle)
										ui.Spacer()
										ui.Text(func() string {
											return fmt.Sprintf("昨收 %.3f · 共 %d 笔", lastClose, len(rows))
										}).Style(shellMutedText)
									})
									auctionPlot(rows, lastClose, auctionPlotHeight)
								})
								auctionImbalance(summary)
								auctionPrints(rows, lastClose)
							})
						})
					})
				})
				ui.Show(func() bool { return len(data.auction.Get()) == 0 }, func() {
					noteCard("今天没有集合竞价记录：可能不在交易时段，或该股今日停牌。")
				})
			})
		})
	})
}

// auctionVerdictCard is the line a user reads first: the price the
// auction settled on, how it opened, the volume it matched and the money
// that volume is worth.
func auctionVerdictCard(sum auctionSummary) {
	ui.Row().Style(style.Of(
		style.Width(style.Fill),
		style.Background(shell.Surface),
		style.BorderColor(shell.Border),
		style.BorderWidth(1),
		style.Radius(shell.Radius10),
		style.Padding(12, 14),
		style.Gap(24),
		style.Wrap(true),
	)).Children(func() {
		auctionFigure("竞价成交价", fmt.Sprintf("%.3f", sum.price), sum.openColor)
		auctionFigure("相对昨收", fmt.Sprintf("%+.2f%%", sum.changePct), priceColorOf(sum.changePct))
		auctionFigure("开盘", sum.open, sum.openColor)
		auctionFigure("竞价量", formatQuantity(sum.match), shell.Text)
		auctionFigure("竞价金额", formatMoney(float64(sum.match)*sum.price), shell.Text)
	})
}

// auctionFigure is one figure of the verdict card.
func auctionFigure(label, value string, color style.Color) {
	ui.Column().Style(style.Of(style.MinWidth(120), style.Gap(2))).Children(func() {
		ui.Text(label).Style(style.Of(
			style.FontSize(shell.FontLabel), style.TextColor(shell.TextMuted),
		))
		ui.Text(value).Style(style.Of(
			style.FontSize(shell.FontSection), style.FontWeight(style.Bold),
			style.TextColor(color), style.Font(monoFont),
		))
	})
}

// auctionImbalance is the unmatched orders of the two sides as one bar:
// how much of the auction's pressure leans to the buy side.
func auctionImbalance(sum auctionSummary) {
	total := sum.buyUnmatch + sum.sellUnmatch
	bias, biasColor := auctionBias(sum)
	share := float32(0.5)
	if total > 0 {
		share = float32(sum.buyUnmatch) / float32(total)
	}
	ui.Column().Style(shellCardStyle).Children(func() {
		ui.Row().Style(style.Of(
			style.Width(style.Fill), style.Gap(shell.Space8), style.Align(style.Center),
		)).Children(func() {
			ui.Text("未匹配委托").Style(shellSectionTitle)
			ui.Spacer()
			ui.Text(bias).Style(style.Of(
				style.FontSize(shell.FontBody), style.FontWeight(style.Bold), style.TextColor(biasColor),
			))
		})
		ui.Row().Style(style.Of(
			style.Width(style.Fill), style.Gap(shell.Space8), style.Align(style.Center),
		)).Children(func() {
			ui.Text("买 " + formatQuantity(sum.buyUnmatch)).Style(style.Of(
				style.MinWidth(96), style.FontSize(shell.FontBody),
				style.TextColor(shell.PriceUp), style.Font(monoFont),
			))
			ui.Row().Style(style.Of(
				style.Grow(1), style.Height(10), style.Radius(5), style.Background(shell.PriceDown),
			)).Children(func() {
				ui.Row().Style(style.Of(
					style.Width(style.Percent(share*100)), style.Height(style.Fill),
					style.Radius(5), style.Background(shell.PriceUp),
				))
			})
			ui.Text("卖 " + formatQuantity(sum.sellUnmatch)).Style(style.Of(
				style.MinWidth(96), style.FontSize(shell.FontBody),
				style.TextColor(shell.PriceDown), style.Font(monoFont),
				style.Justify(style.End),
			))
		})
		ui.Text("买和卖是最后一笔各自一侧留下的未匹配量，不是全天累计。").Style(shellMutedText)
	})
}

// auctionPrints is the table of the prints, the latest first, with the
// price and the side in 涨红跌绿.
func auctionPrints(rows []AuctionRow, lastClose float64) {
	ui.Column().Style(style.Of(
		style.Width(style.Fill), shellCardStyle,
	)).Children(func() {
		ui.Text(fmt.Sprintf("竞价明细 · %d 笔", len(rows))).Style(shellSectionTitle)
		auctionHeader()
		// The table takes the room its rows need, up to a limit: past
		// that the table scrolls in itself, and the page keeps its own.
		ui.ScrollView().Style(style.Of(
			style.Width(style.Fill),
			style.Height(func() float32 {
				room := auctionPrintHeaderHeight + float32(len(rows))*auctionPrintRowHeight
				if room > auctionPrintsHeight {
					room = auctionPrintsHeight
				}
				return room
			}),
		)).Children(func() {
			latest := make([]AuctionRow, 0, len(rows))
			for i := len(rows) - 1; i >= 0; i-- {
				latest = append(latest, rows[i])
			}
			ui.For(func() []AuctionRow { return latest },
				func(row AuctionRow) string {
					return fmt.Sprintf("%s/%.3f/%s", row.Time, row.Price, row.Side)
				},
				func(row AuctionRow) { auctionRow(row, lastClose) })
		})
	})
}

// auctionHeader is the header of the prints, its columns as wide as the
// rows' so that the two line up.
func auctionHeader() {
	ui.Row().Style(style.Of(
		style.Width(style.Fill), style.Gap(shell.Space12),
		style.Padding(0, 8), style.BorderColor(shell.Border), style.BorderWidth(1),
	)).Children(func() {
		for _, label := range []string{"时间", "价格", "匹配量", "未匹配量", "方向"} {
			auctionCell(label, style.Of(
				style.FontSize(shell.FontLabel), style.FontWeight(style.Bold),
				style.TextColor(shell.TextMuted),
			))
		}
	})
}

// auctionRow is one print of the auction.
func auctionRow(row AuctionRow, lastClose float64) {
	priceColor := shell.PriceFlat
	switch {
	case row.Price > lastClose:
		priceColor = shell.PriceUp
	case row.Price < lastClose:
		priceColor = shell.PriceDown
	}
	sideColor := shell.PriceUp
	side := "▲ 买"
	if row.Side == "卖" {
		sideColor, side = shell.PriceDown, "▼ 卖"
	}
	ui.Row().Style(style.Of(
		style.Width(style.Fill), style.Gap(shell.Space12), style.Padding(4, 8),
	)).Children(func() {
		auctionCell(row.Time, shellMonoText)
		auctionCell(fmt.Sprintf("%.3f", row.Price), style.Of(
			style.FontSize(shell.FontBody), style.TextColor(priceColor), style.Font(monoFont),
		))
		auctionCell(formatQuantity(row.Match), shellMonoText)
		auctionCell(formatQuantity(row.Unmatched), shellMonoText)
		auctionCell(side, style.Of(
			style.FontSize(shell.FontBody), style.FontWeight(style.Bold), style.TextColor(sideColor),
		))
	})
}

// auctionCell is one cell of the prints: it shares the room the others
// leave, so that a wide window does not leave a gap and a narrow one does
// not cut the last column.
func auctionCell(text string, look style.Attr) {
	ui.Text(text).Style(style.Of(style.Grow(1), style.MinWidth(0), look))
}

// formatQuantity writes a share count the way the pages read it: 万 and
// 亿 for the large ones.
func formatQuantity(n int64) string {
	switch {
	case n >= 100000000:
		return fmt.Sprintf("%.2f 亿", float64(n)/100000000)
	case n >= 10000:
		return fmt.Sprintf("%.2f 万", float64(n)/10000)
	}
	return fmt.Sprintf("%d", n)
}

// formatMoney writes an amount in 元 the way the pages read it.
func formatMoney(v float64) string {
	switch {
	case v >= 100000000:
		return fmt.Sprintf("%.2f 亿", v/100000000)
	case v >= 10000:
		return fmt.Sprintf("%.2f 万", v/10000)
	}
	return fmt.Sprintf("%.0f", v)
}

// stockBlocksPanel is 板块归属: block chips and the membership table.
// blockType is how one block file reads: what it classifies and the color
// its group takes.
type blockType struct {
	name  string
	desc  string
	color style.Color
}

// blockTypeOrder is the order the groups show in: the themes and the
// industries a stock is traded on come before the indexes and the rest.
var blockTypeOrder = []string{"block_gn.dat", "block_fg.dat", "block_zs.dat", "block.dat"}

// blockTypeOf reads the file a block came from.
func blockTypeOf(file string) blockType {
	switch file {
	case "block_gn.dat":
		return blockType{"概念板块", "题材与主题", shell.Primary}
	case "block_fg.dat":
		return blockType{"行业板块", "行业分类", style.Hex("#38bdf8")}
	case "block_zs.dat":
		return blockType{"指数板块", "指数成分股", shell.StatusAttention}
	case "block.dat":
		return blockType{"综合板块", "综合分类", shell.TextMuted}
	}
	return blockType{"其他板块", "未知口径", shell.TextMuted}
}

// blockGroup is the blocks of one file: a stock's themes, its industries
// and so on, kept apart.
type blockGroup struct {
	file   string
	kind   blockType
	blocks []string
}

// groupBlocks sorts a stock's blocks by the file they came from, the
// order of blockTypeOrder first and the files it does not name after,
// without repeating a block within one group.
func groupBlocks(rows []BlockMemberRow) []blockGroup {
	seen := make(map[string]map[string]bool)
	blocks := make(map[string][]string)
	var files []string
	for _, row := range rows {
		name := strings.TrimSpace(row.Block)
		if name == "" {
			continue
		}
		if _, ok := blocks[row.File]; !ok {
			files = append(files, row.File)
			seen[row.File] = map[string]bool{}
		}
		if seen[row.File][name] {
			continue
		}
		seen[row.File][name] = true
		blocks[row.File] = append(blocks[row.File], name)
	}
	ordered := make([]string, 0, len(files))
	for _, file := range blockTypeOrder {
		for _, f := range files {
			if f == file {
				ordered = append(ordered, f)
			}
		}
	}
	for _, f := range files {
		if !slices.Contains(blockTypeOrder, f) {
			ordered = append(ordered, f)
		}
	}
	out := make([]blockGroup, 0, len(ordered))
	for _, file := range ordered {
		out = append(out, blockGroup{file: file, kind: blockTypeOf(file), blocks: blocks[file]})
	}
	return out
}

// stockBlocksPanel is 板块归属: the blocks a stock belongs to, kept
// together by what they classify — its themes first, then its industries,
// its indexes and the rest — as chips under a heading each.
func stockBlocksPanel(data *stockTabData, navigate func(string)) {
	tabColumn(func() {
		ui.Errored(func(err error, reset func()) {
			ErrorState(err, reset)
		}, func() {
			ui.Loading(func() { LoadingRows(3) }, func() {
				ui.Dynamic(func() {
					rows := data.blocks.Get()
					groups := groupBlocks(rows)
					blockSummary(data, groups, navigate)
					aiInterpretButton(data.interpreter, aiReadRequest{
						Tab:      "板块归属",
						Label:    "解读板块归属",
						Title:    func() string { return aiReadSessionTitle(data.sources.code, "板块归属") },
						Navigate: data.navigate,
						Subject:  func() string { return blocksSubject(data.sources.code, rows) },
						Instruction: func() string {
							return "这只股票属于哪些板块，这些板块说明它的什么特征？"
						},
					}, &data.aiReads)
					ui.Show(func() bool { return len(groups) > 0 }, func() {
						ui.ScrollView().Style(style.Of(
							style.Width(style.Fill), style.Grow(1), style.MinHeight(0),
						)).Children(func() {
							ui.Column().Style(style.Of(
								style.Width(style.Fill), style.Gap(shell.Space12),
							)).Children(func() {
								for _, group := range groups {
									blockGroupCard(group)
								}
							})
						})
					})
				})
				ui.Show(func() bool { return len(data.blocks.Get()) == 0 }, func() {
					noteCard("该股票不在任何板块文件中；离线时请联网后刷新。")
				})
			})
		})
	})
}

// blockSummary names the stock the blocks belong to and counts them by
// what they classify.
func blockSummary(data *stockTabData, groups []blockGroup, navigate func(string)) {
	detail := data.detail.Get()
	name := strings.TrimSpace(detail.Code + " " + detail.Name)
	parts := make([]string, 0, len(groups))
	total := 0
	for _, group := range groups {
		total += len(group.blocks)
		parts = append(parts, fmt.Sprintf("%s %d", blockTypeOf(group.file).name, len(group.blocks)))
	}
	ui.Row().Style(style.Of(
		style.Width(style.Fill), style.Gap(shell.Space12),
		style.Align(style.Center), style.Wrap(true),
	)).Children(func() {
		ui.Text(fmt.Sprintf("%s · 共 %d 个板块", name, total)).Style(style.Of(
			style.FontSize(shell.FontBody), style.TextColor(shell.Text),
		))
		ui.Text(strings.Join(parts, " · ")).Style(shellMutedText)
		ui.Spacer()
		if navigate != nil {
			ui.Button("打开板块页").OnClick(func() { navigate(shell.RouteBlocks) })
		}
	})
}

// blockGroupCard is one group: its heading, what it classifies, and its
// blocks as chips.
func blockGroupCard(group blockGroup) {
	ui.Column().Style(shellCardStyle).Children(func() {
		ui.Row().Style(style.Of(
			style.Width(style.Fill), style.Gap(shell.Space8), style.Align(style.Center),
		)).Children(func() {
			ui.Box().Style(style.Of(style.Width(3), style.Height(14), style.Radius(2), style.Background(group.kind.color)))
			ui.Text(group.kind.name).Style(shellSectionTitle)
			ui.Text(fmt.Sprintf("%d 个", len(group.blocks))).Style(shellMutedText)
			ui.Spacer()
			ui.Text(group.kind.desc).Style(shellMutedText)
		})
		ui.Row().Style(style.Of(style.Width(style.Fill), style.Gap(shell.Space8), style.Wrap(true))).Children(func() {
			for _, block := range group.blocks {
				blockChip(block, group.kind.color)
			}
		})
	})
}

// blockChipColor is the background of a block chip: a step above the card
// it sits on, so that the chip reads as a chip.
var blockChipColor = style.Hex("#1f2937")

// blockChip is the name of a block in the color of what it classifies.
func blockChip(block string, color style.Color) {
	ui.Row().Style(style.Of(
		style.Padding(4, 10),
		style.Radius(shell.Radius8),
		style.Background(blockChipColor),
		style.BorderColor(color),
		style.BorderWidth(1),
	)).Children(func() {
		ui.Text(block).Style(style.Of(style.FontSize(shell.FontBody), style.TextColor(shell.Text)))
	})
}
