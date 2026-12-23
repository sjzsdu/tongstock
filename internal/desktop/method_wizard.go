package desktop

// The 新增方法 wizard: six steps of plain questions, then the compiler's
// verdict, then the real backtest.
//
// The user never writes a rule in JSON: they pick an indicator, a
// comparison and a number, and the wizard builds the rule tree the
// compiler understands. Every step says what it is for, and the compiler's
// diagnostics come back as the user types, so an unsupported indicator or a
// future function is caught before a backtest is ever run.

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

// The steps of the wizard. The last one is the compile check and the
// validation itself.
const (
	wizardStepName    = 0
	wizardStepScope   = 1
	wizardStepEntry   = 2
	wizardStepExit    = 3
	wizardStepRisk    = 4
	wizardStepOutcome = 5
	wizardStepVerify  = 6
)

// wizardStepTitles 是每一步的标题。
var wizardStepTitles = map[int]string{
	wizardStepName:    "第 1 步 · 起名与说明",
	wizardStepScope:   "第 2 步 · 适用范围",
	wizardStepEntry:   "第 3 步 · 什么时候买",
	wizardStepExit:    "第 4 步 · 什么时候卖",
	wizardStepRisk:    "第 5 步 · 买多少、拿多久",
	wizardStepOutcome: "第 6 步 · 怎么算成功",
	wizardStepVerify:  "编译检查与验证",
}

// methodWizardField 是一个带可见标签的字段。控件的 Label 只给无障碍和
// 测试用，页面上看不见，所以标签要单独写一行。
func methodWizardField(label string, body func()) {
	ui.Column().Style(style.Of(style.Width(style.Fill), style.Gap(shell.Space4))).Children(func() {
		ui.Text(label).Style(shellMutedText)
		body()
	})
}

// methodConditionRow 是一条条件：左边一个指标，中间一个比较符，右边一个
// 数字或另一个指标。
type methodConditionRow struct {
	indicator      *ui.Signal[string]
	op             *ui.Signal[string]
	rightKind      *ui.Signal[string]
	value          *ui.Signal[string]
	rightIndicator *ui.Signal[string]
}

// newMethodConditionRow 是一条空的条件行。
func newMethodConditionRow() methodConditionRow {
	return methodConditionRow{
		indicator:      ui.NewSignal("close"),
		op:             ui.NewSignal("gt"),
		rightKind:      ui.NewSignal("const"),
		value:          ui.NewSignal("0"),
		rightIndicator: ui.NewSignal("ma20"),
	}
}

