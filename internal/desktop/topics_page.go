package desktop

import (
	"context"
	"fmt"
	"strings"
	"time"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/sjzsdu/tongstock/internal/desktop/shell"
)

// TopicService is what the news topic page reads.
type TopicService interface {
	HotTopics(ctx context.Context, date string) (TopicView, error)
}

// NewsOps is the news feed maintenance the topic page offers.
type NewsOps interface {
	FetchNews(ctx context.Context) (ActionResult, error)
	ReindexNews(ctx context.Context) (ActionResult, error)
}

// PageTopics is the read model id of the news topic page.
const PageTopics = "topics"

// topicColumns are the columns of the 新闻热点 table.
var topicColumns = []PageColumn{
	{"rank", "排名"}, {"code", "代码"}, {"name", "名称"},
	{"mentions", "提及"}, {"hot", "热度"}, {"sources", "来源"},
}

// TopicsPage is 新闻热点: the hot stocks of one day. The date left empty
// means today; the table sorts by the rank, the mentions or the heat.
// Choosing a row shows why that stock is hot — the representative news
// behind the rank — and a button still opens the stock itself.
func TopicsPage(svc TopicService, navigate func(string)) shell.Page {
	return func(string) {
		date := ui.NewSignal("")
		revision := ui.NewSignal(0)
		meta := ui.NewSignal("")
		selected := ui.NewSignal("")
		chosen := ui.NewSet[string]()
		view := ui.NewAsync(func() string {
			return fmt.Sprintf("%d|%s", revision.Get(), date.Peek())
		}, func(ctx context.Context, key string) (TopicView, error) {
			_, d, _ := strings.Cut(key, "|")
			return svc.HotTopics(ctx, d)
		})
		refresh := func() { revision.Update(func(n int) int { return n + 1 }) }
		rowsOf := func() []PageRow { return topicPageRows(view.Get()) }

		// The header stays put while the body scrolls: a long hot list
		// must be reachable in a short window.
		ui.Column().Style(style.Of(shellPageStyle, style.Grow(1), style.MinHeight(0))).Children(func() {
			PageHeader("新闻热点", func() string { return meta.Get() }, func() {
				ui.Button("刷新").
					Tooltip("按当前日期重新读库、计算榜单；不会抓取新资讯。").
					OnClick(refresh)
			})
			ui.ScrollView().Style(style.Of(
				style.Width(style.Fill),
				style.Grow(1),
				style.MinHeight(0),
				style.Gap(16),
			)).Children(func() {
				SectionCard("查询", "日期留空为今天；非交易日自动回溯到最近交易日。", func() {
					ui.Row().Style(style.Of(style.Width(style.Fill), style.Gap(8), style.Align(style.Center))).Children(func() {
						ui.TextInput(date).Placeholder(fmt.Sprintf("留空为今天（%s）", time.Now().Format(dateLayout))).Label("日期")
						ui.PrimaryButton("查询").OnClick(refresh)
					})
				})
				if ops, ok := svc.(NewsOps); ok {
					newsOpsCard(ops)
				}
				ui.Errored(func(err error, reset func()) {
					ErrorState(err, reset)
				}, func() {
					ui.Watch(func() string {
						return topicMetaText(view.Get())
					}, func(v, _ string) { meta.Set(v) })
					ui.Loading(func() {
						LoadingRows(3)
					}, func() {
						// A wide window puts the list and the "why it's hot"
						// pane side by side; a narrow one stacks them.
						ui.Show(func() bool { return windowWidth() >= shell.NarrowWidth }, func() {
							ui.Row().Style(style.Of(style.Width(style.Fill), style.Grow(1), style.MinHeight(0), style.Gap(12))).Children(func() {
								topicListCard(rowsOf, func() string { return view.Get().Message }, selected, chosen)
								topicDetailCard(selected, func() TopicView { return view.Get() }, navigate)
							})
						})
						ui.Show(func() bool { return windowWidth() < shell.NarrowWidth }, func() {
							ui.Column().Style(style.Of(style.Width(style.Fill), style.Grow(1), style.MinHeight(0), style.Gap(12))).Children(func() {
								topicListCard(rowsOf, func() string { return view.Get().Message }, selected, chosen)
								topicDetailCard(selected, func() TopicView { return view.Get() }, navigate)
							})
						})
					})
				})
			})
		})
	}
}

