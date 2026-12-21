package desktop

import (
	"context"
	"fmt"
	"strconv"
	"strings"

	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/sjzsdu/tongstock/internal/dashboard"
	"github.com/sjzsdu/tongstock/internal/desktop/shell"
	"github.com/sjzsdu/tongstock/internal/selection"
)

// DashboardService is what the 决策 pages and the settings page read: the
// dashboard read model of the day, the position decisions of the last run
// and the key-value table of the settings. *Facade implements it; headless
// tests use an in-memory fake.
type DashboardService interface {
	Today(ctx context.Context) (*dashboard.Today, error)
	SellQueue(ctx context.Context) (SellQueue, error)
	Page(ctx context.Context, id string) (PageData, error)
}

// MountDashboardPages mounts the 决策 pages and the settings page of the
// shell: 今日决策 (the shell's default route), 持仓卖出 and 配置. The
// candidates of 今日决策 drill into the detail page of a stock.
func MountDashboardPages(sh *shell.Shell, svc DashboardService, sync SyncService) {
	sh.Register(shell.RouteToday, todayPage(svc, sync, sh.Navigate, sh.Refresh))
	positions := SellQueuePage(svc)
	if runner, ok := svc.(PositionRunner); ok {
		positions = sellQueuePage(svc, runner)
	}
	sh.Register(shell.RoutePositions, positions)
	sh.Register(shell.RouteSettings, ListPage(svc, PageSettings, nil))
}

// TodayPage is the page the shell opens on: the three summary cards (方法
// 健康 / 持仓概览 / 选股概览), the card that says why the list is empty,
// the table of the candidates, the sync card and the work log
// (desktop-shell spec §3).
func TodayPage(svc DashboardService, sync SyncService, navigate func(string)) shell.Page {
	return todayPage(svc, sync, navigate, nil)
}

// todayPage is TodayPage plus the callback that refreshes the shell's own
// data date: a full-market sync moves the watermark, and the top bar has to
// follow it without a restart.
func todayPage(svc DashboardService, sync SyncService, navigate func(string), refreshShell func()) shell.Page {
	return func(string) {
		codes := ui.NewSignal("")
		progress := ui.NewSignal("")
		running := ui.NewSignal(false)
		revision := ui.NewSignal(0)

		// follow keeps the progress line of one sync task, and refreshes the
		// page (and the shell) when it ends.
		follow := func(ch <-chan SyncProgress, err error) {
			if err != nil {
				progress.Set(err.Error())
				return
			}
			running.Set(true)
			c := ui.Current()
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
							if refreshShell != nil {
								refreshShell()
							}
						}
					})
				}
			}()
		}

		// startSync runs the sync task and keeps its progress line. The
		// shell's backend watches the same tracked sync, so the dot beside
		// 今日决策 in the sidebar follows it.
		startSync := func() {
			ch, err := sync.Start(syncCodes(codes))
			follow(ch, err)
		}

		// startAll is the one-click bootstrap: securities master → full
		// market daily bars → today's frozen snapshot. A database without a
		// securities master renders every decision page empty, and the
		// per-code sync box cannot fix that.
		startAll := func() {
			bulk, ok := sync.(BulkSyncService)
			if !ok {
				progress.Set("当前内核不支持一键初始化")
				return
			}
			ch, err := bulk.StartAll()
			follow(ch, err)
		}

		today := ui.NewAsync(func() int { return revision.Get() }, func(ctx context.Context, _ int) (*dashboard.Today, error) {
			return svc.Today(ctx)
		})
		refresh := func() { revision.Update(func(n int) int { return n + 1 }) }

		// The page fills the window: the header with its actions stays
		// and the body under it is the only thing that scrolls, so that
		// a window of 960×640 still reaches the last card.
		ui.Column().Style(style.Of(shellPageStyle, style.Grow(1), style.MinHeight(0))).Children(func() {
			PageHeader("今日决策", nil, func() {
				ui.Button("刷新").OnClick(refresh)
			})
			ui.ScrollView().Style(style.Of(
				style.Width(style.Fill),
				style.Grow(1),
				style.MinHeight(0),
				style.Gap(16),
			)).Children(func() {
				OfflineBanner(svc)
				ui.Errored(func(err error, reset func()) {
					ErrorState(err, reset)
				}, func() {
					ui.Loading(func() {
						LoadingRows(3)
					}, func() {
						ui.Show(func() bool { return today.Get() != nil }, func() {
							todaySummaryCards(today)
						})
						todayEmptyCard(today)
						todayCandidates(today, navigate)
						todayWorkLog(today)
					})
				})
				todayActionCards(svc, refresh)
				todaySyncCard(codes, progress, running, sync, startSync, startAll)
			})
		})
	}
}

