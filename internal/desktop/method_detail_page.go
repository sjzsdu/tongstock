package desktop

// The detail page of one method: /methods/{id}.
//
// It is a route of its own, so it can be reloaded, shared and linked to. The
// page shows the four things a reader needs before trusting a method: what
// it actually does, what the evidence says, which gates it passed or missed,
// and what it selected today.

import (
	"context"
	"fmt"
	"strings"

	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/sjzsdu/tongstock/internal/desktop/shell"
	"github.com/sjzsdu/tongstock/internal/methodregistry"
	"github.com/sjzsdu/tongstock/internal/methods"
)

// MethodDetailPage mounts the detail page of one method. The shell passes
// the method id the route names.
func MethodDetailPage(svc any, navigate func(string)) shell.Page {
	return func(id string) {
		revision := ui.NewSignal(0)
		detail := ui.NewAsync(func() int { return revision.Get() }, func(ctx context.Context, _ int) (*MethodDetailView, error) {
			library, ok := svc.(MethodLibraryService)
			if !ok {
				return nil, fmt.Errorf("当前服务不支持方法详情")
			}
			return library.MethodDetail(ctx, id)
		})
		running := ui.NewSignal(false)
		result := ui.NewSignal("")
		confirmDelete := ui.NewSignal(false)
		refresh := func() { revision.Update(func(n int) int { return n + 1 }) }
		// activator 是方法库的停用/启用。服务不支持时就没有这个按钮：
		// 没接通的按钮不显示。
		activator, canActivate := svc.(MethodActivator)
		// adder 把今天选出的一只或一批股票写进每日复盘和自选股；
		// 服务不支持时整块添加按钮都不出现。
		adder := newCandidateAdder(svc)

		// setActive 停用或重新启用这个方法。启用之后它是什么状态由方法库
		// 按它当前保存的证据决定：没过门槛的方法仍然过不了门槛。
		setActive := func(active bool) {
			if !canActivate {
				result.Set("当前服务不支持停用/启用方法")
				return
			}
			if err := activator.SetMethodActive(context.Background(), id, active); err != nil {
				result.Set("操作失败：" + err.Error())
				return
			}
			if active {
				result.Set("已重新启用这个方法；能否参与今日选股取决于它当前的证据")
			} else {
				result.Set("已停用这个方法，它不再参与今日选股")
			}
			refresh()
		}

		runRevalidate := func() {
			writer, ok := svc.(MethodWriter)
			if !ok {
				result.Set("当前服务不支持重跑验证")
				return
			}
			ch, err := writer.RevalidateMethod(context.Background(), id)
			if err != nil {
				result.Set("重跑失败：" + err.Error())
				return
			}
			running.Set(true)
			result.Set("正在用当前真实数据重跑验证…")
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
								result.Set("重跑失败：" + update.Err)
								return
							}
							refresh()
						}
					})
				}
			}()
		}

		deleteMethod := func() {
			writer, ok := svc.(MethodWriter)
			if !ok {
				result.Set("当前服务不支持删除方法")
				return
			}
			if err := writer.DeleteMethod(context.Background(), id); err != nil {
				result.Set("删除失败：" + err.Error())
				return
			}
			result.Set("已删除该方法，审计记录保留")
			if navigate != nil {
				navigate(shell.RouteMethods)
			}
		}

		ui.Column().Style(style.Of(shellPageStyle, style.Grow(1), style.MinHeight(0))).Children(func() {
			followData(refresh)
			PageHeader("方法详情", func() string {
				return "这个方法做什么、证据是什么、今天选出了什么"
			}, func() {
				ui.Button(func() string {
					if running.Get() {
						return "重跑中…"
					}
					return "重跑验证"
				}).Disabled(func() bool { return running.Get() }).OnClick(runRevalidate)
				// 停用/启用：按钮跟着方法的状态出现——在用的方法可以
				// 停用，已停用的方法可以启用；没有证据支持的方法不显示
				// 「启用」，因为启用救不了它，只能重跑验证。
				ui.Dynamic(func() {
					d := detail.Get()
					if d == nil {
						return
					}
					switch methodregistry.Status(d.Status) {
					case methodregistry.StatusRetired:
						ui.Button("启用方法").OnClick(func() { setActive(true) })
					case methodregistry.StatusVerified, methodregistry.StatusObserving, methodregistry.StatusDegraded, methodregistry.StatusCandidate:
						ui.Button("停用方法").OnClick(func() { setActive(false) })
					}
				})
				ui.Button("删除方法").OnClick(func() { confirmDelete.Set(true) })
				ui.Button("返回方法库").OnClick(func() {
					if navigate != nil {
						navigate(shell.RouteMethods)
					}
				})
			})
			// The cards are the direct children of the scroll view, with
			// its gap between them: a table inside another column of the
			// content gets no height to lay its rows out in.
			ui.ScrollView().Style(style.Of(style.Width(style.Fill), style.Grow(1), style.MinHeight(0), style.Gap(16))).Children(func() {
				OfflineBanner(svc)
				ui.Errored(func(err error, reset func()) {
					ErrorState(err, reset)
				}, func() {
					ui.Loading(func() {
						LoadingRows(3)
					}, func() {
						ui.Show(func() bool { return result.Get() != "" }, func() {
							ui.Text(func() string { return result.Get() }).Style(shellMutedText)
						})
						// 方法详情读在一个被跟踪的地方：数据落地时这
						// 一块重做一次，页面才有规则、证据和门槛。
						ui.Dynamic(func() {
							d := detail.Get()
							if d == nil {
								return
							}
							methodDetailRulesCard(d)
							methodDetailEvidenceCard(d)
							methodDetailGatesCard(d)
							methodDetailAdviceCard(d)
							methodDetailVersionsCard(d)
							methodDetailHitsCard(d, navigate, adder)
						})
					})
				})
			})
			ConfirmDialog(confirmDelete, "删除这个方法",
				"将删除该方法及其版本记录，删除后不可恢复；审计记录仍会保留。", deleteMethod)
		})
	}
}