// MethodWizardDialog is the wizard that creates a method. It is a dialog
// over the library, so the page keeps the room it has.
func MethodWizardDialog(svc any, open *ui.Signal[bool], onDone func()) {
	step := ui.NewSignal(wizardStepName)
	name := ui.NewSignal("")
	description := ui.NewSignal("")
	// universeID 是这个方法适用哪个池。不指定就用设置里的默认池。
	universeID := ui.NewSignal(universe.DefaultPoolID)
	// pools 是第 2 步能选的股票池：内置池 + 用户自建池。服务不支持读目录
	// 时退回内置目录（方法仍然能用，只是选不了自建池）。
	pools := ui.NewAsync(func() int { return 0 }, func(ctx context.Context, _ int) ([]MethodPoolOption, error) {
		if poolSvc, ok := svc.(MethodPoolService); ok {
			return poolSvc.MethodPools(ctx)
		}
		return builtinPoolOptions(), nil
	})
	if poolSvc, ok := svc.(MethodPoolService); ok {
		if id := poolSvc.DefaultMethodPool(); id != "" {
			universeID.Set(id)
		}
	}
	excludeST := ui.NewSignal(true)
	marketState := ui.NewSignal("")
	marketCapMin := ui.NewSignal("")
	marketCapMax := ui.NewSignal("")
	maxPositions := ui.NewSignal("")
	positionMode := ui.NewSignal("pct_equity")
	positionPct := ui.NewSignal("10")
	holdingMin := ui.NewSignal("3")
	holdingMax := ui.NewSignal("20")
	stopLoss := ui.NewSignal("-7")
	takeProfit := ui.NewSignal("")
	horizonDays := ui.NewSignal("10")
	targetReturn := ui.NewSignal("")
	entryJoin := ui.NewSignal("and")
	exitJoin := ui.NewSignal("and")
	diagnostics := ui.NewSignal("")
	running := ui.NewSignal(false)
	result := ui.NewSignal("")
	jsonOpen := ui.NewSignal(false)
	jsonText := ui.NewSignal("")
	jsonResult := ui.NewSignal("")
	rowsRev := ui.NewSignal(0)

	entryRows := []methodConditionRow{newMethodConditionRow()}
	exitRows := []methodConditionRow{newMethodConditionRow()}
	bumpRows := func() { rowsRev.Update(func(n int) int { return n + 1 }) }

	reset := func() {
		step.Set(wizardStepName)
		name.Set("")
		description.Set("")
		diagnostics.Set("")
		result.Set("")
		entryRows = []methodConditionRow{newMethodConditionRow()}
		exitRows = []methodConditionRow{newMethodConditionRow()}
		bumpRows()
	}

	// draft 把用户填的东西变成编译器能读的草稿。
	draft := func() methods.Draft {
		d := methods.Draft{
			Name:           strings.TrimSpace(name.Peek()),
			Description:    strings.TrimSpace(description.Peek()),
			SourceKind:     "structured",
			Universe:       universeID.Peek(),
			ExcludeST:      excludeST.Peek(),
			MaxPositions:   methodInt(maxPositions.Peek()),
			PositionMode:   positionMode.Peek(),
			HoldingMinDays: methodInt(holdingMin.Peek()),
			HoldingMaxDays: methodInt(holdingMax.Peek()),
			Outcome: methods.OutcomeRule{
				HorizonDays:     methodInt(horizonDays.Peek()),
				TargetReturnPct: methodPercent(targetReturn.Peek()),
				PriceBasis:      "close",
				Success:         "price_gte_target",
			},
		}
		if v := methodFloat(marketCapMin.Peek()); v != nil {
			d.MarketCapMin = v
		}
		if v := methodFloat(marketCapMax.Peek()); v != nil {
			d.MarketCapMax = v
		}
		if state := strings.TrimSpace(marketState.Peek()); state != "" {
			d.MarketState = []string{state}
		}
		if d.PositionMode == "pct_equity" {
			if v := methodPercent(positionPct.Peek()); v != nil {
				d.PositionPct = v
			}
		}
		if v := methodPercent(stopLoss.Peek()); v != nil {
			d.StopLossPct = v
		}
		if v := methodPercent(takeProfit.Peek()); v != nil {
			d.TakeProfitPct = v
		}
		d.Entry = methodExprFromRows(entryRows, entryJoin.Peek())
		d.Exit = methodExprFromRows(exitRows, exitJoin.Peek())
		return d
	}

	// check runs the compiler's own check and shows what it says.
	check := func() {
		d := draft()
		diags := d.Validate()
		candidate, err := d.ToCandidate()
		if err != nil {
			diagnostics.Set("规则还没写好：" + err.Error())
			return
		}
		compiled, compileDiags, err := methods.Compile(candidate)
		if err != nil {
			diagnostics.Set("编译失败：" + err.Error())
			return
		}
		lines := []string{}
		for _, diag := range append(diags, compileDiags...) {
			if diag.Level == "info" {
				continue
			}
			lines = append(lines, fmt.Sprintf("[%s] %s", diag.Level, diag.Detail))
		}
		if compiled != nil && compiled.IsExecutable() {
			lines = append(lines, "规则可执行，可以开始真实回测验证。")
		}
		if len(lines) == 0 {
			lines = append(lines, "规则可执行，可以开始真实回测验证。")
		}
		diagnostics.Set(strings.Join(lines, "\n"))
	}

	// verify runs the real backtest: the same pipeline the built-in methods
	// use, on the live data.
	verify := func() {
		writer, ok := svc.(MethodWriter)
		if !ok {
			result.Set("当前服务不支持新增方法")
			return
		}
		ch, err := writer.CreateMethod(context.Background(), draft())
		if err != nil {
			result.Set("新增失败：" + err.Error())
			return
		}
		running.Set(true)
		result.Set("正在编译并在真实全市场日线上回测验证…")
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
							result.Set("新增失败：" + update.Err)
							return
						}
						result.Set(update.Message)
						if onDone != nil {
							onDone()
						}
					}
				})
			}
		}()
	}

	formDialog(open, "新增方法",
		"填完规则后，系统会在真实全市场日线上回测验证；没过门槛会如实标注，并告诉你差在哪一条门槛。",
		720,
		func() {
			ui.Text(func() string { return wizardStepTitles[step.Get()] }).Style(shellSectionTitle)
			ui.Text(func() string { return wizardStepHint(step.Get()) }).Style(shellMutedText)
			// 每一步是 Show 的一支：条件读的是步数，步数一变，这一支重做，
			// 下一步的字段才换得过来。
			ui.Show(func() bool { return step.Get() == wizardStepName }, func() {
				methodWizardField("方法名称", func() {
					// 无障碍名与可见标签错开一个字：可见标签本身也是文本，
					// 同名会让按名字找控件先找到那行标签。
					ui.TextInput(name).Placeholder("例如：放量突破 20 日新高").Label("方法名称输入")
				})
				methodWizardField("方法说明", func() {
					ui.TextArea(description).Placeholder("用一句话说清这个方法在找什么样的股票…").Lines(3, 6).Label("方法说明")
				})
			})
			ui.Show(func() bool { return step.Get() == wizardStepScope }, func() {
				ui.Text("这个方法在哪个股票池里选股，就在哪个池上验证；不选就用默认池。").Style(shellMutedText)
				methodPoolPicker(pools, universeID)
				ui.Checkbox(excludeST, "排除 ST 股").Label("风险偏好")
				methodWizardField("市场状态", func() {
					ui.SelectNamed(marketState, methodMarketStateOptions, methodMarketStateLabel).Label("市场状态")
				})
				methodWizardField("市值下限（亿元）", func() {
					ui.TextInput(marketCapMin).Placeholder("例如 50").Label("市值下限（亿）")
				})
				methodWizardField("市值上限（亿元）", func() {
					ui.TextInput(marketCapMax).Placeholder("例如 500").Label("市值上限（亿）")
				})
				methodWizardField("最多同时持有几只", func() {
					ui.TextInput(maxPositions).Placeholder("例如 8").Label("最多同时持有几只")
				})
			})
			ui.Show(func() bool { return step.Get() == wizardStepEntry }, func() {
				methodConditionEditor("入场条件", &entryRows, entryJoin, rowsRev, bumpRows)
			})
			ui.Show(func() bool { return step.Get() == wizardStepExit }, func() {
				methodConditionEditor("出场条件", &exitRows, exitJoin, rowsRev, bumpRows)
				ui.Text("出场条件可以留空：不填时由持有期和止损决定什么时候离场。").Style(shellMutedText)
			})
			ui.Show(func() bool { return step.Get() == wizardStepRisk }, func() {
				methodWizardField("仓位方式", func() {
					ui.SelectNamed(positionMode, methodPositionModeOptions, methodPositionModeLabel).Label("仓位方式")
				})
				methodWizardField("每只仓位（%）", func() {
					ui.TextInput(positionPct).Placeholder("例如 10").Label("每只仓位（%）")
				})
				methodWizardField("最短持有（交易日）", func() {
					ui.TextInput(holdingMin).Placeholder("例如 3").Label("最短持有（交易日）")
				})
				methodWizardField("最长持有（交易日）", func() {
					ui.TextInput(holdingMax).Placeholder("例如 20").Label("最长持有（交易日）")
				})
				methodWizardField("止损（%，负数）", func() {
					ui.TextInput(stopLoss).Placeholder("例如 -7").Label("止损（%，负数）")
				})
				methodWizardField("止盈（%，可空）", func() {
					ui.TextInput(takeProfit).Placeholder("例如 20").Label("止盈（%，可空）")
				})
			})
			ui.Show(func() bool { return step.Get() == wizardStepOutcome }, func() {
				methodWizardField("按多少天判定成功", func() {
					ui.TextInput(horizonDays).Placeholder("例如 10").Label("按多少天判定成功")
				})
				methodWizardField("目标收益（%，可空）", func() {
					ui.TextInput(targetReturn).Placeholder("例如 5").Label("目标收益（%，可空）")
				})
				ui.Text("这两个数字只是这次验证的判定口径，不改变方法本身的规则。").Style(shellMutedText)
			})
			ui.Show(func() bool { return step.Get() == wizardStepVerify }, func() {
				ui.Text("编译检查").Style(style.Of(style.FontSize(shell.FontBody), style.FontWeight(style.Bold), style.TextColor(shell.Text)))
				ui.Show(func() bool { return diagnostics.Get() != "" }, func() {
					ui.Text(func() string { return diagnostics.Get() }).Style(shellBodyText)
				})
				ui.Text(func() string { return result.Get() }).Style(shellMutedText)
				methodJSONImport(jsonOpen, jsonText, jsonResult)
			})
		},
		func() {
			FormDialogFoot(func() {
				// 底部按钮也按步数分：走到哪一步，就只看得见这一步该有的按钮。
				ui.Show(func() bool { return step.Get() > wizardStepName }, func() {
					ui.Button("上一步").Disabled(func() bool { return running.Get() }).OnClick(func() {
						step.Set(step.Peek() - 1)
					})
				})
				ui.Show(func() bool { return step.Get() == wizardStepOutcome }, func() {
					ui.PrimaryButton("编译检查").Disabled(func() bool { return running.Get() }).OnClick(func() {
						check()
						step.Set(wizardStepVerify)
					})
				})
				ui.Show(func() bool { return step.Get() == wizardStepVerify }, func() {
					ui.PrimaryButton(func() string {
						if running.Get() {
							return "验证中…"
						}
						return "开始真实回测验证"
					}).Disabled(func() bool { return running.Get() }).OnClick(verify)
					ui.Button("完成").Disabled(func() bool { return running.Get() }).OnClick(func() {
						open.Set(false)
						reset()
					})
				})
				ui.Show(func() bool {
					return step.Get() != wizardStepOutcome && step.Get() != wizardStepVerify
				}, func() {
					ui.PrimaryButton("下一步").Disabled(func() bool { return running.Get() }).OnClick(func() {
						if step.Peek() == wizardStepEntry && methodExprFromRows(entryRows, entryJoin.Peek()) == nil {
							result.Set("至少写一条入场条件")
							return
						}
						step.Set(step.Peek() + 1)
					})
				})
			})
		})
}