// syncCodes splits the text of the sync input into the codes to sync.
func syncCodes(codes *ui.Signal[string]) []string {
	return strings.FieldsFunc(codes.Peek(), func(r rune) bool {
		return r == ',' || r == ' ' || r == '\n' || r == '\t'
	})
}

// todaySummaryCards is the line of the three summary cards: 方法健康 /
// 持仓概览 / 选股概览. In a narrow window the line wraps and the cards
// stack (desktop-shell states.md).
func todaySummaryCards(today *ui.Async[*dashboard.Today]) {
	ui.Row().Style(style.Of(
		style.Width(style.Fill),
		style.Gap(12),
		style.Wrap(true),
	)).Children(func() {
		StatTile("方法健康", func() string {
			t := today.Get()
			if t == nil {
				return ""
			}
			return fmt.Sprintf("验证 %d · 观察 %d · 系统健康 %s", t.Methods.Verified, t.Methods.Observing, deskHealthLabel(t.Health.Overall))
		}(), func() string { return "ok" })
		StatTile("持仓概览", func() string {
			t := today.Get()
			if t == nil {
				return ""
			}
			return fmt.Sprintf("持仓 %d 只 · 紧急动作 %d · 最近决策 %s",
				t.Positions.HoldingCount, t.Positions.UrgentActions, orDash(t.Positions.LatestRunDate))
		}(), func() string {
			t := today.Get()
			if t != nil && t.Positions.UrgentActions > 0 {
				return "attention"
			}
			return "ok"
		})
		StatTile("选股概览", func() string {
			t := today.Get()
			if t == nil {
				return ""
			}
			if t.Selection == nil {
				return "暂无选股结果"
			}
			return fmt.Sprintf("%s · 候选 %d · 买入 %d",
				t.Selection.SnapshotDate, t.Selection.CandidateCount, t.Selection.BuyCount)
		}(), func() string { return "ok" })
	})
}

// todayCard is one summary card: its title and one line of facts, which
// follows the read model as it refreshes.
func todayCard(today *ui.Async[*dashboard.Today], title string, facts func(*dashboard.Today) string) {
	ui.Column().Style(shellCardStyle).Children(func() {
		ui.Text(title).Style(style.Of(
			style.FontSize(shell.FontBody),
			style.FontWeight(style.Bold),
			style.TextColor(shell.Text),
		))
		ui.Text(func() string {
			t := today.Get()
			if t == nil {
				return ""
			}
			return facts(t)
		}).Style(shellMutedText)
	})
}

// todayEmptyCard is the card that says why the candidate list is empty,
// with the words of the read model. It only shows when the read model
// names a reason that is not「有候选」.
func todayEmptyCard(today *ui.Async[*dashboard.Today]) {
	ui.Show(func() bool {
		t := today.Get()
		return t != nil && t.Empty.Reason != "" && t.Empty.Reason != dashboard.ReasonHasCandidates
	}, func() {
		ui.Column().Style(shellCardStyle).Children(func() {
			ui.Text(func() string { return today.Get().Empty.Title }).Style(shellBodyText)
			ui.Text(func() string { return today.Get().Empty.Message }).Style(shellMutedText)
		})
	})
}

// todayColumn is one column of the candidate table.
type todayColumn struct{ key, label string }

// todayCandidateColumns are the columns of the candidate table, in order.
var todayCandidateColumns = []todayColumn{
	{"rank", "排名"},
	{"code", "代码"},
	{"action", "动作"},
	{"score", "得分"},
	{"buy_window", "买入窗口"},
	{"position_cap", "仓位上限"},
	{"date", "数据日期"},
}

// todayVisibleColumns drops the data-date column in a narrow window
// (desktop-shell states.md).
func todayVisibleColumns() []todayColumn {
	if windowWidth() >= shell.NarrowWidth {
		return todayCandidateColumns
	}
	out := make([]todayColumn, 0, len(todayCandidateColumns)-1)
	for _, c := range todayCandidateColumns {
		if c.key != "date" {
			out = append(out, c)
		}
	}
	return out
}

