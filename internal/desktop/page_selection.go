package desktop

import (
	"context"
	"fmt"
	"strconv"

	"github.com/sjzsdu/tongstock/internal/selection"
)

// deskSelectionStatusLabels are the states a selection run carries. The
// shared tables of desk_labels.go hold the enums the whole desktop
// speaks; the state of a run is the selection's own word, so it is read
// here the same way: the kernel's word in, the user's word and its tone
// out. A state nobody knows comes back as it came, in the muted tone: an
// unknown state is not a failure.
var deskSelectionStatusLabels = map[string]deskStatusLabel{
	"completed": {label: "已完成", tone: deskToneOK},
	"ready":     {label: "可用", tone: deskToneOK},
	"running":   {label: "运行中", tone: deskToneAttention},
	"partial":   {label: "部分完成", tone: deskToneAttention},
	"failed":    {label: "失败", tone: deskToneBlocked},
}

// deskSelectionStatus is the Chinese name of the state of a selection
// run and the tone it is written in.
func deskSelectionStatus(status string) (string, string) {
	if state, ok := deskSelectionStatusLabels[deskEnumKey(status)]; ok {
		return state.label, state.tone
	}
	return status, deskToneMuted
}

// deskSelectionStatusLabel is the Chinese name of the state of a
// selection run, for the line under the head of the page.
func deskSelectionStatusLabel(status string) string {
	label, _ := deskSelectionStatus(status)
	return label
}

// selectionPage is the read model of 选股结果: the candidates of the
// newest run, with the state of that run beside them. The state is kept
// as the kernel wrote it in the cell, so that the page can write it in
// Chinese the way every other state of the desktop is written.
func (f *Facade) selectionPage(ctx context.Context) (PageData, error) {
	runs, err := f.selectionRepo.List(ctx, "", "", 1)
	if err != nil {
		return PageData{}, fmt.Errorf("读取选股结果失败: %w", err)
	}
	p := PageData{
		Title: "信号筛选 / 选股结果",
		Columns: []PageColumn{
			{"rank", "排名"}, {"code", "代码"}, {"action", "动作"},
			{"score", "得分"}, {"date", "数据日期"}, {"status", "状态"},
		},
	}
	if len(runs) == 0 || runs[0] == nil {
		p.Note = "还没有选股运行。在「信号筛选」页运行选股后再查看结果；离线时需要联网才能运行。"
		return p, nil
	}
	run := runs[0]
	p.DataDate = run.SnapshotDate
	p.Status = deskSelectionStatusLabel(run.Status)
	for _, c := range run.Candidates {
		p.Rows = append(p.Rows, pageRow(map[string]string{
			"rank": strconv.Itoa(c.Rank), "code": c.Code, "action": c.Action,
			"score": fmt.Sprintf("%.1f", c.Score), "date": c.DataDate,
			"status": run.Status,
		}))
	}
	if len(p.Rows) == 0 {
		gated := gatedMethodSentence(run)
		if run.EligibleMethods == 0 {
			p.Note = fmt.Sprintf(
				"没有候选是结论，不是失败：行情日 %s 的这次选股有 0 个方法通过验证，所以没有股票被选中，原因在方法库，不在行情。%s先到「我的选股方法」载入内置示例方法或重跑验证，也可以先用「按代码筛选」检查你已经看好的股票。",
				run.SnapshotDate, gated)
		} else {
			p.Note = fmt.Sprintf(
				"没有候选是结论，不是失败：行情日 %s 的这次选股用了 %d 个通过验证的方法，但没有股票同时满足它们的条件。%s可以放宽方法条件，或换一个行情日再运行。",
				run.SnapshotDate, run.EligibleMethods, gated)
		}
	}
	return p, nil
}

// gatedMethodSentence 数出被胜率门挡下的方法，写成一句人话。
//
// 空榜时用户最需要知道的就是这个：不是系统坏了，也不是行情没数据，而是
// 方法本身没有边际——验证层把「超额收益不足」「成本吞噬毛收益」记成 soft
// blocker，方法仍是 verified，却不再值得每天占一屏候选。没有这一句，
// 空榜看起来就像故障。
func gatedMethodSentence(run *selection.Run) string {
	n := 0
	for _, e := range run.Exclusions {
		if e.ReasonCode == "evidence_win_rate_below_floor" || e.ReasonCode == "evidence_win_rate_missing" {
			n++
		}
	}
	if n == 0 {
		return ""
	}
	return fmt.Sprintf("另有 %d 个方法因样本外胜率不优于 50%% 被挡在门外：它们没有比抛硬币更好的边际。", n)
}
