package methods

import (
	"errors"
	"fmt"
	"reflect"
	"strings"
	"unicode/utf8"
)

// Draft 是用户通过向导填写的方法草稿：结构化的字段，不是 JSON。
//
// 为什么不直接让用户写 JSON：向导第 3~5 步要逐项给出可定位到控件的诊断，
// 只有结构化字段做得到；JSON 只能报一整段错误。
// 草稿本身不产生任何结论——是否有效仍由编译 + 真实回测决定。
type Draft struct {
	Name        string
	Description string
	SourceKind  string // structured / natural_lang / existing_paradigm

	// 适用范围
	Universe                                     string
	BoardFilter                                  []string
	MarketCapMin, MarketCapMax                   *float64
	AvgSharesPerHolderMin, AvgSharesPerHolderMax *float64
	AvgTurnoverMin, AvgTurnoverMax               *float64
	ExcludeST                                    bool
	MarketState                                  []string
	MaxPositions                                 int

	// 规则
	Entry   *Expr
	Exit    *Expr
	Invalid *Expr

	// 仓位与持有
	PositionMode                                string // pct_equity / fixed_lots / kelly_half
	PositionPct                                 *float64
	PositionLots                                *int
	HoldingMinDays, HoldingMaxDays              int
	StopLossPct, TakeProfitPct, TrailingStopPct *float64

	// 验证标签
	Outcome OutcomeRule
}

// ToCandidate 把向导草稿转成编译器输入。
//
// Scope 相关字段映射到 Candidate 的平铺字段（编译器再装配回 Scope），
// 规则以 *Expr 原样交给编译器。空规则必须保持"真正的 nil"：
// Candidate 的规则字段是 any，装进去一个类型化的 nil 指针会让编译器
// 以为"有规则"，最后报出与真实原因无关的错。
func (d Draft) ToCandidate() (*Candidate, error) {
	if d.Entry == nil {
		return nil, errors.New("entry rule is required")
	}
	c := &Candidate{
		Name:                  strings.TrimSpace(d.Name),
		Description:           strings.TrimSpace(d.Description),
		SourceKind:            firstNonEmpty(strings.TrimSpace(d.SourceKind), "structured"),
		Universe:              strings.TrimSpace(d.Universe),
		BoardFilter:           trimDraftStrings(d.BoardFilter),
		MarketCapMin:          d.MarketCapMin,
		MarketCapMax:          d.MarketCapMax,
		AvgSharesPerHolderMin: d.AvgSharesPerHolderMin,
		AvgSharesPerHolderMax: d.AvgSharesPerHolderMax,
		AvgTurnoverMin:        d.AvgTurnoverMin,
		AvgTurnoverMax:        d.AvgTurnoverMax,
		ExcludeST:             d.ExcludeST,
		MarketState:           trimDraftStrings(d.MarketState),
		MaxPositions:          d.MaxPositions,
		Entry:                 d.Entry,
		PositionMode:          strings.ToLower(strings.TrimSpace(d.PositionMode)),
		PositionPct:           d.PositionPct,
		PositionLots:          d.PositionLots,
		HoldingMinDays:        d.HoldingMinDays,
		HoldingMaxDays:        d.HoldingMaxDays,
		StopLossPct:           d.StopLossPct,
		TakeProfitPct:         d.TakeProfitPct,
		TrailingStopPct:       d.TrailingStopPct,
	}
	if d.Exit != nil {
		c.Exit = d.Exit
	}
	if d.Invalid != nil {
		c.Invalid = d.Invalid
	}
	// 全空的验证标签交给编译器按持仓/止盈推导兼容定义，
	// 显式写一个空标签反而会让 outcome 失去语义。
	if !isZeroOutcomeRule(d.Outcome) {
		outcome := d.Outcome
		c.Outcome = &outcome
	}
	return c, nil
}

