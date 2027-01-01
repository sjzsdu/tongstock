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

// OpsDiagnostics is the diagnosis half of the ops page: the watermarks of
// the data, the counts of what the user keeps, the paradigm alerts and the
// background tasks.
type OpsDiagnostics interface {
	Diagnostics(ctx context.Context) (DiagnosticsView, error)
}

// OpsPage is 质量与验收: the diagnosis of the system, the gate
// configuration, the quick verification, the daily closed loop, the
// reconciliation and the lineage of the formal database.
//
// navigate goes to another route of the shell. The market snapshot page
// is not an entry of the sidebar: it is the troubleshooting page of the
// snapshots, and the diagnosis links to it, so that the reason a
// snapshot is not ready is one click away. navigate may be nil: the page
// then shows everything but the link.
func OpsPage(svc OpsService, navigate func(string)) shell.Page {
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
		confirmAccept := ui.NewSignal(false)
		confirmUnlock := ui.NewSignal(false)
		// unlockTaskID is the snapshot the unlock confirmation names:
		// the card fills it from its input, the dialog reads it.
		unlockTaskID := ui.NewSignal("")
		// The page opens on the diagnosis of the system: the other four
		// groups of cards wait for the click that asks for them.
		openDiagnosis := ui.NewSignal(true)
		openQuality := ui.NewSignal(false)
		openAcceptance := ui.NewSignal(false)
		openAutomation := ui.NewSignal(false)
		openNews := ui.NewSignal(false)

		// The diagnosis of the system: read in the background, so that
		// the page opens right away.
		var diagnostics DiagnosticsView
		diagnosticsReady := ui.NewSignal(0)
		diagnosticsErr := ui.NewSignal("")
		loadDiagnostics := func() {
			diag, ok := svc.(OpsDiagnostics)
			if !ok {
				return
			}
			c := ui.Current()
			go func() {
				view, err := diag.Diagnostics(context.Background())
				c.Post(func() {
					if err != nil {
						diagnosticsErr.Set(err.Error())
						return
					}
					diagnostics = view
					diagnosticsReady.Update(func(n int) int { return n + 1 })
				})
			}()
		}
		loadDiagnostics()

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

		// The page fills the window: the head with the refresh stays
		// put, and the groups of cards under it scroll.
		ui.Column().Style(style.Of(shellPageStyle, style.Grow(1), style.MinHeight(0))).Children(func() {
			// The diagnosis follows the data as well as the button: a
			// sync that ended reads it again on its own.
			followData(loadDiagnostics)
			PageHeader("质量与验收", func() string {
				return "质量门、快速验证、每日闭环、对账与验收链路"
			}, func() {
				ui.Button("刷新诊断").OnClick(loadDiagnostics)
			})
			ui.ScrollView().Style(style.Of(
				style.Width(style.Fill),
				style.Grow(1),
				style.MinHeight(0),
				style.Gap(16),
			)).Children(func() {
				OfflineBanner(svc)
				// The cards of the page are five groups. The page opens
				// on the diagnosis of the system, which is the answer to
				// 「什么不对」; the rest open when they are asked for.
				collapsibleCard("运行诊断", "数据水位、快照状态、清单数量、范式告警与后台任务。", openDiagnosis, func() {
					ui.Show(func() bool { return diagnosticsErr.Get() != "" }, func() {
						StatusBanner("blocked", func() string { return "诊断读取失败：" + diagnosticsErr.Get() })
					})
					ui.Show(func() bool { return diagnosticsReady.Get() == 0 && diagnosticsErr.Get() == "" }, func() {
						LoadingRows(2)
					})
					ui.Show(func() bool { return diagnosticsReady.Get() > 0 }, func() {
						opsDiagnostics(diagnostics, navigate)
					})
				})
				collapsibleCard("数据质量", "配置来自质量门默认配置；快速验证用本地真实日线跑数据质量与回测黄金集两道门。", openQuality, func() {
					ui.Row().Style(style.Of(style.Width(style.Fill), style.Gap(8), style.Wrap(true))).Children(func() {
						ui.PrimaryButton("运行快速验证").Disabled(func() bool { return running.Get() }).OnClick(verify)
						ui.Button("重跑验收").OnClick(func() { confirmAccept.Set(true) })
					})
					feedbackLine(message, errText)
					ui.Show(func() bool { return gates.Get() > 0 }, func() {
						StatusBanner(gateBannerLevel(gateRows), func() string {
							return fmt.Sprintf("快速验证：%d 个门，%d 个通过", len(gateRows), gateRowsPassed(gateRows))
						})
						deskTableArea(func() {
							DeskTable(DeskTableOptions{
								Columns: []PageColumn{{"name", "验证项"}, {"status", "状态"}, {"score", "得分"}, {"message", "说明"}},
								Rows: func() []PageRow {
									out := make([]PageRow, 0, len(gateRows))
									for _, gate := range gateRows {
										out = append(out, pageRow(map[string]string{
											"name": gate.Name, "status": deskGateStatusLabel(gate.Status),
											"score": fmt.Sprintf("%.1f", gate.Score), "message": gate.Message,
										}))
									}
									return out
								},
								EmptyTitle: "没有验证结果",
							})
						})
					})
					deskTableArea(func() {
						DeskTable(DeskTableOptions{
							Columns: []PageColumn{{"name", "质量门"}, {"status", "配置"}},
							Rows: func() []PageRow {
								out := make([]PageRow, 0, len(QualityGates()))
								for _, gate := range QualityGates() {
									out = append(out, pageRow(map[string]string{"name": gate.Name, "status": gate.Status}))
								}
								return out
							},
							EmptyTitle: "没有质量门",
						})
					})
				})
				collapsibleCard("验收", "验收证明软件链路与血缘，不承诺未来收益。", openAcceptance, func() {
					ui.Errored(func(err error, reset func()) {
						ErrorState(err, reset)
					}, func() {
						ui.Loading(func() {
							LoadingRows(3)
						}, func() {
							deskTableArea(func() {
								DeskTable(DeskTableOptions{
									Columns: []PageColumn{{"check", "检查项"}, {"value", "值"}, {"status", "状态"}},
									Rows: func() []PageRow {
										out := make([]PageRow, 0, len(acceptance.Get()))
										for _, row := range acceptance.Get() {
											out = append(out, pageRow(map[string]string{
												"check": row.Check, "value": row.Value, "status": row.Status,
											}))
										}
										return out
									},
									EmptyTitle: "没有验收项",
								})
							})
						})
					})
				})
				if ops, ok := svc.(AutomationOps); ok {
					collapsibleCard("自动化", "每日闭环跑当天的链路；对账在同一交易日对比冻结快照与 as-of 读取。", openAutomation, func() {
						automationCard(ops, confirmUnlock, unlockTaskID)
						if reconcile, ok := svc.(ReconcileOps); ok {
							reconcileCard(reconcile)
						}
					})
				}
				if news, ok := svc.(NewsOps); ok {
					collapsibleCard("资讯维护", "抓取全局快讯入库，或用当前实体规则重建新闻与股票的关联。", openNews, func() {
						newsOpsCard(news, loadDiagnostics)
					})
				}
			})
			// The confirmations sit at the head of the page, outside
			// the groups they act on: a dialog inside a closed group
			// would be hidden behind it.
			ConfirmDialog(confirmAccept, "重跑验收", "验收会重新核对正式数据库的血缘与完整性，可能需要一点时间。", reverify)
			if ops, ok := svc.(AutomationOps); ok {
				unlockTaskDialog(ops, confirmUnlock, unlockTaskID)
			}
		})
	}
}

