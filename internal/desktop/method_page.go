package desktop

// The cards of 我的选股方法: the summary line, the card of a method that
// takes part in today's selection, and the folded table of the experiments.
//
// A method that takes part in today's selection is an asset of the user, so
// it gets a card that answers three questions at a glance: what it buys,
// whether it can be trusted, and what it selected today. A method that did
// not pass validation is an experiment: it stays in a folded table, with the
// reason it did not pass, until the user asks for it.

import (
	"fmt"
	"strings"

	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/sjzsdu/tongstock/internal/desktop/shell"
	"github.com/sjzsdu/tongstock/internal/methodregistry"
)

// methodLibrarySummaryCard 是页面顶部的摘要：每种状态各有多少个方法，
// 以及这些证据所依据的行情数据日期。
//
// 摘要读的是 view()，不是一份算好的字符串：数据落地时它自己更新，
// 不用把整页重做一遍。状态过滤在摘要之外，改筛选时列表重做，筛选器
// 不动。
func methodLibrarySummaryCard(view func() MethodLibraryView, statusFilter *ui.Signal[string]) {
	SectionCard("方法库", "", func() {
		ui.Text(func() string { return methodLibrarySummaryLine(view()) }).Style(shellMutedText)
		ui.Row().Style(style.Of(style.Width(style.Fill), style.Gap(8), style.Align(style.Center))).Children(func() {
			ui.SelectNamed(statusFilter, methodStatusChoices, methodStatusFilterLabel).Label("状态过滤")
		})
	})
}

// methodLibrarySummaryLine 是摘要那一行：各状态各有多少个方法，证据依据
// 的行情数据是哪一天。
func methodLibrarySummaryLine(view MethodLibraryView) string {
	parts := []string{}
	if view.Counts.InUse > 0 {
		parts = append(parts, fmt.Sprintf("%d 个在用", view.Counts.InUse))
	}
	if view.Counts.Observing > 0 {
		parts = append(parts, fmt.Sprintf("%d 个观察中", view.Counts.Observing))
	}
	if view.Counts.Degraded > 0 {
		parts = append(parts, fmt.Sprintf("%d 个已降级", view.Counts.Degraded))
	}
	if view.Counts.Failed > 0 {
		parts = append(parts, fmt.Sprintf("%d 个未通过验证", view.Counts.Failed))
	}
	if view.Counts.Draft > 0 {
		parts = append(parts, fmt.Sprintf("%d 个草稿", view.Counts.Draft))
	}
	if view.Counts.Retired > 0 {
		parts = append(parts, fmt.Sprintf("%d 个已停用", view.Counts.Retired))
	}
	if len(parts) == 0 {
		parts = append(parts, "还没有方法")
	}
	summary := strings.Join(parts, " · ")
	if view.DataDate != "" {
		summary += " · 数据日期 " + view.DataDate
	}
	return summary
}

// methodFiltered 是按状态过滤后的方法：空选择是全部。
func methodFiltered(items []MethodSummary, status string) []MethodSummary {
	if strings.TrimSpace(status) == "" {
		return items
	}
	out := []MethodSummary{}
	for _, item := range items {
		if item.Status == status {
			out = append(out, item)
		}
	}
	return out
}

// methodActiveSection 是参与今日选股的方法：每个方法一张卡片。
func methodActiveSection(view MethodLibraryView, navigate func(string), status string, actions methodRowActions) {
	items := methodFiltered(view.Active, status)
	if len(items) == 0 {
		EmptyState("还没有在用的方法", view.EmptyReason, nil)
		return
	}
	SectionCard("我的方法（参与今日选股）", "点卡片上的「查看详情」打开这个方法自己的页面；「编辑」改规则后会存为新版本并重新验证。", func() {
		for _, item := range items {
			methodCard(item, navigate, actions)
		}
	})
}

