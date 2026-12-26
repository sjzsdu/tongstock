package desktop

// The read model of 我的选股方法: two sections and one line of summary.
//
// The page splits the methods in two: the ones that take part in today's
// selection (在用 / 观察中 / 已降级) and the ones that did not pass
// validation (未通过验证 / 草稿 / 已停用). The second group is folded away
// by default, because a validation experiment is not an asset of the user —
// showing both groups with the same weight left the page reading as a wall
// of "已拒绝".

import (
	"fmt"
	"math"
	"strconv"
	"strings"

	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/sjzsdu/tongstock/internal/desktop/shell"
	"github.com/sjzsdu/tongstock/internal/methodregistry"
	"github.com/sjzsdu/tongstock/internal/methods"
	"github.com/sjzsdu/tongstock/internal/universe"
)

// MethodLibraryView 是方法库页面的数据：两个分区 + 摘要 + 空态说明。
type MethodLibraryView struct {
	// Active 是参与今日选股的方法和在观察中的方法。
	Active []MethodSummary
	// Experiments 是未通过验证、草稿和已停用的方法，页面默认折叠它们。
	Experiments []MethodSummary
	// Counts 是摘要条上的数字。
	Counts MethodCounts
	// DataDate 是证据所依据的行情数据日期。
	DataDate string
	// Note 是页面开头的一句话，说明这一页是干什么的。
	Note string
	// EmptyReason 是空态时的话：库里没有方法，还是有方法但都没通过验证。
	EmptyReason string
}

// MethodCounts 是方法库里每种状态各有多少个方法。
type MethodCounts struct {
	InUse     int
	Observing int
	Degraded  int
	Failed    int
	Draft     int
	Retired   int
	Total     int
}

// MethodSummary 是方法卡片的一条数据：状态、人话规则、证据和健康度。
type MethodSummary struct {
	ID           string
	Name         string
	FamilyID     string
	VariantID    string
	VersionID    string
	Status       string
	StatusLabel  string
	StatusTone   string
	RuleLine     string
	EntrySummary string
	ExitSummary  string
	Holding      string
	// Universe 是股票池的中文名；UniverseID 是它真正的池 ID，编辑表单
	// 用它把方法放回自己原来的池。
	Universe   string
	UniverseID string
	// Description 是方法说明，编辑表单的「方法说明」一栏读它。
	Description string
	Scope       methods.Scope
	// Rules 是编译产物里的可执行规则；编辑表单据此把规则反解回控件。
	// nil = 这个方法没有可执行的规则，不能编辑。
	Rules    *methodregistry.CardRules
	Outcome  methods.OutcomeRule
	Evidence MethodEvidenceView
	Health   *methodregistry.HealthState
	// HitsToday 是今天这个方法选出的股票数；没有选股运行时是 0。
	HitsToday int
	UpdatedAt string
}

// MethodEvidenceView 是证据块：每个数字都带口径，缺失的就是缺失。
type MethodEvidenceView struct {
	OOSTrades    int
	WinRate      *float64
	Return       float64
	MaxDrawdown  float64
	Sharpe       *float64
	Sortino      *float64
	UniverseSize int
	WindowStart  string
	WindowEnd    string
	Confidence   string
	Reason       string
	// Verdict 是给用户看的一句话结论：过了什么、差在哪里。
	Verdict string
	// Gates 是门槛对照表：哪条门槛没过、实际值多少。
	Gates []methodregistry.GateResult
	// Advice 是针对没过门槛的可执行建议。
	Advice []string
}

// MethodDetailView 是方法详情页的数据：摘要 + 规则 + 版本 + 今日命中。
type MethodDetailView struct {
	MethodSummary
	Rules         *methodregistry.CardRules
	Invalidations []string
	Versions      []MethodVersionView
	Audit         []methodregistry.AuditEvent
	TodayHits     []MethodHit
	// DataDate 是这些命中来自的那次选股的数据日期。
	DataDate string
}

// MethodVersionView 是版本时间线上的一行：一次改动和它当时的验证结论。
type MethodVersionView struct {
	Version   int
	CreatedAt string
	Verdict   string
	Reason    string
}

// MethodHit 是今天这个方法选出的一只股票。
type MethodHit struct {
	Code   string
	Action string
	Rank   int
}

// methodLibraryNote 是页面开头那句话：这一页管什么。
const methodLibraryNote = "方法 = 一套选股规则 + 一次真实回测的证据。只有「在用」和「观察中」的方法参与今天的选股。"

