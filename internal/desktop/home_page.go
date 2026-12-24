package desktop

// 首页与指数详情页：打开软件先看到主要指数的涨跌、新闻热点与热点股票，
// 点指数卡片进入指数详情（走势、近期日线与涨跌家数）；点新闻打开原文，
// 点热点股票进入个股详情。

import (
	"context"
	"fmt"
	"strings"

	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/sjzsdu/tongstock/internal/desktop/shell"
)

// HomeService is what the home page reads: the index board and the same news
// read model the 新闻热点 page shows (stream plus hot stocks).
type HomeService interface {
	IndexService
	TopicService
}

// homeNewsLimit and homeHotStockLimit keep the home page short: a few lines
// each, with a way into the full list.
const (
	homeNewsLimit     = 5
	homeHotStockLimit = 8
)

// MountHomePages mounts the home page (the shell's default route) and the
// index detail page its cards drill into.
func MountHomePages(sh *shell.Shell, svc HomeService) {
	sh.Register(shell.RouteHome, HomePage(svc, sh.Navigate))
	sh.Register(shell.RouteIndex, IndexDetailPage(svc, sh.Navigate))
}

// HomePage is 首页: the main indices, quick entries to the pages used daily,
// the latest hot news and the day's hot stocks.
func HomePage(svc HomeService, navigate func(string)) shell.Page {
	return func(string) {
		revision := ui.NewSignal(0)
		meta := ui.NewSignal("")
		indices := ui.NewAsync(func() int { return revision.Get() },
			func(ctx context.Context, _ int) (IndexBoard, error) {
				return svc.MarketIndices(ctx)
			})
		news := ui.NewAsync(func() int { return revision.Get() },
			func(ctx context.Context, _ int) (NewsPageView, error) {
				return svc.NewsPage(ctx, NewsFeedQuery{SortBy: "hot", Page: 1})
			})
		refresh := func() { revision.Update(func(n int) int { return n + 1 }) }

		syncMeta := func() { meta.Set(homeMeta(indices.Peek(), news.Peek())) }
		ui.Column().Style(style.Of(shellPageStyle, style.Grow(1), style.MinHeight(0))).Children(func() {
			followData(refresh)
			PageHeader("首页", func() string { return meta.Get() })
			ui.ScrollView().Style(style.Of(
				style.Width(style.Fill), style.Grow(1), style.MinHeight(0), style.Gap(16),
			)).Children(func() {
				OfflineBanner(svc)
				homeQuickLinks(navigate)
				homeIndicesCard(indices, navigate, syncMeta)
				homeNewsCard(news, navigate, syncMeta)
				homeHotStocksCard(news, navigate)
			})
		})
	}
}

// homeMeta is the subtitle of the home page: the date of the index quotes
// and when the news was last updated.
func homeMeta(board IndexBoard, news NewsPageView) string {
	var parts []string
	if board.DataDate != "" {
		line := "指数行情 " + board.DataDate
		if board.UpdatedAt != "" {
			line += "（更新于 " + board.UpdatedAt + "）"
		}
		parts = append(parts, line)
	}
	if news.UpdatedAt != "" {
		parts = append(parts, "资讯更新于 "+news.UpdatedAt)
	}
	if len(parts) == 0 {
		return "主要指数、新闻热点与热点股票速览"
	}
	return strings.Join(parts, " · ")
}

// homeQuickLinks are the pages the user opens the app for: one click from
// the home page, instead of hunting through the sidebar.
func homeQuickLinks(navigate func(string)) {
	links := []struct {
		label string
		path  string
	}{
		{"今日决策", shell.RouteToday},
		{"信号筛选", shell.RouteSelection},
		{"持仓卖出", shell.RoutePositions},
		{"我的选股方法", shell.RouteMethods},
		{"每日复盘", shell.RouteReview},
		{"自选股", shell.RouteWatchlist},
		{"新闻热点", shell.RouteTopics},
	}
	ui.Row().Style(style.Of(style.Width(style.Fill), style.Gap(8), style.Wrap(true), style.Align(style.Center))).Children(func() {
		for _, link := range links {
			target := link.path
			ui.Button(link.label).OnClick(func() {
				if navigate != nil {
					navigate(target)
				}
			})
		}
	})
}

