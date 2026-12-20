package desktop

import (
	"context"
	"fmt"
	"strconv"
	"strings"

	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/sjzsdu/tongstock/internal/desktop/shell"
)

// ActionService is what the decision pages call besides reading their list:
// the two one-shot runs of the daily chain and the method seed.
type ActionService interface {
	ListPageService
	RunSelection(ctx context.Context) (ActionResult, error)
	RunPositionDecision(ctx context.Context) (ActionResult, error)
	SeedMethods() (<-chan SyncProgress, error)
}

// MountActionPages mounts the two pages whose list is driven by an action:
// 信号筛选 (run selection) and 我的选股方法 (load the built-in methods). They
// replace the read-only list pages mounted before.
func MountActionPages(sh *shell.Shell, svc ActionService) {
	sh.Register(shell.RouteSelection, SelectionPage(svc))
	sh.Register(shell.RouteMethods, MethodsPage(svc))
}

// actionCard is the card above a list: the button that runs one action and
// the line that says what it is doing.
func actionCard(title, hint, button string, running *ui.Signal[bool], result *ui.Signal[string], run func()) {
	ui.Column().Style(shellCardStyle).Children(func() {
		ui.Text(title).Style(shellSectionTitle)
		if hint != "" {
			ui.Text(hint).Style(shellMutedText)
		}
		ui.Row().Style(style.Of(style.Width(style.Fill), style.Gap(8), style.Align(style.Center))).Children(func() {
			ui.PrimaryButton(func() string {
				if running.Get() {
					return "运行中…"
				}
				return button
			}).Disabled(func() bool { return running.Get() }).OnClick(run)
		})
		ui.Show(func() bool { return result.Get() != "" }, func() {
			ui.Text(func() string { return result.Get() }).Style(shellMutedText)
		})
	})
}

// selectionCell is the content of a cell of the table of 选股结果: the
// state of the run that produced the row, in Chinese and in the colour
// of its tone, and the action of the candidate (hold, watch, reduce,
// exit) as a badge in the colour of that action.
func selectionCell(row PageRow, col PageColumn) {
	switch col.Key {
	case "status":
		label, tone := deskSelectionStatus(row.Cells["status"])
		actionBadge(label, tone)
		return
	case "action":
		actionBadge(deskActionLabel(row.Cells["action"]), deskActionTone(row.Cells["action"]))
		return
	}
	deskCell(deskRow{row: row}, col, "", nil)
}

// selectionEmptyHint is what the table of the results says when it is
// empty: the note of the read model, which says that no candidate is a
// conclusion and not a failure.
func selectionEmptyHint(data *ui.Async[PageData]) string {
	d := data.Get()
	if len(d.Rows) == 0 {
		return d.Note
	}
	return ""
}

// ScreenService is the batch signal screen the 信号筛选 page offers when the
// service supports it.
type ScreenService interface {
	Screen(ctx context.Context, codes []string, period, kind string) ([]ScreenRow, error)
	// ScreenMulti screens the codes by several signals at once: the
	// stocks that satisfy every one of them.
	ScreenMulti(ctx context.Context, codes []string, period string, kinds []string) ([]ScreenRow, error)
}