// Validate 是编译前的表单自检。
//
// 它只回答"这份草稿能不能编译"，不回答"这个方法赚不赚钱"：
// 指标、参数、区间的语义错误在这里被挡下，编译器的 fail-closed 规则
// 在下一道关卡再兜一遍底。诊断 Path 指到具体控件，
// 前端据此高亮出错的输入项。
func (d Draft) Validate() []Diagnostic {
	var out []Diagnostic

	name := strings.TrimSpace(d.Name)
	switch {
	case name == "":
		out = append(out, Diagnostic{Level: "error", Code: "NAME_EMPTY", Path: "name", Detail: "方法名称不能为空"})
	case utf8.RuneCountInString(name) > 40:
		out = append(out, Diagnostic{
			Level: "error", Code: "NAME_TOO_LONG", Path: "name",
			Detail: fmt.Sprintf("方法名称 %d 字，超过 40 字上限", utf8.RuneCountInString(name)),
		})
	}

	if strings.TrimSpace(d.Universe) == "" {
		out = append(out, Diagnostic{Level: "error", Code: "UNIVERSE_EMPTY", Path: "universe", Detail: "必须选择股票池"})
	}

	if d.Entry == nil {
		out = append(out, Diagnostic{Level: "error", Code: "ENTRY_MISSING", Path: "entry_rule", Detail: "入场规则不能为空"})
	} else {
		out = append(out, validateDraftExpr(d.Entry, "entry_rule")...)
	}
	if d.Exit != nil {
		out = append(out, validateDraftExpr(d.Exit, "exit_rule")...)
	}
	if d.Invalid != nil {
		out = append(out, validateDraftExpr(d.Invalid, "invalid_rule")...)
	}

	out = append(out, validateDraftPosition(d)...)
	out = append(out, validateDraftHolding(d)...)
	out = append(out, validateDraftScope(d)...)

	if d.Outcome.HorizonDays < 0 {
		out = append(out, Diagnostic{
			Level: "error", Code: "OUTCOME_HORIZON_NEGATIVE", Path: "outcome.horizon_days",
			Detail: "验证持有期不能为负",
		})
	}
	return out
}

// validateDraftPosition 校验仓位模式与其参数。
func validateDraftPosition(d Draft) []Diagnostic {
	var out []Diagnostic
	switch strings.ToLower(strings.TrimSpace(d.PositionMode)) {
	case "":
		out = append(out, Diagnostic{Level: "error", Code: "POSITION_MODE_EMPTY", Path: "position.mode", Detail: "必须选择仓位模式"})
	case "pct_equity":
		switch {
		case d.PositionPct == nil:
			out = append(out, Diagnostic{Level: "error", Code: "POSITION_PCT_MISSING", Path: "position.pct", Detail: "按权益比例下单时必须填写仓位比例"})
		case *d.PositionPct <= 0 || *d.PositionPct > 1:
			out = append(out, Diagnostic{Level: "error", Code: "POSITION_PCT_RANGE", Path: "position.pct", Detail: "仓位比例必须在 (0,1] 之间（10% 写作 0.1）"})
		}
	case "fixed_lots":
		switch {
		case d.PositionLots == nil:
			out = append(out, Diagnostic{Level: "error", Code: "POSITION_LOTS_MISSING", Path: "position.lots", Detail: "按固定手数下单时必须填写手数"})
		case *d.PositionLots <= 0:
			out = append(out, Diagnostic{Level: "error", Code: "POSITION_LOTS_RANGE", Path: "position.lots", Detail: "手数必须大于 0"})
		}
	case "kelly_half":
		// 动态仓位，无需静态参数
	default:
		out = append(out, Diagnostic{
			Level: "error", Code: "POSITION_MODE_UNKNOWN", Path: "position.mode",
			Detail: fmt.Sprintf("未知仓位模式 %q，可选：pct_equity / fixed_lots / kelly_half", d.PositionMode),
		})
	}
	return out
}