// methodCard 是一个方法：名字、状态、它做什么、它的证据和它今天选出了什么。
func methodCard(item MethodSummary, navigate func(string), actions methodRowActions) {
	ui.Column().Style(style.Of(shellCardStyle, style.Gap(8))).Children(func() {
		ui.Row().Style(style.Of(style.Width(style.Fill), style.Gap(8), style.Align(style.Center))).Children(func() {
			ui.Text(item.Name).Style(style.Of(style.FontSize(shell.FontSizeSection), style.FontWeight(style.Bold), style.TextColor(shell.Text)))
			actionBadge(item.StatusLabel, item.StatusTone)
			ui.Spacer()
			ui.Button("查看详情 →").OnClick(func() {
				if navigate != nil {
					navigate(shell.MethodPath(item.ID))
				}
			})
		})
		ui.Text(item.RuleLine).Style(shellBodyText)
		meta := []string{}
		if item.Universe != "" {
			meta = append(meta, item.Universe)
		}
		if item.Holding != "" {
			meta = append(meta, "持有 "+item.Holding)
		}
		if health := methodHealthLine(item.Health); health != "" && health != "未跟踪" {
			meta = append(meta, health)
		}
		if len(meta) > 0 {
			ui.Text(strings.Join(meta, " · ")).Style(shellMutedText)
		}
		ui.Text(methodEvidenceLine(item.Evidence)).Style(shellMutedText)
		ui.Text(methodHitsLine(item)).Style(shellMutedText)
		if actions.hasAny() {
			methodActionButtons(item, actions)
		}
	})
}

// methodHitsLine 是卡片上今天命中那一行。
func methodHitsLine(item MethodSummary) string {
	if item.HitsToday > 0 {
		return fmt.Sprintf("今天命中 %d 只", item.HitsToday)
	}
	return "今天未命中"
}

// methodRowActions 是方法上可以直接做的三件事：用当前数据重新验证、改
// 规则并重验、删除。页面上每个方法（卡片或表格行）都带上它，用户不用先
// 进详情页才能动一个方法。
type methodRowActions struct {
	Revalidate func(MethodSummary)
	Edit       func(MethodSummary)
	Delete     func(MethodSummary)
	// Busy 表示有一个操作正在跑：跑的时候按钮都按下去。
	Busy func() bool
}

// hasAny 说明这里有没有可做的操作；一个都没有时页面上不画空的操作栏。
func (a methodRowActions) hasAny() bool {
	return a.Revalidate != nil || a.Edit != nil || a.Delete != nil
}

// idle 是按钮能不能按：没有操作在跑。
func (a methodRowActions) idle() bool {
	return a.Busy == nil || !a.Busy()
}

// canEdit 说明这个方法能不能进编辑表单：规则得是已经编译出来的可执行
// 规则，否则表单没有东西可反解。
func (a methodRowActions) canEdit(item MethodSummary) bool {
	return a.Edit != nil && item.Rules != nil && item.Rules.EntryRule != nil
}

// methodActionButtons 是一行操作按钮。按钮的无障碍标签带上方法名，屏幕上
// 只看得到「重新验证」「编辑」「删除」，读屏和测试却知道它动的是哪个方法。
func methodActionButtons(item MethodSummary, actions methodRowActions) {
	ui.Row().Style(style.Of(style.Width(style.Fill), style.Gap(shell.Space4), style.Align(style.Center))).Children(func() {
		if actions.Revalidate != nil {
			ui.Button("重新验证").
				Label("重新验证 " + item.Name).
				Disabled(func() bool { return !actions.idle() }).
				OnClick(func() { actions.Revalidate(item) })
		}
		if actions.Edit != nil {
			ui.Button("编辑").
				Label("编辑 " + item.Name).
				Disabled(func() bool { return !actions.idle() || !actions.canEdit(item) }).
				OnClick(func() { actions.Edit(item) })
		}
		if actions.Delete != nil {
			ui.Button("删除").
				Label("删除 " + item.Name).
				Disabled(func() bool { return !actions.idle() }).
				OnClick(func() { actions.Delete(item) })
		}
	})
}

// methodExperimentsSection 是没有通过验证的方法：折叠着的表格，表格下面是
// 选中这些行之后的操作栏。
func methodExperimentsSection(view MethodLibraryView, open *ui.Signal[bool], chosen *ui.Set[string], navigate func(string), status string, toolbar func(), actions methodRowActions) {
	items := methodFiltered(view.Experiments, status)
	if len(items) == 0 {
		return
	}
	title := fmt.Sprintf("实验与未通过验证（%d）", len(view.Experiments))
	hint := methodExperimentsHint(view)
	byID := methodSummariesByID(items)
	collapsibleCard(title, hint, open, func() {
		DeskTable(DeskTableOptions{
			PageID:  PageMethods,
			Columns: methodExperimentColumns,
			Rows:    func() []PageRow { return methodExperimentRows(items) },
			Cell: func(row PageRow, col PageColumn) {
				methodExperimentCell(row, col, navigate, actions, byID[row.Cells["id"]])
			},
			Chosen: chosen,
			RowKey: func(r PageRow) string { return r.Cells["id"] },
			OnActivate: func(row PageRow) {
				if navigate != nil {
					navigate(shell.MethodPath(row.Cells["id"]))
				}
			},
			EmptyTitle: "没有实验",
			EmptyHint:  func() string { return "" },
		})
		if toolbar != nil {
			toolbar()
		}
	})
}