// todayCandidates is the table of the candidates of the day: a header row,
// then one row per candidate. A row goes to the detail page of its stock.
func todayCandidates(today *ui.Async[*dashboard.Today], navigate func(string)) {
	ui.Show(func() bool {
		t := today.Get()
		return t != nil && t.Selection != nil && len(t.Selection.Candidates) > 0
	}, func() {
		ui.Column().Style(shellCardStyle).Children(func() {
			ui.Row().Style(style.Of(style.Width(style.Fill), style.Gap(8), style.Align(style.Center))).Children(func() {
				ui.Spacer()
				ui.Button("复制候选代码").OnClick(func() {
					t := today.Get()
					if t == nil || t.Selection == nil {
						return
					}
					codes := make([]string, 0, len(t.Selection.Candidates))
					for _, c := range t.Selection.Candidates {
						codes = append(codes, c.Code)
					}
					ui.Current().Clipboard().SetText(strings.Join(codes, ","))
				})
			})
			// The table keeps an area of its own: in the scroll view of
			// the page a short table would otherwise collapse to the
			// height of its rows (desktop-shell spec §3).
			deskTableArea(func() {
				DeskTable(DeskTableOptions{
					PageID: PageSelection,
					Columns: []PageColumn{
						{"rank", "排名"}, {"code", "代码"}, {"action", "动作"}, {"score", "得分"},
						{"buy_window", "买入窗口"}, {"position_cap", "仓位上限"}, {"date", "数据日期"},
					},
					Rows: func() []PageRow {
						t := today.Get()
						if t == nil || t.Selection == nil {
							return nil
						}
						out := make([]PageRow, 0, len(t.Selection.Candidates))
						for _, c := range t.Selection.Candidates {
							positionCap := "—"
							if c.PositionCapPct > 0 {
								positionCap = fmt.Sprintf("%.0f%%", c.PositionCapPct)
							}
							out = append(out, pageRow(map[string]string{
								"rank":         fmt.Sprintf("#%d", c.Rank),
								"code":         c.Code,
								"action":       c.Action,
								"score":        fmt.Sprintf("%.1f", c.Score),
								"buy_window":   orDash(c.BuyWindow),
								"position_cap": positionCap,
								"date":         c.DataDate,
							}))
						}
						return out
					},
					// The action is the kernel's word in the cell and the
					// user's word on the screen (desk_labels.go); every
					// other cell keeps the click that opens the stock.
					Cell: func(row PageRow, col PageColumn) {
						if col.Key == "action" {
							actionBadge(deskActionLabel(row.Cells["action"]), deskActionTone(row.Cells["action"]))
							return
						}
						deskCell(deskRow{row: row}, col, "code", func(r PageRow) {
							openStock(navigate, r.Cells["code"])
						})
					},
				})
			})
		})
	})
}

// todayCandidateRow is one candidate: 排名 / 代码 / 动作 / 得分 / 买入
// 窗口 / 仓位上限 / 数据日期. A click goes to the detail page of the
// stock.
func todayCandidateRow(c selection.Candidate, navigate func(string)) {
	r := ui.Row().Style(style.Of(
		style.Width(style.Fill),
		style.Gap(12),
		style.Padding(4, 8),
	))
	if navigate != nil && c.Code != "" {
		r = r.OnClick(func() { navigate(shell.StockPath(c.Code)) })
	}
	positionCap := "—"
	if c.PositionCapPct > 0 {
		positionCap = fmt.Sprintf("%.0f%%", c.PositionCapPct)
	}
	r.Children(func() {
		ui.Text(fmt.Sprintf("#%d", c.Rank)).Style(style.Of(shellBodyText, style.Font(monoFont)))
		ui.Text(c.Code).Style(shellMonoText)
		ui.Text(deskActionLabel(c.Action)).Style(shellBodyText)
		ui.Text(fmt.Sprintf("%.1f", c.Score)).Style(shellMonoText)
		ui.Text(orDash(c.BuyWindow)).Style(shellBodyText)
		ui.Text(positionCap).Style(style.Of(shellBodyText, style.Font(monoFont)))
		if windowWidth() >= shell.NarrowWidth {
			ui.Text(c.DataDate).Style(shellMutedText)
		}
	})
}