// homeSection is a card of the home page whose header carries a way into
// the full page on the right.
func homeSection(title, hint, moreLabel string, more func(), body func()) {
	ui.Column().Style(shellCardStyle).Children(func() {
		ui.Row().Style(style.Of(
			style.Width(style.Fill), style.Gap(8), style.Align(style.Center), style.Wrap(true),
		)).Children(func() {
			ui.Text(title).Style(shellSectionTitle)
			if hint != "" {
				ui.Text(hint).Style(shellMutedText)
			}
			ui.Spacer()
			if more != nil && moreLabel != "" {
				ui.Button(moreLabel).OnClick(more)
			}
		})
		if body != nil {
			body()
		}
	})
}

// homeIndicesCard shows the main indices as clickable cards; a card opens
// the index detail page.
func homeIndicesCard(board *ui.Async[IndexBoard], navigate func(string), onLoaded func()) {
	homeSection("主要指数", "点击卡片查看指数详情", "", nil, func() {
		ui.Errored(func(err error, reset func()) {
			ErrorState(err, reset)
		}, func() {
			ui.Loading(func() {
				LoadingRows(2)
			}, func() {
				if onLoaded != nil {
					ui.Watch(func() string {
						b := board.Get()
						return fmt.Sprintf("%s|%s|%s|%d", b.DataDate, b.UpdatedAt, b.Note, len(b.Indices))
					}, func(_, _ string) { onLoaded() })
				}
				ui.Dynamic(func() {
					b := board.Get()
					ui.Show(func() bool { return len(b.Indices) > 0 }, func() {
						ui.Row().Style(style.Of(
							style.Width(style.Fill), style.Gap(12), style.Wrap(true), style.Align(style.Stretch),
						)).Children(func() {
							ui.For(func() []MarketIndexQuote { return board.Get().Indices },
								func(q MarketIndexQuote) string { return q.Code },
								func(q MarketIndexQuote) { homeIndexCard(q, navigate) })
						})
					})
					ui.Show(func() bool { return len(b.Indices) == 0 && b.Note != "" }, func() {
						ui.Text(func() string { return board.Get().Note }).Style(shellMutedText)
					})
					ui.Show(func() bool { return b.Stale && b.Note != "" && len(b.Indices) > 0 }, func() {
						ui.Text(func() string { return board.Get().Note }).Style(shellMutedText)
					})
				})
			})
		})
	})
}

// homeIndexCard is one index card: its name, latest close, change and the
// rise/fall counts of its constituents when the data has them.
func homeIndexCard(q MarketIndexQuote, navigate func(string)) {
	color := priceColorOf(q.ChangePct)
	card := ui.Column().Style(style.Of(
		style.Width(200), style.MinWidth(160), style.MaxWidth(260), style.Grow(1),
		style.Background(shell.Surface),
		style.BorderColor(shell.Border), style.BorderWidth(1),
		style.Radius(shell.Radius12), style.Padding(12), style.Gap(4),
		style.Cursor(style.CursorPointer),
		style.Hover(style.BorderColor(shell.Primary)),
	)).Label("查看指数 " + q.Name)
	if navigate != nil {
		code := q.Code
		card = card.OnClick(func() { navigate(shell.IndexPath(code)) })
	}
	card.Children(func() {
		ui.Row().Style(style.Of(style.Width(style.Fill), style.Gap(6), style.Align(style.Center))).Children(func() {
			ui.Text(q.Name).Style(style.Of(
				style.FontSize(shell.FontBody), style.FontWeight(style.Bold), style.TextColor(shell.Text),
				style.NoWrap(true),
			))
			ui.Spacer()
			ui.Text(q.Code).Style(style.Of(
				style.FontSize(shell.FontMuted), style.TextColor(shell.TextMuted), style.Font(monoFont),
			))
		})
		ui.Text(fmt.Sprintf("%.2f", q.Close)).Style(style.Of(
			style.FontSize(20), style.FontWeight(style.Bold), style.TextColor(color), style.Font(monoFont),
		))
		ui.Row().Style(style.Of(style.Gap(8), style.Align(style.Center))).Children(func() {
			ui.Text(fmt.Sprintf("%+.2f", q.Change)).Style(style.Of(
				style.FontSize(shell.FontMuted), style.TextColor(color), style.Font(monoFont),
			))
			ui.Text(fmt.Sprintf("%+.2f%%", q.ChangePct)).Style(style.Of(
				style.FontSize(shell.FontBody), style.FontWeight(style.Bold), style.TextColor(color), style.Font(monoFont),
			))
		})
		if q.UpCount+q.DownCount > 0 {
			ui.Text(fmt.Sprintf("涨 %d · 跌 %d", q.UpCount, q.DownCount)).Style(shellMutedText)
		}
	})
}

