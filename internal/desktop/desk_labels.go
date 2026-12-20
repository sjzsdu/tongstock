package desktop

import "strings"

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
var deskMethodStatusLabels = map[string]deskStatusLabel{
	"draft":     {label: "草稿", tone: deskToneMuted},
	"candidate": {label: "候选", tone: deskToneAttention},
	"verified":  {label: "已验证", tone: deskToneOK},
	"observing": {label: "观察中", tone: deskToneAttention},
	"degraded":  {label: "已退化", tone: deskToneAttention},
	"retired":   {label: "已退役", tone: deskToneMuted},
	"rejected":  {label: "已拒绝", tone: deskToneBlocked},
}

// deskSignalLabels are the technical signals a page may show.
var deskSignalLabels = map[string]string{
	"golden_cross": "金叉",
	"death_cross":  "死叉",
	"overbought":   "超买",
	"oversold":     "超卖",
}

// deskFreshnessLabels are the states of a data freshness check.
var deskFreshnessLabels = map[string]string{
	"fresh":     "新鲜",
	"attention": "注意",
	"blocked":   "阻塞",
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