// todayWorkLog is the work log of the day. It is closed when the page
// opens: the log is the detail of a day the user asks for, not its
// summary, so it takes a click to read (desktop-shell spec §3).
func todayWorkLog(today *ui.Async[*dashboard.Today]) {
	open := ui.NewSignal(false)
	ui.Show(func() bool {
		t := today.Get()
		return t != nil && t.WorkLog.Available && len(t.WorkLog.Lines) > 0
	}, func() {
		ui.Column().Style(shellCardStyle).Children(func() {
			ui.Row().Style(style.Of(style.Width(style.Fill), style.Gap(8), style.Align(style.Center))).Children(func() {
				ui.Text("工作日志").Style(shellSectionTitle)
				ui.Spacer()
				ui.Button(func() string {
					if open.Get() {
						return "收起工作日志"
					}
					return "展开工作日志"
				}).OnClick(func() { open.Set(!open.Peek()) })
			})
			ui.Show(func() bool { return open.Get() }, func() {
				ui.For(func() []dashboard.WorkLogLine {
					t := today.Get()
					if t == nil {
						return nil
					}
					return t.WorkLog.Lines
				}, func(l dashboard.WorkLogLine) string { return l.Key }, func(l dashboard.WorkLogLine) {
					ui.Text(func() string {
						return fmt.Sprintf("%s %s: %d", l.Label, l.Detail, l.Value)
					}).Style(shellMutedText)
				})
			})
		})
	})
}

// todaySyncCard is the card of the sync task: the codes to sync, the
// button that starts it, the way out, and the progress line (desktop-shell
// spec §3).
func todaySyncCard(codes, progress *ui.Signal[string], running *ui.Signal[bool], sync SyncService, startSync, startAll func()) {
	ui.Column().Style(shellCardStyle).Children(func() {
		ui.Text("同步数据").Style(shellSectionTitle)
		ui.Text("同步日线后会自动更新今日快照；首次使用请点「一键初始化」：证券主数据 → 全市场日线 → 今日快照。").Style(shellMutedText)
		ui.Row().Style(style.Of(style.Width(style.Fill), style.Gap(8), style.Align(style.Center))).Children(func() {
			ui.TextInput(codes).Placeholder("000001,600519").Label("同步代码输入")
			ui.PrimaryButton("同步数据").Disabled(func() bool { return running.Get() }).OnClick(startSync)
			ui.PrimaryButton("一键初始化").Disabled(func() bool { return running.Get() }).OnClick(startAll)
			ui.Button("取消同步").Disabled(func() bool { return !running.Get() }).OnClick(func() { sync.Cancel() })
		})
		ui.Text(func() string {
			v := progress.Get()
			if v == "" {
				return "同步进度：空闲"
			}
			return "同步进度：" + v
		}).Style(shellMutedText)
	})
}

// SellQueuePage is the 持仓卖出 page: the meta line of the last decision
// run, then one card per decision. The confirmation of a decision asks
// the kernel to record the trade (desktop-shell spec §3, states.md).
func SellQueuePage(svc DashboardService) shell.Page {
	return sellQueuePage(svc, nil)
}

// sellQueuePage is SellQueuePage with the optional run card: when the
// service runs the decision itself, the page offers the button that starts
// it.
func sellQueuePage(svc DashboardService, runner PositionRunner) shell.Page {
	return func(string) {
		revision := ui.NewSignal(0)
		queue := ui.NewAsync(func() int { return revision.Get() }, func(ctx context.Context, _ int) (SellQueue, error) {
			return svc.SellQueue(ctx)
		})
		refresh := func() { revision.Update(func(n int) int { return n + 1 }) }

		// The page fills the window: the header with its actions stays
		// and the decisions under it scroll, so that a short window
		// reaches the last one.
		ui.Column().Style(style.Of(shellPageStyle, style.Grow(1), style.MinHeight(0))).Children(func() {
			PageHeader("持仓卖出", nil, func() {
				ui.Button("刷新").OnClick(refresh)
			})
			ui.ScrollView().Style(style.Of(
				style.Width(style.Fill),
				style.Grow(1),
				style.MinHeight(0),
				style.Gap(16),
			)).Children(func() {
				OfflineBanner(svc)
				if runner != nil {
					positionActionCard(runner, refresh)
				}
				ui.Errored(func(err error, reset func()) {
					ErrorState(err, reset)
				}, func() {
					ui.Loading(func() {
						LoadingRows(3)
					}, func() {
						sellQueueMeta(queue)
						ui.Show(func() bool { return len(queue.Get().Decisions) == 0 }, func() {
							EmptyState("暂无持仓决策", sellQueueEmptyNote(queue.Get()), nil)
						})
						ui.Show(func() bool { return len(queue.Get().Decisions) > 0 }, func() {
							// The queue keeps an area of its own: in the
							// scroll view of the page a queue of one
							// decision would otherwise have no height
							// (desktop-shell spec §3).
							ui.Column().Style(style.Of(style.Width(style.Fill), style.Gap(8), style.MinHeight(300))).Children(func() {
								ui.For(func() []SellDecision { return sortedSellDecisions(queue.Get().Decisions) },
									func(d SellDecision) string { return sellDecisionKey(d) },
									func(d SellDecision) {
										sellDecisionCard(d, refresh, svc)
									})
							})
						})
					})
				})
			})
		})
	}
}