// homeNewsCard shows the latest hot news: a few lines with the outlet and
// the stock chips. A line opens the original article; a chip opens the
// stock.
func homeNewsCard(news *ui.Async[NewsPageView], navigate func(string), onLoaded func()) {
	toTopics := func() {
		if navigate != nil {
			navigate(shell.RouteTopics)
		}
	}
	homeSection("新闻热点", "按热度取前几条，点标题看原文", "查看全部资讯", toTopics, func() {
		ui.Errored(func(err error, reset func()) {
			ErrorState(err, reset)
		}, func() {
			ui.Loading(func() {
				LoadingRows(2)
			}, func() {
				if onLoaded != nil {
					ui.Watch(func() string {
						v := news.Get()
						return fmt.Sprintf("%s|%s|%d|%d", v.UpdatedAt, v.Message, len(v.Feed.Rows), len(v.Topics.Rows))
					}, func(_, _ string) { onLoaded() })
				}
				ui.Dynamic(func() {
					v := news.Get()
					rows := homeNewsRows(v.Feed.Rows)
					ui.Show(func() bool { return len(rows) > 0 }, func() {
						ui.Column().Style(style.Of(style.Width(style.Fill), style.Gap(8))).Children(func() {
							ui.For(func() []FeedRow { return homeNewsRows(news.Get().Feed.Rows) },
								func(r FeedRow) string { return r.Time + "|" + r.Title },
								func(r FeedRow) { homeNewsRow(r, navigate) })
						})
					})
					ui.Show(func() bool { return len(rows) == 0 }, func() {
						msg := strings.TrimSpace(news.Get().Message)
						if msg == "" {
							msg = "还没有资讯；进入「新闻热点」可抓取一次。"
						}
						ui.Text(msg).Style(shellMutedText)
					})
				})
			})
		})
	})
}

// homeNewsRows cuts the stream to the few lines the home page shows.
func homeNewsRows(rows []FeedRow) []FeedRow {
	if len(rows) > homeNewsLimit {
		return rows[:homeNewsLimit]
	}
	return rows
}

// homeNewsRow is one news line: where it came from, what it said, and the
// stocks it touched.
func homeNewsRow(r FeedRow, navigate func(string)) {
	u := strings.TrimSpace(r.URL)
	attrs := []style.Attr{
		style.Width(style.Fill), style.Gap(4), style.Padding(8, 10),
		style.Background(shell.Surface), style.BorderColor(shell.Border),
		style.BorderWidth(1), style.Radius(shell.Radius10),
	}
	card := ui.Column().Style(style.Of(attrs...))
	if u != "" {
		card = card.Style(style.Of(append(attrs,
			style.Cursor(style.CursorPointer),
			style.Hover(style.BorderColor(shell.Primary)),
		)...)).Label("打开原文 " + r.Title).OnClick(func() { openArticle(u) })
	}
	card.Children(func() {
		ui.Text(r.Title).Style(style.Of(
			style.FontSize(shell.FontBody), style.FontWeight(style.Bold), style.TextColor(shell.Text),
		))
		meta := fmt.Sprintf("%s · %s", orDash(r.Source), orDash(r.Time))
		if r.Hot > 0 {
			meta += fmt.Sprintf(" · 热度 %d", r.Hot)
		}
		ui.Row().Style(style.Of(style.Width(style.Fill), style.Gap(8), style.Align(style.Center), style.Wrap(true))).Children(func() {
			ui.Text(meta).Style(shellMutedText)
			for _, code := range r.Stocks {
				c := code
				if c == "" {
					continue
				}
				ui.Button(stockChipLabel(c, r.StockNames)).OnClick(func() { openStock(navigate, c) })
			}
		})
	})
}

