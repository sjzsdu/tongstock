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
// row in the editor under the filter card.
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
			out := make([]string, 0, chosen.PeekLen())
			for _, key := range chosen.PeekKeys() {
				if code := strings.TrimSpace(key); code != "" {
					out = append(out, code)
				}
			}
			slices.Sort(out)
			return out
		}
		// selectedCounts is how many rows the user chose and how many of
		// them the current group and search filter hide.
		selectedCounts := func() (total, hidden int) {
			total = chosen.Len()
			if total == 0 {
				return 0, 0
			}
			visible := make(map[string]bool, len(data.Get().Rows))
			for _, r := range rows() {
				visible[r.Cells["code"]] = true
			}
			for _, key := range chosen.PeekKeys() {
				if !visible[strings.TrimSpace(key)] {
					hidden++
				}
			}
			return total, hidden
		}
		selectionText := func() string {
			total, hidden := selectedCounts()
			return fmt.Sprintf("已选中 %d 只（其中 %d 只被当前筛选隐藏）", total, hidden)
		}
		clearSelection := func() {
			chosen.Clear()
			editing.Set("")
			editNote.Set("")
			editGroup.Set("")
		}
		// loadEdit fills the editor from the row the selection names.
		loadEdit := func(code string) {
			editing.Set(code)
			if code == "" {
				editNote.Set("")
				editGroup.Set("")
				return
			}
			for _, r := range data.Get().Rows {
				if r.Cells["code"] == code {
					editNote.Set(r.Cells["note"])
					editGroup.Set(r.Cells["group"])
					return
				}
			}
			editNote.Set("")
			editGroup.Set("")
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
				if len(failed) > 0 {
					return "移除失败：" + strings.Join(failed, "、"), true, clearSelection
				}
				return fmt.Sprintf("已移除 %d 只自选股", len(codes)), false, clearSelection
			})
		}
		saveEdit := func() {
			// Snapshot the editor while still on the window thread.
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
				return "已更新 " + target, false, nil
			})
		}

		ui.Column().Style(style.Of(shellPageStyle, style.Grow(1), style.MinHeight(0))).Children(func() {
			PageHeader("自选股", func() string { return meta.Get() }, func() {
				ui.Button("刷新").Disabled(func() bool { return busy.Get() }).OnClick(refresh)
				ui.Button(func() string {
					if addOpen.Get() {
						return "收起添加"
					}
					return "添加自选股"
				}).OnClick(func() { addOpen.Set(!addOpen.Get()) })
			})
			ui.ScrollView().Style(style.Of(style.Width(style.Fill), style.Grow(1), style.MinHeight(0))).Children(func() {
				ui.Column().Style(style.Of(style.Width(style.Fill), style.Gap(16))).Children(func() {
					OfflineBanner(svc)
					ui.Errored(func(err error, reset func()) {
						ErrorState(err, reset)
					}, func() {
						ui.Watch(func() string { return listMetaText(data) }, func(v, _ string) { meta.Set(v) })
						// The editor follows the one row the user chose.
						ui.Watch(func() string {
							keys := chosen.Keys()
							if len(keys) != 1 {
								return ""
							}
							return strings.TrimSpace(keys[0])
						}, func(selected, _ string) { loadEdit(selected) })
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
							SectionCard("筛选与操作", "点一行选中它，按住 Cmd 可多选；恰好选中 1 只时可在下方编辑备注与分组。", func() {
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
								ui.Row().Style(style.Of(style.Width(style.Fill), style.Gap(8), style.Wrap(true), style.Align(style.Center))).Children(func() {
									ui.TextInput(query).Placeholder("名称或代码").Label("搜索")
									ui.Button(func() string { return fmt.Sprintf("移除选中 (%d)", chosen.Len()) }).
										Disabled(func() bool { return busy.Get() || chosen.Len() == 0 }).
										OnClick(func() { confirmOpen.Set(true) })
									ui.Button("清除选择").
										Disabled(func() bool { return busy.Get() || chosen.Len() == 0 }).
										OnClick(clearSelection)
									ui.Text(selectionText).Style(shellMutedText)
								})
							})
							ui.Show(func() bool { return chosen.Len() == 1 }, func() {
								SectionCard("编辑选中行", "保存后写入本地自选股。", func() {
									ui.Row().Style(style.Of(style.Width(style.Fill), style.Gap(8), style.Wrap(true), style.Align(style.Center))).Children(func() {
										ui.TextInput(editNote).Placeholder("备注").Label("编辑备注")
										ui.TextInput(editGroup).Placeholder("分组").Label("编辑分组")
									})
									ui.Row().Style(style.Of(style.Width(style.Fill), style.Gap(8), style.Align(style.Center))).Children(func() {
										ui.PrimaryButton("保存").Disabled(func() bool { return busy.Get() }).OnClick(saveEdit)
										ui.Button("取消").Disabled(func() bool { return busy.Get() }).OnClick(clearSelection)
									})
								})
							})
							ui.Column().Style(style.Of(style.Width(style.Fill), style.MinHeight(320))).Children(func() {
								deskTableOf(data, DeskTableOptions{
									PageID: PageWatchlist,
									Rows:   rows,
									Chosen: chosen,
									// The selection is keyed by code: a row chosen
									// before the filter hides it still belongs to
									// the removal.
									RowKey:     func(r PageRow) string { return r.Cells["code"] },
									EmptyTitle: "没有自选股",
									EmptyHint:  func() string { return data.Get().Note },
								})
							})
							ui.Show(func() bool { return len(data.Get().Rows) > 0 && data.Get().Note != "" }, func() {
								ui.Text(func() string { return data.Get().Note }).Style(shellMutedText)
							})
						})
					})
				})
			})
			ui.Dialog(confirmOpen, func(panel ui.Element) {
				ui.Text("移除选中的自选股").Style(style.Of(
					style.FontSize(shell.FontSizeSection),
					style.FontWeight(style.Bold),
					style.TextColor(shell.Text),
				))
				ui.Text(func() string {
					total, hidden := selectedCounts()
					return fmt.Sprintf("已选中 %d 只（其中 %d 只被当前筛选隐藏）。选中的股票将从自选股中移除，此操作不可撤销。", total, hidden)
				}).Style(style.Of(
					style.FontSize(shell.FontSizeBody),
					style.TextColor(shell.TextMuted),
				))
				ui.Row().Style(style.Of(style.Gap(shell.Space8), style.Justify(style.End))).Children(func() {
					ui.Button("取消").OnClick(func() { confirmOpen.Set(false) })
					ui.Button("确认").OnClick(func() {
						removeChosen()
						confirmOpen.Set(false)
					})
				})
			})
		})
	}
}