// SelectionPage is 信号筛选: run the selection on the newest frozen snapshot,
// then show the candidates of the newest run.
func SelectionPage(svc ActionService) shell.Page {
	return func(string) {
		revision := ui.NewSignal(0)
		data := ui.NewAsync(func() int { return revision.Get() }, func(ctx context.Context, _ int) (PageData, error) {
			return svc.Page(ctx, PageSelection)
		})
		running := ui.NewSignal(false)
		result := ui.NewSignal("")
		refresh := func() { revision.Update(func(n int) int { return n + 1 }) }

		run := func() {
			running.Set(true)
			result.Set("正在运行选股…")
			c := ui.Current()
			go func() {
				out, err := svc.RunSelection(context.Background())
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

		ui.Column().Style(shellPageStyle).Children(func() {
			PageHeader("信号筛选 / 选股结果", nil, func() {
				ui.Button("刷新").OnClick(refresh)
			})
			OfflineBanner(svc)
			actionCard("运行选股", "在最新 frozen + ready 快照上运行全部可信方法。", "运行选股", running, result, run)
			if screener, ok := svc.(ScreenService); ok {
				screenCard(screener)
			}
			ui.Errored(func(err error, reset func()) {
				ErrorState(err, reset)
			}, func() {
				ui.Loading(func() {
					LoadingRows(3)
				}, func() {
					listMetaRow(data)
					deskTableOf(data, DeskTableOptions{
						PageID:     PageSelection,
						Rows:       func() []PageRow { return data.Get().Rows },
						Cell:       selectionCell,
						EmptyTitle: "没有数据",
						EmptyHint:  func() string { return selectionEmptyHint(data) },
					})
				})
			})
		})
	}
}

// The signals the batch screen filters by, as the kernel names them.
// The user reads the Chinese the shared word table gives them.
const (
	signalGoldenCross = "golden_cross"
	signalDeathCross  = "death_cross"
	signalOverbought  = "overbought"
	signalOversold    = "oversold"
)

// screenPeriodChoices are the periods the batch screen checks, as the
// kernel names them.
var screenPeriodChoices = []string{"day", "week", "month"}

// screenPeriodLabel is the Chinese name of one choice of the period
// filter: the screen reads a period as a span of time, not as a chart.
func screenPeriodLabel(period string) string {
	switch deskEnumKey(period) {
	case "day":
		return "日"
	case "week":
		return "周"
	case "month":
		return "月"
	}
	return deskPeriodLabel(period)
}

// screenCard is the batch signal screen: a code list, a signal filter and
// the latest bar of each stock that has it.
func screenCard(svc ScreenService) {
	codes := ui.NewSignal("")
	period := ui.NewSignal("day")
	golden := ui.NewSignal(false)
	death := ui.NewSignal(false)
	overbought := ui.NewSignal(false)
	oversold := ui.NewSignal(false)
	revision := ui.NewSignal(0)
	running := ui.NewSignal(false)
	message := ui.NewSignal("")
	var screenRows []ScreenRow

	selectedSignals := func() []string {
		var out []string
		if golden.Get() {
			out = append(out, signalGoldenCross)
		}
		if death.Get() {
			out = append(out, signalDeathCross)
		}
		if overbought.Get() {
			out = append(out, signalOverbought)
		}
		if oversold.Get() {
			out = append(out, signalOversold)
		}
		return out
	}

	run := func() {
		// The window's thread reads the inputs and hands the goroutine
		// a snapshot of them: MyGo's signals are not safe to read from
		// another goroutine.
		list := splitCodes(codes.Peek())
		if len(list) == 0 {
			message.Set("请先输入股票代码")
			return
		}
		periodSnapshot := period.Peek()
		signals := selectedSignals()
		running.Set(true)
		message.Set("正在筛选…")
		c := ui.Current()
		go func() {
			rows, err := svc.ScreenMulti(context.Background(), list, periodSnapshot, signals)
			c.Post(func() {
				running.Set(false)
				if err != nil {
					message.Set("筛选失败：" + err.Error())
					return
				}
				screenRows = rows
				revision.Update(func(n int) int { return n + 1 })
				message.Set(fmt.Sprintf("筛选完成：%d 只", len(rows)))
			})
		}()
	}

	// copyHitCodes puts the codes the screen kept on the clipboard: the
	// ones that carry no error, so that a code that could not be read
	// is not passed on as a hit.
	copyHitCodes := func() {
		_ = revision.Get()
		hits := make([]string, 0, len(screenRows))
		for _, r := range screenRows {
			if r.Err == "" {
				hits = append(hits, r.Code)
			}
		}
		ui.Current().Clipboard().SetText(strings.Join(hits, ","))
	}

	ui.Column().Style(shellCardStyle).Children(func() {
		ui.Text("批量检查输入的代码").Style(shellSectionTitle)
		ui.Text("只检查你输入的代码；全市场选股请用今日决策/我的选股方法。").Style(shellMutedText)
		ui.Text("代码用逗号或空格分隔。").Style(shellMutedText)
		ui.Row().Style(style.Of(style.Width(style.Fill), style.Gap(8), style.Wrap(true), style.Align(style.Center))).Children(func() {
			ui.TextInput(codes).Placeholder("600519,000001").Label("股票代码")
			ui.SelectNamed(period, screenPeriodChoices, screenPeriodLabel).Label("周期")
			ui.PrimaryButton("筛选").Disabled(func() bool { return running.Get() }).OnClick(run)
			ui.Button("复制命中代码").OnClick(copyHitCodes)
		})
		ui.Row().Style(style.Of(style.Width(style.Fill), style.Gap(8), style.Wrap(true), style.Align(style.Center))).Children(func() {
			ui.Checkbox(golden, deskSignalLabel(signalGoldenCross))
			ui.Checkbox(death, deskSignalLabel(signalDeathCross))
			ui.Checkbox(overbought, deskSignalLabel(signalOverbought))
			ui.Checkbox(oversold, deskSignalLabel(signalOversold))
			ui.Text("多选表示同时满足").Style(shellMutedText)
		})
		ui.Text(func() string { return message.Get() }).Style(shellMutedText)
		pageTable(
			[]PageColumn{
				{"code", "代码"}, {"date", "日期"}, {"close", "收盘"}, {"ma5", "MA5"},
				{"ma20", "MA20"}, {"dif", "DIF"}, {"signals", "信号"}, {"err", "错误"},
			},
			func() []PageRow {
				_ = revision.Get()
				out := make([]PageRow, 0, len(screenRows))
				for _, row := range screenRows {
					out = append(out, pageRow(map[string]string{
						"code": row.Code, "date": row.Date, "close": fmt.Sprintf("%.2f", row.Close),
						"ma5": fmt.Sprintf("%.2f", row.MA5), "ma20": fmt.Sprintf("%.2f", row.MA20),
						"dif": fmt.Sprintf("%.3f", row.DIF), "signals": orDash(row.Signals), "err": row.Err,
					}))
				}
				return out
			}, "", nil)
	})
}

// splitCodes splits the text of a code input.
func splitCodes(raw string) []string {
	var out []string
	for _, part := range strings.FieldsFunc(raw, func(r rune) bool {
		return r == ',' || r == ' ' || r == '\n' || r == '\t' || r == ';'
	}) {
		if part = strings.TrimSpace(part); part != "" {
			out = append(out, part)
		}
	}
	return out
}

// MethodAdminService is the write path of 我的选股方法 when the service
// supports it: add one custom method and delete the chosen methods.
// *Facade implements it.
type MethodAdminService interface {
	AddMethod(candidateJSON string) (<-chan SyncProgress, error)
	DeleteMethod(ctx context.Context, id string) error
}

// methodCandidateTemplate is a valid definition of the method compiler, so
// that a new method can be made by changing the rules of a working example.
const methodCandidateTemplate = `{
  "name": "我的新高放量策略",
  "description": "收盘价创 20 日新高、成交量高于 20 日均量且站上 10 日线时入场；跌破 10 日线离场。",
  "source_kind": "structured",
  "universe": "universe_usable",
  "feature_deps": ["close", "ma10", "prevhigh20", "volume", "volma20"],
  "position_mode": "pct_equity",
  "position_pct": 0.1,
  "holding_min_days": 3,
  "holding_max_days": 20,
  "stop_loss_pct": -0.07,
  "take_profit_pct": 0.2,
  "entry_rule": {
    "type": "and",
    "children": [
      {"type": "compare", "op": "gt", "left": {"type": "indicator", "indicator": "close"}, "right": {"type": "indicator", "indicator": "prevhigh20"}},
      {"type": "compare", "op": "gt", "left": {"type": "indicator", "indicator": "volume"}, "right": {"type": "indicator", "indicator": "volma20"}},
      {"type": "compare", "op": "gt", "left": {"type": "indicator", "indicator": "close"}, "right": {"type": "indicator", "indicator": "ma10"}}
    ]
  },
  "exit_rule": {"type": "compare", "op": "lt", "left": {"type": "indicator", "indicator": "close"}, "right": {"type": "indicator", "indicator": "ma10"}}
}`

// MethodsPage is 我的选股方法: the method library, the action that loads the
// built-in examples, the form that adds a custom method, the detail of the
// chosen row and its removal. The page scrolls as a whole and the table
// hides its rows inside the card, so a long library never pushes the page
// past the window.
func MethodsPage(svc ActionService) shell.Page {
	return func(string) {
		revision := ui.NewSignal(0)
		data := ui.NewAsync(func() int { return revision.Get() }, func(ctx context.Context, _ int) (PageData, error) {
			return svc.Page(ctx, PageMethods)
		})
		running := ui.NewSignal(false)
		result := ui.NewSignal("")
		statusFilter := ui.NewSignal("")
		healthMin := ui.NewSignal("")
		chosen := ui.NewSet[string]()
		addOpen := ui.NewSignal(false)
		addRunning := ui.NewSignal(false)
		addResult := ui.NewSignal("")
		candidateJSON := ui.NewSignal("")
		confirmDelete := ui.NewSignal(false)
		busy := ui.NewSignal(false)
		refresh := func() { revision.Update(func(n int) int { return n + 1 }) }
		admin, _ := svc.(MethodAdminService)

		run := func() {
			ch, err := svc.SeedMethods()
			if err != nil {
				result.Set("载入失败：" + err.Error())
				return
			}
			running.Set(true)
			result.Set("正在载入内置示例方法…")
			c := ui.Current()
			go func() {
				for p := range ch {
					update := p
					c.Post(func() {
						if update.Message != "" {
							result.Set(update.Message)
						}
						if update.Ended {
							running.Set(false)
							if update.Err != "" {
								result.Set("载入失败：" + update.Err)
								return
							}
							refresh()
						}
					})
				}
			}()
		}

		runAdd := func() {
			if admin == nil {
				addResult.Set("当前服务不支持新增方法")
				return
			}
			raw := strings.TrimSpace(candidateJSON.Peek())
			if raw == "" {
				addResult.Set("请先粘贴方法定义 JSON，或点「填入示例模板」后再修改")
				return
			}
			ch, err := admin.AddMethod(raw)
			if err != nil {
				addResult.Set("新增失败：" + err.Error())
				return
			}
			addRunning.Set(true)
			addResult.Set("正在编译并在真实数据上回测验证…")
			c := ui.Current()
			go func() {
				for p := range ch {
					update := p
					c.Post(func() {
						if update.Message != "" {
							addResult.Set(update.Message)
						}
						if update.Ended {
							addRunning.Set(false)
							if update.Err != "" {
								addResult.Set("新增失败：" + update.Err)
								return
							}
							refresh()
						}
					})
				}
			}()
		}

		deleteSelected := func() {
			if admin == nil || busy.Peek() {
				return
			}
			ids := make([]string, 0, chosen.PeekLen())
			for _, key := range chosen.PeekKeys() {
				if id := strings.TrimSpace(key); id != "" {
					ids = append(ids, id)
				}
			}
			if len(ids) == 0 {
				return
			}
			busy.Set(true)
			result.Set("正在删除方法…")
			c := ui.Current()
			go func() {
				failed := 0
				var firstErr error
				for _, id := range ids {
					if err := admin.DeleteMethod(context.Background(), id); err != nil {
						failed++
						if firstErr == nil {
							firstErr = err
						}
					}
				}
				c.Post(func() {
					busy.Set(false)
					if failed > 0 {
						result.Set(fmt.Sprintf("删除失败 %d 个：%s", failed, firstErr.Error()))
					} else {
						result.Set(fmt.Sprintf("已删除 %d 个方法", len(ids)))
					}
					chosen.Clear()
					refresh()
				})
			}()
		}

		// selectedRow is the row of the one method the user chose, when
		// there is exactly one.
		selectedRow := func() (PageRow, bool) {
			keys := chosen.PeekKeys()
			if len(keys) != 1 {
				return PageRow{}, false
			}
			id := strings.TrimSpace(keys[0])
			for _, r := range data.Get().Rows {
				if r.Cells["id"] == id {
					return r, true
				}
			}
			return PageRow{}, false
		}

		ui.Column().Style(style.Of(shellPageStyle, style.Grow(1), style.MinHeight(0))).Children(func() {
			PageHeader("我的选股方法", nil, func() {
				ui.Button("刷新").Disabled(func() bool { return busy.Get() }).OnClick(refresh)
				ui.Button(func() string {
					if addOpen.Get() {
						return "收起新增"
					}
					return "新增方法"
				}).OnClick(func() { addOpen.Set(!addOpen.Get()) })
			})
			ui.ScrollView().Style(style.Of(style.Width(style.Fill), style.Grow(1), style.MinHeight(0))).Children(func() {
				ui.Column().Style(style.Of(style.Width(style.Fill), style.Gap(16))).Children(func() {
					OfflineBanner(svc)
					actionCard("载入内置示例方法",
						"逐个编译并在真实数据上回测，按验证工厂的结论注册。已拒绝的方法不参与选股，原因与指标见表格。",
						"载入内置方法", running, result, run)
					ui.Show(func() bool { return addOpen.Get() }, func() {
						SectionCard("新增方法", "粘贴方法定义 JSON（与 `tongstock method library seed --candidate 文件.json` 相同格式）。系统会在真实全量日线上编译并回测验证，未过门槛会如实标注为已拒绝并保留，可随时删除。", func() {
							ui.TextArea(candidateJSON).Placeholder("粘贴方法定义 JSON…").Lines(6, 14).Label("方法定义 JSON")
							ui.Row().Style(style.Of(style.Width(style.Fill), style.Gap(8), style.Wrap(true), style.Align(style.Center))).Children(func() {
								ui.PrimaryButton(func() string {
									if addRunning.Get() {
										return "验证中…"
									}
									return "验证并加入方法库"
								}).Disabled(func() bool { return addRunning.Get() || admin == nil }).OnClick(runAdd)
								ui.Button("填入示例模板").OnClick(func() { candidateJSON.Set(methodCandidateTemplate) })
								ui.Text("示例模板可直接验证，也可改成自己的规则。").Style(shellMutedText)
							})
							ui.Show(func() bool { return addResult.Get() != "" }, func() {
								ui.Text(func() string { return addResult.Get() }).Style(shellMutedText)
							})
						})
					})
					ui.Errored(func(err error, reset func()) {
						ErrorState(err, reset)
					}, func() {
						ui.Loading(func() {
							LoadingRows(3)
						}, func() {
							listMetaRow(data)
							ui.Show(func() bool { return data.Get().Note != "" && len(data.Get().Rows) > 0 }, func() {
								ui.Text(func() string { return data.Get().Note }).Style(shellMutedText)
							})
							SectionCard("筛选与操作", "点一行查看验证详情；按住 Cmd 可多选后删除。", func() {
								ui.Row().Style(style.Of(style.Width(style.Fill), style.Gap(8), style.Wrap(true), style.Align(style.Center))).Children(func() {
									ui.SelectNamed(statusFilter, methodStatusChoices, methodStatusFilterLabel).Label("状态过滤")
									ui.TextInput(healthMin).Placeholder("最低健康分").Label("健康分")
									ui.Text(func() string { return fmt.Sprintf("已选中 %d 个方法", chosen.Len()) }).Style(shellMutedText)
									ui.Button(func() string { return fmt.Sprintf("删除选中 (%d)", chosen.Len()) }).
										Disabled(func() bool { return admin == nil || busy.Get() || chosen.Len() == 0 }).
										OnClick(func() { confirmDelete.Set(true) })
									ui.Button("清除选择").
										Disabled(func() bool { return chosen.Len() == 0 }).
										OnClick(func() { chosen.Clear() })
								})
							})
							ui.Show(func() bool { return chosen.Len() == 1 }, func() {
								row, _ := selectedRow()
								label, _ := deskMethodStatus(row.Cells["status"])
								SectionCard("方法详情", "验证结论与样本外指标来自本机方法库保存的验证证据。", func() {
									methodDetailLine("名称", row.Cells["name"]+"（"+label+"）")
									methodDetailLine("验证结论", row.Cells["reason"])
									methodDetailLine("方法说明", orDash(row.Cells["desc"]))
									methodDetailLine("退出规则", orDash(row.Cells["exit"]))
									methodDetailLine("样本外回测", fmt.Sprintf("交易 %s 笔 · 胜率 %s · 收益 %s · 最大回撤 %s · 夏普 %s",
										row.Cells["trades"], row.Cells["winrate"], row.Cells["return"], row.Cells["drawdown"], row.Cells["sharpe"]))
									methodDetailLine("验证范围", fmt.Sprintf("股票池 %s · 验证区间 %s", row.Cells["universe"], row.Cells["window"]))
									methodDetailLine("方法 ID", row.Cells["id"])
									ui.Row().Style(style.Of(style.Width(style.Fill), style.Gap(8), style.Align(style.Center))).Children(func() {
										ui.Button("删除此方法").Disabled(func() bool { return admin == nil || busy.Get() }).OnClick(func() { confirmDelete.Set(true) })
										ui.Button("关闭").OnClick(func() { chosen.Clear() })
									})
								})
							})
							ui.Column().Style(style.Of(style.Width(style.Fill), style.MinHeight(320))).Children(func() {
								DeskTable(DeskTableOptions{
									PageID: PageMethods,
									Columns: methodColumns,
									Rows:    func() []PageRow { return methodRows(data, statusFilter, healthMin) },
									Cell:    methodCell,
									Chosen:  chosen,
									RowKey:  func(r PageRow) string { return r.Cells["id"] },
									EmptyTitle: "没有数据",
									EmptyHint:  func() string { return methodsEmptyHint(data) },
								})
							})
						})
					})
				})
			})
			ConfirmDialog(confirmDelete, "删除选中的方法", "将删除选中的方法，删除后不可恢复；删除记录仍保留审计。", deleteSelected)
		})
	}
}

// methodDetailLine is one line of the detail card: the label in the muted
// colour and the value beside it.
func methodDetailLine(label, value string) {
	ui.Row().Style(style.Of(style.Width(style.Fill), style.Gap(12), style.Align(style.Center))).Children(func() {
		ui.Text(label).Style(style.Of(style.Width(96), style.FontSize(shell.FontBody), style.TextColor(shell.TextMuted)))
		ui.Text(value).Style(style.Of(style.FontSize(shell.FontBody), style.TextColor(shell.Text)))
	})
}

// methodStatusChoices are the states a method may be filtered by, as
// the kernel names them: the empty one is every method.
var methodStatusChoices = []string{"", "verified", "observing", "rejected"}

// methodStatusFilterLabel is the Chinese name of one choice of the
// status filter: the very words the table writes in its status column,
// so that the filter and the table never say different things about the
// same method.
func methodStatusFilterLabel(status string) string {
	if strings.TrimSpace(status) == "" {
		return "全部"
	}
	label, _ := deskMethodStatus(status)
	return label
}

// methodRows are the methods the page shows: the ones of the state the
// user picked, with a health score of at least what they asked for.
func methodRows(data *ui.Async[PageData], statusFilter, healthMin *ui.Signal[string]) []PageRow {
	rows := []PageRow{}
	for _, r := range data.Get().Rows {
		if st := statusFilter.Get(); st != "" && r.Cells["status"] != st {
			continue
		}
		if min := strings.TrimSpace(healthMin.Get()); min != "" {
			if v, _ := strconv.ParseFloat(r.Cells["health"], 64); v < mustFloat(min) {
				continue
			}
		}
		rows = append(rows, r)
	}
	return rows
}

// methodsEmptyHint is what the table of the methods says when it is
// empty: the note of the read model when there is no method at all, and
// nothing when a filter hid them all.
func methodsEmptyHint(data *ui.Async[PageData]) string {
	d := data.Get()
	if len(d.Rows) == 0 {
		return d.Note
	}
	return ""
}

// methodCell is the content of a cell of the table of 我的选股方法: the
// state of the method in Chinese and in the colour of its tone, and the
// health score with the note of where the score comes from.
func methodCell(row PageRow, col PageColumn) {
	switch col.Key {
	case "status":
		label, tone := deskMethodStatus(row.Cells["status"])
		actionBadge(label, tone)
		return
	case "health":
		value := row.Cells["health"]
		ui.Text(value).Style(deskCellStyle("health", value)).Tooltip("来自验证与跟踪结果")
		return
	}
	deskCell(deskRow{row: row}, col, "", nil)
}

// actionBadge is a short value written as a badge, in the colour of the
// tone it carries: a state of the desktop always looks the same way.
func actionBadge(text, tone string) {
	ui.Text(text).Style(style.Of(
		style.FontSize(shell.FontBody),
		style.TextColor(actionToneColor(tone)),
		style.Background(shell.Surface),
		style.Radius(shell.Radius6),
		style.Padding(shell.Space4, shell.Space8),
	))
}

// actionToneColor is the colour a value of the tone is written in: the
// tokens of the shell, so that a state says the same thing wherever it
// shows.
func actionToneColor(tone string) style.Color {
	switch tone {
	case deskToneOK:
		return shell.StatusOK
	case deskToneAttention:
		return shell.StatusAttention
	case deskToneBlocked:
		return shell.StatusBlocked
	default:
		return shell.TextMuted
	}
}

// PositionRunner is the sell-side run the 持仓卖出 page offers when the
// service supports it.
type PositionRunner interface {
	RunPositionDecision(ctx context.Context) (ActionResult, error)
}

// positionActionCard is the run card of 持仓卖出.
func positionActionCard(runner PositionRunner, refresh func()) {
	running := ui.NewSignal(false)
	result := ui.NewSignal("")
	run := func() {
		running.Set(true)
		result.Set("正在运行持仓判断…")
		c := ui.Current()
		go func() {
			out, err := runner.RunPositionDecision(context.Background())
			c.Post(func() {
				running.Set(false)
				if err != nil {
					result.Set("持仓判断失败：" + err.Error())
					return
				}
				result.Set(out.Summary + "　" + out.Detail)
				if refresh != nil {
					refresh()
				}
			})
		}()
	}
	actionCard("运行持仓判断", "基于真实持仓与最新 frozen 快照生成不可变卖出决策。", "运行持仓判断", running, result, run)
}

func mustFloat(s string) float64 { v, _ := strconv.ParseFloat(s, 64); return v }
