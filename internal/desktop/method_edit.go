package desktop

// 编辑一个方法：把方法当前版本的规则反解到向导的控件上，改完存为新版本，
// 并在真实数据上重新验证。
//
// 编辑不是「改个名字」：规则、股票池、仓位和止损都在这张表单里，保存走的
// 是 UpdateMethodRules —— 新版本 + 新证据，旧证据留在版本时间线里。表单
// 反解不出来的规则（交叉、排名、时间窗口）原样保留，界面明说这里不能改。

import (
	"context"
	"fmt"
	"strconv"
	"strings"

	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/sjzsdu/tongstock/internal/desktop/shell"
	"github.com/sjzsdu/tongstock/internal/methods"
	"github.com/sjzsdu/tongstock/internal/universe"
)

// methodEditForm 是编辑一个方法的表单状态：一份草稿反解到控件上，保存时
// 再从控件读回一份草稿。
type methodEditForm struct {
	svc    any
	onDone func()

	open         *ui.Signal[bool]
	id           *ui.Signal[string]
	name         *ui.Signal[string]
	description  *ui.Signal[string]
	universeID   *ui.Signal[string]
	excludeST    *ui.Signal[bool]
	marketState  *ui.Signal[string]
	marketCapMin *ui.Signal[string]
	marketCapMax *ui.Signal[string]
	maxPositions *ui.Signal[string]
	positionMode *ui.Signal[string]
	positionPct  *ui.Signal[string]
	holdingMin   *ui.Signal[string]
	holdingMax   *ui.Signal[string]
	stopLoss     *ui.Signal[string]
	takeProfit   *ui.Signal[string]
	entryJoin    *ui.Signal[string]
	exitJoin     *ui.Signal[string]
	entryRows    []methodConditionRow
	exitRows     []methodConditionRow
	// entryRaw / exitRaw 是表单不能逐条展开的规则：原样保留，保存时用它们，
	// 不用条件行重建。
	entryRaw *methods.Expr
	exitRaw  *methods.Expr
	rowsRev  *ui.Signal[int]
	running  *ui.Signal[bool]
	result   *ui.Signal[string]
	pools    *ui.Async[[]MethodPoolOption]
	original methods.Draft
}

// newMethodEditForm 是编辑表单的初始状态：控件给默认值，打开时由 Load
// 用方法自己的规则覆盖。
func newMethodEditForm(svc any, onDone func()) *methodEditForm {
	f := &methodEditForm{
		svc:          svc,
		onDone:       onDone,
		open:         ui.NewSignal(false),
		id:           ui.NewSignal(""),
		name:         ui.NewSignal(""),
		description:  ui.NewSignal(""),
		universeID:   ui.NewSignal(universe.DefaultPoolID),
		excludeST:    ui.NewSignal(true),
		marketState:  ui.NewSignal(""),
		marketCapMin: ui.NewSignal(""),
		marketCapMax: ui.NewSignal(""),
		maxPositions: ui.NewSignal(""),
		positionMode: ui.NewSignal("pct_equity"),
		positionPct:  ui.NewSignal("10"),
		holdingMin:   ui.NewSignal("3"),
		holdingMax:   ui.NewSignal("20"),
		stopLoss:     ui.NewSignal("-7"),
		takeProfit:   ui.NewSignal(""),
		entryJoin:    ui.NewSignal("and"),
		exitJoin:     ui.NewSignal("and"),
		rowsRev:      ui.NewSignal(0),
		running:      ui.NewSignal(false),
		result:       ui.NewSignal(""),
	}
	f.pools = ui.NewAsync(func() int { return 0 }, func(ctx context.Context, _ int) ([]MethodPoolOption, error) {
		if poolSvc, ok := svc.(MethodPoolService); ok {
			return poolSvc.MethodPools(ctx)
		}
		return builtinPoolOptions(), nil
	})
	return f
}