// methodSummaryFromCard 把方法卡变成页面的一条数据。
func methodSummaryFromCard(card methodregistry.Card) MethodSummary {
	label, tone := deskMethodStatus(string(card.Status))
	s := MethodSummary{
		ID:           card.ID,
		Name:         card.Name,
		FamilyID:     card.FamilyID,
		VariantID:    card.VariantID,
		VersionID:    card.MethodVersionID,
		Status:       string(card.Status),
		StatusLabel:  label,
		StatusTone:   tone,
		EntrySummary: card.EntrySummary,
		ExitSummary:  card.ExitSummary,
		Holding:      card.HoldingPeriod,
		Universe:     methodUniverseLabel(card.Universe),
		UniverseID:   card.Universe,
		Description:  card.Description,
		Scope:        card.Scope,
		Rules:        card.Rules,
		Outcome:      card.Outcome,
		Health:       card.Health,
		UpdatedAt:    pageDate(card.UpdatedAt),
	}
	s.RuleLine = methodRuleLine(card)
	s.Evidence = methodEvidenceView(card)
	return s
}

// methodRuleLine 是卡片上那句话：这个方法什么时候买、什么时候卖。
func methodRuleLine(card methodregistry.Card) string {
	parts := []string{}
	if entry := strings.TrimSpace(card.EntrySummary); entry != "" {
		parts = append(parts, entry)
	} else if desc := strings.TrimSpace(card.Description); desc != "" {
		parts = append(parts, desc)
	}
	if exit := strings.TrimSpace(card.ExitSummary); exit != "" {
		parts = append(parts, "离场："+exit)
	}
	if len(parts) == 0 {
		return "规则未填写"
	}
	return strings.Join(parts, "；")
}

// methodEvidenceView 把证据变成页面的一块：数字带口径，缺失即缺失。
func methodEvidenceView(card methodregistry.Card) MethodEvidenceView {
	ev := card.Evidence
	if ev == nil {
		return MethodEvidenceView{Verdict: "尚未验证"}
	}
	view := MethodEvidenceView{
		OOSTrades:    ev.OOSTrades,
		WinRate:      ev.OOSWinRate,
		Return:       ev.OOSReturn,
		MaxDrawdown:  ev.OOSMaxDrawdown,
		Sharpe:       ev.SharpeRatio,
		Sortino:      ev.SortinoRatio,
		UniverseSize: ev.UniverseSize,
		WindowStart:  ev.ValidationStart,
		WindowEnd:    ev.ValidationEnd,
		Confidence:   ev.Confidence,
		Reason:       ev.ConfidenceReason,
	}
	view.Gates = methodregistry.Gates(ev)
	view.Advice = methodregistry.GateAdvice(view.Gates)
	view.Verdict = methodVerdictLine(string(card.Status), view)
	return view
}

// methodVerdictLine 是给用户看的一句话结论：通过了什么，或者差在哪里。
func methodVerdictLine(status string, ev MethodEvidenceView) string {
	switch methodregistry.Status(status) {
	case methodregistry.StatusVerified:
		return "已通过验证，参与今天的选股"
	case methodregistry.StatusObserving:
		return "已通过验证，正在积累前向样本"
	case methodregistry.StatusDegraded:
		return "曾通过验证，前向表现变差，需要复查"
	case methodregistry.StatusDraft:
		return "草稿，还没有验证过"
	case methodregistry.StatusCandidate:
		return "等待验证"
	case methodregistry.StatusRetired:
		return "已停用，不参与选股"
	}
	// 未通过验证：说清差在哪一条门槛，而不是只说「未通过」。
	for _, gate := range ev.Gates {
		if gate.Known && !gate.Passed {
			return gate.Name + " " + gate.Actual + "，未达 " + gate.Threshold
		}
	}
	if ev.Reason != "" {
		return deskMethodConfidenceReason(ev.Reason)
	}
	return "未通过验证"
}

// methodUniverseLabel 是股票池的中文名字。
//
// 目录里有的池给它的中文名；用户自建的池写「自建股票池」；目录里没有的
// （老的、只带标签的方法）如实写「未知池」，不编一个名字。
func methodUniverseLabel(id string) string {
	id = strings.TrimSpace(id)
	switch {
	case id == "":
		return "未限定"
	case strings.HasPrefix(id, "single:"):
		return "单只股票 " + strings.TrimPrefix(id, "single:")
	}
	if pool, ok := universe.ByID(id); ok {
		if pool.IsCustom() {
			return "自建股票池"
		}
		return pool.Name
	}
	return "未知池 " + id
}