// sellQueueMeta is the line of the run's meta facts: which run, which
// snapshot, which engine, how many decisions.
func sellQueueMeta(queue *ui.Async[SellQueue]) {
	ui.Text(func() string {
		q := queue.Get()
		created := "未知"
		if !q.CreatedAt.IsZero() {
			created = q.CreatedAt.Format(dateLayout)
		}
		return fmt.Sprintf("决策运行 %s · 快照 %s · 引擎 %s · 决策 %d 条 · %s",
			q.ID, q.SnapshotDate, q.EngineVersion, len(q.Decisions), created)
	}).Style(shellMutedText)
}

// sellQueueEmptyNote is the hint of the empty state of the sell queue: the
// note of the read model, or the way out when it has none.
func sellQueueEmptyNote(q SellQueue) string {
	if strings.TrimSpace(q.Note) != "" {
		return q.Note
	}
	return "执行 `tongstock position decide` 后在这里展示。"
}

// sellDecisionCard is one decision of the queue: the action it names as
// a badge in the colour of that action's status, its numbers in the
// color of the market (涨红跌绿, ADR-0001), the ids it rests on and the
// partitions of its reasoning.
func sellDecisionCard(d SellDecision, refresh func(), svc any) {
	ui.Column().Style(shellCardStyle).Children(func() {
		ui.Row().Style(style.Of(style.Width(style.Fill), style.Gap(12), style.Align(style.Center), style.Wrap(true))).Children(func() {
			// The action is a state of the position, so it shows as a
			// badge in the colour of that state, in the Chinese the user
			// reads (desk_labels.go).
			actionBadge(deskActionLabel(d.Action), deskActionTone(d.Action))
			ui.Show(func() bool { return d.Inferred }, func() {
				ui.Text("（推断）").Style(shellMutedText)
			})
			ui.Text(d.Code).Style(shellMonoText)
			ui.Text(d.Name).Style(shellBodyText)
			ui.Show(func() bool { return strings.TrimSpace(d.Priority) != "" }, func() {
				ui.Text("优先级 " + deskPriorityLabel(d.Priority)).Style(shellMutedText)
			})
			ui.Spacer()
			sellTradeAction(d, refresh, svc)
		})
		ui.Text(func() string {
			return fmt.Sprintf("数量 %d · 成本 %.2f · 现价 %.2f · 收益 %+.2f%%", d.Quantity, d.Cost, d.CurrentPrice, d.ReturnPct)
		}).Style(style.Of(
			style.FontSize(shell.FontBody),
			style.TextColor(func() style.Color {
				switch {
				case d.ReturnPct > 0:
					return shell.PriceUp
				case d.ReturnPct < 0:
					return shell.PriceDown
				default:
					return shell.PriceFlat
				}
			}),
			style.Font(monoFont),
		))
		ui.Text(func() string {
			return fmt.Sprintf("时限 %s · 价格时间 %s · 可执行 %s",
				d.Deadline, d.PriceTime, deskBoolLabel(d.Executable))
		}).Style(shellMutedText)
		sellDecisionBasisLine(d)
		sellDecisionLine("约束", func() string { return d.Constraint })
		sellDecisionJoinedLine("事实", func() []string {
			parts := make([]string, 0, len(d.Facts))
			for _, fact := range d.Facts {
				parts = append(parts, fact.Detail)
			}
			return parts
		})
		sellDecisionJoinedLine("反证", func() []string { return d.CounterEvidence })
		ui.Show(func() bool { return d.Explanation != "" }, func() {
			ui.Text(func() string { return d.Explanation }).Style(shellMutedText)
		})
	})
}