// Load 用方法当前的规则填满表单并打开它。没有可执行规则的方法不进表单：
// 没有东西可反解，硬打开只会得到一份空规则。
func (f *methodEditForm) Load(item MethodSummary) bool {
	if item.Rules == nil || item.Rules.EntryRule == nil {
		return false
	}
	d := methodDraftFromSummary(item)
	f.original = d
	f.id.Set(item.ID)
	f.name.Set(d.Name)
	f.description.Set(d.Description)
	f.universeID.Set(d.Universe)
	f.excludeST.Set(d.ExcludeST)
	f.marketState.Set(methodMarketStateValue(d.MarketState))
	f.marketCapMin.Set(methodNumberEditText(d.MarketCapMin))
	f.marketCapMax.Set(methodNumberEditText(d.MarketCapMax))
	f.maxPositions.Set(methodPositiveEditText(d.MaxPositions))
	f.positionMode.Set(d.PositionMode)
	f.positionPct.Set(methodPercentEditText(d.PositionPct))
	f.holdingMin.Set(methodPositiveEditText(d.HoldingMinDays))
	f.holdingMax.Set(methodPositiveEditText(d.HoldingMaxDays))
	f.stopLoss.Set(methodPercentEditText(d.StopLossPct))
	f.takeProfit.Set(methodPercentEditText(d.TakeProfitPct))
	entryRows, entryJoin, entryRaw := methodRowsFromExpr(d.Entry, false)
	f.entryRows, f.entryRaw = entryRows, entryRaw
	f.entryJoin.Set(entryJoin)
	exitRows, exitJoin, exitRaw := methodRowsFromExpr(d.Exit, true)
	f.exitRows, f.exitRaw = exitRows, exitRaw
	f.exitJoin.Set(exitJoin)
	f.rowsRev.Update(func(n int) int { return n + 1 })
	f.result.Set("")
	f.running.Set(false)
	f.open.Set(true)
	return true
}

// methodDraftFromSummary 把页面的一条方法数据还原成编辑表单的草稿。表单
// 不展示的字段（板块过滤、户均持股、换手率、移动止盈、验证口径）也一并
// 带上，保存时原样交回去，不会因为一次改名被悄悄丢掉。
func methodDraftFromSummary(item MethodSummary) methods.Draft {
	d := methods.Draft{
		Name:                  item.Name,
		Description:           item.Description,
		SourceKind:            "structured",
		Universe:              item.UniverseID,
		BoardFilter:           append([]string{}, item.Scope.BoardFilter...),
		MarketCapMin:          item.Scope.MarketCapMin,
		MarketCapMax:          item.Scope.MarketCapMax,
		AvgSharesPerHolderMin: item.Scope.AvgSharesPerHolderMin,
		AvgSharesPerHolderMax: item.Scope.AvgSharesPerHolderMax,
		AvgTurnoverMin:        item.Scope.AvgTurnoverMin,
		AvgTurnoverMax:        item.Scope.AvgTurnoverMax,
		ExcludeST:             item.Scope.ExcludeST,
		MarketState:           append([]string{}, item.Scope.MarketState...),
		MaxPositions:          item.Scope.MaxPositions,
		Outcome:               item.Outcome,
	}
	if item.Rules != nil {
		d.Entry = item.Rules.EntryRule
		d.Exit = item.Rules.ExitRule
		d.Invalid = item.Rules.InvalidRule
		if p := item.Rules.Position; p != nil {
			d.PositionMode = p.Mode
			d.PositionPct = p.PctEquity
			d.PositionLots = p.FixedLots
		}
		if h := item.Rules.Holding; h != nil {
			d.HoldingMinDays = h.MinDays
			d.HoldingMaxDays = h.MaxDays
			d.StopLossPct = h.StopLoss
			d.TakeProfitPct = h.TakeProfit
			d.TrailingStopPct = h.TrailingStop
		}
	}
	if strings.TrimSpace(d.Universe) == "" {
		d.Universe = universe.DefaultPoolID
	}
	if strings.TrimSpace(d.PositionMode) == "" {
		d.PositionMode = "pct_equity"
	}
	return d
}

