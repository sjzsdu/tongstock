package desktop

import (
	"strings"
)

// The desktop pages speak the enums the kernel stores (hold, watch,
// ready, verified, ...) while the user reads Chinese. The functions in
// this file are the one place that turns one into the other, so that two
// pages never say different things about the same value.
//
// A value that is not in a table comes back as it came in. A page that
// meets an enum it does not know still shows something the user can
// read, and no page invents a label of its own. The look-up itself runs
// on the trimmed, lower-cased value, so "HOLD" and " hold " are the same
// action.
//
// A tone says how loud a value is, not what it is: ok, attention,
// blocked or muted. A value nobody knows is muted, because an unknown
// enum is not a failure.

// deskTone levels a value may carry.
const (
	deskToneOK        = "ok"
	deskToneAttention = "attention"
	deskToneBlocked   = "blocked"
	deskToneMuted     = "muted"
)

// deskStatusLabel is a label together with the tone it is written in.
type deskStatusLabel struct {
	label string
	tone  string
}

// deskActionLabels are the actions a decision may carry.
var deskActionLabels = map[string]string{
	"hold":   "持有",
	"watch":  "观察",
	"reduce": "减仓",
	"exit":   "退出",
}

// deskCandidateActions are the actions a candidate of the day may carry:
// the kernel's own vocabulary of a buy, a watch and an avoid.
var deskCandidateActions = map[string]string{
	"buy":   "买入",
	"watch": "观察",
	"avoid": "回避",
}

// deskCandidateTones are the tones those actions are written in: a buy is
// the one the user acts on, a watch asks for attention, an avoid is out.
var deskCandidateTones = map[string]string{
	"buy":   deskToneOK,
	"watch": deskToneAttention,
	"avoid": deskToneBlocked,
}

// deskActionTones are the tones the actions are written in.
var deskActionTones = map[string]string{
	"hold":   deskToneOK,
	"watch":  deskToneAttention,
	"reduce": deskToneAttention,
	"exit":   deskToneBlocked,
}

// deskPriorityLabels are the priorities of a task.
var deskPriorityLabels = map[string]string{
	"urgent": "紧急",
	"high":   "高",
	"medium": "中",
	"low":    "低",
}

// deskSideLabels are the sides of a trade.
var deskSideLabels = map[string]string{
	"buy":  "买入",
	"sell": "卖出",
}

// deskPeriodLabels are the periods a chart may show.
var deskPeriodLabels = map[string]string{
	"day":   "日K",
	"week":  "周K",
	"month": "月K",
	"60m":   "60分",
	"30m":   "30分",
	"15m":   "15分",
	"5m":    "5分",
	"1m":    "1分",
}

// deskSnapshotStatusLabels are the states of a market snapshot.
var deskSnapshotStatusLabels = map[string]deskStatusLabel{
	"building": {label: "构建中", tone: deskToneAttention},
	"ready":    {label: "可用", tone: deskToneOK},
	"partial":  {label: "部分可用", tone: deskToneAttention},
	"failed":   {label: "失败", tone: deskToneBlocked},
}

// deskMethodStatusLabels are the states of a method.
//
// The wording is the user's, not the kernel's: a method that did not pass
// validation is 「未通过验证」, not 「已拒绝」 — what was rejected is that
// run of the validation, not the method itself. Its tone is muted so that a
// wall of experiments does not shout at the methods that do work.
var deskMethodStatusLabels = map[string]deskStatusLabel{
	"draft":     {label: "草稿", tone: deskToneMuted},
	"candidate": {label: "验证中", tone: deskToneAttention},
	"verified":  {label: "在用", tone: deskToneOK},
	"observing": {label: "观察中", tone: deskToneAttention},
	"degraded":  {label: "已降级", tone: deskToneAttention},
	"retired":   {label: "已停用", tone: deskToneMuted},
	"rejected":  {label: "未通过验证", tone: deskToneMuted},
}

// deskExclusionReasons are the reasons a stock may be left out of the
// candidates, as the kernel names them.
var deskExclusionReasons = map[string]string{
	"insufficient_data":               "数据不足（缺特征）",
	"historical_features_unavailable": "历史特征不可用",
	"market_state_unavailable":        "市场状态不可用",
	"method_not_eligible":             "方法未通过验证门槛",
	"method_degraded":                 "方法已退化",
	"method_not_executable":           "方法不可执行",
	"evidence_insufficient":           "证据不足",
	"universe_mismatch":               "股票池不匹配",
	"invalidation_matched":            "命中失效条件",
	"execution_failed":                "规则执行失败",
	"method_not_found":                "方法不存在",
	"factor_pick_unavailable":         "因子名单不可用",
	"factor_pick_stale":               "因子名单过期",
}

// deskExclusionReasonLabel is the Chinese name of a reason a stock was
// left out of the candidates.
func deskExclusionReasonLabel(code string) string {
	return deskLabelOf(deskExclusionReasons, code)
}