// MethodPoolOption 是向导与设置页里一个股票池的选项：它的 ID、中文名、
// 说明，以及当前有多少只成分股。
type MethodPoolOption struct {
	ID          string
	Name        string
	Description string
	// Size 是这个池当前的成分股数；SizeKnown 说明它是真的读到了。
	// 读不到时页面上写「规模未知」，不写 0。
	Size      int
	SizeKnown bool
	// Preview 是当前名单的前几只，写成「代码 名称」；空 = 没有读到。
	Preview []string
	// BacktestSize 是历史回测实际使用的股票数。自建池里市值、价格等
	// 当日条件不参与历史验证，所以它可能大于当前池规模。
	BacktestSize      int
	BacktestSizeKnown bool
	// Custom 是用户自建的池。
	Custom bool
	// Default 是默认池：不指定股票池时用它。
	Default bool
}

// methodPoolSizeText 是池的规模那一行。当前规模和回测规模不同时两个都写，
// 因为回测只保留时点安全的条件，池看起来会更宽。
func methodPoolSizeText(p MethodPoolOption) string {
	if !p.SizeKnown {
		return "规模未知"
	}
	if p.BacktestSizeKnown && p.BacktestSize != p.Size {
		return fmt.Sprintf("当前 %d 只 / 回测 %d 只", p.Size, p.BacktestSize)
	}
	return fmt.Sprintf("%d 只", p.Size)
}

// methodPoolCurrentSizeText 是池当前有多少只成分股，不写回测规模。
func methodPoolCurrentSizeText(p MethodPoolOption) string {
	if !p.SizeKnown {
		return "规模未知"
	}
	return fmt.Sprintf("%d 只", p.Size)
}

// methodPoolOptionLabel 是池选项在选择器里的名字：内置池用中文名，用户
// 自建池用它自己的名字。
func methodPoolOptionLabel(p MethodPoolOption) string {
	if p.Name != "" {
		return p.Name
	}
	return p.ID
}

// builtinPoolOptions 是内置池目录（读不到服务时的回退）：只有 ID 和名字，
// 规模未知。
func builtinPoolOptions() []MethodPoolOption {
	out := make([]MethodPoolOption, 0, len(universe.Catalog()))
	for _, p := range universe.Catalog() {
		out = append(out, MethodPoolOption{
			ID: p.ID, Name: p.Name, Description: p.Description,
			Default: p.ID == universe.DefaultPoolID,
		})
	}
	return out
}

// methodPoolPicker 是股票池选择器：一行一个池，写着它装多少只股票、它是什么
// 池；点一行就选中它，选中项用颜色标出来。
//
// 列表是异步读来的（内置池 + 用户自建池），所以读取放在被跟踪的地方：读到
// 之后这一块重画一次。
func methodPoolPicker(pools *ui.Async[[]MethodPoolOption], selected *ui.Signal[string]) {
	ui.Loading(func() {
		LoadingRows(2)
	}, func() {
		ui.Dynamic(func() {
			list := pools.Get()
			if list == nil {
				return
			}
			for _, p := range list {
				methodPoolRow(p, selected)
			}
		})
	})
}

// methodPoolRow 是池列表里的一行。
func methodPoolRow(p MethodPoolOption, selected *ui.Signal[string]) {
	id := p.ID
	ui.Column().Style(style.Of(style.Width(style.Fill), style.Gap(shell.Space4))).Children(func() {
		ui.Row().Style(style.Of(style.Width(style.Fill), style.Gap(12), style.Align(style.Center))).Children(func() {
			ui.Text(func() string {
				mark := "  "
				if selected.Get() == id {
					mark = "✓ "
				}
				return mark + methodPoolOptionLabel(p) + " · " + methodPoolSizeText(p)
			}).Style(style.Of(
				style.FontSize(shell.FontBody),
				style.TextColor(func() style.Color {
					if selected.Get() == id {
						return shell.StatusOK
					}
					return shell.Text
				}),
			)).OnClick(func() { selected.Set(id) })
			if p.Description != "" {
				ui.Text(p.Description).Style(shellMutedText)
			}
		})
		// 选中的池把当前名单的前几只摊开：只写「有多少只」看不出池里装的是
		// 什么，用户还得跳到股票池页去确认。
		ui.Show(func() bool { return selected.Get() == id && len(p.Preview) > 0 }, func() {
			ui.Text(fmt.Sprintf("名单前 %d 只：%s", len(p.Preview), strings.Join(p.Preview, "、"))).Style(shellMutedText)
		})
		ui.Show(func() bool {
			return selected.Get() == id && p.BacktestSizeKnown && p.BacktestSize != p.Size
		}, func() {
			ui.Text("回测只保留交易所、板块、ST 这类时点安全条件；市值、价格等当日条件不参与历史验证，所以回测池更大。").Style(shellMutedText)
		})
	})
}