// draft 把控件读回一份草稿：从原草稿出发，只覆盖表单真正展示的字段。
func (f *methodEditForm) draft() methods.Draft {
	d := f.original
	d.Name = strings.TrimSpace(f.name.Peek())
	d.Description = strings.TrimSpace(f.description.Peek())
	d.SourceKind = "structured"
	d.Universe = f.universeID.Peek()
	d.ExcludeST = f.excludeST.Peek()
	d.MaxPositions = methodInt(f.maxPositions.Peek())
	d.MarketCapMin = methodFloat(f.marketCapMin.Peek())
	d.MarketCapMax = methodFloat(f.marketCapMax.Peek())
	if state := strings.TrimSpace(f.marketState.Peek()); state != "" {
		d.MarketState = []string{state}
	} else {
		d.MarketState = nil
	}
	d.PositionMode = f.positionMode.Peek()
	if d.PositionMode == "pct_equity" {
		d.PositionPct = methodPercent(f.positionPct.Peek())
	}
	d.HoldingMinDays = methodInt(f.holdingMin.Peek())
	d.HoldingMaxDays = methodInt(f.holdingMax.Peek())
	d.StopLossPct = methodPercent(f.stopLoss.Peek())
	d.TakeProfitPct = methodPercent(f.takeProfit.Peek())
	d.Entry = f.entryExpr()
	d.Exit = f.exitExpr()
	return d
}

// entryExpr 是入场规则：能逐条反解时按条件行重建，否则用原规则。
func (f *methodEditForm) entryExpr() *methods.Expr {
	if f.entryRaw != nil {
		return f.entryRaw
	}
	return methodExprFromRows(f.entryRows, f.entryJoin.Peek())
}

// exitExpr 是出场规则；没有出场规则时是 nil，表单里也不硬造一条。
func (f *methodEditForm) exitExpr() *methods.Expr {
	if f.exitRaw != nil {
		return f.exitRaw
	}
	return methodExprFromRows(f.exitRows, f.exitJoin.Peek())
}

// save 保存并重新验证：走 UpdateMethodRules，同一个方法追加一个新版本。
func (f *methodEditForm) save() {
	if f.running.Peek() {
		return
	}
	writer, ok := f.svc.(MethodWriter)
	if !ok {
		f.result.Set("当前服务不支持编辑方法")
		return
	}
	d := f.draft()
	if errs := d.Validate(); methodDraftHasError(errs) {
		f.result.Set(fmt.Sprintf("方法还有 %d 处没填好：%s", methodDraftErrorCount(errs), methodDiagSummary(errs)))
		return
	}
	ch, err := writer.UpdateMethodRules(context.Background(), f.id.Peek(), d)
	if err != nil {
		f.result.Set("保存失败：" + err.Error())
		return
	}
	f.running.Set(true)
	f.result.Set("正在用当前真实数据重新验证…")
	c := ui.Current()
	go func() {
		for p := range ch {
			update := p
			c.Post(func() {
				if update.Message != "" {
					f.result.Set(update.Message)
				}
				if update.Ended {
					f.running.Set(false)
					if update.Err != "" {
						f.result.Set("验证失败：" + update.Err)
						return
					}
					if f.onDone != nil {
						f.onDone()
					}
				}
			})
		}
	}()
}