// opsDiagnostics is the diagnosis section: the watermarks of the data, the
// counts of what the user keeps, the paradigm alerts and the background
// tasks.
func opsDiagnostics(view DiagnosticsView, navigate func(string)) {
	DeskTable(DeskTableOptions{
		Columns: []PageColumn{{"item", "项目"}, {"value", "值"}},
		Rows: func() []PageRow {
			return []PageRow{
				pageRow(map[string]string{"item": "最新日线", "value": orDashText(view.LatestKlineDate)}),
				pageRow(map[string]string{"item": "最新快照", "value": orDashText(view.SnapshotID)}),
				pageRow(map[string]string{"item": "快照状态", "value": orDashText(deskSnapshotStatusLabel(view.SnapshotStatus))}),
				pageRow(map[string]string{"item": "快照覆盖率", "value": orDashText(view.SnapshotCoverage)}),
				pageRow(map[string]string{"item": "方法数量", "value": fmt.Sprintf("%d", view.MethodCount)}),
				pageRow(map[string]string{"item": "自选股数量", "value": fmt.Sprintf("%d", view.WatchlistCount)}),
				pageRow(map[string]string{"item": "股票池数量", "value": fmt.Sprintf("%d", view.PoolCount)}),
			}
		},
		EmptyTitle: "没有诊断数据",
	})
	// The snapshot page itself is not an entry of the sidebar: the
	// diagnosis is where it is entered from, right below the rows that
	// say how the newest snapshot stands.
	ui.Show(func() bool { return navigate != nil }, func() {
		ui.Row().Style(style.Of(style.Width(style.Fill), style.Gap(8), style.Align(style.Center))).Children(func() {
			ui.Button("查看快照详情").OnClick(func() { navigate(shell.RouteMarket) })
		})
	})
	DeskTable(DeskTableOptions{
		Columns: []PageColumn{{"time", "时间"}, {"title", "标题"}, {"detail", "说明"}, {"severity", "级别"}},
		Rows: func() []PageRow {
			out := make([]PageRow, 0, len(view.Alerts))
			for _, alert := range view.Alerts {
				out = append(out, pageRow(map[string]string{
					"time": alert.Time, "title": alert.Title,
					"detail": alert.Detail, "severity": deskSeverityLabel(alert.Severity),
				}))
			}
			return out
		},
		EmptyTitle: "没有范式告警",
		EmptyHint:  func() string { return "范式条件触发时，告警会出现在这里。" },
	})
	DeskTable(DeskTableOptions{
		Columns: []PageColumn{
			{"name", "任务"}, {"kind", "类型"}, {"running", "运行中"},
			{"started", "开始时间"}, {"ended", "上次结束"}, {"error", "上次错误"},
		},
		Rows: func() []PageRow {
			out := make([]PageRow, 0, len(view.Tasks))
			for _, task := range view.Tasks {
				out = append(out, pageRow(map[string]string{
					"name": task.Name, "kind": task.Kind, "running": yesNo(task.Running),
					"started": task.StartedAt, "ended": task.LastEnded, "error": task.LastError,
				}))
			}
			return out
		},
		EmptyTitle: "没有后台任务",
	})
}

