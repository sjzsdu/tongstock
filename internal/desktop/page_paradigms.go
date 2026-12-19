package desktop

import (
	"fmt"
)

func (f *Facade) paradigmsPage() (PageData, error) {
	items, err := f.paradigms.LoadAll()
	if err != nil {
		return PageData{}, fmt.Errorf("读取范式库失败: %w", err)
	}
	p := PageData{
		Title:   "范式库",
		Columns: []PageColumn{{"id", "ID"}, {"name", "名称"}, {"side", "方向"}, {"status", "复核状态"}, {"reliability", "可靠性"}, {"updated", "更新时间"}},
	}
	dataDate := ""
	for _, item := range items {
		if d := pageDate(item.UpdatedAt); d > dataDate {
			dataDate = d
		}
		p.Rows = append(p.Rows, pageRow(map[string]string{
			"id": item.ID, "name": item.Name, "side": item.Side,
			"status": item.ReviewStatus, "reliability": item.Validation.ReliabilityLabel,
			"updated": pageDate(item.UpdatedAt),
		}))
	}
	p.DataDate = dataDate
	if len(p.Rows) == 0 {
		p.Note = "范式库为空。范式由 Agent 对话沉淀，复核状态与可靠性随回测更新。"
	}
	return p, nil
}