// methodDetailRulesCard 是规则块：这个方法什么时候买、什么时候卖、拿多久。
func methodDetailRulesCard(d *MethodDetailView) {
	SectionCard("规则", "规则来自本机保存的编译产物；改动规则会存为新版本并重新验证。", func() {
		methodDetailLine("入场", methodRuleText(d.Rules, "entry"))
		methodDetailLine("退出", methodRuleText(d.Rules, "exit"))
		methodDetailLine("失效", methodRuleText(d.Rules, "invalid"))
		methodDetailLine("仓位", methodPositionText(d))
		methodDetailLine("持有", methodHoldingText(d))
		methodDetailLine("适用范围", d.Universe)
		if len(d.Invalidations) > 0 {
			methodDetailLine("失效条件", strings.Join(d.Invalidations, "；"))
		}
	})
}

// methodDetailEvidenceCard 是证据块：样本外的真实数字，以及它们的口径。
func methodDetailEvidenceCard(d *MethodDetailView) {
	ev := d.Evidence
	SectionCard("证据（样本外）", "口径：把同一验证窗口里所有触发信号放进一个组合账户——现金共享、每笔仓位按方法里设定的比例（默认 10%，最多同时 10 只），受涨跌停/停牌/成本约束，和「等权买入并持有整个股票池」的基准同资本、同窗口比较。夏普 = 收益 ÷ 波动率，衡量每承担一单位波动换来多少收益（门槛 ≥ 0.50）。收益是各验证窗口的均值，不是累计收益。", func() {
		if ev.OOSTrades == 0 && ev.Sharpe == nil {
			methodDetailLine("状态", "尚未验证")
			return
		}
		methodDetailLine("结论", ev.Verdict)
		methodDetailLine("样本外交易", fmt.Sprintf("%d 笔", ev.OOSTrades))
		if ev.WinRate != nil {
			methodDetailLine("胜率", fmt.Sprintf("%.1f%%", *ev.WinRate*100))
		}
		methodDetailLine("收益", fmt.Sprintf("%+.2f%%（各段均值）", ev.Return*100))
		methodDetailLine("最大回撤", fmt.Sprintf("%.2f%%", ev.MaxDrawdown*100))
		if ev.Sharpe != nil {
			methodDetailLine("夏普", fmt.Sprintf("%.2f", *ev.Sharpe))
		} else {
			methodDetailLine("夏普", "待验证")
		}
		if ev.Sortino != nil {
			methodDetailLine("索提诺", fmt.Sprintf("%.2f", *ev.Sortino))
		}
		if ev.UniverseSize > 0 {
			methodDetailLine("验证股票池", fmt.Sprintf("%d 只", ev.UniverseSize))
		}
		if ev.WindowStart != "" || ev.WindowEnd != "" {
			methodDetailLine("验证窗口", ev.WindowStart+" ~ "+ev.WindowEnd)
		}
		methodDetailLine("更新于", d.UpdatedAt)
	})
}