// deskSignalLabels are the technical signals a page may show.
var deskSignalLabels = map[string]string{
	"golden_cross":      "金叉",
	"macd_golden_cross": "MACD金叉",
	"kdj_golden_cross":  "KDJ金叉",
	"ma_golden_cross":   "均线金叉",
	"death_cross":       "死叉",
	"macd_death_cross":  "MACD死叉",
	"kdj_death_cross":   "KDJ死叉",
	"ma_death_cross":    "均线死叉",
	"overbought":        "超买",
	"rsi_overbought":    "RSI超买",
	"kdj_overbought":    "KDJ超买",
	"oversold":          "超卖",
	"rsi_oversold":      "RSI超卖",
	"kdj_oversold":      "KDJ超卖",
	"break_upper":       "突破上轨",
	"break_lower":       "跌破下轨",
	"bull_align":        "多头排列",
	"bear_align":        "空头排列",
}

// deskFreshnessLabels are the states of a data freshness check.
var deskFreshnessLabels = map[string]string{
	"fresh":     "新鲜",
	"attention": "注意",
	"blocked":   "阻塞",
}

// deskReviewStatusLabels are the review states of a paradigm.
var deskReviewStatusLabels = map[string]string{
	"pending":   "待复核",
	"reviewed":  "已复核",
	"verified":  "已验证",
	"promoted":  "已晋级",
	"degraded":  "已退化",
	"suspended": "已暂停",
	"rejected":  "已拒绝",
}

// deskReliabilityLabels are the reliability levels of a paradigm.
var deskReliabilityLabels = map[string]string{
	"high":   "高",
	"medium": "中",
	"low":    "低",
}

// deskHealthLabels are the states of the system health of the day.
var deskHealthLabels = map[string]string{
	"ok":        "正常",
	"attention": "注意",
	"blocked":   "阻塞",
}

// deskGateStatusLabels are the states of a quality gate.
var deskGateStatusLabels = map[string]string{
	"pass":    "通过",
	"passed":  "通过",
	"warn":    "警告",
	"warning": "警告",
	"block":   "阻塞",
	"blocked": "阻塞",
	"fail":    "失败",
	"failed":  "失败",
	"skipped": "跳过",
	"error":   "错误",
}

// deskSeverityLabels are the severities of a paradigm alert.
var deskSeverityLabels = map[string]string{
	"info":     "提示",
	"warning":  "警告",
	"critical": "严重",
	"high":     "高",
	"medium":   "中",
	"low":      "低",
}

// deskNewsStatusLabels are the states of a news read.
var deskNewsStatusLabels = map[string]string{
	"ok":                "正常",
	"stale":             "数据偏旧",
	"insufficient_data": "数据不足",
}

// deskJobStatusLabels are the states of a background job or a run.
var deskJobStatusLabels = map[string]string{
	"completed": "已完成",
	"running":   "运行中",
	"pending":   "等待中",
	"queued":    "已入队",
	"failed":    "失败",
}

// deskEnumKey normalises an enum for the look-up. The kernel writes
// lower case, but a value may also reach a page by hand.
func deskEnumKey(value string) string {
	return strings.ToLower(strings.TrimSpace(value))
}

// deskActionLabel is the Chinese name of an action.
func deskActionLabel(action string) string {
	if label, ok := deskActionLabels[deskEnumKey(action)]; ok {
		return label
	}
	return action
}

// deskActionTone is the tone an action is written in.
func deskActionTone(action string) string {
	if tone, ok := deskActionTones[deskEnumKey(action)]; ok {
		return tone
	}
	return deskToneMuted
}

// deskCandidateActionLabel is the Chinese name of the action of a
// candidate: it is the kernel's buy / watch / avoid, not the vocabulary of
// a sell-side decision.
func deskCandidateActionLabel(action string) string {
	return deskLabelOf(deskCandidateActions, action)
}

// deskCandidateActionTone is the tone of the action of a candidate.
func deskCandidateActionTone(action string) string {
	if tone, ok := deskCandidateTones[deskEnumKey(action)]; ok {
		return tone
	}
	return deskToneMuted
}

// deskPriorityLabel is the Chinese name of a priority.
func deskPriorityLabel(priority string) string {
	if label, ok := deskPriorityLabels[deskEnumKey(priority)]; ok {
		return label
	}
	return priority
}

// deskSideLabel is the Chinese name of a trade side.
func deskSideLabel(side string) string {
	if label, ok := deskSideLabels[deskEnumKey(side)]; ok {
		return label
	}
	return side
}

// deskPeriodLabel is the Chinese name of a chart period.
func deskPeriodLabel(period string) string {
	if label, ok := deskPeriodLabels[deskEnumKey(period)]; ok {
		return label
	}
	return period
}

// deskSnapshotStatus is the Chinese name of a snapshot state and the tone
// it is written in.
func deskSnapshotStatus(status string) (string, string) {
	if state, ok := deskSnapshotStatusLabels[deskEnumKey(status)]; ok {
		return state.label, state.tone
	}
	return status, deskToneMuted
}

// deskMethodStatus is the Chinese name of a method state and the tone it
// is written in.
func deskMethodStatus(status string) (string, string) {
	if state, ok := deskMethodStatusLabels[deskEnumKey(status)]; ok {
		return state.label, state.tone
	}
	return status, deskToneMuted
}

