package desktop

import (
	"context"
	"fmt"
	"strconv"
	"strings"

	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/sjzsdu/tongstock/internal/dashboard"
	"github.com/sjzsdu/tongstock/internal/selection"
)

// DataService is the view-facing contract. *Facade implements it; tests use a
// fake so views can run without a database or TDX connection.
type DataService interface {
	Today(ctx context.Context) (*dashboard.Today, error)
	StockDetail(ctx context.Context, code string) (StockDetail, error)
	SellQueue(ctx context.Context) (SellQueue, error)
	IsOffline() bool
}

// SyncService drives the long sync task. The real implementation is
// *SyncController; tests provide an in-memory one.
type SyncService interface {
	Start(codes []string) (<-chan SyncProgress, error)
	Cancel()
}

// BulkSyncService is the optional half of the sync card: the one-click
// bootstrap of a database that has no securities master yet. Views ask for it
// with a type assertion so a fake sync service keeps working.
type BulkSyncService interface {
	StartAll() (<-chan SyncProgress, error)
}

var (
	pageStyle   = style.Of(style.Width(style.Fill), style.Height(style.Fill), style.Padding(20), style.Gap(12))
	titleStyle  = style.Of(style.FontSize(22), style.FontWeight(style.Bold))
	labelStyle  = style.Of(style.FontSize(12), style.TextColor(style.Palette.TextMuted))
	dangerStyle = style.Of(style.TextColor(style.Palette.Danger))
	rowStyle    = style.Of(style.Width(style.Fill), style.Gap(12))
	cardStyle   = style.Of(style.Width(style.Fill), style.Padding(10), style.Gap(4))
)

// line makes a text element whose content follows the async value. MyGo views
// run once, so every value read from an Async must be inside such a binding.
func line(fn func() string) ui.Element {
	return ui.Text(fn)
}

// TodayView is the 今日决策 window. It shows the same dashboard read model as
// the CLI, plus a cancellable sync task with visible progress.
func TodayView(svc DataService, sync SyncService) func() {
	return func() {
		codes := ui.NewSignal("")
		progress := ui.NewSignal("")
		running := ui.NewSignal(false)
		revision := ui.NewSignal(0)
		c := ui.Current()

		startSync := func() {
			list := strings.FieldsFunc(codes.Peek(), func(r rune) bool {
				return r == ',' || r == ' ' || r == '\n' || r == '\t'
			})
			ch, err := sync.Start(list)
			if err != nil {
				progress.Set(err.Error())
				return
			}
			running.Set(true)
			go func() {
				for p := range ch {
					msg := p.Message
					if p.Err != "" && p.Err != "canceled" {
						msg += "（" + p.Err + "）"
					}
					update := p
					c.Post(func() {
						progress.Set(fmt.Sprintf("%d/%d %s", update.Done, update.Total, msg))
						if update.Ended {
							running.Set(false)
							revision.Update(func(n int) int { return n + 1 })
						}
					})
				}
			}()
		}

		today := ui.NewAsync(func() int { return revision.Get() }, func(ctx context.Context, _ int) (*dashboard.Today, error) {
			return svc.Today(ctx)
		})

		ui.Column().Style(pageStyle).Children(func() {
			ui.Row().Style(style.Gap(12)).Children(func() {
				ui.Text("今日决策").Style(titleStyle)
				ui.Button("刷新").OnClick(func() { revision.Update(func(n int) int { return n + 1 }) })
			})
			if svc.IsOffline() {
				ui.Text("离线模式：当前只显示本地缓存，联网后重启可刷新。").Style(dangerStyle)
			}
			ui.Errored(func(err error, reset func()) {
				ui.Text("加载失败：" + err.Error()).Style(dangerStyle)
				ui.Button("重试").OnClick(reset)
			}, func() {
				ui.Loading(func() {
					ui.Text("正在加载今日决策…").Style(labelStyle)
				}, func() {
					ui.Row().Style(style.Gap(12)).Children(func() {
						line(func() string {
							t := today.Get()
							if t == nil {
								return ""
							}
							return fmt.Sprintf("数据日期 %s", t.Data.LatestKlineDate)
						})
						line(func() string {
							t := today.Get()
							if t == nil {
								return ""
							}
							return fmt.Sprintf("快照 %s · %s", t.Data.LatestSnapshotID, t.Data.SnapshotStatus)
						})
					})
					line(func() string {
						t := today.Get()
						if t == nil {
							return ""
						}
						return fmt.Sprintf("方法：验证 %d · 观察 %d · 系统健康 %s",
							t.Methods.Verified, t.Methods.Observing, t.Health.Overall)
					})
					line(func() string {
						t := today.Get()
						if t == nil {
							return ""
						}
						return fmt.Sprintf("持仓 %d 只 · 紧急动作 %d · 最近决策 %s",
							t.Positions.HoldingCount, t.Positions.UrgentActions, t.Positions.LatestRunDate)
					})
					line(func() string {
						t := today.Get()
						if t == nil || t.Empty.Reason == "" || t.Empty.Reason == dashboard.ReasonHasCandidates {
							return ""
						}
						return fmt.Sprintf("空榜单原因：%s — %s", t.Empty.Title, t.Empty.Message)
					}).Style(labelStyle)
					ui.For(func() []dashboard.WorkLogLine {
						t := today.Get()
						if t == nil || !t.WorkLog.Available {
							return nil
						}
						if len(t.WorkLog.Lines) > 5 {
							return t.WorkLog.Lines[:5]
						}
						return t.WorkLog.Lines
					}, func(l dashboard.WorkLogLine) string { return l.Key }, func(l dashboard.WorkLogLine) {
						line(func() string { return fmt.Sprintf("工作日志 %s %s: %d", l.Label, l.Detail, l.Value) }).Style(labelStyle)
					})
					line(func() string {
						t := today.Get()
						if t == nil || t.Selection == nil {
							return ""
						}
						return fmt.Sprintf("选股 %s · 候选 %d · 买入 %d",
							t.Selection.SnapshotDate, t.Selection.CandidateCount, t.Selection.BuyCount)
					})
					ui.ScrollView().Style(style.Grow(1), style.Gap(6)).Children(func() {
						ui.For(func() []selection.Candidate {
							t := today.Get()
							if t == nil || t.Selection == nil {
								return nil
							}
							return t.Selection.Candidates
						}, func(c selection.Candidate) string { return c.SnapshotID + "/" + c.Code }, func(c selection.Candidate) {
							ui.Row().Style(rowStyle).Children(func() {
								line(func() string { return fmt.Sprintf("#%d %s %s", c.Rank, c.Code, c.Action) })
								line(func() string { return fmt.Sprintf("得分 %.1f", c.Score) })
								line(func() string { return fmt.Sprintf("数据日期 %s", c.DataDate) }).Style(labelStyle)
							})
						})
					})
				})
			})

			ui.Row().Style(style.Gap(8)).Children(func() {
				ui.Text("同步代码").Style(labelStyle)
				ui.TextInput(codes).Placeholder("000001,600519").Label("同步代码输入")
				ui.PrimaryButton("同步数据").Disabled(func() bool { return running.Get() }).OnClick(startSync)
				ui.Button("取消同步").Disabled(func() bool { return !running.Get() }).OnClick(func() { sync.Cancel() })
			})
			ui.Text(func() string {
				v := progress.Get()
				if v == "" {
					return "同步进度：空闲"
				}
				return "同步进度：" + v
			}).Style(labelStyle)
		})
	}
}

