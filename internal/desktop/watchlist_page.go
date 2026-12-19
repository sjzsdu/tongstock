package desktop

import (
	"context"
	"fmt"
	"slices"
	"strings"

	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/sjzsdu/tongstock/internal/desktop/shell"
	"github.com/sjzsdu/tongstock/pkg/watchlist"
)

// WatchlistFormService is what the writable watchlist page calls.
type WatchlistFormService interface {
	ListPageService
	AddWatchlist(code, name, group, note string) (watchlist.WatchlistStock, error)
	RemoveWatchlist(code string) error
	UpdateWatchlistNote(code, note string) error
	UpdateWatchlistGroup(code, group string) error
}

// WatchlistPage is 自选股 with its write paths: add, remove, note and group.
// The user filters the list by its groups and by the name or the code of a
// stock, chooses the rows to remove, and edits the note and the group of a
// row where it stands.
func WatchlistPage(svc WatchlistFormService) shell.Page {
	return func(string) {
		revision := ui.NewSignal(0)
		data := ui.NewAsync(func() int { return revision.Get() }, func(ctx context.Context, _ int) (PageData, error) {
			return svc.Page(ctx, PageWatchlist)
		})
		group := ui.NewSignal("")
		query := ui.NewSignal("")
		chosen := ui.NewSet[string]()
		editing := ui.NewSignal("")
		editNote := ui.NewSignal("")
		editGroup := ui.NewSignal("")
		addOpen := ui.NewSignal(false)
		confirmOpen := ui.NewSignal(false)
		code := ui.NewSignal("")
		name := ui.NewSignal("")
		newGroup := ui.NewSignal("default")
		newNote := ui.NewSignal("")
		meta := ui.NewSignal("")
		busy := ui.NewSignal(false)
		refresh := func() { revision.Update(func(n int) int { return n + 1 }) }

		toast := func(text string, isErr bool) { Toast(ui.Current(), text, isErr) }
		c := currentContext()
		// MyGo's signals belong to the window thread. The writes below
		// hold a file lock, so they run on a worker; everything the
		// worker has to say comes back to the window through Post.
		post := func(fn func()) {
			if c == nil {
				fn()
				return
			}
			c.Post(fn)
		}
		write := func(fn func() (string, bool, func())) {
			if busy.Peek() {
				return
			}
			busy.Set(true)
			go func() {
				message, isErr, done := fn()
				post(func() {
					busy.Set(false)
					if done != nil {
						done()
					}
					if message != "" {
						toast(message, isErr)
					}
					refresh()
				})
			}()
		}

		// rows are the rows the user sees: the group and the name or the
		// code leave out what they do not match.
		rows := func() []PageRow {
			g := group.Get()
			q := strings.TrimSpace(query.Get())
			out := make([]PageRow, 0, len(data.Get().Rows))
			for _, r := range data.Get().Rows {
				if g != "" && r.Cells["group"] != g {
					continue
				}
				if q != "" && !strings.Contains(r.Cells["code"], q) && !strings.Contains(r.Cells["name"], q) {
					continue
				}
				out = append(out, r)
			}
			return out
		}
		// groups are the groups of the watchlist, the chips of the filter.
		groups := func() []string {
			seen := map[string]bool{}
			out := make([]string, 0)
			for _, r := range data.Get().Rows {
				g := r.Cells["group"]
				if g == "" || seen[g] {
					continue
				}
				seen[g] = true
				out = append(out, g)
			}
			return out
		}
		// chosenCodes are the codes of every row the user chose. The
		// table keys a watchlist row by its code, so the set keeps the
		// rows the filter has hidden as well as the ones on screen.
		chosenCodes := func() []string {
			out := make([]string, 0, chosen.Len())
			for _, key := range chosen.PeekKeys() {
				if code := strings.TrimSpace(key); code != "" {
					out = append(out, code)
				}
			}
			slices.Sort(out)
			return out
		}

		add := func() {
			// Snapshot the form while still on the window thread: the
			// user may type again while the write holds the lock.
			codeValue, nameValue := code.Peek(), name.Peek()
			groupValue, noteValue := newGroup.Peek(), newNote.Peek()
			write(func() (string, bool, func()) {
				stock, err := svc.AddWatchlist(codeValue, nameValue, groupValue, noteValue)
				if err != nil {
					return "添加失败：" + err.Error(), true, nil
				}
				return fmt.Sprintf("已添加 %s %s（分组 %s）", stock.Code, stock.Name, groupValue), false, func() {
					code.Set("")
					name.Set("")
					newNote.Set("")
					// The form folds away again, so that the list has
					// the room it needs.
					addOpen.Set(false)
				}
			})
		}
		removeChosen := func() {
			codes := chosenCodes()
			if len(codes) == 0 {
				return
			}
			write(func() (string, bool, func()) {
				failed := make([]string, 0)
				for _, c := range codes {
					if err := svc.RemoveWatchlist(c); err != nil {
						failed = append(failed, c)
					}
				}
				resetSelection := func() {
					chosen.Clear()
					editing.Set("")
				}
				if len(failed) > 0 {
					return "移除失败：" + strings.Join(failed, "、"), true, resetSelection
				}
				return fmt.Sprintf("已移除 %d 只自选股", len(codes)), false, resetSelection
			})
		}
		startEdit := func() {
			codes := chosenCodes()
			if len(codes) != 1 {
				return
			}
			for _, r := range data.Get().Rows {
				if r.Cells["code"] == codes[0] {
					editing.Set(codes[0])
					editNote.Set(r.Cells["note"])
					editGroup.Set(r.Cells["group"])
					return
				}
			}
		}
		saveEdit := func() {
			target, note, group := editing.Peek(), editNote.Peek(), editGroup.Peek()
			if target == "" {
				return
			}
			write(func() (string, bool, func()) {
				if err := svc.UpdateWatchlistNote(target, note); err != nil {
					return "备注保存失败：" + err.Error(), true, nil
				}
				if err := svc.UpdateWatchlistGroup(target, group); err != nil {
					return "分组保存失败：" + err.Error(), true, nil
				}
				return "已更新 " + target, false, func() { editing.Set("") }
			})
		}

		ui.Column().Style(shellPageStyle).Children(func() {
			PageHeader("自选股", func() string { return meta.Get() }, func() {
				ui.Button("刷新").Disabled(func() bool { return busy.Get() }).OnClick(refresh)
				ui.Button(func() string {
					if addOpen.Get() {
						return "收起添加"
					}
					return "添加自选股"
				}).OnClick(func() { addOpen.Set(!addOpen.Get()) })
			})
			OfflineBanner(svc)
			ui.Errored(func(err error, reset func()) {
				ErrorState(err, reset)
			}, func() {
				ui.Watch(func() string { return listMetaText(data) }, func(v, _ string) { meta.Set(v) })
				ui.Loading(func() {
					LoadingRows(3)
				}, func() {
					// The form of adding folds away, so that the list has
					// the room it needs.
					ui.Show(func() bool { return addOpen.Get() }, func() {
						SectionCard("添加自选股", "代码支持 600519 / sh600519 / 600519.SH；名称留空时从本地证券主数据补全。", func() {
							ui.Row().Style(style.Of(style.Width(style.Fill), style.Gap(8), style.Wrap(true), style.Align(style.Center))).Children(func() {
								ui.TextInput(code).Placeholder("600519").Label("代码")
								ui.TextInput(name).Placeholder("名称（可空）").Label("名称")
								ui.TextInput(newGroup).Placeholder("default").Label("分组")
								ui.TextInput(newNote).Placeholder("备注").Label("备注")
							})
							ui.PrimaryButton("添加").Disabled(func() bool { return busy.Get() }).OnClick(add)
						})
					})
					SectionCard("筛选与操作", "点一行选中它，按住 Cmd 可多选；选中一行后可编辑它的备注与分组。", func() {
						ui.Row().Style(style.Of(style.Width(style.Fill), style.Gap(8), style.Wrap(true))).Children(func() {
							ui.For(func() []string { return append([]string{""}, groups()...) },
								func(g string) string { return g },
								func(g string) {
									label := g
									if label == "" {
										label = "全部"
									}
									ui.Button(label).Style(style.Of(
										style.Background(func() style.Color {
											if group.Get() == g {
												return shell.Primary
											}
											return style.Transparent
										}),
									)).OnClick(func() { group.Set(g) })
								})
						})
						ui.Row().Style(style.Of(style.Width(style.Fill), style.Gap(8), style.Align(style.Center))).Children(func() {
							ui.TextInput(query).Placeholder("名称或代码").Label("搜索")
							ui.Button(func() string { return fmt.Sprintf("移除选中 (%d)", chosen.Len()) }).
								Disabled(func() bool { return busy.Get() || chosen.Len() == 0 }).
								OnClick(func() { confirmOpen.Set(true) })
							ui.Button("编辑选中行").
								Disabled(func() bool { return busy.Get() || chosen.Len() != 1 }).
								OnClick(startEdit)
						})
					})
					deskTableOf(data, DeskTableOptions{
						PageID: PageWatchlist,
						Rows:   rows,
						Chosen: chosen,
						// The selection is keyed by code: a row chosen
						// before the filter hides it still belongs to
						// the removal.
						RowKey:     func(r PageRow) string { return r.Cells["code"] },
						Cell:       watchlistCell(editing, editNote, editGroup, saveEdit, func() bool { return busy.Get() }),
						EmptyTitle: "没有自选股",
						EmptyHint:  func() string { return data.Get().Note },
					})
					ui.Show(func() bool { return len(data.Get().Rows) > 0 && data.Get().Note != "" }, func() {
						ui.Text(func() string { return data.Get().Note }).Style(shellMutedText)
					})
				})
			})
			ConfirmDialog(confirmOpen, "移除选中的自选股", "选中的股票将从自选股中移除，此操作不可撤销。", removeChosen)
		})
	}
}

// watchlistCell is the content of a cell of the 自选股 table: the note and
// the group of the row being edited are inputs the user writes in, and
// the row is edited where it stands. The cell follows the row that is being
// edited, so that the inputs appear as soon as the user starts editing.
func watchlistCell(editing *ui.Signal[string], note, group *ui.Signal[string], save func(), disabled func() bool) func(PageRow, PageColumn) {
	return func(row PageRow, col PageColumn) {
		editingRow := func() bool {
			target := editing.Get()
			return target != "" && target == row.Cells["code"]
		}
		ui.Show(editingRow, func() {
			switch col.Key {
			case "note":
				ui.Row().Style(style.Of(style.Gap(4), style.Align(style.Center))).Children(func() {
					ui.TextInput(note).Placeholder("编辑备注").Label("编辑备注")
					ui.Button("保存").Disabled(disabled).OnClick(save)
				})
			case "group":
				ui.TextInput(group).Placeholder("编辑分组").Label("编辑分组")
			default:
				deskCell(deskRow{row: row}, col, "", nil)
			}
		}, func() {
			deskCell(deskRow{row: row}, col, "", nil)
		})
	}
}
