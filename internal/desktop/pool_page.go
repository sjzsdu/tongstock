package desktop

import (
	"context"
	"fmt"

	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/sjzsdu/tongstock/internal/desktop/shell"
	"github.com/sjzsdu/tongstock/pkg/stockpool"
)

// PoolFormService is what the writable stock pool page calls.
type PoolFormService interface {
	ListPageService
	SavePool(in PoolInput) (stockpool.StockPool, error)
	DeletePool(id string) error
}

// PoolPage is 股票池 with its write paths: create, edit and delete.
func PoolPage(svc PoolFormService) shell.Page {
	return func(string) {
		revision := ui.NewSignal(0)
		data := ui.NewAsync(func() int { return revision.Get() }, func(ctx context.Context, _ int) (PageData, error) {
			return svc.Page(ctx, PageBlocks)
		})
		id := ui.NewSignal("")
		name := ui.NewSignal("")
		desc := ui.NewSignal("")
		filters := ui.NewSignal("")
		message := ui.NewSignal("")
		errText := ui.NewSignal("")
		refresh := func() { revision.Update(func(n int) int { return n + 1 }) }

		save := func() {
			pool, err := svc.SavePool(PoolInput{
				ID: id.Peek(), Name: name.Peek(), Description: desc.Peek(), Filters: filters.Peek(),
			})
			if err != nil {
				errText.Set(err.Error())
				return
			}
			errText.Set("")
			message.Set(fmt.Sprintf("已保存股票池 %s（%s）", pool.ID, pool.Name))
			id.Set(pool.ID)
			refresh()
		}
		remove := func() {
			if err := svc.DeletePool(id.Peek()); err != nil {
				errText.Set(err.Error())
				return
			}
			errText.Set("")
			message.Set("已删除股票池 " + id.Peek())
			id.Set("")
			refresh()
		}

		ui.Column().Style(shellPageStyle).Children(func() {
			pageHead("股票池", refresh)
			formCard("新建 / 编辑股票池", "ID 留空时新建；筛选条件是 JSON 数组，留空表示无条件股票池。", func() {
				ui.Row().Style(style.Of(style.Width(style.Fill), style.Gap(8), style.Wrap(true), style.Align(style.Center))).Children(func() {
					ui.TextInput(id).Placeholder("pool-…（编辑时填）").Label("ID")
					ui.TextInput(name).Placeholder("核心持仓").Label("名称")
					ui.TextInput(desc).Placeholder("说明").Label("描述")
				})
				ui.TextInput(filters).Placeholder(`[{"field":"market_cap","operator":"gt","value":100}]`).Label("筛选条件 JSON")
				ui.Row().Style(style.Of(style.Width(style.Fill), style.Gap(8))).Children(func() {
					ui.PrimaryButton("保存").OnClick(save)
					ui.Button("删除").OnClick(remove)
				})
				feedbackLine(message, errText)
			})
			ui.Errored(func(err error, reset func()) {
				ui.Text(err.Error()).Style(shellErrorText)
				ui.Button("重试").OnClick(reset)
			}, func() {
				ui.Loading(func() {
					ui.Text("正在加载…").Style(shellMutedText)
				}, func() {
					listMetaRow(data)
					listEmptyNote(data)
					listTable(data, PageBlocks, nil)
				})
			})
		})
	}
}
