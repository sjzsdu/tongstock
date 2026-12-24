package desktop

import (
	"context"
	"fmt"
	"strings"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/sjzsdu/tongstock/internal/desktop/shell"
)

// TopicService is what the news topic page reads.
type TopicService interface {
	NewsPage(ctx context.Context, q NewsFeedQuery) (NewsPageView, error)
}

// NewsOps is the news feed maintenance the topic page offers.
type NewsOps interface {
	FetchNews(ctx context.Context) (ActionResult, error)
	ReindexNews(ctx context.Context) (ActionResult, error)
}

// PageTopics is the read model id of the news topic page.
const PageTopics = "topics"

// feedSortLabels and feedSorts stay aligned: the label shown and the value
// passed to the facade.
var (
	feedSorts      = []string{"hot", "time"}
	feedSortLabels = []string{"按热度", "按最新"}
)

// feedSourceOptions is the outlet filter of the media stream; the empty
// value means every outlet.
var feedSourceOptions = []string{
	"", "财联社", "东方财富", "证券时报", "第一财经", "新浪财经",
	"腾讯财经", "雪球", "巨潮资讯", "21世纪经济报道",
}

func feedSourceName(v string) string {
	if v == "" {
		return "全部来源"
	}
	return v
}

// tabNews and tabHot are the two views of 新闻热点: the media stream first,
// the aggregated hot stocks second.
const (
	newsTabStream = iota
	newsTabHot
)

var topicTabLabels = []string{"最新资讯", "热点股票"}

// openArticle opens a news item's original URL. It is a variable so tests can
// capture the URL instead of calling the system browser.
var openArticle = func(url string) { _ = mygo.Shell.OpenExternal(url) }

// TopicsPage is 新闻热点. Entering it prepares the data once (the hot-list
// query refreshes stale news), then shows what a reader actually came for:
// the latest news from every outlet, sortable by heat or time and filterable
// by source, with the day's hot stocks in their own tab as a way into a stock.
func TopicsPage(svc TopicService, navigate func(string)) shell.Page {
	return func(string) {
		rev := ui.NewSignal(0)
		sort := ui.NewSignal(0)
		source := ui.NewSignal("")
		page := ui.NewSignal(1)
		tab := ui.NewSignal(newsTabStream)
		opsOpen := ui.NewSignal(false)
		meta := ui.NewSignal("")

		// The async key covers every input, so changing sort, source or page
		// reloads. Entering the page runs the first load automatically: that
		// first read is what prepares the data, with no manual fetch.
		view := ui.NewAsync(func() string {
			return fmt.Sprintf("%d|%d|%s|%d", rev.Get(), sort.Get(), source.Get(), page.Get())
		}, func(ctx context.Context, key string) (NewsPageView, error) {
			parts := strings.Split(key, "|")
			p, s := 1, 0
			fmt.Sscanf(parts[3], "%d", &p)
			fmt.Sscanf(parts[1], "%d", &s)
			if s < 0 || s >= len(feedSorts) {
				s = 0
			}
			return svc.NewsPage(ctx, NewsFeedQuery{SortBy: feedSorts[s], Source: parts[2], Page: p})
		})
		refresh := func() { rev.Update(func(n int) int { return n + 1 }) }
		setSort := func(_ int) { page.Set(1) }

		// The header and the tab strip stay put; each tab scrolls on its own.
		ui.Column().Style(style.Of(shellPageStyle, style.Grow(1), style.MinHeight(0))).Children(func() {
			// The shell tells the page when data changed; no manual refresh.
			followData(refresh)
			PageHeader("新闻热点", func() string { return meta.Get() })
			ui.Watch(func() string { return newsPageMetaText(view.Get()) }, func(v, _ string) { meta.Set(v) })
			ui.Errored(func(err error, reset func()) {
				ErrorState(err, reset)
			}, func() {
				ui.Loading(func() {
					LoadingRows(3)
				}, func() {
					ui.Row().Style(style.Of(style.Width(style.Fill), style.Align(style.Center))).Children(func() {
						ui.Tabs(tab, topicTabLabels...)
					})
					ui.TabPanels(tab,
						func() {
							ui.ScrollView().Style(style.Of(
								style.Width(style.Fill), style.Grow(1), style.MinHeight(0), style.Gap(16),
							)).Children(func() {
								newsStreamCard(view, sort, source, page, navigate, refresh, setSort)
								if ops, ok := svc.(NewsOps); ok {
									ui.Collapsible("数据管理（抓取资讯 / 重建关联，通常无需手动操作）", opsOpen, func() {
										newsOpsBody(ops, refresh)
									})
								}
							})
						},
						func() {
							ui.ScrollView().Style(style.Of(
								style.Width(style.Fill), style.Grow(1), style.MinHeight(0), style.Gap(16),
							)).Children(func() {
								hotStockCard(view, navigate)
							})
						},
					)
				})
			})
		})
	}
}