// unlockTaskDialog is the confirmation before a stuck task lock is
// released. It sits at the head of the page, outside the group it acts
// on, so that it is never behind a closed group; what it ran is said by
// a toast, which the whole page can show.
func unlockTaskDialog(ops AutomationOps, confirmUnlock *ui.Signal[bool], unlock *ui.Signal[string]) {
	ConfirmDialog(confirmUnlock, "解锁任务锁", "解锁会释放卡住的任务锁，让每日闭环可以重新运行；正在运行的任务不受影响。", func() {
		id := unlock.Peek()
		c := ui.Current()
		go func() {
			out, err := ops.UnlockAutomation(context.Background(), id)
			c.Post(func() {
				if err != nil {
					Toast(c, "解锁失败："+err.Error(), true)
					return
				}
				Toast(c, out.Summary, false)
			})
		}()
	})
}

// automationCard runs the daily closed loop and releases a stuck lock. The
// unlock asks first: it lets a job run that another job may be holding.
func automationCard(ops AutomationOps, confirmUnlock *ui.Signal[bool], unlock *ui.Signal[string]) {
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

	SectionCard("每日闭环", "在最新 frozen + ready 快照上跑选股、持仓判断和提醒；任务锁卡住时先解锁。", func() {
		ui.Row().Style(style.Of(style.Width(style.Fill), style.Gap(8), style.Wrap(true), style.Align(style.Center))).Children(func() {
			ui.TextInput(snapshotID).Placeholder("快照 ID（解锁时填）").Label("快照 ID")
			ui.PrimaryButton("运行每日闭环").Disabled(func() bool { return running.Get() }).OnClick(func() {
				act(func() (ActionResult, error) {
					return ops.RunAutomation(context.Background())
				})
			})
			ui.Button("解锁任务锁").Disabled(func() bool { return running.Get() }).OnClick(func() {
				unlock.Set(snapshotID.Peek())
				confirmUnlock.Set(true)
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
	SectionCard("对账诊断", "同一交易日对比冻结快照路径与 as-of 读取路径；不写入正式结果。", func() {
		ui.Row().Style(style.Of(style.Width(style.Fill), style.Gap(8), style.Wrap(true), style.Align(style.Center))).Children(func() {
			ui.TextInput(date).Placeholder("2026-12-18").Label("交易日")
			ui.PrimaryButton("运行对账").Disabled(func() bool { return running.Get() }).OnClick(run)
		})
		ui.Text(func() string { return message.Get() }).Style(shellMutedText)
	})
}

// gateBannerLevel is the level of the banner of the quick verification: it
// is green when every gate passed, red when one did not.
func gateBannerLevel(rows []GateRow) string {
	if gateRowsPassed(rows) == len(rows) && len(rows) > 0 {
		return "ok"
	}
	return "blocked"
}

// gateRowsPassed counts the gates that passed.
func gateRowsPassed(rows []GateRow) int {
	passed := 0
	for _, row := range rows {
		if strings.EqualFold(row.Status, "passed") || strings.EqualFold(row.Status, "pass") {
			passed++
		}
	}
	return passed
}

// orDashText is the value, or a dash when there is none.
func orDashText(value string) string {
	if strings.TrimSpace(value) == "" {
		return "—"
	}
	return value
}

// yesNo says whether a task runs, in Chinese.
func yesNo(on bool) string {
	if on {
		return "是"
	}
	return "否"
}
