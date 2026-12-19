package desktop

import (
	"context"
	"fmt"
)

func (f *Facade) watchlistPage(context.Context) (PageData, error) {
	items, err := f.watchlist.GetAll()
	if err != nil {
		return PageData{}, fmt.Errorf("读取自选股失败: %w", err)
	}
	p := PageData{
		Title:   "自选股",
		Columns: []PageColumn{{"code", "代码"}, {"name", "名称"}, {"group", "分组"}, {"note", "备注"}, {"added", "加入时间"}},
	}
	for _, s := range items {
		p.Rows = append(p.Rows, pageRow(map[string]string{
			"code": s.Code, "name": s.Name, "group": s.Group,
			"note": s.Note, "added": pageDate(s.AddedAt),
		}))
	}
	if len(p.Rows) == 0 {
		p.Note = "自选股为空。可在 CLI 中执行 `tongstock watchlist add` 添加。"
	}
	return p, nil
}