// Mount 把编辑表单挂到页面上。它自己不占地方，打开时才是一个对话框。
func (f *methodEditForm) Mount() {
	formDialog(f.open, "编辑方法",
		"改动存为新版本，并在真实数据上重新验证。旧证据留在版本时间线里，不会被当成新规则的成绩；没过门槛照样标为未通过。",
		720,
		func() {
			ui.ScrollView().Style(style.Of(style.Width(style.Fill), style.MaxHeight(520))).Children(func() {
				ui.Column().Style(style.Of(style.Width(style.Fill), style.Gap(shell.Space12))).Children(func() {
					ui.Text("名称与说明").Style(shellSectionTitle)
					methodWizardField("方法名称", func() {
						ui.TextInput(f.name).Placeholder("例如：放量突破 20 日新高").Label("编辑方法名称")
					})
					methodWizardField("方法说明", func() {
						ui.TextArea(f.description).Placeholder("用一句话说清这个方法在找什么样的股票…").Lines(2, 4).Label("编辑方法说明")
					})

					ui.Text("适用范围").Style(shellSectionTitle)
					methodPoolPicker(f.pools, f.universeID)
					ui.Checkbox(f.excludeST, "排除 ST 股").Label("编辑排除 ST 股")
					methodWizardField("市场状态", func() {
						ui.SelectNamed(f.marketState, methodMarketStateOptions, methodMarketStateLabel).Label("编辑市场状态")
					})
					methodWizardField("市值下限（亿元）", func() {
						ui.TextInput(f.marketCapMin).Placeholder("例如 50").Label("编辑市值下限（亿）")
					})
					methodWizardField("市值上限（亿元）", func() {
						ui.TextInput(f.marketCapMax).Placeholder("例如 500").Label("编辑市值上限（亿）")
					})
					methodWizardField("最多同时持有几只", func() {
						ui.TextInput(f.maxPositions).Placeholder("例如 8").Label("编辑最多同时持有几只")
					})

					ui.Text("什么时候买").Style(shellSectionTitle)
					methodConditionEditor("入场条件", &f.entryRows, f.entryJoin, f.rowsRev, func() {
						f.rowsRev.Update(func(n int) int { return n + 1 })
					})
					methodRawRuleNote(f.entryRaw)

					ui.Text("什么时候卖").Style(shellSectionTitle)
					methodConditionEditor("出场条件", &f.exitRows, f.exitJoin, f.rowsRev, func() {
						f.rowsRev.Update(func(n int) int { return n + 1 })
					})
					methodRawRuleNote(f.exitRaw)
					ui.Text("出场条件可以留空：不填时由持有期和止损决定什么时候离场。").Style(shellMutedText)

					ui.Text("买多少、拿多久").Style(shellSectionTitle)
					methodWizardField("仓位方式", func() {
						ui.SelectNamed(f.positionMode, methodPositionModeOptions, methodPositionModeLabel).Label("编辑仓位方式")
					})
					methodWizardField("每只仓位（%）", func() {
						ui.TextInput(f.positionPct).Placeholder("例如 10").Label("编辑每只仓位（%）")
					})
					methodWizardField("最短持有（交易日）", func() {
						ui.TextInput(f.holdingMin).Placeholder("例如 3").Label("编辑最短持有（交易日）")
					})
					methodWizardField("最长持有（交易日）", func() {
						ui.TextInput(f.holdingMax).Placeholder("例如 20").Label("编辑最长持有（交易日）")
					})
					methodWizardField("止损（%，负数）", func() {
						ui.TextInput(f.stopLoss).Placeholder("例如 -7").Label("编辑止损（%，负数）")
					})
					methodWizardField("止盈（%，可空）", func() {
						ui.TextInput(f.takeProfit).Placeholder("例如 20").Label("编辑止盈（%，可空）")
					})

					ui.Show(func() bool { return f.result.Get() != "" }, func() {
						ui.Text(func() string { return f.result.Get() }).Style(shellBodyText)
					})
				})
			})
		},
		func() {
			FormDialogFoot(func() {
				ui.Button("关闭").Disabled(func() bool { return f.running.Get() }).OnClick(func() {
					f.open.Set(false)
				})
				ui.PrimaryButton(func() string {
					if f.running.Get() {
						return "验证中…"
					}
					return "保存并重新验证"
				}).Disabled(func() bool { return f.running.Get() }).OnClick(f.save)
			})
		})
}

