package desktop

import (
	"context"
	"fmt"
	"strings"

	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/sjzsdu/tongstock/internal/desktop/shell"
)

// UniverseService is what the securities master page reads.
type UniverseService interface {
	Universe(query string) (UniverseView, error)
}

// PageUniverse is the read model id of the securities master page.
const PageUniverse = "universe"

// UniversePage is 证券主数据: the local master, searchable.
func UniversePage(svc UniverseService, navigate func(string)) shell.Page {
	return func(string) {
		revision := ui.NewSignal(0)
		query := ui.NewSignal("")
		view := ui.NewAsync(func() string {
			return fmt.Sprintf("%d|%s", revision.Get(), query.Peek())
		}, func(ctx context.Context, key string) (UniverseView, error) {
			_, q, _ := strings.Cut(key, "|")
			return svc.Universe(q)
		})
		refresh := func() { revision.Update(func(n int) int { return n + 1 }) }

		ui.Column().Style(shellPageStyle).Children(func() {
			pageHead("证券主数据", refresh)
			formCard("查询", "按代码或名称过滤；留空显示全部（最多 500 行）。", func() {
				ui.Row().Style(style.Of(style.Width(style.Fill), style.Gap(8), style.Align(style.Center))).Children(func() {
					ui.TextInput(query).Placeholder("600519 / 茅台").Label("查询")
					ui.PrimaryButton("查询").OnClick(refresh)
				})
			})
			ui.Errored(func(err error, reset func()) {
				ui.Text(err.Error()).Style(shellErrorText)
				ui.Button("重试").OnClick(reset)
			}, func() {
				ui.Loading(func() {
					ui.Text("正在读取证券主数据…").Style(shellMutedText)
				}, func() {
					ui.Text(func() string {
						v := view.Get()
						parts := make([]string, 0, len(v.Exchanges))
						for _, exchange := range []string{"sh", "sz", "bj"} {
							if n, ok := v.Exchanges[exchange]; ok {
								parts = append(parts, fmt.Sprintf("%s %d", exchange, n))
							}
						}
						if len(parts) == 0 {
							for exchange, n := range v.Exchanges {
								parts = append(parts, fmt.Sprintf("%s %d", exchange, n))
							}
						}
						return fmt.Sprintf("共 %d 只 · %s · 当前显示 %d 行",
							v.Total, strings.Join(parts, " / "), len(v.Rows))
					}).Style(shellMutedText)
					pageTable(
						[]PageColumn{
							{"code", "代码"}, {"name", "名称"}, {"exchange", "交易所"},
							{"price", "现价"}, {"change", "涨跌幅"}, {"cap", "流通市值"}, {"updated", "更新"},
						},
						func() []PageRow {
							v := view.Get()
							out := make([]PageRow, 0, len(v.Rows))
							for _, row := range v.Rows {
								out = append(out, pageRow(map[string]string{
									"code": row.Code, "name": row.Name, "exchange": row.Exchange,
									"price":  fmt.Sprintf("%.2f", row.Price),
									"change": fmt.Sprintf("%+.2f%%", row.ChangePct),
									"cap":    fmt.Sprintf("%.2f", row.MarketCap), "updated": row.Updated,
								}))
							}
							return out
						}, PageUniverse, navigate)
					ui.Show(func() bool { return view.Get().Note != "" }, func() {
						ui.Column().Style(shellCardStyle).Children(func() {
							ui.Text(func() string { return view.Get().Note }).Style(shellBodyText)
						})
					})
				})
			})
		})
	}
}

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

// BlockService is what the block page reads.
type BlockService interface {
	Blocks(file string) ([]BlockRow, error)
	BlockMembers(file, query string) ([]BlockMemberRow, error)
	BlocksOfStock(code string) ([]BlockMemberRow, error)
}

// blockBrowserMode is what the block page shows: the list of blocks, the
// members of a named block, or the blocks of one stock.
const (
	blockModeList = iota
	blockModeMembers
	blockModeOwnership
)