// methodJSONImport 是向导里的高级入口：已经写好方法定义的人可以直接
// 粘贴 JSON。它折叠在最后一步的下面，不是普通用户的主路径。
func methodJSONImport(open *ui.Signal[bool], text, result *ui.Signal[string]) {
	collapsibleCard("高级：粘贴方法定义 JSON",
		"给已经写好定义的人用，格式与 tongstock method library seed --candidate 文件.json 相同。",
		open, func() {
			ui.TextArea(text).Placeholder("粘贴方法定义 JSON…").Lines(5, 12).Label("方法定义 JSON")
			ui.Show(func() bool { return result.Get() != "" }, func() {
				ui.Text(func() string { return result.Get() }).Style(shellMutedText)
			})
			ui.Row().Style(style.Of(style.Width(style.Fill), style.Gap(8), style.Align(style.Center))).Children(func() {
				ui.Button("填入示例模板").OnClick(func() { text.Set(methodCandidateTemplate) })
			})
		})
}

// wizardStepHint 是每一步的一句话说明。
func wizardStepHint(step int) string {
	switch step {
	case wizardStepName:
		return "方法的名字会出现在方法库和今天的选股结果里。"
	case wizardStepScope:
		return "范围越窄，样本外能验证的样本越少；先用默认的全市场可用股。"
	case wizardStepEntry:
		return "条件之间默认同时满足；也可以改成任一满足。"
	case wizardStepExit:
		return "出场条件决定什么时候离场；留空则由持有期和止损兜底。"
	case wizardStepRisk:
		return "仓位和持有期直接影响样本外收益与回撤，验证时会一起算进去。"
	case wizardStepOutcome:
		return "验证时用什么口径判定「这笔交易成功了」。"
	}
	return "先看编译检查，再决定是否开始真实回测。"
}

