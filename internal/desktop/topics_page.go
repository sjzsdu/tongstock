package desktop

import (
	"context"
	"fmt"
	"strings"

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

// TopicsPage is 新闻热点: the hot stocks of one day.
func TopicsPage(svc TopicService, navigate func(string)) shell.Page {
	return func(string) {
		date := ui.NewSignal("")
		revision := ui.NewSignal(0)
		view := ui.NewAsync(func() string {
			return fmt.Sprintf("%d|%s", revision.Get(), date.Peek())
		}, func(ctx context.Context, key string) (TopicView, error) {
			_, d, _ := strings.Cut(key, "|")
			return svc.HotTopics(ctx, d)
		})
		refresh := func() { revision.Update(func(n int) int { return n + 1 }) }

		ui.Column().Style(shellPageStyle).Children(func() {
			pageHead("新闻热点", refresh)
			formCard("查询", "日期留空为今天；非交易日自动回溯到最近交易日。", func() {
				ui.Row().Style(style.Of(style.Width(style.Fill), style.Gap(8), style.Align(style.Center))).Children(func() {
					ui.TextInput(date).Placeholder("2026-12-18").Label("日期")
					ui.PrimaryButton("查询").OnClick(refresh)
				})
			})
			if ops, ok := svc.(NewsOps); ok {
				newsOpsCard(ops)
			}
			ui.Errored(func(err error, reset func()) {
				ui.Text(err.Error()).Style(shellErrorText)
				ui.Button("重试").OnClick(reset)
			}, func() {
				ui.Loading(func() {
					ui.Text("正在聚合当日资讯…").Style(shellMutedText)
				}, func() {
					ui.Text(func() string {
						v := view.Get()
						line := fmt.Sprintf("日期 %s · 统计交易日 %s · 状态 %s", v.Date, v.TradingDate, v.Status)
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
					}).Style(shellMutedText)
					pageTable(
						[]PageColumn{
							{"rank", "排名"}, {"code", "代码"}, {"name", "名称"},
							{"mentions", "提及"}, {"hot", "热度"}, {"sources", "来源"},
						},
						func() []PageRow {
							v := view.Get()
							out := make([]PageRow, 0, len(v.Rows))
							for _, row := range v.Rows {
								out = append(out, pageRow(map[string]string{
									"rank": fmt.Sprintf("#%d", row.Rank), "code": row.Code, "name": row.Name,
									"mentions": fmt.Sprintf("%d", row.Mentions),
									"hot":      fmt.Sprintf("%d", row.HotScore), "sources": row.Sources,
								}))
							}
							return out
						}, PageTopics, navigate)
				})
			})
		})
	}
}

// PageTopics is the read model id of the news topic page.
const PageTopics = "topics"

// newsOpsCard fetches the news feed now and rebuilds the associations.
func newsOpsCard(ops NewsOps) {
	message := ui.NewSignal("")
	run := func(fn func(context.Context) (ActionResult, error)) {
		message.Set("正在执行…")
		c := ui.Current()
		go func() {
			out, err := fn(context.Background())
			c.Post(func() {
				if err != nil {
					message.Set("失败：" + err.Error())
					return
				}
				message.Set(out.Summary + "　" + out.Detail)
			})
		}()
	}
	formCard("资讯维护", "抓取全局快讯入库，或用当前实体规则重建新闻与股票的关联。", func() {
		ui.Row().Style(style.Of(style.Width(style.Fill), style.Gap(8), style.Wrap(true))).Children(func() {
			ui.Button("抓取最新资讯").OnClick(func() { run(ops.FetchNews) })
			ui.Button("重建关联").OnClick(func() { run(ops.ReindexNews) })
		})
		ui.Text(func() string { return message.Get() }).Style(shellMutedText)
	})
}