// sellTradeAction is what the user may do with a decision. Only a
// decision to reduce or exit that the run says is executable has a trade
// behind it; everything else has nothing to record, and the page says so
// instead of offering one (desktop-shell spec §3).
func sellTradeAction(d SellDecision, refresh func(), svc any) {
	key := deskEnumKey(d.Action)
	if !d.Executable || (key != "reduce" && key != "exit") {
		ui.Button("暂不操作").Disabled(true)
		return
	}
	open := ui.NewSignal(false)
	qtySig := ui.NewSignal(strconv.Itoa(d.Quantity))
	priceSig := ui.NewSignal(fmt.Sprintf("%.2f", d.CurrentPrice))
	message := ui.NewSignal("")
	failure := ui.NewSignal("")
	recording := ui.NewSignal(false)

	// record takes the values the user typed on the window thread,
	// then writes in the background: the confirmation never waits on
	// the write lock.
	record := func() {
		if recording.Peek() {
			return
		}
		qty, err := strconv.Atoi(strings.TrimSpace(qtySig.Peek()))
		if err != nil || qty <= 0 {
			failure.Set("数量必须是正整数")
			return
		}
		price, err := strconv.ParseFloat(strings.TrimSpace(priceSig.Peek()), 64)
		if err != nil || price <= 0 {
			failure.Set("价格必须是正数")
			return
		}
		hs, ok := svc.(HoldingsService)
		if !ok {
			failure.Set("内核不可用，无法记录成交")
			return
		}
		in := TradeInput{
			Code: d.Code, Name: d.Name, Action: "sell",
			Price: price, Quantity: qty, Reason: "持仓卖出决策",
		}
		recording.Set(true)
		message.Set("正在写入成交…")
		failure.Set("")
		c := ui.Current()
		go func() {
			writeErr := hs.RecordTrade(context.Background(), in)
			c.Post(func() {
				recording.Set(false)
				message.Set("")
				if writeErr != nil {
					failure.Set("记录卖出成交失败：" + writeErr.Error())
					return
				}
				failure.Set("")
				open.Set(false)
				if refresh != nil {
					refresh()
				}
			})
		}()
	}

	// The decision got here only as one the run says may be executed:
	// what it says 可执行 是 is the line of facts under the card.
	ui.Button("记录卖出成交").OnClick(func() { open.Set(true) })
	ui.Dialog(open, func(panel ui.Element) {
		ui.Text("记录卖出成交").Style(shellSectionTitle)
		ui.TextInput(qtySig).Label("数量")
		ui.TextInput(priceSig).Label("价格")
		ui.Show(func() bool { return message.Get() != "" }, func() {
			ui.Text(func() string { return message.Get() }).Style(shellMutedText)
		})
		ui.Show(func() bool { return failure.Get() != "" }, func() {
			ui.Text(func() string { return failure.Get() }).Style(shellErrorText)
		})
		ui.Row().Style(style.Of(style.Gap(8), style.Justify(style.End))).Children(func() {
			ui.Button("取消").OnClick(func() { open.Set(false) })
			ui.Button("确认").Disabled(func() bool { return recording.Get() }).OnClick(record)
		})
	})
}

// deskIDWidth is how many characters of an id a page shows: the rest is
// in the tooltip of the text.
const deskIDWidth = 8

// deskShortID is an id as a page shows it: its first deskIDWidth
// characters. The whole id is the tooltip of the text, so nothing of it
// is lost.
func deskShortID(id string) string {
	runes := []rune(strings.TrimSpace(id))
	if len(runes) <= deskIDWidth {
		return string(runes)
	}
	return string(runes[:deskIDWidth])
}

// sellDecisionBasis is one id a decision rests on: what it names in the
// run and the id itself.
type sellDecisionBasis struct{ label, id string }

// sellDecisionBases lists the ids a decision rests on: the ones it has,
// in the order the run writes them.
func sellDecisionBases(d SellDecision) []sellDecisionBasis {
	all := []sellDecisionBasis{
		{"快照", d.SnapshotID},
		{"方法", d.MethodID},
		{"版本", d.MethodVersionID},
		{"选股", d.SelectionRunID},
	}
	out := make([]sellDecisionBasis, 0, len(all))
	for _, basis := range all {
		if strings.TrimSpace(basis.id) != "" {
			out = append(out, basis)
		}
	}
	return out
}