// deskMethodConfidenceReason turns the reason code the validation factory
// wrote into one sentence the user can read. An unknown code is shown as
// it came, never hidden.
func deskMethodConfidenceReason(code string) string {
	reason := strings.TrimSpace(code)
	if reason == "" {
		return ""
	}
	switch {
	case strings.HasPrefix(reason, "hard_blocker:"):
		return "硬门槛未通过：" + deskBlockerText(strings.TrimPrefix(reason, "hard_blocker:"))
	case strings.HasPrefix(reason, "soft_blocker:"):
		return "软门槛未通过：" + deskBlockerText(strings.TrimPrefix(reason, "soft_blocker:"))
	}
	switch reason {
	case "strong_evidence":
		return "证据充分"
	case "insufficient_oos_trades":
		return "样本外交易少于 8 笔，数据不足"
	case "no_trades":
		return "回测没有产生交易"
	case "multiple_testing_not_significant":
		return "多重检验不显著"
	case "oos_sharpe_below_threshold":
		return "样本外夏普低于 0.5"
	case "oos_max_drawdown_above_threshold":
		return "样本外最大回撤超过 40%"
	}
	return reason
}

// deskBlockerText is the Chinese name of the critic issue that blocked a
// method. The issue codes carry the hash of the method after a dash, so
// they are matched by prefix.
func deskBlockerText(code string) string {
	switch {
	case strings.HasPrefix(code, "ss-trades"):
		return "交易次数过少"
	case strings.HasPrefix(code, "ss-sample"):
		return "样本量不足"
	case strings.HasPrefix(code, "bl-excess"):
		return "超额收益不足"
	case strings.HasPrefix(code, "bl-sharpe"):
		return "超额夏普不足"
	case strings.HasPrefix(code, "bl-return"):
		return "收益过低"
	case strings.HasPrefix(code, "bl-underperform"):
		return "跑输基准"
	case strings.HasPrefix(code, "dl-embargo"):
		return "隔离期过短"
	case strings.HasPrefix(code, "dl-purge"):
		return "清洗期过短"
	case strings.HasPrefix(code, "dl-overlap"):
		return "训练与验证集重叠"
	case strings.HasPrefix(code, "cs-ratio"):
		return "成本占比过高"
	case strings.HasPrefix(code, "cs-impact"):
		return "成本对收益影响过大"
	case strings.HasPrefix(code, "conc-weight"):
		return "单票权重过高"
	case strings.HasPrefix(code, "conc-index"):
		return "集中度指数过高"
	case strings.HasPrefix(code, "nar-"):
		return "叙事偏差"
	}
	return code
}

// deskBoolLabel is the Chinese name of a flag.
func deskBoolLabel(value bool) string {
	if value {
		return "是"
	}
	return "否"
}

// deskSignalLabel is the Chinese name of a technical signal. No signal at
// all reads as "无".
func deskSignalLabel(signal string) string {
	key := deskEnumKey(signal)
	if key == "" {
		return "无"
	}
	if label, ok := deskSignalLabels[key]; ok {
		return label
	}
	return signal
}

// deskFreshnessLabel is the Chinese name of a freshness state.
func deskFreshnessLabel(freshness string) string {
	if label, ok := deskFreshnessLabels[deskEnumKey(freshness)]; ok {
		return label
	}
	return freshness
}

// deskLabelOf is the label the table gives the value: one look-up for the
// tables of this file, so that a page that shows a value never writes a
// second word for it.
func deskLabelOf(table map[string]string, value string) string {
	if label, ok := table[deskEnumKey(value)]; ok {
		return label
	}
	return value
}

// deskReviewStatusLabel is the Chinese name of the review state of a
// paradigm.
func deskReviewStatusLabel(status string) string {
	return deskLabelOf(deskReviewStatusLabels, status)
}

// deskReliabilityLabel is the Chinese name of a reliability level.
func deskReliabilityLabel(level string) string {
	return deskLabelOf(deskReliabilityLabels, level)
}

// deskHealthLabel is the Chinese name of a state of the system health.
func deskHealthLabel(health string) string {
	return deskLabelOf(deskHealthLabels, health)
}

// deskGateStatusLabel is the Chinese name of the state of a quality gate.
func deskGateStatusLabel(status string) string {
	return deskLabelOf(deskGateStatusLabels, status)
}

// deskSeverityLabel is the Chinese name of the severity of an alert.
func deskSeverityLabel(severity string) string {
	return deskLabelOf(deskSeverityLabels, severity)
}

// deskNewsStatusLabel is the Chinese name of the state of a news read.
func deskNewsStatusLabel(status string) string {
	return deskLabelOf(deskNewsStatusLabels, status)
}

// deskJobStatusLabel is the Chinese name of the state of a job or a run.
func deskJobStatusLabel(status string) string {
	return deskLabelOf(deskJobStatusLabels, status)
}

// deskSnapshotStatusLabel is the Chinese name of the state of a snapshot,
// for the places that show the name without its tone.
func deskSnapshotStatusLabel(status string) string {
	label, _ := deskSnapshotStatus(status)
	return label
}