// newsStreamCard is the main content: the latest news from every outlet,
// with sorting and source filtering above the list and "load more" below it.
func newsStreamCard(
	view *ui.Async[NewsPageView], sort *ui.Signal[int], source *ui.Signal[string],
	page *ui.Signal[int], navigate func(string), refresh func(), setSort func(int),
) {
	SectionCard("各家媒体最新消息", "进入页面已自动加载；按热度或时间浏览，点关联股票进个股。", func() {
		ui.Row().Style(style.Of(style.Width(style.Fill), style.Gap(8), style.Wrap(true), style.Align(style.Center))).Children(func() {
			ui.Segmented(sort, feedSortLabels...).Tooltip("切换排序后回到第一页")
			ui.SelectNamed(source, feedSourceOptions, feedSourceName).Label("来源")
		})
		// Switching between heat and time returns to the first page.
		ui.Watch(func() int { return sort.Get() }, func(_, _ int) { setSort(sort.Peek()) })
		ui.Column().Style(style.Of(style.Width(style.Fill), style.Gap(8))).Children(func() {
			ui.For(func() []FeedRow { return view.Get().Feed.Rows }, func(r FeedRow) string {
				return r.Time + "|" + r.Title + "|" + r.Source
			}, func(r FeedRow) {
				feedRowCard(r, navigate)
			})
		})
		ui.Show(func() bool {
			v := view.Get()
			return len(v.Feed.Rows) == 0 && v.Message != ""
		}, func() {
			ui.Text(func() string { return view.Get().Message }).Style(shellMutedText)
		})
		ui.Show(func() bool { return view.Get().Feed.HasMore }, func() {
			ui.Button("加载更多").
				Tooltip("再载入 30 条更早的资讯").
				OnClick(func() { page.Update(func(n int) int { return n + 1 }) })
		})
	})
}

// feedRowCard is one news item: where it came from, what it said, and the
// stocks it touched. With a URL the whole card opens the original article —
// no repeated "打开原文" label — while the stock chips still open the stock.
func feedRowCard(r FeedRow, navigate func(string)) {
	u := strings.TrimSpace(r.URL)
	attrs := []style.Attr{
		style.Width(style.Fill), style.Gap(4), style.Padding(8, 10),
		style.Background(shell.Surface), style.BorderColor(shell.Border),
		style.BorderWidth(1), style.Radius(shell.Radius10),
	}
	card := ui.Column().Style(style.Of(attrs...))
	if u != "" {
		// A pointer cursor and a hover border say the card is clickable.
		card = card.Style(style.Of(append(attrs,
			style.Cursor(style.CursorPointer),
			style.Hover(style.BorderColor(shell.Primary)),
		)...))
		article := u
		card = card.Label("打开原文 " + r.Title).OnClick(func() { openArticle(article) })
	}
	card.Children(func() {
		ui.Text(r.Title).Style(style.Of(
			style.FontSize(shell.FontBody), style.FontWeight(style.Bold), style.TextColor(shell.Text),
		))
		ui.Text(fmt.Sprintf("%s · %s · 热度 %d", orDash(r.Source), orDash(r.Time), r.Hot)).Style(shellMutedText)
		if strings.TrimSpace(r.Summary) != "" {
			ui.Text(r.Summary).Style(shellBodyText)
		}
		if len(r.Stocks) > 0 {
			ui.Row().Style(style.Of(style.Width(style.Fill), style.Gap(8), style.Wrap(true), style.Align(style.Center))).Children(func() {
				for _, code := range r.Stocks {
					c := code
					if c != "" {
						ui.Button(stockChipLabel(c, r.StockNames)).OnClick(func() { openStock(navigate, c) })
					}
				}
			})
		}
	})
}