// methodDetailGatesCard 是门槛对照块：哪条门槛没过、实际值多少。
func methodDetailGatesCard(d *MethodDetailView) {
	gates := d.Evidence.Gates
	if len(gates) == 0 {
		return
	}
	SectionCard("门槛对照", "门槛由验证工厂固定，页面上只如实显示实际值，不改门槛。", func() {
		for _, gate := range gates {
			mark := "✗"
			tone := shell.StatusBlocked
			switch {
			case !gate.Known:
				mark = "—"
				tone = shell.TextMuted
			case gate.Passed:
				mark = "✓"
				tone = shell.StatusOK
			}
			ui.Row().Style(style.Of(style.Width(style.Fill), style.Gap(12), style.Align(style.Center))).Children(func() {
				ui.Text(mark).Style(style.Of(style.FontSize(shell.FontBody), style.TextColor(tone), style.Width(16)))
				ui.Text(gate.Name).Style(style.Of(style.Width(140), style.FontSize(shell.FontBody), style.TextColor(shell.Text)))
				ui.Text(gate.Threshold).Style(style.Of(style.Width(96), style.FontSize(shell.FontBody), style.TextColor(shell.TextMuted)))
				ui.Text(func() string {
					if gate.Known {
						return gate.Actual
					}
					return "未知"
				}).Style(style.Of(style.FontSize(shell.FontBody), style.TextColor(shell.Text)))
			})
		}
	})
}

// methodDetailAdviceCard 是建议块：没过门槛时给出下一步。
func methodDetailAdviceCard(d *MethodDetailView) {
	advice := d.Evidence.Advice
	if len(advice) == 0 {
		return
	}
	SectionCard("下一步", "这些建议不改变验证门槛，只改方法本身。", func() {
		for _, line := range advice {
			ui.Text("· " + line).Style(shellBodyText)
		}
	})
}

// methodDetailVersionsCard 是版本时间线：每次改动和它当时的验证结论。
func methodDetailVersionsCard(d *MethodDetailView) {
	if len(d.Versions) == 0 {
		return
	}
	SectionCard("版本时间线", "每一条版本都带着当时的验证结论和审计记录。", func() {
		for _, v := range d.Versions {
			ui.Row().Style(style.Of(style.Width(style.Fill), style.Gap(12), style.Align(style.Center))).Children(func() {
				ui.Text(fmt.Sprintf("v%d", v.Version)).Style(style.Of(style.Width(48), style.FontSize(shell.FontBody), style.TextColor(shell.Text)))
				ui.Text(v.CreatedAt).Style(style.Of(style.Width(96), style.FontSize(shell.FontBody), style.TextColor(shell.TextMuted)))
				ui.Text(v.Verdict).Style(style.Of(style.Width(120), style.FontSize(shell.FontBody), style.TextColor(shell.Text)))
				ui.Text(v.Reason).Style(style.Of(style.FontSize(shell.FontBody), style.TextColor(shell.TextMuted)))
			})
		}
	})
}

// methodHitColumns are the columns of 今天选出了什么: the rank of the hit, the
// stock, the action of the run and the way to add it.
var methodHitColumns = []PageColumn{
	{"rank", "排名"},
	{"code", "代码"},
	{"action", "动作"},
	{"op", "操作"},
}

// pageMethodHits is the read model of the table of 今天选出了什么: its column
// preferences stay apart from the tables of the other pages.
const pageMethodHits = "method-hits"