// homeHotStocksCard shows the day's hot stocks as tiles; a tile opens the
// stock detail page.
func homeHotStocksCard(news *ui.Async[NewsPageView], navigate func(string)) {
	toTopics := func() {
		if navigate != nil {
			navigate(shell.RouteTopics)
		}
	}
	homeSection("热点股票", "由资讯聚合而来，点卡片进个股详情", "查看全部热点", toTopics, func() {
		ui.Errored(func(err error, reset func()) {
			ErrorState(err, reset)
		}, func() {
			ui.Loading(func() {
				LoadingRows(2)
			}, func() {
				ui.Dynamic(func() {
					rows := homeHotStockRows(news.Get().Topics.Rows)
					ui.Show(func() bool { return len(rows) > 0 }, func() {
						ui.Row().Style(style.Of(style.Width(style.Fill), style.Gap(8), style.Wrap(true))).Children(func() {
							ui.For(func() []TopicRow { return homeHotStockRows(news.Get().Topics.Rows) },
								func(r TopicRow) string { return r.Code },
								func(r TopicRow) { homeHotStockTile(r, navigate) })
						})
					})
					ui.Show(func() bool { return len(rows) == 0 }, func() {
						msg := strings.TrimSpace(news.Get().Topics.Message)
						if msg == "" {
							msg = "这一天没有热点股票。"
						}
						ui.Text(msg).Style(shellMutedText)
					})
				})
			})
		})
	})
}

// homeHotStockRows cuts the hot list to the few tiles the home page shows.
func homeHotStockRows(rows []TopicRow) []TopicRow {
	if len(rows) > homeHotStockLimit {
		return rows[:homeHotStockLimit]
	}
	return rows
}

// homeHotStockTile is one hot stock: its rank, name, code and how hot it is.
func homeHotStockTile(r TopicRow, navigate func(string)) {
	card := ui.Column().Style(style.Of(
		style.Width(190), style.MinWidth(150), style.Grow(1), style.MaxWidth(230), style.Gap(4), style.Padding(10),
		style.Background(shell.Surface), style.BorderColor(shell.Border),
		style.BorderWidth(1), style.Radius(shell.Radius12),
		style.Cursor(style.CursorPointer),
		style.Hover(style.BorderColor(shell.Primary)),
	)).Label("查看个股 " + r.Name)
	if navigate != nil && r.Code != "" {
		code := r.Code
		card = card.OnClick(func() { openStock(navigate, code) })
	}
	card.Children(func() {
		title := r.Name
		if title == "" {
			title = r.Code
		}
		ui.Text(fmt.Sprintf("%d. %s", r.Rank, title)).Style(style.Of(
			style.FontSize(shell.FontBody), style.FontWeight(style.Bold), style.TextColor(shell.Text),
			style.NoWrap(true),
		))
		ui.Text(r.Code).Style(shellMutedText)
		ui.Text(fmt.Sprintf("提及 %d · 热度 %d", r.Mentions, r.HotScore)).Style(shellMutedText)
	})
}

