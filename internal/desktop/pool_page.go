package desktop

import (
	"context"
	"fmt"
	"slices"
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

// poolFormHint is what the pool dialog says its fields take.
const poolFormHint = "填写名称与筛选条件；点「添加条件」逐条配置，保存后立即生效。"

// PoolPage is 股票池 with its write paths: create, edit and delete. A click
// on a row edits that pool, 新建股票池 opens an empty form, and both writes
// take their input on the window thread and write in the background, so the
// window never waits on the write lock; delete asks first.
func PoolPage(svc PoolFormService) shell.Page {
	return func(string) {
		revision := ui.NewSignal(0)
		data := ui.NewAsync(func() int { return revision.Get() }, func(ctx context.Context, _ int) (PageData, error) {
			return svc.Page(ctx, PageBlocks)
		})
		id := ui.NewSignal("")
		name := ui.NewSignal("")
		desc := ui.NewSignal("")
		// rows are the conditions of the form: a slice, so no plain signal
		// compares it.
		rows := ui.NewSignalFunc([]*poolFilterRow(nil), func(a, b []*poolFilterRow) bool {
			return slices.Equal(a, b)
		})
		message := ui.NewSignal("")
		errText := ui.NewSignal("")
		progress := ui.NewSignal("")
		busy := ui.NewSignal(false)
		formOpen := ui.NewSignal(false)
		confirmDelete := ui.NewSignal(false)
		// pendingDelete is the ID the open confirmation names, taken on the
		// window thread when the user asks to delete.
		pendingDelete := ""
		// seq numbers the condition rows, so a row keeps its key and its
		// labels while its neighbours come and go.
		seq := 0
		nextSeq := func() int {
			seq++
			return seq
		}
		refresh := func() { revision.Update(func(n int) int { return n + 1 }) }

		// openNew opens the dialog for a new pool: empty fields and no
		// conditions.
		openNew := func() {
			id.Set("")
			name.Set("")
			desc.Set("")
			rows.Set(nil)
			errText.Set("")
			message.Set("")
			formOpen.Set(true)
		}
		// openEdit opens the dialog with the pool the row names already in
		// it: the user changes what they want and saves.
		openEdit := func(row PageRow) {
			id.Set(row.Cells["id"])
			name.Set(row.Cells["name"])
			desc.Set(row.Cells["desc"])
			rows.Set(poolFilterRowsFromJSON(row.Cells["filtersJSON"], nextSeq))
			errText.Set("")
			message.Set("")
			formOpen.Set(true)
		}
		addRow := func() {
			row := newPoolFilterRow(nextSeq())
			rows.Update(func(list []*poolFilterRow) []*poolFilterRow {
				out := make([]*poolFilterRow, 0, len(list)+1)
				out = append(out, list...)
				return append(out, row)
			})
		}
		removeRow := func(target int) {
			rows.Update(func(list []*poolFilterRow) []*poolFilterRow {
				out := make([]*poolFilterRow, 0, len(list))
				for _, r := range list {
					if r.seq != target {
						out = append(out, r)
					}
				}
				return out
			})
		}

		save := func() {
			// Snapshot the form before leaving the window thread.
			in := PoolInput{
				ID:          strings.TrimSpace(id.Peek()),
				Name:        strings.TrimSpace(name.Peek()),
				Description: strings.TrimSpace(desc.Peek()),
			}
			if in.Name == "" {
				errText.Set("请填写股票池名称")
				return
			}
			filtersRaw, err := poolFiltersFromRows(rows.Peek())
			if err != nil {
				errText.Set(err.Error())
				return
			}
			in.Filters = filtersRaw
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
					formOpen.Set(false)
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
						formOpen.Set(false)
					}
					refresh()
				})
			}()
		}

		ui.Column().Style(style.Of(shellPageStyle, style.Grow(1), style.MinHeight(0))).Children(func() {
			PageHeader("股票池", nil, func() {
				ui.Button("刷新").Disabled(func() bool { return busy.Get() }).OnClick(refresh)
				ui.PrimaryButton("新建股票池").
					Disabled(func() bool { return busy.Get() }).
					OnClick(openNew)
			})
			ui.ScrollView().Style(style.Of(style.Width(style.Fill), style.Grow(1), style.MinHeight(0))).Children(func() {
				ui.Column().Style(style.Of(style.Width(style.Fill), style.Gap(16))).Children(func() {
					OfflineBanner(svc)
					ui.Show(func() bool { return message.Get() != "" }, func() {
						ui.Text(func() string { return message.Get() }).Style(shellMutedText)
					})
					ui.Errored(func(err error, reset func()) {
						ErrorState(err, reset)
					}, func() {
						ui.Loading(func() {
							LoadingRows(3)
						}, func() {
							listMetaRow(data)
							listEmptyNote(data)
							ui.Show(func() bool { return len(data.Get().Rows) > 0 }, func() {
								ui.Text("点击某一行可编辑该股票池。").Style(shellMutedText)
							})
							ui.Column().Style(style.Of(style.Width(style.Fill), style.MinHeight(320))).Children(func() {
								deskTableOf(data, DeskTableOptions{
									PageID: PageBlocks,
									// A row opens its pool for editing: the
									// ID column is the key the row carries.
									DrillKey:   "id",
									Rows:       func() []PageRow { return data.Get().Rows },
									OnActivate: openEdit,
									EmptyTitle: "没有数据",
									EmptyHint:  func() string { return data.Get().Note },
								})
							})
						})
					})
				})
			})
			// Adding and editing a pool happen in a dialog over the list,
			// so the table keeps the room it has. The panel is wider than
			// a one-field form: a condition row carries several controls.
			formDialog(formOpen, "新建 / 编辑股票池", poolFormHint, 720, func() {
				ui.Show(func() bool { return id.Get() != "" }, func() {
					ui.Text(func() string { return "正在编辑股票池 " + id.Get() }).Style(shellMutedText)
				})
				ui.Row().Style(style.Of(style.Width(style.Fill), style.Gap(shell.Space12))).Children(func() {
					poolFormField("名称", "股票池名称", "核心持仓", name)
					poolFormField("描述", "股票池描述", "说明（可留空）", desc)
				})
				poolConditionEditor(rows, addRow, removeRow)
				ui.Show(func() bool { return progress.Get() != "" }, func() {
					ui.Text(func() string { return progress.Get() }).Style(shellMutedText)
				})
				ui.Show(func() bool { return errText.Get() != "" }, func() {
					ui.Text(func() string { return errText.Get() }).Style(shellErrorText)
				})
			}, func() {
				FormDialogFoot(func() {
					ui.Show(func() bool { return id.Get() != "" }, func() {
						ui.Button("删除股票池").Disabled(func() bool { return busy.Get() }).OnClick(func() {
							target := strings.TrimSpace(id.Peek())
							if target == "" {
								errText.Set("请先选择要删除的股票池")
								return
							}
							pendingDelete = target
							confirmDelete.Set(true)
						})
					})
					ui.Button("取消").Disabled(func() bool { return busy.Get() }).OnClick(func() {
						errText.Set("")
						formOpen.Set(false)
					})
					ui.PrimaryButton("保存").Disabled(func() bool { return busy.Get() }).OnClick(save)
				})
			})
			ConfirmDialog(confirmDelete, "删除股票池", func() string {
				if pendingDelete == "" {
					return "将删除该股票池，删除后不可恢复。"
				}
				return fmt.Sprintf("将删除股票池 %s，删除后不可恢复。", pendingDelete)
			}(), func() {
				remove(pendingDelete)
			})
		})
	}
}