// validateDraftHolding 校验持有期与止损/止盈的符号。
func validateDraftHolding(d Draft) []Diagnostic {
	var out []Diagnostic
	if d.HoldingMinDays < 0 {
		out = append(out, Diagnostic{Level: "error", Code: "HOLDING_DAYS_NEGATIVE", Path: "holding.min_days", Detail: "最短持有天数不能为负"})
	}
	if d.HoldingMaxDays < 0 {
		out = append(out, Diagnostic{Level: "error", Code: "HOLDING_DAYS_NEGATIVE", Path: "holding.max_days", Detail: "最长持有天数不能为负"})
	}
	// max_days = 0 表示不限，所以只有 max > 0 时上下限才有可比性。
	if d.HoldingMaxDays > 0 && d.HoldingMinDays > d.HoldingMaxDays {
		out = append(out, Diagnostic{
			Level: "error", Code: "HOLDING_RANGE", Path: "holding.min_days",
			Detail: fmt.Sprintf("最短持有 %d 天不能大于最长持有 %d 天", d.HoldingMinDays, d.HoldingMaxDays),
		})
	}
	if d.StopLossPct != nil && *d.StopLossPct > 0 {
		out = append(out, Diagnostic{
			Level: "error", Code: "STOP_LOSS_SIGN", Path: "holding.stop_loss_pct",
			Detail: "止损应为负数或 0（-5% 写作 -0.05）",
		})
	}
	if d.TakeProfitPct != nil && *d.TakeProfitPct < 0 {
		out = append(out, Diagnostic{
			Level: "error", Code: "TAKE_PROFIT_SIGN", Path: "holding.take_profit_pct",
			Detail: "止盈应为正数或 0（+20% 写作 0.2）",
		})
	}
	if d.TrailingStopPct != nil && *d.TrailingStopPct > 0 {
		out = append(out, Diagnostic{
			Level: "error", Code: "TRAILING_STOP_SIGN", Path: "holding.trailing_stop_pct",
			Detail: "移动止盈应为负数或 0（回撤 8% 写作 -0.08）",
		})
	}
	return out
}

// validateDraftScope 校验适用范围里的区间字段。
func validateDraftScope(d Draft) []Diagnostic {
	var out []Diagnostic
	if d.MarketCapMin != nil && d.MarketCapMax != nil && *d.MarketCapMin > *d.MarketCapMax {
		out = append(out, Diagnostic{Level: "error", Code: "MARKET_CAP_RANGE", Path: "scope.market_cap", Detail: "市值下限不能大于上限"})
	}
	if d.AvgSharesPerHolderMin != nil && d.AvgSharesPerHolderMax != nil && *d.AvgSharesPerHolderMin > *d.AvgSharesPerHolderMax {
		out = append(out, Diagnostic{Level: "error", Code: "SHARES_PER_HOLDER_RANGE", Path: "scope.avg_shares_per_holder", Detail: "户均持股下限不能大于上限"})
	}
	if d.AvgTurnoverMin != nil && d.AvgTurnoverMax != nil && *d.AvgTurnoverMin > *d.AvgTurnoverMax {
		out = append(out, Diagnostic{Level: "error", Code: "AVG_TURNOVER_RANGE", Path: "scope.avg_turnover", Detail: "平均换手率下限不能大于上限"})
	}
	if d.MaxPositions < 0 {
		out = append(out, Diagnostic{Level: "error", Code: "MAX_POSITIONS_NEGATIVE", Path: "scope.max_positions", Detail: "最大持仓数不能为负"})
	}
	return out
}