// IndexDetailPage is 指数详情: the latest quote of one index, its daily
// chart and the recent trading days.
func IndexDetailPage(svc IndexService, navigate func(string)) shell.Page {
	return func(code string) {
		code = strings.TrimSpace(code)
		meta := ui.NewSignal("")
		detail := ui.NewAsync(func() string { return code },
			func(ctx context.Context, key string) (IndexDetail, error) {
				return svc.IndexDetail(ctx, key)
			})
		ui.Column().Style(style.Of(shellPageStyle, style.Grow(1), style.MinHeight(0))).Children(func() {
			PageHeader("指数详情", func() string { return meta.Get() }, func() {
				ui.Button("返回首页").OnClick(func() {
					if navigate != nil {
						navigate(shell.RouteHome)
					}
				})
			})
			ui.ScrollView().Style(style.Of(
				style.Width(style.Fill), style.Grow(1), style.MinHeight(0), style.Gap(16),
			)).Children(func() {
				OfflineBanner(svc)
				ui.Errored(func(err error, reset func()) {
					ErrorState(err, reset)
				}, func() {
					ui.Loading(func() {
						LoadingRows(3)
					}, func() {
						ui.Watch(func() string {
							d := detail.Get()
							return fmt.Sprintf("%s|%s|%s", d.Quote.Code, d.Quote.Date, d.Note)
						}, func(_, _ string) { meta.Set(indexDetailMeta(detail.Peek())) })
						ui.Dynamic(func() {
							d := detail.Get()
							if d.Quote.Code == "" && len(d.History) == 0 {
								return
							}
							indexDetailBody(d)
						})
					})
				})
			})
		})
	}
}

// indexDetailMeta is the subtitle of the detail page: the index name, its
// code and the data date.
func indexDetailMeta(d IndexDetail) string {
	if d.Quote.Code == "" {
		return ""
	}
	line := d.Quote.Name + " · " + d.Quote.Code
	if d.Quote.Date != "" {
		line += " · 数据日期 " + d.Quote.Date
	}
	return line
}

// indexDetailBody is what the detail page shows once the data has landed:
// the quote tiles, the daily chart and the recent trading days.
func indexDetailBody(d IndexDetail) {
	q := d.Quote
	changeColor := priceHex(q.ChangePct)
	ui.Row().Style(style.Of(style.Width(style.Fill), style.Gap(12), style.Align(style.Center), style.Wrap(true))).Children(func() {
		ui.Text(q.Name).Style(style.Of(
			style.FontSize(20), style.FontWeight(style.Bold), style.TextColor(shell.Text),
		))
		ui.Text(fmt.Sprintf("%s · %s", q.Code, orDash(q.Date))).Style(shellMutedText)
	})
	if strings.TrimSpace(d.Note) != "" {
		StatusBanner("attention", func() string { return d.Note })
	}
	ui.Row().Style(style.Of(style.Width(style.Fill), style.Gap(12), style.Wrap(true), style.Align(style.Stretch))).Children(func() {
		StatTile("最新点位", fmt.Sprintf("%.2f", q.Close), func() string { return changeColor })
		StatTile("涨跌额", fmt.Sprintf("%+.2f", q.Change), func() string { return changeColor })
		StatTile("涨跌幅", fmt.Sprintf("%+.2f%%", q.ChangePct), func() string { return changeColor })
		StatTile("今开", fmt.Sprintf("%.2f", q.Open), func() string { return priceHex(q.Open - q.PrevClose) })
		StatTile("最高", fmt.Sprintf("%.2f", q.High), func() string { return priceHex(q.High - q.PrevClose) })
		StatTile("最低", fmt.Sprintf("%.2f", q.Low), func() string { return priceHex(q.Low - q.PrevClose) })
		StatTile("昨收", fmt.Sprintf("%.2f", q.PrevClose), nil)
		StatTile("成交量", formatIndexVolume(q.Volume), nil)
		StatTile("成交额", formatIndexAmount(q.Amount), nil)
		if q.UpCount+q.DownCount > 0 {
			StatTile("上涨 / 下跌", fmt.Sprintf("%d / %d", q.UpCount, q.DownCount), nil)
		}
	})
	if len(d.Series.Points) > 0 {
		SectionCard("日线走势", "滚轮缩放 · 拖动平移 · 悬停查看十字光标 · 双击回到最新", func() {
			series := d.Series
			zoom := newChartZoom()
			klineChart(func() KlineSeries { return series }, func() *chartZoom { return zoom }, 360, true)
		})
	}
	if len(d.History) > 0 {
		indexHistoryCard(d.History)
	}
}