// methodHitsHint says how the table and its buttons work.
const methodHitsHint = "命中来自最近一次选股运行；点代码打开个股详情，点其他列选中行（按住 Cmd 可多选），每行可单独加入复盘和自选，选中的行可一次批量加入。"

// methodDetailHitsCard 是今天这个方法选出了什么：每一只都能加入每日复盘和
// 自选股，选中的行可以一次批量加入。卡片、多选和写入都用 今日候选 的同一
// 套（addToReviewCard / candidateAdder）。
func methodDetailHitsCard(d *MethodDetailView, navigate func(string), adder *candidateAdder) {
	if len(d.TodayHits) == 0 {
		SectionCard("今天选出了什么", methodHitsHint, func() {
			ui.Text("今天未命中").Style(shellBodyText)
		})
		return
	}
	note := func() string { return methodHitsNote(d) }
	addToReviewCard(addToReviewCardOptions{
		PageID:  pageMethodHits,
		Hint:    methodHitsHint,
		Adder:   adder,
		Note:    note,
		Columns: methodHitColumns,
		Title: func() string {
			return fmt.Sprintf("今天选出了什么 · %d 只", len(d.TodayHits))
		},
		Rows: func() []PageRow {
			out := make([]PageRow, 0, len(d.TodayHits))
			for _, hit := range d.TodayHits {
				out = append(out, pageRow(map[string]string{
					"rank":   fmt.Sprintf("#%d", hit.Rank),
					"code":   hit.Code,
					"action": hit.Action,
				}))
			}
			return out
		},
		Cell: func(row PageRow, col PageColumn) {
			code := row.Cells["code"]
			switch col.Key {
			case "action":
				actionBadge(deskCandidateActionLabel(row.Cells["action"]), deskCandidateActionTone(row.Cells["action"]))
			case "op":
				if adder == nil {
					ui.Text("—")
					return
				}
				ui.Button("加复盘").Label("加复盘 " + code).
					Disabled(func() bool { return adder.adding.Get() }).
					OnClick(func() { adder.add(addToReview, []string{code}, note(), false) })
				ui.Button("加自选").Label("加自选 " + code).
					Disabled(func() bool { return adder.adding.Get() }).
					OnClick(func() { adder.add(addToWatchlist, []string{code}, note(), false) })
			case "code":
				cell := deskCell(deskRow{row: row}, col, "", nil)
				if code == "" {
					return
				}
				// ObserveInput hears the press without taking it, so a
				// plain click opens the stock while the table still
				// chooses the row; a Cmd-click only chooses.
				cell.Style(style.Cursor(style.CursorPointer))
				cell.ObserveInput(func(ev ui.InputEvent) {
					if ev.Kind == ui.InputPointerDown && ev.Button == 0 && ev.Clicks == 1 && ev.Mods == 0 {
						openStock(navigate, code)
					}
				})
			default:
				deskCell(deskRow{row: row}, col, "", nil)
			}
		},
	})
}

// methodHitsNote is the automatic source note of a stock added from 今天选出
// 了什么: the method that picked it and the data date of that run.
func methodHitsNote(d *MethodDetailView) string {
	note := "方法选出"
	if d == nil {
		return note
	}
	if name := strings.TrimSpace(d.Name); name != "" {
		note += "：" + name
	}
	if date := strings.TrimSpace(d.DataDate); date != "" {
		note += "（" + date + "）"
	}
	return note
}

// methodDetailLine 是详情页里的一行：左边是标签，右边是值。
func methodDetailLine(label, value string) {
	if strings.TrimSpace(value) == "" {
		value = "未设置"
	}
	ui.Row().Style(style.Of(style.Width(style.Fill), style.Gap(12), style.Align(style.Center))).Children(func() {
		ui.Text(label).Style(style.Of(style.Width(96), style.FontSize(shell.FontBody), style.TextColor(shell.TextMuted)))
		ui.Text(value).Style(style.Of(style.FontSize(shell.FontBody), style.TextColor(shell.Text)))
	})
}

