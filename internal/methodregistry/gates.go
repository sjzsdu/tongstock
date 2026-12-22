package methodregistry

import (
	"fmt"
	"math"
	"strings"
)

// GateResult 是门槛对照表的一行：门槛名、门槛值、实际值、是否通过。
type GateResult struct {
	Name      string
	Threshold string
	Actual    string
	Passed    bool
	// Known 表示这一行有没有可依据的实际值/事实。为 false 时 Actual 写「未知」，
	// 前端必须显示「未知」而不是「未通过」——没被验证过的门槛不能说成没过。
	Known bool
	// Severity 沿用内核口径：hard = 硬阻断（不过就不能晋级），soft = 软门槛
	//（只降级不阻断），info = 纯展示。
	Severity string
}

// 门槛口径常量：数值来自设计稿 §4.3 与内核实现，改这里必须同步改内核。
const (
	gateOOSTradesMin = 8
	gateSharpeMin    = 0.50
	gateDrawdownMax  = 0.40
)

// unknownActual 是实际值不可知时的统一文案，禁止用 0 或估算值顶替。
const unknownActual = "未知"

// gateSource 决定门槛实际值的来源。
type gateSource int

const (
	gateFromOOSTrades gateSource = iota
	gateFromSharpe
	gateFromDrawdown
	gateFromBlocker
)

// gateSpec 描述一条门槛的固定口径。门槛文案恒定不变，只有实际值随证据变化。
type gateSpec struct {
	name      string
	threshold string
	severity  string
	source    gateSource
	// blockerCode 是这条门槛在 EvidenceSummary.Blockers 里的 code 前缀：
	// 内核（internal/validation/critic.go → internal/ai_critic/critic.go）用
	// "<code>-<methodHash>" 的形式给出 blocker，前缀即可对上具体门槛。
	// 内核能产出的 hard blocker（dl-embargo/dl-purge/ss-sample/ss-trades/cs-ratio）
	// 都有对应门槛行，硬阻断不会在对照表里消失。
	blockerCode string
}

// gateSpecs 按设计稿 §4.3 的表格顺序固定排列，测试按行序断言。
//
// 前 5 条的实际值能从证据字段直接读出；后 8 条的内核只给出 blocker 明细，
// 没有 blocker 就说明这条门槛从未被内核量化过，实际值只能如实写「未知」。
var gateSpecs = []gateSpec{
	{name: "样本外交易", threshold: "≥ 8 笔", severity: "hard", source: gateFromOOSTrades},
	{name: "硬门槛交易", threshold: "≥ 10 笔", severity: "hard", source: gateFromBlocker, blockerCode: "ss-trades"},
	{name: "样本量", threshold: "≥ 30", severity: "hard", source: gateFromBlocker, blockerCode: "ss-sample"},
	{name: "样本外夏普", threshold: "≥ 0.50", severity: "hard", source: gateFromSharpe},
	{name: "样本外最大回撤", threshold: "≤ 40%", severity: "hard", source: gateFromDrawdown},
	{name: "成本占比", threshold: "≤ 30%", severity: "hard", source: gateFromBlocker, blockerCode: "cs-ratio"},
	{name: "单票权重", threshold: "≤ 15%", severity: "soft", source: gateFromBlocker, blockerCode: "conc-weight"},
	{name: "集中度", threshold: "≤ 50%", severity: "soft", source: gateFromBlocker, blockerCode: "conc-index"},
	{name: "超额收益", threshold: "≥ 2%", severity: "soft", source: gateFromBlocker, blockerCode: "bl-excess"},
	{name: "超额夏普", threshold: "≥ 0.20", severity: "soft", source: gateFromBlocker, blockerCode: "bl-sharpe"},
	{name: "隔离期", threshold: "≥ 5 天", severity: "hard", source: gateFromBlocker, blockerCode: "dl-embargo"},
	{name: "清洗期", threshold: "≥ 3 天", severity: "hard", source: gateFromBlocker, blockerCode: "dl-purge"},
	// 训练集占比与特征重叠合并成一行：内核只对训练集占比给出 blocker
	//（sb-train），特征重叠 ≤ 80% 目前没有对应的内核指标，实际值不予臆造。
	{name: "训练集占比 / 特征重叠", threshold: "≥ 50% / ≤ 80%", severity: "soft", source: gateFromBlocker, blockerCode: "sb-train"},
}