// BlocksPage is 板块: files, blocks, members and ownership.
func BlocksPage(svc BlockService) shell.Page {
	return func(string) {
		files := BlockFiles()
		fileLabels := make([]string, 0, len(files))
		fileValues := make([]string, 0, len(files))
		for _, file := range files {
			fileLabels = append(fileLabels, file.Name)
			fileValues = append(fileValues, file.File)
		}
		fileIndex := ui.NewSignal(0)
		file := func() string {
			i := fileIndex.Get()
			if i < 0 || i >= len(fileValues) {
				return fileValues[0]
			}
			return fileValues[i]
		}
		mode := ui.NewSignal(blockModeList)
		query := ui.NewSignal("")
		code := ui.NewSignal("")
		revision := ui.NewSignal(0)
		blocks := ui.NewAsync(func() string {
			return fmt.Sprintf("%d|%s|%d|%s", revision.Get(), file(), mode.Get(), query.Peek())
		}, func(ctx context.Context, key string) ([]BlockRow, error) {
			parts := strings.Split(key, "|")
			if len(parts) < 3 || parts[2] != "0" {
				return nil, nil
			}
			return svc.Blocks(parts[1])
		})
		members := ui.NewAsync(func() string {
			return fmt.Sprintf("%d|%s|%d|%s|%s", revision.Get(), file(), mode.Get(), query.Peek(), code.Peek())
		}, func(ctx context.Context, key string) ([]BlockMemberRow, error) {
			parts := strings.Split(key, "|")
			if len(parts) < 5 {
				return nil, nil
			}
			switch parts[2] {
			case "1":
				return svc.BlockMembers(parts[1], parts[3])
			case "2":
				return svc.BlocksOfStock(parts[4])
			default:
				return nil, nil
			}
		})
		refresh := func() { revision.Update(func(n int) int { return n + 1 }) }

		ui.Column().Style(shellPageStyle).Children(func() {
			pageHead("板块", refresh)
			formCard("板块文件与查询", "板块文件决定分类口径；成分查询支持模糊名称。", func() {
				ui.Tabs(fileIndex, fileLabels...)
				ui.Row().Style(style.Of(style.Width(style.Fill), style.Gap(8), style.Wrap(true), style.Align(style.Center))).Children(func() {
					ui.TextInput(query).Placeholder("银行 / 半导体").Label("板块名称")
					ui.TextInput(code).Placeholder("600519").Label("股票代码")
				})
				ui.Row().Style(style.Of(style.Width(style.Fill), style.Gap(8), style.Wrap(true))).Children(func() {
					ui.PrimaryButton("列出板块").OnClick(func() { mode.Set(blockModeList); refresh() })
					ui.Button("查询成分股").OnClick(func() { mode.Set(blockModeMembers); refresh() })
					ui.Button("查股票归属").OnClick(func() { mode.Set(blockModeOwnership); refresh() })
				})
			})
			ui.Errored(func(err error, reset func()) {
				ui.Text(err.Error()).Style(shellErrorText)
				ui.Button("重试").OnClick(reset)
			}, func() {
				ui.Loading(func() {
					ui.Text("正在读取板块…").Style(shellMutedText)
				}, func() {
					ui.Show(func() bool { return mode.Get() == blockModeList }, func() {
						ui.Text(func() string {
							return fmt.Sprintf("文件 %s · %d 个板块", file(), len(blocks.Get()))
						}).Style(shellMutedText)
						pageTable(
							[]PageColumn{{"name", "板块"}, {"type", "类型"}, {"count", "成分股数"}, {"example", "示例代码"}},
							func() []PageRow {
								out := make([]PageRow, 0, len(blocks.Get()))
								for _, row := range blocks.Get() {
									out = append(out, pageRow(map[string]string{
										"name": row.Name, "type": fmt.Sprintf("%d", row.Type),
										"count": fmt.Sprintf("%d", row.Count), "example": row.Example,
									}))
								}
								return out
							}, "", nil)
					})
					ui.Show(func() bool { return mode.Get() != blockModeList }, func() {
						pageTable(
							[]PageColumn{{"block", "板块"}, {"code", "代码"}, {"name", "名称"}},
							func() []PageRow {
								out := make([]PageRow, 0, len(members.Get()))
								for _, row := range members.Get() {
									out = append(out, pageRow(map[string]string{
										"block": row.Block, "code": row.Code, "name": row.Name,
									}))
								}
								return out
							}, "", nil)
						ui.Show(func() bool { return len(members.Get()) == 0 }, func() {
							noteCard("没有匹配的板块或股票。")
						})
					})
				})
			})
		})
	}
}