// validateDraftExpr 递归检查规则树，Path 指到具体节点。
//
// 语义与编译器 validateExpr 对齐：歧义（ambiguous）不当作错误，
// 而是要求用户确认——静默猜一个含义比停下来问一句更危险。
func validateDraftExpr(e *Expr, path string) []Diagnostic {
	if e == nil {
		return nil
	}
	var out []Diagnostic
	switch e.Type {
	case NodeIndicator:
		out = append(out, validateDraftIndicator(e.Indicator, path+".indicator")...)
	case NodeConstant:
		if e.Value == nil {
			out = append(out, Diagnostic{Level: "error", Code: "CONSTANT_EMPTY", Path: path, Detail: "常量缺少数值"})
		}
	case NodeCompare:
		if e.Left == nil || e.Right == nil {
			out = append(out, Diagnostic{Level: "error", Code: "COMPARE_MISSING_SIDE", Path: path, Detail: "比较节点需要左右两侧"})
		}
		switch {
		case e.Op == "":
			out = append(out, Diagnostic{Level: "error", Code: "COMPARE_OP_MISSING", Path: path, Detail: "比较节点缺少比较符"})
		case !knownCmp(e.Op):
			out = append(out, Diagnostic{
				Level: "ambiguous", Code: "OP_UNKNOWN", Path: path,
				Detail: fmt.Sprintf("未知比较符 %q，可选：gt / lt / eq / gte / lte", e.Op),
			})
		}
		out = append(out, validateDraftExpr(e.Left, path+".left")...)
		out = append(out, validateDraftExpr(e.Right, path+".right")...)
	case NodeAnd, NodeOr:
		if len(e.Children) < 2 {
			out = append(out, Diagnostic{Level: "ambiguous", Code: "COMPOSITION_CHILDREN", Path: path, Detail: "and/or 至少需要 2 个子条件"})
		}
		for i, child := range e.Children {
			out = append(out, validateDraftExpr(child, fmt.Sprintf("%s.children[%d]", path, i))...)
		}
	case NodeNot:
		if len(e.Children) != 1 {
			out = append(out, Diagnostic{Level: "ambiguous", Code: "NOT_CHILDREN", Path: path, Detail: "not 需要恰好 1 个子条件"})
		}
		for i, child := range e.Children {
			out = append(out, validateDraftExpr(child, fmt.Sprintf("%s.children[%d]", path, i))...)
		}
	case NodeInWindow:
		if e.WindowDays <= 0 {
			out = append(out, Diagnostic{Level: "ambiguous", Code: "WINDOW_ZERO", Path: path, Detail: "window_days 必须为正数"})
		}
		if e.WindowMode != "" && e.WindowMode != "any" && e.WindowMode != "all" {
			out = append(out, Diagnostic{
				Level: "ambiguous", Code: "WINDOW_MODE", Path: path,
				Detail: fmt.Sprintf("未知 window_mode %q，可选：any / all", e.WindowMode),
			})
		}
		for i, child := range e.Children {
			out = append(out, validateDraftExpr(child, fmt.Sprintf("%s.children[%d]", path, i))...)
		}
	case NodeRank:
		if e.RankPct <= 0 || e.RankPct > 1 {
			out = append(out, Diagnostic{Level: "error", Code: "RANK_PCT", Path: path, Detail: "rank_pct 必须在 (0,1] 之间"})
		}
		if e.RankSide != "top" && e.RankSide != "bottom" {
			out = append(out, Diagnostic{Level: "ambiguous", Code: "RANK_SIDE", Path: path, Detail: "rank_side 必须是 top 或 bottom"})
		}
	case NodeCross:
		if e.Cross != "above" && e.Cross != "below" {
			out = append(out, Diagnostic{Level: "ambiguous", Code: "CROSS_SIDE", Path: path, Detail: "cross 必须是 above 或 below"})
		}
		out = append(out, validateDraftExpr(e.Left, path+".left")...)
		out = append(out, validateDraftExpr(e.Right, path+".right")...)
	case NodeAmbiguous:
		out = append(out, Diagnostic{
			Level: "ambiguous", Code: "AMBIGUOUS_NODE", Path: path,
			Detail: ambiguousDraftDetail(e),
		})
	case "":
		out = append(out, Diagnostic{Level: "error", Code: "EXPR_TYPE_EMPTY", Path: path, Detail: "规则节点缺少 type"})
	default:
		out = append(out, Diagnostic{
			Level: "error", Code: "EXPR_TYPE_UNKNOWN", Path: path,
			Detail: fmt.Sprintf("未知节点类型 %q", e.Type),
		})
	}
	return out
}