// Gates 根据证据生成门槛对照表。门槛值来自设计稿 §4.3 的表格，恒定不变。
//
// 判定口径与内核一致：
//   - 样本外交易笔数 < 8（internal/validation/critic.go 的 OosTradeCount 口径）；
//   - 样本外夏普 < 0.50 未通过；
//   - 样本外最大回撤幅度 > 40% 未通过；
//   - 内核给出 hard blocker 时，该 blocker 对应的门槛行判为未通过，
//     方法整体是否过门槛仍由 policy.Initial 按 status 决定。
//
// 实际值不可知时 Known=false、Actual 写「未知」，不判定通过也不判定未通过。
func Gates(ev *EvidenceSummary) []GateResult {
	results := make([]GateResult, 0, len(gateSpecs))
	if ev == nil {
		return results
	}
	for _, spec := range gateSpecs {
		results = append(results, spec.evaluate(ev))
	}
	return results
}

func (s gateSpec) evaluate(ev *EvidenceSummary) GateResult {
	r := GateResult{Name: s.name, Threshold: s.threshold, Severity: s.severity}
	switch s.source {
	case gateFromOOSTrades:
		r.Actual = fmt.Sprintf("%d 笔", ev.OOSTrades)
		r.Known = true
		r.Passed = ev.OOSTrades >= gateOOSTradesMin
	case gateFromSharpe:
		if ev.SharpeRatio == nil {
			// 老证据没有夏普值：不知道就是不知道，不能拿 0 当夏普去判门槛。
			r.Actual = unknownActual
			return r
		}
		r.Actual = fmt.Sprintf("%.2f", *ev.SharpeRatio)
		r.Known = true
		r.Passed = *ev.SharpeRatio >= gateSharpeMin
	case gateFromDrawdown:
		// 口径：internal/validation/backtester.go 的 maxDrawdown 返回正的回撤幅度
		//（0.45 表示 45%），内核按「幅度 > 40% 即未通过」判定。这里取绝对值，
		// 兼容历史上按负数写入的记录，比较口径与内核保持一致。
		dd := math.Abs(ev.OOSMaxDrawdown)
		r.Actual = fmt.Sprintf("%.1f%%", dd*100)
		r.Known = true
		r.Passed = dd <= gateDrawdownMax
	case gateFromBlocker:
		b, ok := findBlocker(ev.Blockers, s.blockerCode)
		if !ok {
			// 内核没有产出这条门槛的 blocker：既没有实际值，也没有被拦下的事实。
			r.Actual = unknownActual
			return r
		}
		r.Actual = blockerActual(b)
		r.Known = r.Actual != unknownActual
		// 内核既然拦下了这条门槛，它就没过；不从展示文本反推数值再判一次。
		r.Passed = false
	}
	return r
}

// findBlocker 按 code 前缀找门槛记录：内核的 blocker code 形如
// "ss-trades-<methodHash>"，前缀即可对上具体门槛。
func findBlocker(blockers []GateBlocker, prefix string) (GateBlocker, bool) {
	if prefix == "" {
		return GateBlocker{}, false
	}
	for _, b := range blockers {
		if b.Code == prefix || strings.HasPrefix(b.Code, prefix+"-") {
			return b, true
		}
	}
	return GateBlocker{}, false
}

// blockerActual 取门槛实际值的可读文本：优先内核给的指标值，没有就用内核
// 写的未通过描述，两者都没有就如实写「未知」。
func blockerActual(b GateBlocker) string {
	if m := strings.TrimSpace(b.Metric); m != "" {
		return m
	}
	if e := strings.TrimSpace(b.Evidence); e != "" {
		return e
	}
	return unknownActual
}
