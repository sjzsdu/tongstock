package desktop

import (
	"context"
	"fmt"
	"strconv"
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
		if run.EligibleMethods == 0 {
			p.Note = fmt.Sprintf(
				"没有候选是结论，不是失败：行情日 %s 的这次选股有 0 个方法通过验证，所以没有股票被选中，原因在方法库，不在行情。先到「我的选股方法」载入内置示例方法或重跑验证，也可以先用「按代码筛选」检查你已经看好的股票。",
				run.SnapshotDate)
		} else {
			p.Note = fmt.Sprintf(
				"没有候选是结论，不是失败：行情日 %s 的这次选股用了 %d 个通过验证的方法，但没有股票同时满足它们的条件。可以放宽方法条件，或换一个行情日再运行。",
				run.SnapshotDate, run.EligibleMethods)
		}
	}
	return p, nil
}