// methodEvidenceLine 是卡片上证据那一行：样本外交易、胜率、收益和夏普。
func methodEvidenceLine(ev MethodEvidenceView) string {
	if ev.OOSTrades == 0 && ev.Sharpe == nil {
		return "证据待验证"
	}
	parts := []string{fmt.Sprintf("样本外 %d 笔", ev.OOSTrades)}
	if ev.WinRate != nil {
		parts = append(parts, fmt.Sprintf("胜率 %.1f%%", *ev.WinRate*100))
	}
	parts = append(parts, fmt.Sprintf("收益 %+.2f%%", ev.Return*100))
	if ev.Sharpe != nil {
		parts = append(parts, fmt.Sprintf("夏普 %.2f", *ev.Sharpe))
	} else {
		parts = append(parts, "夏普待验证")
	}
	return strings.Join(parts, " · ")
}

// methodHealthLine 是卡片上健康度那一行。
func methodHealthLine(h *methodregistry.HealthState) string {
	if h == nil {
		return "未跟踪"
	}
	parts := []string{fmt.Sprintf("健康 %.0f", math.Round(h.Score))}
	if h.ForwardSamples > 0 {
		parts = append(parts, fmt.Sprintf("前向样本 %d", h.ForwardSamples))
	}
	if h.Drift {
		parts = append(parts, "有漂移")
	}
	if h.Decay {
		parts = append(parts, "有衰减")
	}
	return strings.Join(parts, " · ")
}

// methodGateLine 是门槛对照表的一行文案：门槛、实际值和判定。
func methodGateLine(gate methodregistry.GateResult) string {
	actual := gate.Actual
	if !gate.Known {
		actual = "未知"
	}
	mark := "未过"
	switch {
	case !gate.Known:
		mark = "待验证"
	case gate.Passed:
		mark = "通过"
	}
	return fmt.Sprintf("%s：%s（实际 %s）· %s", gate.Name, gate.Threshold, actual, mark)
}

// methodIndicatorLabel 是指标的中文名字：规则卡上写「20 日均线」而不是 ma20。
func methodIndicatorLabel(name string) string {
	key := strings.ToLower(strings.TrimSpace(name))
	for _, doc := range methods.BuiltinIndicators() {
		if strings.ToLower(doc.Name) == key {
			return doc.Label
		}
	}
	if key == "" {
		return ""
	}
	return key
}

// methodPositionModeOptions 是仓位模式的可选项。
var methodPositionModeOptions = []string{"pct_equity", "fixed_lots", "kelly_half"}

// methodPositionModeLabel 是仓位模式的中文名字。
func methodPositionModeLabel(mode string) string {
	switch mode {
	case "pct_equity":
		return "按权益比例"
	case "fixed_lots":
		return "固定手数"
	case "kelly_half":
		return "半凯利仓位"
	}
	return mode
}

// methodCmpOptions 是条件行里比较符的可选项。
var methodCmpOptions = []string{"gt", "lt", "gte", "lte", "eq"}

// methodCmpLabel 是比较符的中文名字。
func methodCmpLabel(op string) string {
	switch op {
	case "gt":
		return "大于 >"
	case "lt":
		return "小于 <"
	case "gte":
		return "大于等于 ≥"
	case "lte":
		return "小于等于 ≤"
	case "eq":
		return "等于 ="
	}
	return op
}

// methodHoldPeriodLabel 是持有期的一句话。
func methodHoldPeriodLabel(min, max int) string {
	switch {
	case min > 0 && max > 0:
		return fmt.Sprintf("%d~%d 个交易日", min, max)
	case max > 0:
		return fmt.Sprintf("最多 %d 个交易日", max)
	case min > 0:
		return fmt.Sprintf("至少 %d 个交易日", min)
	}
	return "由退出规则决定"
}

// methodNumberText 是一个数字的文案，空值写成「未填」。
func methodNumberText(v *float64) string {
	if v == nil {
		return "未填"
	}
	return strconv.FormatFloat(*v, 'f', -1, 64)
}