// OpsService is what the quality / acceptance page reads and runs.
type OpsService interface {
	QualityVerify(ctx context.Context) ([]GateRow, error)
	Acceptance(ctx context.Context) ([]AcceptanceRow, error)
}

// ReconcileOps is the reconciliation half of the ops page.
type ReconcileOps interface {
	ReconcileAsOf(ctx context.Context, date string) (ActionResult, error)
}

// AutomationOps is the automation half of the ops page: the daily closed
// loop and the unlock of a stuck job.
type AutomationOps interface {
	RunAutomation(ctx context.Context) (ActionResult, error)
	UnlockAutomation(ctx context.Context, snapshotID string) (ActionResult, error)
}

// OpsPage is 质量与验收: the gate configuration, the quick verification and
// the lineage of the formal database.
func OpsPage(svc OpsService) shell.Page {
	return func(string) {
		revision := ui.NewSignal(0)
		var gateRows []GateRow
		gates := ui.NewSignal(0)
		acceptance := ui.NewAsync(func() int { return revision.Get() }, func(ctx context.Context, _ int) ([]AcceptanceRow, error) {
			return svc.Acceptance(ctx)
		})
		message := ui.NewSignal("")
		errText := ui.NewSignal("")
		running := ui.NewSignal(false)

		verify := func() {
			running.Set(true)
			message.Set("正在运行数据质量与回测黄金集…")
			c := ui.Current()
			go func() {
				rows, err := svc.QualityVerify(context.Background())
				c.Post(func() {
					running.Set(false)
					if err != nil {
						errText.Set(err.Error())
						return
					}
					errText.Set("")
					gateRows = rows
					gates.Update(func(n int) int { return n + 1 })
					message.Set(fmt.Sprintf("快速验证完成：%d 个门", len(rows)))
				})
			}()
		}
		reverify := func() {
			errText.Set("")
			message.Set("正在重跑验收…")
			revision.Update(func(n int) int { return n + 1 })
		}

		ui.Column().Style(shellPageStyle).Children(func() {
			pageHead("质量与验收", nil)
			formCard("质量门", "配置来自质量门默认配置；快速验证只跑数据质量与回测黄金集两个门。", func() {
				ui.Row().Style(style.Of(style.Width(style.Fill), style.Gap(8), style.Wrap(true))).Children(func() {
					ui.PrimaryButton("运行快速验证").Disabled(func() bool { return running.Get() }).OnClick(verify)
					ui.Button("重跑验收").OnClick(reverify)
				})
				feedbackLine(message, errText)
				pageTable(
					[]PageColumn{{"name", "质量门"}, {"status", "配置"}},
					func() []PageRow {
						out := make([]PageRow, 0, len(QualityGates()))
						for _, gate := range QualityGates() {
							out = append(out, pageRow(map[string]string{"name": gate.Name, "status": gate.Status}))
						}
						return out
					}, "", nil)
				ui.Show(func() bool { return gates.Get() > 0 }, func() {
					pageTable(
						[]PageColumn{{"name", "验证项"}, {"status", "状态"}, {"score", "得分"}, {"message", "说明"}},
						func() []PageRow {
							out := make([]PageRow, 0, len(gateRows))
							for _, gate := range gateRows {
								out = append(out, pageRow(map[string]string{
									"name": gate.Name, "status": gate.Status,
									"score": fmt.Sprintf("%.1f", gate.Score), "message": gate.Message,
								}))
							}
							return out
						}, "", nil)
				})
			})
			if ops, ok := svc.(AutomationOps); ok {
				automationCard(ops)
			}
			if ops, ok := svc.(ReconcileOps); ok {
				reconcileCard(ops)
			}
			ui.Errored(func(err error, reset func()) {
				ui.Text(err.Error()).Style(shellErrorText)
				ui.Button("重试").OnClick(reset)
			}, func() {
				ui.Loading(func() {
					ui.Text("正在核对验收链路…").Style(shellMutedText)
				}, func() {
					pageTable(
						[]PageColumn{{"check", "检查项"}, {"value", "值"}, {"status", "状态"}},
						func() []PageRow {
							out := make([]PageRow, 0, len(acceptance.Get()))
							for _, row := range acceptance.Get() {
								out = append(out, pageRow(map[string]string{
									"check": row.Check, "value": row.Value, "status": row.Status,
								}))
							}
							return out
						}, "", nil)
					ui.Text("验收证明软件链路与血缘，不承诺未来收益。").Style(shellMutedText)
				})
			})
		})
	}
}