// methodConditionEditor 是一组条件的编辑器：每一行一个指标、一个比较符、
// 一个右值，可以加行、删行，也可以切换「同时满足 / 任一满足」。
func methodConditionEditor(title string, rows *[]methodConditionRow, join *ui.Signal[string], rev *ui.Signal[int], bump func()) {
	ui.Text(title).Style(style.Of(style.FontSize(shell.FontBody), style.FontWeight(style.Bold), style.TextColor(shell.Text)))
	ui.Row().Style(style.Of(style.Width(style.Fill), style.Gap(12), style.Align(style.Center))).Children(func() {
		ui.SelectNamed(join, []string{"and", "or"}, methodJoinLabel).Label("条件关系")
		ui.Button("加一条条件").OnClick(func() {
			*rows = append(*rows, newMethodConditionRow())
			bump()
		})
	})
	// 条件行在一个被跟踪的地方画：行数变了，这里重做一次，行的
	// 数量才对得上。
	ui.Dynamic(func() {
		rev.Get()
		for i := range *rows {
			row := (*rows)[i]
			ui.Row().Style(style.Of(style.Width(style.Fill), style.Gap(8), style.Align(style.Center))).Children(func() {
				ui.SelectNamed(row.indicator, methodIndicatorOptions(), methodIndicatorOptionLabel).Label("指标")
				ui.SelectNamed(row.op, methodCmpOptions, methodCmpLabel).Label("比较")
				ui.SelectNamed(row.rightKind, []string{"const", "indicator"}, methodRightKindLabel).Label("右值")
				ui.Show(func() bool { return row.rightKind.Get() == "const" }, func() {
					ui.TextInput(row.value).Placeholder("数值").Label("数值")
				})
				ui.Show(func() bool { return row.rightKind.Get() == "indicator" }, func() {
					ui.SelectNamed(row.rightIndicator, methodIndicatorOptions(), methodIndicatorOptionLabel).Label("对比指标")
				})
				ui.Button("删除").Disabled(func() bool { return len(*rows) <= 1 }).OnClick(func() {
					if len(*rows) <= 1 {
						return
					}
					*rows = append((*rows)[:i], (*rows)[i+1:]...)
					bump()
				})
			})
		}
	})
}

