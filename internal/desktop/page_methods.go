package desktop

import (
	"context"
	"fmt"
	"strconv"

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

func (f *Facade) methodsPage(ctx context.Context) (PageData, error) {
	methods, err := f.methodRepo.Query(ctx, methodregistry.Query{Limit: 500})
	if err != nil {
		return PageData{}, fmt.Errorf("读取方法列表失败: %w", err)
	}
	p := PageData{
		Title:   "我的选股方法",
		Columns: []PageColumn{{"id", "ID"}, {"name", "名称"}, {"status", "状态"}, {"version", "版本"}, {"health", "健康分"}, {"updated", "更新时间"}},
	}
	dataDate := ""
	for _, m := range methods {
		health := ""
		if m.Health != nil {
			health = fmt.Sprintf("%.1f", m.Health.Score)
		}
		if d := pageDate(m.UpdatedAt); d > dataDate {
			dataDate = d
		}
		p.Rows = append(p.Rows, pageRow(map[string]string{
			"id": m.ID, "name": m.Name, "status": string(m.Status),
			"version": strconv.Itoa(m.CurrentVersion), "health": health,
			"updated": pageDate(m.UpdatedAt),
		}))
	}
	p.DataDate = dataDate
	if len(p.Rows) == 0 {
		p.Note = "还没有选股方法。在「我的选股方法」页载入内置方法，或由自动研究/挖掘生成后在这里展示。"
	}
	return p, nil
}
