package desktop

import (
	"context"
	"fmt"
	"strings"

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

// PoolPage is 股票池 with its write paths: create, edit and delete. Both
// writes take their input on the window thread and write in the background,
// so the window never waits on the write lock; delete asks first.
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
		progress := ui.NewSignal("")
		busy := ui.NewSignal(false)
		formOpen := ui.NewSignal(false)
		confirmDelete := ui.NewSignal(false)
		// pendingDelete is the ID the open confirmation names, taken on the
		// window thread when the user asks to delete.
		pendingDelete := ""
		refresh := func() { revision.Update(func(n int) int { return n + 1 }) }

		save := func() {
			// Snapshot the form before leaving the window thread.
			in := PoolInput{
				ID:          strings.TrimSpace(id.Peek()),
				Name:        strings.TrimSpace(name.Peek()),
				Description: strings.TrimSpace(desc.Peek()),
				Filters:     strings.TrimSpace(filters.Peek()),
			}
			busy.Set(true)
			progress.Set("正在保存股票池…")
			errText.Set("")
			message.Set("")
			c := ui.Current()
			go func() {
				pool, err := svc.SavePool(in)
				c.Post(func() {
					busy.Set(false)
					progress.Set("")
					if err != nil {
						errText.Set("保存失败：" + err.Error())
						return
					}
					errText.Set("")
					message.Set(fmt.Sprintf("已保存股票池 %s（%s）", pool.ID, pool.Name))
					id.Set(pool.ID)
					refresh()
				})
			}()
		}
		remove := func(target string) {
			busy.Set(true)
			progress.Set("正在删除股票池…")
			errText.Set("")
			message.Set("")
			c := ui.Current()
			go func() {
				err := svc.DeletePool(target)
				c.Post(func() {
					busy.Set(false)
					progress.Set("")
					if err != nil {
						errText.Set("删除失败：" + err.Error())
						return
					}
					errText.Set("")
					message.Set("已删除股票池 " + target)
					if id.Peek() == target {
						id.Set("")
					}
					refresh()
				})
			}()
		}

		ui.Column().Style(style.Of(shellPageStyle, style.Grow(1), style.MinHeight(0))).Children(func() {
			PageHeader("股票池", nil, func() {
				ui.Button("刷新").OnClick(refresh)
				ui.PrimaryButton("新建 / 编辑股票池").
					Disabled(func() bool { return busy.Get() }).
					OnClick(func() { formOpen.Set(true) })
			})
			ui.ScrollView().Style(style.Of(style.Width(style.Fill), style.Grow(1), style.MinHeight(0))).Children(func() {
				ui.Column().Style(style.Of(style.Width(style.Fill), style.Gap(16))).Children(func() {
					OfflineBanner(svc)
					ui.Errored(func(err error, reset func()) {
						ErrorState(err, reset)
					}, func() {
						ui.Loading(func() {
							LoadingRows(3)
						}, func() {
							listMetaRow(data)
							listEmptyNote(data)
							ui.Column().Style(style.Of(style.Width(style.Fill), style.MinHeight(320))).Children(func() {
								listTable(data, PageBlocks, nil)
							})
						})
					})
				})
			})
			// Adding and editing a pool happen in a dialog over the
			// list, so the table keeps the room it has.
			FormDialog(formOpen, "新建 / 编辑股票池", "ID 留空时新建；筛选条件是 JSON 数组，留空表示无条件股票池。", func() {
				ui.Row().Style(style.Of(style.Width(style.Fill), style.Gap(shell.Space12), style.Wrap(true), style.Align(style.Center))).Children(func() {
					ui.TextInput(id).Placeholder("pool-…（编辑时填）").Label("ID")
					ui.TextInput(name).Placeholder("核心持仓").Label("名称")
					ui.TextInput(desc).Placeholder("说明").Label("描述")
				})
				ui.TextInput(filters).Placeholder(`[{"field":"market_cap","operator":"gt","value":100}]`).Label("筛选条件 JSON")
				ui.Show(func() bool { return progress.Get() != "" }, func() {
					ui.Text(func() string { return progress.Get() }).Style(shellMutedText)
				})
				feedbackLine(message, errText)
			}, func() {
				FormDialogFoot(func() {
					ui.PrimaryButton("保存").Disabled(func() bool { return busy.Get() }).OnClick(save)
					ui.Button("删除").Disabled(func() bool { return busy.Get() }).OnClick(func() {
						if strings.TrimSpace(id.Peek()) == "" {
							errText.Set("请先填写要删除的股票池 ID")
							return
						}
						pendingDelete = strings.TrimSpace(id.Peek())
						confirmDelete.Set(true)
					})
				})
			})
			ConfirmDialog(confirmDelete, "删除股票池", "将删除所填 ID 的股票池，删除后不可恢复。", func() {
				remove(pendingDelete)
			})
		})
	}
}