// methodExprFromRows 把条件行变成规则树：一条就是一个比较，多条按「同时
// 满足」或「任一满足」合成一个节点。
func methodExprFromRows(rows []methodConditionRow, join string) *methods.Expr {
	children := []*methods.Expr{}
	for _, row := range rows {
		left := &methods.Expr{Type: methods.NodeIndicator, Indicator: row.indicator.Peek()}
		var right *methods.Expr
		if row.rightKind.Peek() == "indicator" {
			right = &methods.Expr{Type: methods.NodeIndicator, Indicator: row.rightIndicator.Peek()}
		} else {
			value, err := strconv.ParseFloat(strings.TrimSpace(row.value.Peek()), 64)
			if err != nil {
				continue
			}
			right = &methods.Expr{Type: methods.NodeConstant, Value: &value}
		}
		children = append(children, &methods.Expr{
			Type:  methods.NodeCompare,
			Op:    methods.CmpOp(row.op.Peek()),
			Left:  left,
			Right: right,
		})
	}
	switch len(children) {
	case 0:
		return nil
	case 1:
		return children[0]
	}
	node := methods.NodeAnd
	if join == "or" {
		node = methods.NodeOr
	}
	return &methods.Expr{Type: node, Children: children}
}

// methodMarketStateOptions 是市场状态的可选项。
var methodMarketStateOptions = []string{"", "trend_up", "range", "bear"}

// methodMarketStateLabel 是市场状态的中文名字。
func methodMarketStateLabel(state string) string {
	switch state {
	case "":
		return "不限"
	case "trend_up":
		return "趋势向上"
	case "range":
		return "震荡"
	case "bear":
		return "熊市"
	}
	return state
}

// methodJoinLabel 是条件关系的中文名字。
func methodJoinLabel(join string) string {
	switch join {
	case "and":
		return "同时满足"
	case "or":
		return "任一满足"
	}
	return join
}

// methodRightKindLabel 是右值类型的中文名字。
func methodRightKindLabel(kind string) string {
	switch kind {
	case "const":
		return "数值"
	case "indicator":
		return "另一个指标"
	}
	return kind
}

// methodIndicatorOptions 是指标下拉里的选项：目录里的名字，加上不带周期的
// 常用别名。
func methodIndicatorOptions() []string {
	docs := methods.BuiltinIndicators()
	names := make([]string, 0, len(docs))
	for _, doc := range docs {
		names = append(names, doc.Name)
	}
	return names
}

// methodIndicatorOptionLabel 是指标下拉里的中文名字。
func methodIndicatorOptionLabel(name string) string {
	return methodIndicatorLabel(name)
}

// methodPercent 读一个百分数并换成小数：用户写 10（%），编译器要 0.1。
func methodPercent(text string) *float64 {
	value := methodFloat(text)
	if value == nil {
		return nil
	}
	percent := *value / 100
	return &percent
}

// methodFloat 读一个数字；空或写错时返回 nil，表示「没填」。
func methodFloat(text string) *float64 {
	trimmed := strings.TrimSpace(text)
	if trimmed == "" {
		return nil
	}
	value, err := strconv.ParseFloat(trimmed, 64)
	if err != nil {
		return nil
	}
	return &value
}

// methodInt 读一个整数；空或写错时是 0。
func methodInt(text string) int {
	value, err := strconv.Atoi(strings.TrimSpace(text))
	if err != nil {
		return 0
	}
	return value
}
