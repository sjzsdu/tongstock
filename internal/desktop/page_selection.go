package desktop

import (
	"context"
	"fmt"
	"strconv"
)

func (f *Facade) selectionPage(ctx context.Context) (PageData, error) {
	runs, err := f.selectionRepo.List(ctx, "", "", 1)
	if err != nil {
		return PageData{}, fmt.Errorf("读取选股结果失败: %w", err)
	}
	p := PageData{
		Title:   "信号筛选 / 选股结果",
		Columns: []PageColumn{{"rank", "排名"}, {"code", "代码"}, {"action", "动作"}, {"score", "得分"}, {"date", "数据日期"}},
	}
	if len(runs) == 0 || runs[0] == nil {
		p.Note = "还没有选股运行。在「信号筛选」页运行选股后再查看结果；离线时需要联网才能运行。"
		return p, nil
	}
	run := runs[0]
	p.DataDate = run.SnapshotDate
	p.Status = run.Status
	for _, c := range run.Candidates {
		p.Rows = append(p.Rows, pageRow(map[string]string{
			"rank": strconv.Itoa(c.Rank), "code": c.Code, "action": c.Action,
			"score": fmt.Sprintf("%.1f", c.Score), "date": c.DataDate,
		}))
	}
	if len(p.Rows) == 0 {
		p.Note = fmt.Sprintf("选股运行 %s 没有候选。", run.ID)
	}
	return p, nil
}