// methodRawRuleNote 说明这一侧的规则为什么不能逐条改：它含交叉、排名或
// 时间窗口这类条件，表单原样保留它。
func methodRawRuleNote(raw *methods.Expr) {
	if raw == nil {
		return
	}
	text := methodExprText(raw)
	if text == "" {
		text = "当前规则"
	}
	ui.Text("这条规则含交叉、排名或时间窗口条件，表单不逐条展开，保存时原样保留：" + text).Style(shellMutedText)
}

// methodRowsFromExpr 把一条规则反解成条件行和条件关系。只反解「指标 比较
// 数值/指标」这一类条件（可以嵌在 and/or 里）；反解不出来时原样返回规则，
// emptyWhenNil 让没有出场规则的方法保持「没有出场规则」。
func methodRowsFromExpr(expr *methods.Expr, emptyWhenNil bool) ([]methodConditionRow, string, *methods.Expr) {
	if expr == nil {
		if emptyWhenNil {
			return nil, "and", nil
		}
		return []methodConditionRow{newMethodConditionRow()}, "and", nil
	}
	if expr.Type == methods.NodeAnd || expr.Type == methods.NodeOr {
		rows := make([]methodConditionRow, 0, len(expr.Children))
		for _, child := range expr.Children {
			row, ok := methodConditionRowOf(child)
			if !ok {
				return []methodConditionRow{newMethodConditionRow()}, "and", expr
			}
			rows = append(rows, row)
		}
		if len(rows) == 0 {
			return []methodConditionRow{newMethodConditionRow()}, "and", expr
		}
		join := "and"
		if expr.Type == methods.NodeOr {
			join = "or"
		}
		return rows, join, nil
	}
	row, ok := methodConditionRowOf(expr)
	if !ok {
		return []methodConditionRow{newMethodConditionRow()}, "and", expr
	}
	return []methodConditionRow{row}, "and", nil
}

// methodConditionRowOf 把一条比较反解成一行条件。
func methodConditionRowOf(expr *methods.Expr) (methodConditionRow, bool) {
	if expr == nil || expr.Type != methods.NodeCompare || expr.Left == nil || expr.Right == nil {
		return methodConditionRow{}, false
	}
	if expr.Left.Type != methods.NodeIndicator || strings.TrimSpace(expr.Left.Indicator) == "" {
		return methodConditionRow{}, false
	}
	row := newMethodConditionRow()
	row.indicator.Set(expr.Left.Indicator)
	row.op.Set(string(expr.Op))
	switch expr.Right.Type {
	case methods.NodeConstant:
		if expr.Right.Value == nil {
			return methodConditionRow{}, false
		}
		row.rightKind.Set("const")
		row.value.Set(strconv.FormatFloat(*expr.Right.Value, 'f', -1, 64))
	case methods.NodeIndicator:
		row.rightKind.Set("indicator")
		row.rightIndicator.Set(expr.Right.Indicator)
	default:
		return methodConditionRow{}, false
	}
	return row, true
}

// methodMarketStateValue 是市场状态那一个值：表单只支持单选。
func methodMarketStateValue(states []string) string {
	if len(states) == 0 {
		return ""
	}
	return states[0]
}

// methodNumberEditText 是一个可空的数字，0 与空都写空串。
func methodNumberEditText(v *float64) string {
	if v == nil {
		return ""
	}
	return strconv.FormatFloat(*v, 'f', -1, 64)
}

// methodPositiveEditText 是一个可空的整数，0 表示没填。
func methodPositiveEditText(v int) string {
	if v == 0 {
		return ""
	}
	return strconv.Itoa(v)
}

// methodPercentEditText 是一个百分数，控件里写 -7 而不是 -0.07。
func methodPercentEditText(v *float64) string {
	if v == nil {
		return ""
	}
	return strconv.FormatFloat(*v*100, 'f', -1, 64)
}