// indexHistoryCard lists the recent trading days of the index, newest first.
func indexHistoryCard(history []IndexBarPoint) {
	const limit = 20
	start := len(history) - limit
	if start < 0 {
		start = 0
	}
	recent := history[start:]
	ui.Column().Style(shellCardStyle).Children(func() {
		ui.Text(fmt.Sprintf("最近 %d 个交易日", len(recent))).Style(shellSectionTitle)
		ui.ScrollView().Style(style.Of(style.Width(style.Fill), style.MaxHeight(380))).Children(func() {
			ui.Column().Style(style.Of(style.Width(style.Fill), style.Gap(2))).Children(func() {
				row := func(cells []string, colors []style.Color, bold bool) {
					ui.Row().Style(style.Of(
						style.Width(style.Fill), style.Gap(8), style.Padding(4, 6),
						style.BorderColor(shell.Border), style.BorderWidth(1),
					)).Children(func() {
						for i, cell := range cells {
							attrs := []style.Attr{
								style.FontSize(shell.FontMuted), style.Font(monoFont),
								style.NoWrap(true),
							}
							if i == 0 {
								attrs = append(attrs, style.Width(96), style.TextAlign(style.Start))
							} else {
								attrs = append(attrs, style.Grow(1), style.MinWidth(52), style.TextAlign(style.End))
							}
							if bold {
								attrs = append(attrs, style.FontWeight(style.Bold), style.TextColor(shell.TextMuted))
							} else if len(colors) > i {
								attrs = append(attrs, style.TextColor(colors[i]))
							} else {
								attrs = append(attrs, style.TextColor(shell.Text))
							}
							ui.Text(cell).Style(style.Of(attrs...))
						}
					})
				}
				row([]string{"日期", "开盘", "最高", "最低", "收盘", "涨跌幅", "成交量", "成交额"}, nil, true)
				for i := len(recent) - 1; i >= 0; i-- {
					b := recent[i]
					color := priceColorOf(b.ChangePct)
					row([]string{
						b.Date,
						fmt.Sprintf("%.2f", b.Open),
						fmt.Sprintf("%.2f", b.High),
						fmt.Sprintf("%.2f", b.Low),
						fmt.Sprintf("%.2f", b.Close),
						fmt.Sprintf("%+.2f%%", b.ChangePct),
						formatIndexVolume(b.Volume),
						formatIndexAmount(b.Amount),
					}, []style.Color{shell.TextMuted, shell.Text, shell.Text, shell.Text, color, color, shell.Text, shell.Text}, false)
				}
			})
		})
	})
}

// priceHex is the quote color of a change in the hex form the stat tiles
// take: red for a rise, green for a fall, neutral for flat (ADR-0001).
func priceHex(delta float64) string {
	switch {
	case delta > 0:
		return "#ef4444"
	case delta < 0:
		return "#22c55e"
	default:
		return "#cbd5e1"
	}
}

// formatIndexVolume writes an index volume in 亿手, 万手 or 手.
func formatIndexVolume(volume float64) string {
	switch {
	case volume >= 1e8:
		return fmt.Sprintf("%.2f 亿手", volume/1e8)
	case volume >= 1e4:
		return fmt.Sprintf("%.2f 万手", volume/1e4)
	}
	return fmt.Sprintf("%.0f 手", volume)
}

// formatIndexAmount writes an index turnover in 亿元, 万元 or 元.
func formatIndexAmount(amount float64) string {
	switch {
	case amount >= 1e8:
		return fmt.Sprintf("%.2f 亿元", amount/1e8)
	case amount >= 1e4:
		return fmt.Sprintf("%.2f 万元", amount/1e4)
	}
	return fmt.Sprintf("%.0f 元", amount)
}