// methodSummariesByID 把一组方法按 ID 索引：表格的一行只带单元格文字，
// 操作列要找回它背后的方法。
func methodSummariesByID(items []MethodSummary) map[string]MethodSummary {
	out := make(map[string]MethodSummary, len(items))
	for _, item := range items {
		out[item.ID] = item
	}
	return out
}

// methodExperimentsHint 是折叠区的说明：这些方法为什么没通过。
func methodExperimentsHint(view MethodLibraryView) string {
	reasons := map[string]int{}
	for _, item := range view.Experiments {
		if item.Evidence.Verdict != "" {
			reasons[item.Evidence.Verdict]++
		}
	}
	parts := []string{}
	for reason, count := range reasons {
		parts = append(parts, fmt.Sprintf("%s（%d 个）", reason, count))
	}
	if len(parts) == 0 {
		return "这些方法没有通过验证门槛，不参与今天的选股。"
	}
	sortStrings(parts)
	return "未通过原因：" + strings.Join(parts, "；") + "。点一行打开它自己的页面，看差在哪条门槛；「操作」列可以直接重新验证、编辑或删除。「夏普」是风险调整后的收益：收益 ÷ 波动率，越高越稳；样本外夏普按组合账户口径计算，≥ 0.50 才过门槛。"
}

// methodExperimentColumns 是实验表格的列：名字、状态、原因和几个关键数字，
// 最后一列是这一行能做的操作。
var methodExperimentColumns = []PageColumn{
	{"name", "名称"},
	{"status", "状态"},
	{"reason", "验证结论"},
	{"trades", "样本外交易"},
	{"sharpe", "夏普"},
	{"updated", "更新时间"},
	{"actions", "操作"},
}

// methodExperimentRows 把实验变成表格的行。
func methodExperimentRows(items []MethodSummary) []PageRow {
	rows := []PageRow{}
	for _, item := range items {
		cells := map[string]string{
			"id":      item.ID,
			"name":    item.Name,
			"status":  item.Status,
			"reason":  item.Evidence.Verdict,
			"updated": item.UpdatedAt,
		}
		if item.Evidence.OOSTrades > 0 {
			cells["trades"] = fmt.Sprintf("%d", item.Evidence.OOSTrades)
		} else {
			cells["trades"] = "待验证"
		}
		if item.Evidence.Sharpe != nil {
			cells["sharpe"] = fmt.Sprintf("%.2f", *item.Evidence.Sharpe)
		} else {
			cells["sharpe"] = "待验证"
		}
		rows = append(rows, pageRow(cells))
	}
	return rows
}

// methodExperimentCell 是实验表格里一格的内容：状态写成中文并带语气，
// 名字那一格打开这个方法自己的页面，操作列放重新验证/编辑/删除。
func methodExperimentCell(row PageRow, col PageColumn, navigate func(string), actions methodRowActions, item MethodSummary) {
	switch col.Key {
	case "status":
		label, tone := deskMethodStatus(row.Cells["status"])
		actionBadge(label, tone)
		return
	case "name":
		cell := ui.Text(row.Cells["name"])
		if navigate != nil {
			cell.OnClick(func() { navigate(shell.MethodPath(row.Cells["id"])) })
		}
		return
	case "actions":
		if item.ID == "" {
			return
		}
		methodActionButtons(item, actions)
		return
	}
	deskCell(deskRow{row: row}, col, "", nil)
}

// sortStrings 把一段文字排成稳定的顺序，让折叠区的说明每次都一样。
func sortStrings(items []string) {
	for i := 1; i < len(items); i++ {
		for j := i; j > 0 && items[j] < items[j-1]; j-- {
			items[j], items[j-1] = items[j-1], items[j]
		}
	}
}

// methodStatusLabel 是状态的中文名字，详情页和卡片共用。
func methodStatusLabel(status string) string {
	label, _ := deskMethodStatus(status)
	return label
}

// methodIsActiveState 是一个状态是否属于「参与今日选股」那一组。
func methodIsActiveState(status methodregistry.Status) bool {
	switch status {
	case methodregistry.StatusVerified, methodregistry.StatusObserving, methodregistry.StatusDegraded:
		return true
	}
	return false
}
