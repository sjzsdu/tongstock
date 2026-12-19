package desktop

import (
	"context"
	"fmt"
	"strings"

	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/sjzsdu/tongstock/internal/desktop/shell"
)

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