// methodRuleText 把一条规则翻译成人能读的话。
func methodRuleText(rules *methodregistry.CardRules, kind string) string {
	if rules == nil {
		return "未设置"
	}
	var expr *methods.Expr
	switch kind {
	case "entry":
		expr = rules.EntryRule
	case "exit":
		expr = rules.ExitRule
	case "invalid":
		expr = rules.InvalidRule
	}
	return methodExprText(expr)
}

// methodExprText 把一个表达式节点翻译成一句话。
func methodExprText(expr *methods.Expr) string {
	if expr == nil {
		return ""
	}
	switch expr.Type {
	case methods.NodeIndicator:
		return methodIndicatorLabel(expr.Indicator)
	case methods.NodeConstant:
		if expr.Value == nil {
			return "0"
		}
		return fmt.Sprintf("%g", *expr.Value)
	case methods.NodeCompare:
		left := methodExprText(expr.Left)
		right := methodExprText(expr.Right)
		if left == "" || right == "" {
			return ""
		}
		return left + " " + methodCmpLabel(string(expr.Op)) + " " + right
	case methods.NodeAnd:
		return methodExprJoin(expr.Children, "同时满足")
	case methods.NodeOr:
		return methodExprJoin(expr.Children, "任一满足")
	case methods.NodeNot:
		inner := methodExprText(firstExpr(expr))
		if inner == "" {
			return ""
		}
		return "不满足 " + inner
	case methods.NodeInWindow:
		inner := methodExprText(firstExpr(expr))
		return fmt.Sprintf("最近 %d 天内 %s", expr.WindowDays, inner)
	case methods.NodeRank:
		return fmt.Sprintf("按 %s 排在横截面前 %g%%", methodIndicatorLabel(expr.RankBy), expr.RankPct*100)
	case methods.NodeCross:
		return fmt.Sprintf("%s %s", methodIndicatorLabel(expr.Indicator), map[string]string{"above": "上穿", "below": "下穿"}[expr.Cross])
	case methods.NodeAmbiguous:
		return "条件未写清楚（" + strings.Join(expr.AmbiguousReasons, "；") + "）"
	}
	return ""
}

// methodExprJoin 把一组条件合成一句话。
func methodExprJoin(children []*methods.Expr, joiner string) string {
	parts := []string{}
	for _, child := range children {
		if text := methodExprText(child); text != "" {
			parts = append(parts, text)
		}
	}
	if len(parts) == 0 {
		return ""
	}
	return strings.Join(parts, " 且 ")
}

// firstExpr 取出第一个子节点。
func firstExpr(expr *methods.Expr) *methods.Expr {
	if expr == nil || len(expr.Children) == 0 {
		return nil
	}
	return expr.Children[0]
}

// methodPositionText 是仓位那行。
func methodPositionText(d *MethodDetailView) string {
	if d.Rules == nil || d.Rules.Position == nil {
		return "未设置"
	}
	pos := d.Rules.Position
	switch pos.Mode {
	case "pct_equity":
		if pos.PctEquity == nil {
			return "按权益比例（未填）"
		}
		return fmt.Sprintf("按权益 %.1f%%", *pos.PctEquity*100)
	case "fixed_lots":
		if pos.FixedLots == nil {
			return "固定手数（未填）"
		}
		return fmt.Sprintf("固定 %d 手", *pos.FixedLots)
	case "kelly_half":
		return "半凯利仓位（按回测胜率动态定仓）"
	}
	return "未设置"
}

// methodHoldingText 是持有与止损那行。
func methodHoldingText(d *MethodDetailView) string {
	if d.Rules == nil || d.Rules.Holding == nil {
		return d.Holding
	}
	h := d.Rules.Holding
	parts := []string{}
	if text := d.Holding; text != "" {
		parts = append(parts, text)
	}
	if h.StopLoss != nil {
		parts = append(parts, fmt.Sprintf("止损 %.1f%%", *h.StopLoss*100))
	}
	if h.TakeProfit != nil {
		parts = append(parts, fmt.Sprintf("止盈 %.1f%%", *h.TakeProfit*100))
	}
	if h.TrailingStop != nil {
		parts = append(parts, fmt.Sprintf("移动止盈 %.1f%%", *h.TrailingStop*100))
	}
	if len(parts) == 0 {
		return "由退出规则决定"
	}
	return strings.Join(parts, " · ")
}