// validateDraftIndicator 校验规则里引用的指标名。
func validateDraftIndicator(name, path string) []Diagnostic {
	normalized := normalizeIndicatorInput(name)
	if normalized == "" {
		return []Diagnostic{{Level: "error", Code: "INDICATOR_EMPTY", Path: path, Detail: "指标名不能为空"}}
	}
	if IsBuiltinIndicator(normalized) {
		return nil
	}
	if family, ok := matchIndicatorFamily(normalized); ok && len(normalized) == len(family.prefix) {
		return []Diagnostic{{
			Level: "error", Code: "INDICATOR_PARAM_MISSING", Path: path,
			Detail: fmt.Sprintf("指标 %q 需要周期参数（常用 %d）", normalized, family.defaultPeriod),
		}}
	}
	return []Diagnostic{{
		Level: "error", Code: "INDICATOR_UNKNOWN", Path: path,
		Detail: fmt.Sprintf("指标 %q 不受支持，可选：%s", normalized, supportedIndicatorHints()),
	}}
}

// ambiguousDraftDetail 描述一个歧义节点：来源 + 原因。
func ambiguousDraftDetail(e *Expr) string {
	source := strings.TrimSpace(e.AmbiguousSource)
	if source == "" {
		source = "rule"
	}
	if len(e.AmbiguousReasons) == 0 {
		return fmt.Sprintf("规则中存在歧义节点（%s），需要人工确认后才能执行", source)
	}
	return fmt.Sprintf("规则中存在歧义节点（%s）：%s，需要人工确认后才能执行", source, strings.Join(e.AmbiguousReasons, "；"))
}

// scopeFieldMapping 记录 Scope 每个字段到 Candidate 顶层字段的映射。
// Scope 与 Candidate 的对应关系以编译器为准，这里显式列出，
// Scope 新增字段而这里没同步时，CandidateFromCompiled 会报错而不是悄悄丢字段。
var scopeFieldMapping = map[string]string{
	"Universe":              "universe",
	"BoardFilter":           "board_filter",
	"MarketCapMin":          "market_cap_min",
	"MarketCapMax":          "market_cap_max",
	"AvgSharesPerHolderMin": "avg_shares_per_holder_min",
	"AvgSharesPerHolderMax": "avg_shares_per_holder_max",
	"AvgTurnoverMin":        "avg_turnover_min",
	"AvgTurnoverMax":        "avg_turnover_max",
	"ExcludeST":             "exclude_st",
	"MarketState":           "market_state",
	"FeatureDeps":           "feature_deps",
	"MaxPositions":          "max_positions",
}

// holdingFieldMapping 记录 HoldingRule 每个字段到 Candidate 顶层字段的映射。
var holdingFieldMapping = map[string]string{
	"MaxDays":      "holding_max_days",
	"MinDays":      "holding_min_days",
	"StopLoss":     "stop_loss_pct",
	"TakeProfit":   "take_profit_pct",
	"TrailingStop": "trailing_stop_pct",
	"Outcome":      "outcome",
}

// positionFieldMapping 记录 PosRule 每个字段到 Candidate 顶层字段的映射。
var positionFieldMapping = map[string]string{
	"Mode":      "position_mode",
	"PctEquity": "position_pct",
	"FixedLots": "position_lots",
}