// sellDecisionBasisLine is the line of the ids a decision rests on: the
// first few characters of each, the whole one where the pointer rests,
// and one button that copies them all.
func sellDecisionBasisLine(d SellDecision) {
	bases := sellDecisionBases(d)
	ui.Show(func() bool { return len(bases) > 0 }, func() {
		ui.Row().Style(style.Of(style.Width(style.Fill), style.Gap(8), style.Align(style.Center), style.Wrap(true))).Children(func() {
			ui.Text("依据").Style(shellMutedText)
			for _, basis := range bases {
				ui.Text(basis.label).Style(shellMutedText)
				ui.Text(deskShortID(basis.id)).Style(shellMonoText).Tooltip(basis.id)
			}
			ui.Button("复制").OnClick(func() {
				lines := make([]string, 0, len(bases))
				for _, basis := range bases {
					lines = append(lines, basis.label+" "+basis.id)
				}
				ui.Current().Clipboard().SetText(strings.Join(lines, "\n"))
			})
		})
	})
}

// sellDecisionLine is one partition of a decision card, shown only when
// the read model has content for it.
func sellDecisionLine(label string, content func() string) {
	ui.Show(func() bool { return strings.TrimSpace(content()) != "" }, func() {
		ui.Text(func() string { return label + ": " + content() }).Style(shellMutedText)
	})
}

// sellDecisionJoinedLine is one partition whose lines the read model gives
// as a list.
func sellDecisionJoinedLine(label string, parts func() []string) {
	ui.Show(func() bool { return len(parts()) > 0 }, func() {
		ui.Text(func() string { return label + ": " + strings.Join(parts(), "；") }).Style(shellMutedText)
	})
}

// todayActionCards offers the one-shot runs of the daily chain on the today
// page, when the service supports them.
func todayActionCards(svc DashboardService, refresh func()) {
	if actionSvc, ok := svc.(ActionService); ok {
		running := ui.NewSignal(false)
		result := ui.NewSignal("")
		run := func() {
			running.Set(true)
			result.Set("正在运行选股…")
			c := ui.Current()
			go func() {
				out, err := actionSvc.RunSelection(context.Background())
				c.Post(func() {
					running.Set(false)
					if err != nil {
						result.Set("选股失败：" + err.Error())
						return
					}
					result.Set(out.Summary + "　" + out.Detail)
					refresh()
				})
			}()
		}
		actionCard("运行选股", "在最新 frozen + ready 快照上运行全部可信方法。", "运行选股", running, result, run)
	}
	if posRunner, ok := svc.(PositionRunner); ok {
		positionActionCard(posRunner, nil)
	}
}

// sortedSellDecisions orders decisions by action then priority.
func sortedSellDecisions(in []SellDecision) []SellDecision {
	out := append([]SellDecision(nil), in...)
	// simple stable-ish sort by action then priority
	for i := 1; i < len(out); i++ {
		for j := i; j > 0; j-- {
			if sellDecisionLess(out[j-1], out[j]) {
				break
			}
			out[j-1], out[j] = out[j], out[j-1]
		}
	}
	return out
}

func sellDecisionLess(a, b SellDecision) bool {
	if a.Action != b.Action {
		return a.Action < b.Action
	}
	return a.Priority < b.Priority
}

// collapsibleCard is a card whose body the user opens and closes: the
// title says which group of the page it is, and the button says what
// clicking it does, so that two groups of one page are never named the
// same way. A page that opens on one group keeps the others closed.
func collapsibleCard(title, hint string, open *ui.Signal[bool], body func()) {
	ui.Column().Style(shellCardStyle).Children(func() {
		ui.Row().Style(style.Of(style.Width(style.Fill), style.Gap(8), style.Align(style.Center))).Children(func() {
			ui.Text(title).Style(shellSectionTitle)
			ui.Spacer()
			ui.Button(func() string {
				if open.Get() {
					return "收起" + title
				}
				return "展开" + title
			}).OnClick(func() { open.Set(!open.Peek()) })
		})
		if hint != "" {
			ui.Text(hint).Style(shellMutedText)
		}
		ui.Show(func() bool { return open.Get() }, func() {
			ui.Column().Style(style.Of(style.Width(style.Fill), style.Gap(8))).Children(body)
		})
	})
}

// deskTableArea is one table of a page in an area of its own: the height
// keeps a short table from collapsing to the height of its rows in the
// scroll view of the page (desktop-shell spec §3).
func deskTableArea(body func()) {
	ui.Column().Style(style.Of(style.Width(style.Fill), style.MinHeight(300))).Children(body)
}