// topicListCard is the rank table. Choosing a row records its code in
// selected, which is what the detail pane reads to explain the stock.
func topicListCard(rows func() []PageRow, message func() string, selected *ui.Signal[string], chosen *ui.Set[string]) {
	ui.Column().Style(style.Of(style.Width(style.Fill), style.Grow(1), style.MinWidth(0), style.MinHeight(260), shellCardStyle)).Children(func() {
		DeskTable(DeskTableOptions{
			PageID:  PageTopics,
			Columns: topicColumns,
			Rows:    rows,
			Chosen:  chosen,
			OnChosen: func(row PageRow) {
				if code := row.Cells["code"]; code != "" {
					selected.Set(code)
				}
			},
			Cell:       topicCell(),
			FillHeight: true,
			EmptyTitle: "没有热点",
			EmptyHint:  message,
		})
	})
}

// topicDetailCard shows why the chosen stock is hot: the representative
// news that mentioned it, with the original article one click away. Without
// a choice it says how to use the pane instead of showing an empty table.
func topicDetailCard(selected *ui.Signal[string], view func() TopicView, navigate func(string)) {
	rowOf := func() (TopicRow, bool) {
		code := selected.Get()
		if code == "" {
			return TopicRow{}, false
		}
		for _, row := range view().Rows {
			if row.Code == code {
				return row, true
			}
		}
		return TopicRow{}, false
	}
	ui.Column().Style(style.Of(style.Width(style.Fill), style.Grow(1), style.MinWidth(0), style.MinHeight(260), shellCardStyle)).Children(func() {
		ui.Text(func() string {
			if row, ok := rowOf(); ok {
				return fmt.Sprintf("%s %s · 上榜原因", row.Code, row.Name)
			}
			return "上榜原因"
		}).Style(shellSectionTitle)
		ui.Show(func() bool { _, ok := rowOf(); return !ok }, func() {
			ui.Text("在榜单中选中一行，查看它因哪些资讯上榜。").Style(shellMutedText)
		})
		ui.Show(func() bool { _, ok := rowOf(); return ok }, func() {
			ui.Text(func() string {
				row, _ := rowOf()
				return fmt.Sprintf("提及 %d 次 · 热度 %d · 来源 %s", row.Mentions, row.HotScore, orDash(row.Sources))
			}).Style(shellMutedText)
			ui.Show(func() bool {
				row, _ := rowOf()
				return len(row.Headlines) == 0
			}, func() {
				ui.Text("这一天没有可展示的代表新闻。").Style(shellMutedText)
			})
			ui.ScrollView().Style(style.Of(style.Width(style.Fill), style.Grow(1), style.MinHeight(0))).Children(func() {
				ui.For(func() []TopicHeadline {
					row, ok := rowOf()
					if !ok {
						return nil
					}
					return row.Headlines
				}, func(h TopicHeadline) string { return h.Time + "|" + h.Title }, func(h TopicHeadline) {
					topicHeadlineCard(h)
				})
			})
			if navigate != nil {
				ui.Button("查看个股").OnClick(func() {
					if row, ok := rowOf(); ok {
						openStock(navigate, row.Code)
					}
				})
			}
		})
	})
}

// topicHeadlineCard is one representative news item of a hot stock: what
// the article said, where it came from, why it matched, and a way to read it.
func topicHeadlineCard(h TopicHeadline) {
	ui.Column().Style(style.Of(
		style.Width(style.Fill), style.Padding(6, 8), style.Gap(2), style.Radius(6),
		style.Background(shell.Surface),
	)).Children(func() {
		ui.Text(h.Title).Style(style.Of(
			style.FontSize(shell.FontBody), style.FontWeight(style.Bold), style.TextColor(shell.Text),
		))
		ui.Text(fmt.Sprintf("%s · %s%s", orDash(h.Time), orDash(h.Source), topicMatchSuffix(h.Match))).Style(shellMutedText)
		if strings.TrimSpace(h.Summary) != "" {
			ui.Text(h.Summary).Style(shellBodyText)
		}
		if strings.TrimSpace(h.URL) != "" {
			url := h.URL
			ui.Button("打开原文").OnClick(func() { _ = mygo.Shell.OpenExternal(url) })
		}
	})
}