// StockDetailView is the 个股详情 window. It reads quote / daily K-line /
// finance through the unified stockdata service, the same path as the CLI.
func StockDetailView(svc DataService) func() {
	return func() {
		code := ui.NewSignal("000001")
		revision := ui.NewSignal(0)
		queryKey := func() string {
			return strings.TrimSpace(code.Get()) + "|" + strconv.Itoa(revision.Get())
		}
		detail := ui.NewAsync(queryKey, func(ctx context.Context, key string) (StockDetail, error) {
			c, _, _ := strings.Cut(key, "|")
			return svc.StockDetail(ctx, c)
		})
		query := func() { revision.Update(func(n int) int { return n + 1 }) }

		ui.Column().Style(pageStyle).Children(func() {
			ui.Text("个股详情").Style(titleStyle)
			ui.Row().Style(style.Gap(8)).Children(func() {
				ui.TextInput(code).Placeholder("股票代码").OnSubmit(query).Label("股票代码")
				ui.PrimaryButton("查询").OnClick(query)
			})
			ui.Errored(func(err error, reset func()) {
				ui.Text("查询失败：" + err.Error()).Style(dangerStyle)
				ui.Button("重试").OnClick(reset)
			}, func() {
				ui.Loading(func() {
					ui.Text("正在读取个股数据…").Style(labelStyle)
				}, func() {
					ui.Row().Style(style.Gap(12)).Children(func() {
						line(func() string {
							d := detail.Get()
							return fmt.Sprintf("%s %s", d.Code, d.Name)
						}).Style(style.FontWeight(style.Bold))
						line(func() string { return fmt.Sprintf("数据日期 %s", detail.Get().DataDate) })
						line(func() string { return fmt.Sprintf("新鲜度 %s", detail.Get().Freshness) })
					})
					ui.Row().Style(style.Gap(12)).Children(func() {
						line(func() string { return fmt.Sprintf("现价 %.2f", detail.Get().Price) })
						line(func() string { return fmt.Sprintf("涨跌幅 %.2f%%", detail.Get().ChangePct) })
						line(func() string { return fmt.Sprintf("昨收 %.2f", detail.Get().LastClose) })
					})
					ui.Row().Style(style.Gap(12)).Children(func() {
						line(func() string { return fmt.Sprintf("开 %.2f", detail.Get().Open) })
						line(func() string { return fmt.Sprintf("高 %.2f", detail.Get().High) })
						line(func() string { return fmt.Sprintf("低 %.2f", detail.Get().Low) })
						line(func() string { return fmt.Sprintf("成交量 %.0f", detail.Get().Volume) })
					})
					line(func() string {
						d := detail.Get()
						return fmt.Sprintf("日K %d 根 · 财务快照：%t", d.KlineCount, d.FinanceAvailable)
					}).Style(labelStyle)
					line(func() string {
						d := detail.Get()
						if d.KlineError == "" && d.FinanceError == "" {
							return ""
						}
						return fmt.Sprintf("子数据读取失败：日K[%s] 财务[%s]", d.KlineError, d.FinanceError)
					}).Style(dangerStyle)
					line(func() string {
						r := detail.Get().Reason
						if r == "" {
							return ""
						}
						return "决策说明: " + r
					}).Style(labelStyle)
				})
			})
		})
	}
}

