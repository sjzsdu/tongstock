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

// The words the page keeps out of its cards. watchlistSelectHint says how
// the table is used and shows on the help mark beside the title of the
// filter card; watchlistAddHint says what the fields of the add dialog
// take, and lives in that dialog.
const (
	watchlistSelectHint = "点一行选中它，按住 Cmd 可多选；恰好选中 1 只时可编辑它的备注与分组。"
	watchlistAddHint    = "代码支持 600519 / sh600519 / 600519.SH；名称留空时从本地证券主数据补全。"
)

// WatchlistPage is 自选股 with its write paths: add, remove, note and group.
// The user filters the list by its groups and by the name or the code of a
// stock, chooses the rows to remove, and edits the note and the group of a
// row in the editor under the filter card. Adding a stock happens in a
// dialog over the page, so the list keeps the room it has.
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
		// selectionText is the line beside the help mark: what the choice
		// holds, and — only when the filter hides some of it — how much of
		// it the filter hides.
		selectionText := func() string {
			total, hidden := selectedCounts()
			switch {
			case total == 0:
				return "未选中行"
			case hidden > 0:
				return fmt.Sprintf("已选中 %d 只（其中 %d 只被当前筛选隐藏）", total, hidden)
			default:
				return fmt.Sprintf("已选中 %d 只", total)
			}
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
					// The dialog closes again, so that the list the
					// add refreshed is what the user reads.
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

		// filterCard is the card of the filter and the actions: the chips
		// of the groups, the search, and what the chosen rows open. The
		// words that only explain how the table is used are behind the
		// help mark, so the card carries controls and nothing else.
		filterCard := func() {
			ui.Column().Style(shellCardStyle).Children(func() {
				ui.Row().Style(style.Of(
					style.Width(style.Fill),
					style.Gap(shell.Space8),
					style.Align(style.Center),
				)).Children(func() {
					ui.Text("筛选与操作").Style(shellSectionTitle)
					helpMark(watchlistSelectHint)
					ui.Spacer()
					ui.Text(selectionText).Style(shellMutedText)
				})
				ui.Row().Style(style.Of(
					style.Width(style.Fill),
					style.Gap(shell.Space8),
					style.Wrap(true),
					style.Align(style.Center),
				)).Children(func() {
					ui.For(func() []string { return append([]string{""}, groups()...) },
						func(g string) string { return g },
						func(g string) { groupChip(group, g) },
					)
				})
				ui.Row().Style(style.Of(
					style.Width(style.Fill),
					style.Gap(shell.Space8),
					style.Align(style.Center),
				)).Children(func() {
					ui.TextInput(query).Placeholder("名称或代码").Label("搜索").Style(style.Width(240))
					ui.Spacer()
					ui.Button("清除选择").
						Disabled(func() bool { return busy.Get() || chosen.Len() == 0 }).
						OnClick(clearSelection)
					ui.Button(func() string { return fmt.Sprintf("移除选中 (%d)", chosen.Len()) }).
						Disabled(func() bool { return busy.Get() || chosen.Len() == 0 }).
						OnClick(func() { confirmOpen.Set(true) })
				})
			})
		}
		// editCard is what one chosen row opens: the note and the group
		// of that row, and the two ways to leave them alone.
		editCard := func() {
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
		}

		ui.Column().Style(style.Of(shellPageStyle, style.Grow(1), style.MinHeight(0))).Children(func() {
			PageHeader("自选股", func() string { return meta.Get() }, func() {
				ui.Button("刷新").Disabled(func() bool { return busy.Get() }).OnClick(refresh)
				ui.PrimaryButton("添加自选股").
					Disabled(func() bool { return busy.Get() }).
					OnClick(func() { addOpen.Set(true) })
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
							filterCard()
							ui.Show(func() bool { return chosen.Len() == 1 }, editCard)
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
			watchlistAddDialog(addOpen, busy, code, name, newGroup, newNote, add)
			ui.Dialog(confirmOpen, func(panel ui.Element) {
				ui.Text("移除选中的自选股").Style(style.Of(
					style.FontSize(shell.FontSizeSection),
					style.FontWeight(style.Bold),
					style.TextColor(shell.Text),
				))
				ui.Text(func() string {
					total, hidden := selectedCounts()
					if hidden > 0 {
						return fmt.Sprintf("已选中 %d 只，其中 %d 只被当前筛选隐藏。选中的股票将从自选股中移除，此操作不可撤销。", total, hidden)
					}
					return fmt.Sprintf("已选中 %d 只。选中的股票将从自选股中移除，此操作不可撤销。", total)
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

// helpMark is the small "?" beside the title of a section. The words that
// only explain the section show when the pointer rests on it, so the card
// keeps its title and its controls alone.
func helpMark(hint string) {
	mark := ui.Text("?").Style(style.Of(
		style.FontSize(shell.FontSizeMuted),
		style.FontWeight(style.Bold),
		style.TextColor(shell.TextMuted),
		style.Background(shell.Surface),
		style.BorderWidth(1),
		style.BorderColor(shell.Border),
		style.Radius(999),
		style.Padding(1, 7),
	))
	mark.Tooltip(hint).TooltipPlacement(ui.Placement{
		Side: ui.SideBottom, Align: style.Start, Offset: 6,
	})
}

// groupChip is one chip of the group filter: the group the filter holds
// is lit in the accent, the others stay quiet on the surface. The lit
// chip and the quiet one are two chips rather than one with a state
// inside its style: the attributes of a hover must be constants, so the
// colour a chip rests on belongs to the chip that has it.
func groupChip(group *ui.Signal[string], g string) {
	label := g
	if label == "" {
		label = "全部"
	}
	click := func() { group.Set(g) }
	ui.Show(func() bool { return group.Get() == g }, func() {
		ui.Button(label).Style(style.Of(
			style.Padding(4, 12),
			style.Radius(12),
			style.FontSize(shell.FontSizeBody),
			style.Background(shell.Primary),
			// The accent itself, a shade deeper, so the pointer
			// still shows that the chip is there.
			style.Hover(style.Background(style.Hex("#0958d9"))),
			style.TextColor(style.Hex("#ffffff")),
		)).OnClick(click)
	})
	ui.Show(func() bool { return group.Get() != g }, func() {
		ui.Button(label).Style(style.Of(
			style.Padding(4, 12),
			style.Radius(12),
			style.FontSize(shell.FontSizeBody),
			style.Background(shell.Surface),
			style.Hover(style.Background(shell.Border)),
			style.TextColor(shell.TextMuted),
		)).OnClick(click)
	})
}

// watchlistAddDialog is the dialog 自选股 adds a stock with: the four
// fields a stock takes, the words that say what they accept, and the two
// ways out of it. It closes when the write lands, so the list the add
// refreshed is what the user reads.
func watchlistAddDialog(open, busy *ui.Signal[bool], code, name, group, note *ui.Signal[string], submit func()) {
	ui.Dialog(open, func(panel ui.Element) {
		panel.Style(style.Of(
			style.Width(560),
			style.MaxWidth(style.Fill),
			style.Background(shell.Surface),
			style.BorderColor(shell.Border),
			style.BorderWidth(1),
			style.Radius(shell.Radius12),
			style.Padding(shell.Space20),
			style.Gap(shell.Space16),
		))
		ui.Column().Style(style.Of(style.Width(style.Fill), style.Gap(shell.Space16))).Children(func() {
			ui.Column().Style(style.Of(style.Width(style.Fill), style.Gap(shell.Space4))).Children(func() {
				ui.Text("添加自选股").Style(shellSectionTitle)
				ui.Text(watchlistAddHint).Style(shellMutedText)
			})
			ui.Row().Style(style.Of(style.Width(style.Fill), style.Gap(shell.Space12))).Children(func() {
				watchlistField("代码", "股票代码", "600519 / sh600519", code, submit)
				watchlistField("名称", "名称输入", "名称（可空）", name, nil)
			})
			ui.Row().Style(style.Of(style.Width(style.Fill), style.Gap(shell.Space12))).Children(func() {
				watchlistField("分组", "分组输入", "default", group, nil)
				watchlistField("备注", "备注输入", "长线观察（可空）", note, submit)
			})
		})
		ui.Row().Style(style.Of(
			style.Width(style.Fill),
			style.Gap(shell.Space8),
			style.Justify(style.End),
		)).Children(func() {
			ui.Button("取消").Disabled(func() bool { return busy.Get() }).OnClick(func() {
				// A cancelled add leaves nothing behind, so the
				// dialog opens clean the next time.
				code.Set("")
				name.Set("")
				note.Set("")
				open.Set(false)
			})
			ui.PrimaryButton("添加").Disabled(func() bool { return busy.Get() }).OnClick(submit)
		})
	})
}

// watchlistField is one field of the add dialog: the name of the field
// over the input that takes it. The input carries a name of its own for
// assistive technology, which is what reaches the keyboard and the tests:
// the name shown above the field and the name of the field are then one
// focus stop each, instead of two ways to say "代码".
func watchlistField(name, fieldName, placeholder string, value *ui.Signal[string], submit func()) {
	ui.Column().Style(style.Of(style.Width(style.Fill), style.Gap(shell.Space4))).Children(func() {
		ui.Text(name).Style(shellMutedText)
		input := ui.TextInput(value).Placeholder(placeholder)
		if submit != nil {
			input = input.OnSubmit(submit)
		}
		input.Style(style.Width(style.Fill)).Label(fieldName)
	})
}