// stockChipLabel is the text of a related-stock chip: the code and its short
// name, or only the code when the name is unknown.
func stockChipLabel(code string, names map[string]string) string {
	code = strings.TrimSpace(code)
	if name := strings.TrimSpace(names[code]); name != "" {
		return code + " " + name
	}
	return code
}

// hotStockCard is the supporting content: the day's hot stocks aggregated
// from the stream. Each tile opens the stock itself on a click, the same way
// the K-line page's recent-stock cards do — no redundant button on the tile.
func hotStockCard(view *ui.Async[NewsPageView], navigate func(string)) {
	SectionCard("今日热点股票", "由资讯聚合而来；点股票卡片进个股详情。", func() {
		ui.Row().Style(style.Of(style.Width(style.Fill), style.Gap(8), style.Wrap(true))).Children(func() {
			ui.For(func() []TopicRow { return view.Get().Topics.Rows }, func(r TopicRow) string {
				return r.Code
			}, func(r TopicRow) {
				card := ui.Column().Style(style.Of(
					style.Width(190), style.Gap(4), style.Padding(10),
					style.Background(shell.Surface), style.BorderColor(shell.Border),
					style.BorderWidth(1), style.Radius(shell.Radius12),
					style.Cursor(style.CursorPointer),
					style.Hover(style.BorderColor(shell.Primary)),
				)).Label("查看个股 " + r.Name)
				if navigate != nil {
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
			})
		})
		ui.Show(func() bool { return len(view.Get().Topics.Rows) == 0 }, func() {
			ui.Text("这一天没有热点股票。").Style(shellMutedText)
		})
	})
}

// topicSourceFirstLimit caps the first source of a short label, so even a
// long name like 21世纪经济报道 cannot crowd a narrow column.
const topicSourceFirstLimit = 4

// topicSourcesLabel is the short form of a source list: one source shows its
// name, several show a capped first name and the count.
func topicSourcesLabel(joined string) string {
	joined = strings.TrimSpace(joined)
	if joined == "" {
		return ""
	}
	parts := strings.Split(joined, "、")
	if len(parts) == 1 {
		return parts[0]
	}
	first := []rune(parts[0])
	if len(first) > topicSourceFirstLimit {
		first = first[:topicSourceFirstLimit]
	}
	return fmt.Sprintf("%s… 等 %d 个", string(first), len(parts))
}

// newsPageMetaText is the head line: when the data was refreshed, how much
// there is, and the state of the read.
func newsPageMetaText(v NewsPageView) string {
	line := "进入页面已自动加载"
	if v.UpdatedAt != "" {
		line = "更新于 " + v.UpdatedAt
	}
	line += fmt.Sprintf(" · 资讯 %d 条", v.Feed.Total)
	if v.Topics.TradingDate != "" {
		line += " · 热点交易日 " + v.Topics.TradingDate
	}
	if v.Status != "" {
		line += " · 状态 " + v.Status
	}
	return line
}

// newsOpsHelpLines say what each refresh-like action does. The page has no
// manual refresh in the header now (the shell reloads on data changes), so
// these lines explain why the maintenance buttons are rarely needed.
var newsOpsHelpLines = []string{
	"进入页面已自动读取资讯与榜单；抓取或重建完成后会自动重新加载。",
	"「抓取最新资讯」= 联网抓取快讯入库，完成后自动重新加载。",
	"「重建关联」= 用当前实体规则重做新闻与股票的对应，只在识别规则变化后需要。",
}

// newsOpsCard is the news maintenance controls used by the ops page. done
// runs after a fetch or reindex so that page reloads its diagnostics.
// It is kept here (not renamed) because ops_page.go calls it by this name.
func newsOpsCard(ops NewsOps, done func()) {
	message := ui.NewSignal("")
	running := ui.NewSignal(false)
	run := func(name string, fn func(context.Context) (ActionResult, error)) {
		running.Set(true)
		message.Set(name + "…")
		c := ui.Current()
		go func() {
			out, err := fn(context.Background())
			c.Post(func() {
				running.Set(false)
				if err != nil {
					message.Set("失败：" + err.Error())
					return
				}
				message.Set(out.Summary + "　" + out.Detail)
				if done != nil {
					done()
				}
			})
		}()
	}
	SectionCard("资讯维护", "抓取全局快讯入库，或用当前实体规则重建新闻与股票的关联。", func() {
		ui.Column().Style(style.Of(style.Width(style.Fill), style.Gap(4))).Children(func() {
			for _, line := range newsOpsHelpLines {
				ui.Text(line).Style(shellMutedText)
			}
		})
		ui.Row().Style(style.Of(style.Width(style.Fill), style.Gap(8), style.Wrap(true))).Children(func() {
			ui.Button("抓取最新资讯").
				Tooltip("联网抓取全局快讯入库；完成后自动重新加载。").
				Disabled(func() bool { return running.Get() }).
				OnClick(func() { run("正在抓取最新资讯", ops.FetchNews) })
			ui.Button("重建关联").
				Tooltip("用当前实体规则重做新闻与股票的对应，不抓取新资讯。").
				Disabled(func() bool { return running.Get() }).
				OnClick(func() { run("正在重建关联", ops.ReindexNews) })
		})
		ui.Text(func() string { return message.Get() }).Style(shellMutedText)
	})
}

// newsOpsBody is the folded maintenance controls: fetch new news and rebuild
// the news→stock associations. Both are rare, so they stay out of the way.
func newsOpsBody(ops NewsOps, refresh func()) {
	message := ui.NewSignal("")
	running := ui.NewSignal(false)
	run := func(name string, fn func(context.Context) (ActionResult, error)) {
		running.Set(true)
		message.Set(name + "…")
		c := ui.Current()
		go func() {
			out, err := fn(context.Background())
			c.Post(func() {
				running.Set(false)
				if err != nil {
					message.Set("失败：" + err.Error())
					return
				}
				message.Set(out.Summary + "　" + out.Detail)
				refresh()
			})
		}()
	}
	ui.Column().Style(style.Of(style.Width(style.Fill), style.Gap(4))).Children(func() {
		for _, line := range newsOpsHelpLines {
			ui.Text(line).Style(shellMutedText)
		}
		ui.Row().Style(style.Of(style.Width(style.Fill), style.Gap(8), style.Wrap(true))).Children(func() {
			ui.Button("抓取最新资讯").
				Tooltip("联网抓取全局快讯入库；完成后自动重新加载。").
				Disabled(func() bool { return running.Get() }).
				OnClick(func() { run("正在抓取最新资讯", ops.FetchNews) })
			ui.Button("重建关联").
				Tooltip("用当前实体规则重做新闻与股票的对应，不抓取新资讯。").
				Disabled(func() bool { return running.Get() }).
				OnClick(func() { run("正在重建关联", ops.ReindexNews) })
		})
		ui.Text(func() string { return message.Get() }).Style(shellMutedText)
	})
}