// SellQueueView is the 持仓卖出 window. It shows the latest immutable
// position-decision run, i.e. the same decisions `tongstock position decide`
// prints.
func SellQueueView(svc DataService) func() {
	return func() {
		revision := ui.NewSignal(0)
		queue := ui.NewAsync(func() int { return revision.Get() }, func(ctx context.Context, _ int) (SellQueue, error) {
			return svc.SellQueue(ctx)
		})
		refresh := func() { revision.Update(func(n int) int { return n + 1 }) }

		ui.Column().Style(pageStyle).Children(func() {
			ui.Row().Style(style.Gap(12)).Children(func() {
				ui.Text("持仓卖出").Style(titleStyle)
				ui.Button("刷新").OnClick(refresh)
			})
			ui.Errored(func(err error, reset func()) {
				ui.Text("加载失败：" + err.Error()).Style(dangerStyle)
				ui.Button("重试").OnClick(reset)
			}, func() {
				ui.Loading(func() {
					ui.Text("正在读取持仓决策…").Style(labelStyle)
				}, func() {
					line(func() string { return queue.Get().Note }).Style(labelStyle)
					line(func() string {
						q := queue.Get()
						created := "未知"
						if !q.CreatedAt.IsZero() {
							created = q.CreatedAt.Format(dateLayout)
						}
						return fmt.Sprintf("决策运行 %s · %s · 快照 %s · 特征 %s · %s",
							q.ID, q.RunHash, q.SnapshotDate, q.FeatureSnapshotID, created)
					}).Style(labelStyle)
					line(func() string {
						q := queue.Get()
						return fmt.Sprintf("引擎 %s · 共 %d 条决策", q.EngineVersion, len(q.Decisions))
					}).Style(labelStyle)
					ui.ScrollView().Style(style.Grow(1), style.Gap(8)).Children(func() {
						ui.For(func() []SellDecision { return queue.Get().Decisions },
							func(d SellDecision) string { return sellDecisionKey(d) },
							func(d SellDecision) {
								ui.Column().Style(cardStyle).Children(func() {
									ui.Textf("%s %s · %s · %s", d.Code, d.Name, d.Action, d.Priority).Style(style.FontWeight(style.Bold))
									ui.Textf("数量 %d · 成本 %.2f · 现价 %.2f · 收益 %.2f%%", d.Quantity, d.Cost, d.CurrentPrice, d.ReturnPct)
									ui.Textf("时限 %s · 价格时间 %s · 可执行 %t · 推断 %t", d.Deadline, d.PriceTime, d.Executable, d.Inferred).Style(labelStyle)
									line(func() string {
										if d.SnapshotID == "" && d.MethodID == "" {
											return ""
										}
										return fmt.Sprintf("依据 快照 %s · 方法 %s · 版本 %s · 选股 %s",
											d.SnapshotID, d.MethodID, d.MethodVersionID, d.SelectionRunID)
									}).Style(labelStyle)
									line(func() string {
										if d.Constraint == "" {
											return ""
										}
										return "约束: " + d.Constraint
									}).Style(labelStyle)
									line(func() string {
										if len(d.Facts) == 0 {
											return ""
										}
										parts := make([]string, 0, len(d.Facts))
										for _, fact := range d.Facts {
											parts = append(parts, fact.Detail)
										}
										return "事实: " + strings.Join(parts, "；")
									}).Style(labelStyle)
									line(func() string {
										if len(d.CounterEvidence) == 0 {
											return ""
										}
										return "反证: " + strings.Join(d.CounterEvidence, "；")
									}).Style(labelStyle)
									ui.Text(d.Explanation).Style(labelStyle)
								})
							})
					})
				})
			})
		})
	}
}

// sellDecisionKey keeps For's keys unique when a code appears more than once.
func sellDecisionKey(d SellDecision) string {
	return d.Code + "|" + d.PriceTime + "|" + strconv.Itoa(d.Quantity)
}
