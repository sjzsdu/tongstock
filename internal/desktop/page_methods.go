package desktop

import (
	"context"
	"fmt"
	"strconv"
	"strings"

	"github.com/sjzsdu/tongstock/internal/methodregistry"
)

// Page returns the read model for a migrated page. Every branch delegates to
// an existing repository/service; no business logic is duplicated here.
func (f *Facade) Page(ctx context.Context, id string) (PageData, error) {
	switch id {
	case PageMethods:
		return f.methodsPage(ctx)
	case PageWatchlist:
		return f.watchlistPage(ctx)
	case PageParadigms:
		return f.paradigmsPage()
	case PageSelection:
		return f.selectionPage(ctx)
	case PageBlocks:
		return f.blocksPage()
	case PageSettings:
		return f.settingsPage()
	default:
		return PageData{}, fmt.Errorf("未知的页面: %s", id)
	}
}

// methodColumns are the columns of 我的选股方法: the state of the method,
// why it got that state, the out-of-sample figures behind it and the
// version bookkeeping.
var methodColumns = []PageColumn{
	{"name", "名称"},
	{"status", "状态"},
	{"reason", "验证结论"},
	{"trades", "样本外交易"},
	{"winrate", "胜率"},
	{"return", "样本外收益"},
	{"drawdown", "最大回撤"},
	{"sharpe", "夏普"},
	{"version", "版本"},
	{"health", "健康分"},
	{"updated", "更新时间"},
}

func (f *Facade) methodsPage(ctx context.Context) (PageData, error) {
	methods, err := f.methodRepo.Query(ctx, methodregistry.Query{Limit: 500})
	if err != nil {
		return PageData{}, fmt.Errorf("读取方法列表失败: %w", err)
	}
	p := PageData{
		Title:   "我的选股方法",
		Columns: methodColumns,
	}
	dataDate := ""
	rejected := 0
	for _, m := range methods {
		health := ""
		if m.Health != nil {
			health = fmt.Sprintf("%.1f", m.Health.Score)
		}
		if d := pageDate(m.UpdatedAt); d > dataDate {
			dataDate = d
		}
		ev := methodLatestEvidence(m)
		cells := map[string]string{
			"id":       m.ID,
			"name":     m.Name,
			"status":   string(m.Status),
			"version":  strconv.Itoa(m.CurrentVersion),
			"health":   health,
			"updated":  pageDate(m.UpdatedAt),
			"desc":     methodDescription(m),
			"exit":     m.ExitSummary,
			"family":   m.FamilyID,
			"reason":   methodVerdictText(string(m.Status), ev),
			"trades":   "—",
			"winrate":  "—",
			"return":   "—",
			"drawdown": "—",
			"sharpe":   "—",
			"universe": "—",
			"window":   "—",
		}
		fillMethodEvidence(cells, ev)
		if m.Status == methodregistry.StatusRejected {
			rejected++
		}
		p.Rows = append(p.Rows, pageRow(cells))
	}
	p.DataDate = dataDate
	switch {
	case len(p.Rows) == 0:
		p.Note = "还没有选股方法。点「载入内置方法」载入示例，或点「新增方法」加入自己的方法；系统会在真实数据上回测验证后注册。"
	case rejected > 0:
		p.Note = "「已拒绝」表示该方法在真实数据回测中没有通过验证门槛，不参与今日决策和选股。原因和指标见表格；点一行查看详情，可删除，也可点「新增方法」加入并在验证后使用。"
	}
	return p, nil
}

// methodLatestEvidence is the evidence of the newest version of a method,
// nil when the method has never been validated.
func methodLatestEvidence(m *methodregistry.Method) *methodregistry.EvidenceSummary {
	for i := len(m.Versions) - 1; i >= 0; i-- {
		if ev := m.Versions[i].Evidence; ev != nil {
			return ev
		}
	}
	return nil
}

// methodDescription is what the method does: the rationale saved at
// registration, falling back to the description of the compiled method.
func methodDescription(m *methodregistry.Method) string {
	if text := strings.TrimSpace(m.EntrySummary); text != "" {
		return text
	}
	for i := len(m.Versions) - 1; i >= 0; i-- {
		if compiled := m.Versions[i].Method; compiled != nil && strings.TrimSpace(compiled.Description) != "" {
			return compiled.Description
		}
	}
	return ""
}

// fillMethodEvidence writes the out-of-sample figures of one method into
// the row. A value the evidence does not have stays a dash.
func fillMethodEvidence(cells map[string]string, ev *methodregistry.EvidenceSummary) {
	if ev == nil {
		return
	}
	cells["trades"] = strconv.Itoa(ev.OOSTrades)
	if ev.OOSWinRate != nil {
		cells["winrate"] = fmt.Sprintf("%.1f%%", *ev.OOSWinRate*100)
	}
	cells["return"] = fmt.Sprintf("%+.2f%%", ev.OOSReturn*100)
	cells["drawdown"] = fmt.Sprintf("%.2f%%", ev.OOSMaxDrawdown*100)
	if ev.SharpeRatio != nil {
		cells["sharpe"] = fmt.Sprintf("%.2f", *ev.SharpeRatio)
	}
	if ev.UniverseSize > 0 {
		cells["universe"] = fmt.Sprintf("%d 只", ev.UniverseSize)
	}
	start, end := strings.TrimSpace(ev.ValidationStart), strings.TrimSpace(ev.ValidationEnd)
	if start != "" || end != "" {
		cells["window"] = start + " ~ " + end
	}
}

// methodVerdictText is the one-line verdict of a method in the language
// of the user: why it passed, or why it was rejected.
func methodVerdictText(status string, ev *methodregistry.EvidenceSummary) string {
	if ev == nil {
		switch methodregistry.Status(deskEnumKey(status)) {
		case methodregistry.StatusRejected:
			return "被拒绝（未记录原因）"
		case methodregistry.StatusDraft:
			return "草稿，尚未验证"
		default:
			return "等待验证"
		}
	}
	if reason := strings.TrimSpace(ev.ConfidenceReason); reason != "" {
		return deskMethodConfidenceReason(reason)
	}
	switch deskEnumKey(ev.Confidence) {
	case "strong":
		return "证据充分"
	case "moderate":
		return "证据中等"
	case "weak":
		return "证据偏弱"
	case "insufficient":
		return "数据不足"
	case "rejected":
		return "验证未通过"
	}
	return "—"
}
