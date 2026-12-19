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
					listEmptyNote(data)
					listTable(data, PageSelection, nil)
				})
			})
		})
	}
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
			out = append(out, "golden_cross")
		}
		if death.Get() {
			out = append(out, "death_cross")
		}
		if overbought.Get() {
			out = append(out, "overbought")
		}
		if oversold.Get() {
			out = append(out, "oversold")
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

	ui.Column().Style(shellCardStyle).Children(func() {
		ui.Text("批量信号筛选").Style(shellSectionTitle)
		ui.Text("代码用逗号或空格分隔；多选表示同时满足（交集）。").Style(shellMutedText)
		ui.Row().Style(style.Of(style.Width(style.Fill), style.Gap(8), style.Wrap(true), style.Align(style.Center))).Children(func() {
			ui.TextInput(codes).Placeholder("600519,000001").Label("股票代码")
			ui.Select(period, []string{"day", "week", "month"})
			ui.Checkbox(golden, "金叉")
			ui.Checkbox(death, "死叉")
			ui.Checkbox(overbought, "超买")
			ui.Checkbox(oversold, "超卖")
			ui.Text("多选表示同时满足").Style(shellMutedText)
			ui.PrimaryButton("筛选").Disabled(func() bool { return running.Get() }).OnClick(run)
			ui.Button("复制命中代码").OnClick(func() {
				_ = revision.Get()
				codes := make([]string, 0, len(screenRows))
				for _, r := range screenRows {
					if r.Err == "" {
						codes = append(codes, r.Code)
					}
				}
				ui.Current().Clipboard().SetText(strings.Join(codes, ","))
			})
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

// MethodsPage is 我的选股方法: the method library and the seed action that
// compiles, backtests and registers the built-in examples.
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
		refresh := func() { revision.Update(func(n int) int { return n + 1 }) }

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

		ui.Column().Style(shellPageStyle).Children(func() {
			PageHeader("我的选股方法", nil, func() {
				ui.Button("刷新").OnClick(refresh)
			})
			OfflineBanner(svc)
			actionCard("载入内置示例方法",
				"逐个编译并在真实数据上回测，按验证工厂的结论注册；未过门槛的方法会如实标注为 rejected。",
				"载入内置方法", running, result, run)
			ui.Errored(func(err error, reset func()) {
				ErrorState(err, reset)
			}, func() {
				ui.Loading(func() {
					LoadingRows(3)
				}, func() {
					listMetaRow(data)
					ui.Row().Style(style.Of(style.Width(style.Fill), style.Gap(8), style.Align(style.Center))).Children(func() {
						ui.Select(statusFilter, []string{"", "verified", "observing", "rejected"})
						ui.TextInput(healthMin).Placeholder("最低健康分").Label("健康分")
					})
					listEmptyNote(data)
					pageTable([]PageColumn{
						{"id", "ID"}, {"name", "名称"}, {"status", "状态"}, {"version", "版本"},
						{"health", "健康分"}, {"updated", "更新时间"},
					}, func() []PageRow {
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
					}, PageMethods, nil)
				})
			})
		})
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