// topicMatchSuffix is the "关联 …" part of a headline's meta line, empty
// when the kernel did not say how the news matched the stock.
func topicMatchSuffix(match string) string {
	match = strings.TrimSpace(match)
	if match == "" {
		return ""
	}
	return " · 关联 " + match
}

// topicMetaText is what the head of the page says: the day it shows and
// the state of the data.
func topicMetaText(v TopicView) string {
	line := fmt.Sprintf("日期 %s · 统计交易日 %s · 状态 %s", v.Date, v.TradingDate, deskNewsStatusLabel(v.Status))
	if v.Fallback {
		line += "（已回溯到最近交易日）"
	}
	if v.SyncedCount > 0 {
		line += fmt.Sprintf(" · 本次抓取 %d 条", v.SyncedCount)
	}
	if v.Message != "" {
		line += " · " + v.Message
	}
	return line
}

// topicPageRows are the rows of the 新闻热点 table.
func topicPageRows(v TopicView) []PageRow {
	out := make([]PageRow, 0, len(v.Rows))
	for _, row := range v.Rows {
		out = append(out, pageRow(map[string]string{
			"rank": fmt.Sprintf("%d", row.Rank), "code": row.Code, "name": row.Name,
			"mentions": fmt.Sprintf("%d", row.Mentions),
			"hot":      fmt.Sprintf("%d", row.HotScore), "sources": row.Sources,
		}))
	}
	return out
}

// topicSourceFirstLimit caps the first source of a short label, so even a
// long name like 21世纪经济报道 cannot crowd the 128px sources column.
const topicSourceFirstLimit = 4

// topicSourcesLabel is the short form of the sources cell: one source shows
// its name, several show a capped first name and the count, so a long list
// never crowds the narrow column. The full list stays on hover.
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

// topicCell renders the cells of the 新闻热点 table. Only the sources cell
// is special: it shows a short label and keeps the full list on hover. Every
// other cell keeps the table's default look. Cells carry no drill click, so
// clicking a row selects it and the detail pane explains why it is hot; the
// way into the stock itself is the button in the detail pane.
func topicCell() func(PageRow, PageColumn) {
	return func(row PageRow, col PageColumn) {
		if col.Key == "sources" {
			joined := strings.TrimSpace(row.Cells["sources"])
			if joined == "" {
				deskCell(deskRow{row: row}, col, "", nil)
				return
			}
			cell := ui.Text(topicSourcesLabel(joined)).Style(style.Of(
				style.FontSize(shell.FontBody),
				style.TextColor(shell.Text),
			))
			cell.Tooltip(joined)
			return
		}
		deskCell(deskRow{row: row}, col, "", nil)
	}
}

// newsOpsHelpLines say what each refresh-like action does. The page has a
// header "刷新" and a maintenance card that also fetches news; without these
// lines a reader cannot tell reading the list from fetching new data.
var newsOpsHelpLines = []string{
	"页首「刷新」= 按当前日期重新读库、重算榜单，不抓取新资讯；改了日期也要用它。",
	"「抓取最新资讯」= 联网抓取快讯入库；抓完再点「刷新」，榜单才会包含新数据。",
	"「重建关联」= 用当前实体规则重做新闻与股票的对应，只在识别规则变化后需要。",
}

// newsOpsCard fetches the news feed now and rebuilds the associations.
func newsOpsCard(ops NewsOps) {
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
			})
		}()
	}
	SectionCard("资讯维护", "抓取新资讯入库、重建新闻与股票的关联；两者都不会自动更新榜单。", func() {
		ui.Column().Style(style.Of(style.Width(style.Fill), style.Gap(4))).Children(func() {
			for _, line := range newsOpsHelpLines {
				ui.Text(line).Style(shellMutedText)
			}
		})
		ui.Row().Style(style.Of(style.Width(style.Fill), style.Gap(8), style.Wrap(true))).Children(func() {
			ui.Button("抓取最新资讯").
				Tooltip("联网抓取全局快讯入库；抓完点页首「刷新」才会更新榜单。").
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