// automationCard runs the daily closed loop and releases a stuck lock.
func automationCard(ops AutomationOps) {
	snapshotID := ui.NewSignal("")
	running := ui.NewSignal(false)
	message := ui.NewSignal("")

	act := func(run func() (ActionResult, error)) {
		running.Set(true)
		c := ui.Current()
		go func() {
			out, err := run()
			c.Post(func() {
				running.Set(false)
				if err != nil {
					message.Set("失败：" + err.Error())
					return
				}
				message.Set(out.Summary)
			})
		}()
	}

	formCard("每日闭环", "在最新 frozen + ready 快照上跑选股、持仓判断和提醒；任务锁卡住时先解锁。", func() {
		ui.Row().Style(style.Of(style.Width(style.Fill), style.Gap(8), style.Wrap(true), style.Align(style.Center))).Children(func() {
			ui.TextInput(snapshotID).Placeholder("快照 ID（解锁时填）").Label("快照 ID")
			ui.PrimaryButton("运行每日闭环").Disabled(func() bool { return running.Get() }).OnClick(func() {
				act(func() (ActionResult, error) {
					return ops.RunAutomation(context.Background())
				})
			})
			ui.Button("解锁任务锁").Disabled(func() bool { return running.Get() }).OnClick(func() {
				id := snapshotID.Peek()
				act(func() (ActionResult, error) {
					return ops.UnlockAutomation(context.Background(), id)
				})
			})
		})
		ui.Text(func() string { return message.Get() }).Style(shellMutedText)
	})
}

// reconcileCard compares the frozen snapshot path with the as-of path for
// one trading day.
func reconcileCard(ops ReconcileOps) {
	date := ui.NewSignal("")
	running := ui.NewSignal(false)
	message := ui.NewSignal("")
	run := func() {
		if strings.TrimSpace(date.Peek()) == "" {
			message.Set("请输入交易日 YYYY-MM-DD")
			return
		}
		running.Set(true)
		message.Set("正在对账…")
		want := date.Peek()
		c := ui.Current()
		go func() {
			out, err := ops.ReconcileAsOf(context.Background(), want)
			c.Post(func() {
				running.Set(false)
				if err != nil {
					message.Set("对账失败：" + err.Error())
					return
				}
				message.Set(out.Summary + "　" + out.Detail)
			})
		}()
	}
	formCard("对账诊断", "同一交易日对比冻结快照路径与 as-of 读取路径；不写入正式结果。", func() {
		ui.Row().Style(style.Of(style.Width(style.Fill), style.Gap(8), style.Wrap(true), style.Align(style.Center))).Children(func() {
			ui.TextInput(date).Placeholder("2026-12-18").Label("交易日")
			ui.PrimaryButton("运行对账").Disabled(func() bool { return running.Get() }).OnClick(run)
		})
		ui.Text(func() string { return message.Get() }).Style(shellMutedText)
	})
}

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