// CandidateFromCompiled 把已编译方法还原成 Candidate，用于「按模板改」和「重跑验证」。
//
// 还原必须无损：往返一次的内容哈希要保持不变，否则"重跑验证"会变成
// 跑另一个方法。遇到无法无损表达的内容（结构新增字段、outcome 与
// holding.outcome 不一致）一律返回 error，不静默丢弃。
func CandidateFromCompiled(m *CompiledMethod) (*Candidate, error) {
	if m == nil {
		return nil, errors.New("nil compiled method")
	}
	if err := checkFieldMapping("Scope", reflect.TypeOf(Scope{}), scopeFieldMapping); err != nil {
		return nil, err
	}
	if err := checkFieldMapping("HoldingRule", reflect.TypeOf(HoldingRule{}), holdingFieldMapping); err != nil {
		return nil, err
	}
	if err := checkFieldMapping("PosRule", reflect.TypeOf(PosRule{}), positionFieldMapping); err != nil {
		return nil, err
	}
	if !reflect.DeepEqual(m.Outcome, m.Holding.Outcome) {
		return nil, fmt.Errorf(
			"outcome 与 holding.outcome 不一致（%+v / %+v），无法无损还原为 Candidate",
			m.Outcome, m.Holding.Outcome)
	}

	c := &Candidate{
		Name:                  m.Name,
		Description:           m.Description,
		SourceKind:            m.SourceKind,
		SourceText:            m.SourceText,
		Universe:              m.Scope.Universe,
		BoardFilter:           append([]string{}, m.Scope.BoardFilter...),
		MarketCapMin:          m.Scope.MarketCapMin,
		MarketCapMax:          m.Scope.MarketCapMax,
		AvgSharesPerHolderMin: m.Scope.AvgSharesPerHolderMin,
		AvgSharesPerHolderMax: m.Scope.AvgSharesPerHolderMax,
		AvgTurnoverMin:        m.Scope.AvgTurnoverMin,
		AvgTurnoverMax:        m.Scope.AvgTurnoverMax,
		ExcludeST:             m.Scope.ExcludeST,
		MarketState:           append([]string{}, m.Scope.MarketState...),
		FeatureDeps:           append([]string{}, m.Scope.FeatureDeps...),
		MaxPositions:          m.Scope.MaxPositions,
		PositionMode:          m.Position.Mode,
		PositionPct:           m.Position.PctEquity,
		PositionLots:          m.Position.FixedLots,
		HoldingMaxDays:        m.Holding.MaxDays,
		HoldingMinDays:        m.Holding.MinDays,
		StopLossPct:           m.Holding.StopLoss,
		TakeProfitPct:         m.Holding.TakeProfit,
		TrailingStopPct:       m.Holding.TrailingStop,
	}
	if m.EntryRule != nil {
		c.Entry = m.EntryRule
	}
	if m.ExitRule != nil {
		c.Exit = m.ExitRule
	}
	if m.InvalidRule != nil {
		c.Invalid = m.InvalidRule
	}
	outcome := m.Outcome
	c.Outcome = &outcome
	return c, nil
}

// checkFieldMapping 核对结构字段与映射表是否一一对应。
// 结构新增字段而映射表没跟上时直接报错，宁可停下也不静默丢字段。
func checkFieldMapping(typeName string, typ reflect.Type, mapping map[string]string) error {
	for i := 0; i < typ.NumField(); i++ {
		field := typ.Field(i)
		if _, ok := mapping[field.Name]; !ok {
			return fmt.Errorf("%s 字段 %q 没有对应的 Candidate 字段，无法无损还原", typeName, field.Name)
		}
	}
	for name := range mapping {
		if _, ok := typ.FieldByName(name); !ok {
			return fmt.Errorf("%s 映射表引用了不存在的字段 %q", typeName, name)
		}
	}
	return nil
}

// trimDraftStrings 去掉表单里多项选择的前后空白，空项丢弃。
func trimDraftStrings(values []string) []string {
	out := make([]string, 0, len(values))
	for _, value := range values {
		trimmed := strings.TrimSpace(value)
		if trimmed == "" {
			continue
		}
		out = append(out, trimmed)
	}
	return out
}

// isZeroOutcomeRule 判断验证标签是否完全为空。
func isZeroOutcomeRule(rule OutcomeRule) bool {
	return rule.HorizonDays == 0 &&
		rule.TargetReturnPct == nil &&
		strings.TrimSpace(rule.PriceBasis) == "" &&
		strings.TrimSpace(rule.Success) == ""
}
