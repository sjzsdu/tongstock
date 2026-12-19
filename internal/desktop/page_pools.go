package desktop

import (
	"fmt"
	"strconv"
)

func (f *Facade) blocksPage() (PageData, error) {
	pools, err := f.pools.GetAll()
	if err != nil {
		return PageData{}, fmt.Errorf("读取股票池失败: %w", err)
	}
	p := PageData{
		Title:   "股票池",
		Columns: []PageColumn{{"id", "ID"}, {"name", "名称"}, {"desc", "描述"}, {"filters", "条件数"}, {"updated", "更新时间"}},
	}
	dataDate := ""
	for _, pool := range pools {
		if d := pageDate(pool.UpdatedAt); d > dataDate {
			dataDate = d
		}
		p.Rows = append(p.Rows, pageRow(map[string]string{
			"id": pool.ID, "name": pool.Name, "desc": pool.Description,
			"filters": strconv.Itoa(len(pool.Filters)), "updated": pageDate(pool.UpdatedAt),
		}))
	}
	p.DataDate = dataDate
	if len(p.Rows) == 0 {
		p.Note = "还没有自定义股票池。板块浏览能力暂未迁移到原生 UI（见验收清单）。"
	}
	return p, nil
}
