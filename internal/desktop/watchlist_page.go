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
	AddWatchlistGroup(name string) error
	RenameWatchlistGroup(oldName, newName string) error
	DeleteWatchlistGroup(name string) (int, error)
}

// The words the page keeps out of its cards. watchlistSelectHint says how
// the table is used and shows on the help mark beside the title of the
// filter card; watchlistGroupHint says how the groups are read and edited
// in the group dialog; watchlistAddHint and watchlistEditHint say what the
// fields of the add and the edit dialog take, and live in those dialogs.
const (
	watchlistSelectHint = "点代码或名称打开个股详情；表格视图点其他列选中行，按住 Cmd 可多选，卡片视图点「选中」多选；每行或每张卡片末尾可直接编辑或删除。"
	watchlistGroupHint  = "点一个分组，表格就只看它；重命名会改掉组内自选股的分组，删除把它们移入 default。"
	watchlistAddHint    = "代码可填 600519 / sh600519 / 600519.SH，也可直接填股票简称；名称从本地证券主数据补全。来源或备注可空，写下来方便回看为什么关注它。"
	watchlistEditHint   = "保存后写入本地自选股。"
)

// WatchlistPage is 自选股 with its write paths: add, remove, note and group.
func WatchlistPage(svc WatchlistFormService) shell.Page {
	return WatchlistPageWithNavigate(svc, nil)
}

// WatchlistPageWithNavigate is 自选股 with the way to open the detail page
// of one stock. The groups live in a dialog over the list, so the table
// keeps the room it has; each row carries its own edit and delete buttons,
// and a click on its code or name opens the stock's detail page.
func WatchlistPageWithNavigate(svc WatchlistFormService, navigate func(string)) shell.Page {
	return func(string) {
		revision := ui.NewSignal(0)
		data := ui.NewAsync(func() int { return revision.Get() }, func(ctx context.Context, _ int) (PageData, error) {
			return svc.Page(ctx, PageWatchlist)
		})
		group := ui.NewSignal("")
		query := ui.NewSignal("")
		view := ui.NewSignal(0) // 0 = 表格, 1 = 卡片
		chosen := ui.NewSet[string]()
		editing := ui.NewSignal("")
		editNote := ui.NewSignal("")
		editGroup := ui.NewSignal("")
		addOpen := ui.NewSignal(false)
		editOpen := ui.NewSignal(false)
		confirmOpen := ui.NewSignal(false)
		code := ui.NewSignal("")
		newGroup := ui.NewSignal("default")
		newNote := ui.NewSignal("")
		newGroupName := ui.NewSignal("")
		renaming := ui.NewSignal("")
		renameTo := ui.NewSignal("")
		groupConfirmOpen := ui.NewSignal(false)
		groupOpen := ui.NewSignal(false)
		deleting := ui.NewSignal("")
		rowDeleting := ui.NewSignal("")
		rowConfirmOpen := ui.NewSignal(false)
		busy := ui.NewSignal(false)
		refresh := func() { revision.Update(func(n int) int { return n + 1 }) }
		// quoteNote is the line under the title: when the market gave the
		// figures of the rows, and why they are old when they are.
		quoteNote := ui.NewSignal("")
		// The AI reading of the list: the page asks about the stocks the
		// user follows. Without a model there is no button.
		interpreter, _ := svc.(AIInterpretService)
		reads := &aiReadStates{}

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
		// groups are the groups of the watchlist: the ones the read model
		// lists, which exist on their own and so hold an empty group too,
		// and the ones the rows still carry. The list the filter reads is
		// the list the dialogs choose from, so a group is written once.
		groups := func() []string {
			seen := map[string]bool{}
			out := make([]string, 0)
			add := func(g string) {
				g = strings.TrimSpace(g)
				if g == "" || seen[g] {
					return
				}
				seen[g] = true
				out = append(out, g)
			}
			for _, g := range data.Get().Groups {
				add(g)
			}
			for _, r := range data.Get().Rows {
				add(r.Cells["group"])
			}
			return out
		}
		// groupCount is how many stocks a group holds, of all the rows
		// and not of the ones the filter leaves on screen: the number
		// beside a group is what deleting it would move.
		groupCount := func(g string) int {
			count := 0
			for _, r := range data.Get().Rows {
				if r.Cells["group"] == g {
					count++
				}
			}
			return count
		}
		// groupChoices is the options of one group select: every group,
		// with the value the select holds added when the list does not
		// carry it yet, so a select never shows a value it cannot show
		// again.
		groupChoices := func(current *ui.Signal[string]) func() []string {
			return func() []string {
				list := groups()
				if value := strings.TrimSpace(current.Peek()); value != "" && !slices.Contains(list, value) {
					list = append(list, value)
				}
				return list
			}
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
			// user may type again while the write holds the lock. The
			// name is not a field: the master gives the stock its own.
			codeValue := strings.TrimSpace(code.Peek())
			groupValue, noteValue := newGroup.Peek(), newNote.Peek()
			if codeValue == "" {
				return
			}
			write(func() (string, bool, func()) {
				stock, err := svc.AddWatchlist(codeValue, "", groupValue, noteValue)
				if err != nil {
					return "添加失败：" + err.Error(), true, nil
				}
				return fmt.Sprintf("已添加 %s %s（分组 %s）", stock.Code, stock.Name, groupValue), false, func() {
					code.Set("")
					newNote.Set("")
					// The dialog closes again, so that the list the
					// add refreshed is what the user reads.
					addOpen.Set(false)
				}
			})
		}
		// addGroup registers a new group on the list: a group is built
		// here, then chosen in a dialog, never typed into one.
		addGroup := func() {
			name := strings.TrimSpace(newGroupName.Peek())
			if name == "" {
				return
			}
			write(func() (string, bool, func()) {
				if err := svc.AddWatchlistGroup(name); err != nil {
					return "新建分组失败：" + err.Error(), true, nil
				}
				return "已新建分组 " + name, false, func() { newGroupName.Set("") }
			})
		}
		// startRename opens the editor of one group row, holding the
		// name it has now.
		startRename := func(g string) {
			renameTo.Set(g)
			renaming.Set(g)
		}
		saveRename := func() {
			oldName := renaming.Peek()
			newName := strings.TrimSpace(renameTo.Peek())
			if oldName == "" || newName == "" || oldName == newName {
				renaming.Set("")
				return
			}
			write(func() (string, bool, func()) {
				if err := svc.RenameWatchlistGroup(oldName, newName); err != nil {
					return "重命名失败：" + err.Error(), true, nil
				}
				return "已重命名为 " + newName, false, func() {
					renaming.Set("")
					// The filter follows the group it named, so the
					// table keeps showing the rows it showed.
					if group.Peek() == oldName {
						group.Set(newName)
					}
				}
			})
		}
		// askDelete names the group the confirmation is about and shows
		// it: how many stocks go with the group decides the words.
		askDelete := func(g string) {
			deleting.Set(g)
			// The management dialog closes first, so only one dialog
			// asks for the confirmation.
			groupOpen.Set(false)
			groupConfirmOpen.Set(true)
		}
		deleteGroup := func() {
			target := deleting.Peek()
			if target == "" {
				return
			}
			write(func() (string, bool, func()) {
				moved, err := svc.DeleteWatchlistGroup(target)
				if err != nil {
					return "删除分组失败：" + err.Error(), true, nil
				}
				message := "已删除分组 " + target
				if moved > 0 {
					message = fmt.Sprintf("已删除分组 %s，%d 只自选股移入 default", target, moved)
				}
				return message, false, func() {
					if group.Peek() == target {
						group.Set("")
					}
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
		// deleteRow removes one stock from the button in its own row.
		// The confirmation names the code so that the removal is never
		// mistaken for the removal of a selection.
		askDeleteRow := func(code string) {
			rowDeleting.Set(code)
			rowConfirmOpen.Set(true)
		}
		deleteRow := func() {
			target := rowDeleting.Peek()
			if target == "" {
				return
			}
			write(func() (string, bool, func()) {
				if err := svc.RemoveWatchlist(target); err != nil {
					return "移除失败：" + err.Error(), true, nil
				}
				return "已移除 " + target, false, func() {
					chosen.Delete(target)
					rowDeleting.Set("")
				}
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
				return "已更新 " + target, false, func() {
					// The dialog closes again, so the row the
					// edit refreshed is what the user reads.
					editOpen.Set(false)
				}
			})
		}
		// openEditFor is what the edit button of one row calls: it needs
		// no selection, so the user edits the row they pointed at.
		openEditFor := func(code string) {
			if code == "" {
				return
			}
			loadEdit(code)
			editOpen.Set(true)
		}
		// filterGroupChoices are the options of the group filter: the
		// empty value stands for 全部, then the groups of the list.
		filterGroupChoices := func() []string {
			return append([]string{""}, groups()...)
		}
		filterGroupName := func(g string) string {
			if g == "" {
				return "全部"
			}
			return g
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
					style.Align(style.Center),
				)).Children(func() {
					ui.TextInput(query).Placeholder("名称或代码").Label("搜索").Style(style.Width(240))
					ui.SelectNamed(group, filterGroupChoices, filterGroupName).Label("分组筛选")
					ui.Spacer()
					ui.Button(func() string { return fmt.Sprintf("管理分组 (%d)", len(groups())) }).
						OnClick(func() { groupOpen.Set(true) })
					ui.Button("清除选择").
						Disabled(func() bool { return busy.Get() || chosen.Len() == 0 }).
						OnClick(clearSelection)
					ui.Button(func() string { return fmt.Sprintf("移除选中 (%d)", chosen.Len()) }).
						Disabled(func() bool { return busy.Get() || chosen.Len() == 0 }).
						OnClick(func() { confirmOpen.Set(true) })
				})
			})
		}
		// editDialog is where the note and the group of the one chosen
		// row are edited: a dialog over the list, opened from the
		// toolbar, so the table keeps the room it has. The group is
		// chosen from the list of groups, never typed.
		editDialog := func() {
			FormDialog(editOpen, "编辑选中行", watchlistEditHint, func() {
				ui.Row().Style(style.Of(style.Width(style.Fill), style.Gap(shell.Space12), style.Wrap(true), style.Align(style.Center))).Children(func() {
					ui.TextInput(editNote).Placeholder("备注").Label("编辑备注")
					watchlistGroupSelect(editGroup, "编辑分组", groupChoices(editGroup))
				})
			}, func() {
				FormDialogFoot(func() {
					ui.Button("取消").
						Disabled(func() bool { return busy.Get() }).
						OnClick(func() { editOpen.Set(false) })
					ui.PrimaryButton("保存").Disabled(func() bool { return busy.Get() }).OnClick(saveEdit)
				})
			})
		}

		// groupRowBody is what a line of the list holds: the name of the
		// group and how many stocks hold it, then the actions. The
		// fallback group is neither renamed nor deleted — every stock
		// without a group belongs to it — so it shows what it is.
		groupRowBody := func(g string, active bool) {
			nameStyle := shellMutedText
			countStyle := shellMutedText
			if active {
				nameStyle = style.Of(style.FontWeight(style.Bold), style.TextColor(style.Hex("#ffffff")))
				countStyle = style.Of(style.TextColor(style.Hex("#ffffff")))
			}
			ui.Row().Style(style.Of(style.Gap(shell.Space8), style.Align(style.Center))).Children(func() {
				ui.Text(g).Style(nameStyle)
				ui.Text(fmt.Sprintf("%d 只", groupCount(g))).Style(countStyle)
			})
			ui.Spacer()
			if g == "default" {
				ui.Text("默认分组").Style(countStyle)
				return
			}
			ui.Row().Style(style.Of(style.Gap(shell.Space4), style.Align(style.Center))).Children(func() {
				ui.Button("重命名").
					Label("重命名分组 " + g).
					Disabled(func() bool { return busy.Get() }).
					OnClick(func() { startRename(g) })
				ui.Button("删除").
					Label("删除分组 " + g).
					Disabled(func() bool { return busy.Get() }).
					OnClick(func() { askDelete(g) })
			})
		}
		// groupRow is one line of the list of groups: its name, how many
		// stocks hold it, and what the user can do with it. The line is
		// the filter — the one lit in the accent is the group the table
		// shows — and while a rename is open it is the editor instead.
		groupRow := func(g string) {
			ui.Show(func() bool { return renaming.Get() == g }, func() {
				ui.Row().Style(style.Of(
					style.Width(style.Fill),
					style.Gap(shell.Space8),
					style.Padding(6, 10),
					style.Radius(8),
					style.Background(shell.Surface),
					style.BorderWidth(1),
					style.BorderColor(shell.Border),
					style.Align(style.Center),
				)).Children(func() {
					ui.TextInput(renameTo).Placeholder("分组名称").Label("重命名分组").Style(style.Width(240))
					ui.Button("保存").
						Disabled(func() bool { return busy.Get() }).
						OnClick(saveRename)
					ui.Button("取消").Disabled(func() bool { return busy.Get() }).OnClick(func() {
						renaming.Set("")
						renameTo.Set("")
					})
				})
			})
			ui.Show(func() bool { return renaming.Get() != g }, func() {
				click := func() {
					group.Set(g)
					groupOpen.Set(false)
				}
				// The lit line and the quiet one are two lines rather
				// than one with a state inside its style: the attributes
				// of a hover must be constants, so the colour a line
				// rests on belongs to the line that has it.
				ui.Show(func() bool { return group.Get() == g }, func() {
					ui.Row().Style(style.Of(
						style.Width(style.Fill),
						style.Gap(shell.Space8),
						style.Padding(6, 10),
						style.Radius(8),
						style.Background(shell.Primary),
						style.Hover(style.Background(style.Hex("#0958d9"))),
						style.TextColor(style.Hex("#ffffff")),
						style.Justify(style.SpaceBetween),
						style.Align(style.Center),
					)).OnClick(click).Children(func() { groupRowBody(g, true) })
				})
				ui.Show(func() bool { return group.Get() != g }, func() {
					ui.Row().Style(style.Of(
						style.Width(style.Fill),
						style.Gap(shell.Space8),
						style.Padding(6, 10),
						style.Radius(8),
						style.Background(shell.Surface),
						style.Hover(style.Background(shell.Border)),
						style.Justify(style.SpaceBetween),
						style.Align(style.Center),
					)).OnClick(click).Children(func() { groupRowBody(g, false) })
				})
			})
		}
		// groupAllRow is the line that takes the filter off: the whole
		// watchlist at once, lit while no group is chosen.
		groupAllRow := func() {
			click := func() {
				group.Set("")
				groupOpen.Set(false)
			}
			body := func(active bool) {
				nameStyle := shellMutedText
				countStyle := shellMutedText
				if active {
					nameStyle = style.Of(style.FontWeight(style.Bold), style.TextColor(style.Hex("#ffffff")))
					countStyle = style.Of(style.TextColor(style.Hex("#ffffff")))
				}
				ui.Row().Style(style.Of(style.Gap(shell.Space8), style.Align(style.Center))).Children(func() {
					ui.Text("全部").Style(nameStyle)
					ui.Text(fmt.Sprintf("%d 只", len(data.Get().Rows))).Style(countStyle)
				})
			}
			// The lit line and the quiet one are two lines rather than
			// one with a state inside its style: the attributes of a
			// hover must be constants, so the colour a line rests on
			// belongs to the line that has it.
			ui.Show(func() bool { return group.Get() == "" }, func() {
				ui.Row().Style(style.Of(
					style.Width(style.Fill),
					style.Gap(shell.Space8),
					style.Padding(6, 10),
					style.Radius(8),
					style.Background(shell.Primary),
					style.Hover(style.Background(style.Hex("#0958d9"))),
					style.TextColor(style.Hex("#ffffff")),
					style.Justify(style.SpaceBetween),
					style.Align(style.Center),
				)).OnClick(click).Children(func() { body(true) })
			})
			ui.Show(func() bool { return group.Get() != "" }, func() {
				ui.Row().Style(style.Of(
					style.Width(style.Fill),
					style.Gap(shell.Space8),
					style.Padding(6, 10),
					style.Radius(8),
					style.Background(shell.Surface),
					style.Hover(style.Background(shell.Border)),
					style.Justify(style.SpaceBetween),
					style.Align(style.Center),
				)).OnClick(click).Children(func() { body(false) })
			})
		}
		// groupDialog is where the groups of the watchlist are managed:
		// a group is chosen to filter the table by, created, renamed and
		// deleted, all in a dialog over the list, so the table keeps the
		// room it has. Choosing a group closes the dialog again.
		groupDialog := func() {
			formDialog(groupOpen, "分组管理", watchlistGroupHint, 640, func() {
				ui.Column().Style(style.Of(style.Width(style.Fill), style.Gap(shell.Space8))).Children(func() {
					groupAllRow()
					ui.For(func() []string { return groups() },
						func(g string) string { return g },
						groupRow,
					)
				})
				ui.Row().Style(style.Of(
					style.Width(style.Fill),
					style.Gap(shell.Space8),
					style.Align(style.Center),
				)).Children(func() {
					ui.TextInput(newGroupName).Placeholder("分组名称").OnSubmit(addGroup).Label("新建分组").Style(style.Width(240))
					ui.Button("新建").
						Disabled(func() bool { return busy.Get() || strings.TrimSpace(newGroupName.Get()) == "" }).
						OnClick(addGroup)
					ui.Spacer()
					ui.Text(func() string { return fmt.Sprintf("%d 个分组", len(groups())) }).Style(shellMutedText)
				})
			}, func() {
				FormDialogFoot(func() {
					ui.Button("完成").OnClick(func() { groupOpen.Set(false) })
				})
			})
		}

		ui.Column().Style(style.Of(shellPageStyle, style.Grow(1), style.MinHeight(0))).Children(func() {
			followData(refresh)
			// The figures are the market's while the page is open: one ask as
			// it opens, then one per tick. A store without a quote source — a
			// test's fake, an offline kernel — simply renders what it has.
			if live, ok := svc.(QuoteRefreshService); ok {
				startLiveQuotes(live, quoteNote, refresh)
			}
			PageHeader("自选股", func() string { return quoteNote.Get() }, func() {
				ui.Segmented(view, "表格", "卡片").Label("视图切换")
			}, func() {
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
						ui.Loading(func() {
							LoadingRows(3)
						}, func() {
							filterCard()
							aiInterpretButton(interpreter, aiReadRequest{
								Tab:      "自选股",
								Label:    "解读我的自选股",
								Title:    func() string { return "解读 · 自选股" },
								Navigate: navigate,
								Subject: func() string {
									return watchlistSubject(rows(), data.Get().DataDate)
								},
								Instruction: func() string {
									return "我的自选股现在是什么状态？最该注意哪几只，为什么？"
								},
							}, reads)
							ui.Column().Style(style.Of(style.Width(style.Fill), style.MinHeight(320))).Children(func() {
								ui.Show(func() bool { return view.Get() == 0 }, func() {
									deskTableOf(data, DeskTableOptions{
										PageID: PageWatchlist,
										Rows:   rows,
										Chosen: chosen,
										// The selection is keyed by code: a row chosen
										// before the filter hides it still belongs to
										// the removal.
										RowKey:     func(r PageRow) string { return r.Cells["code"] },
										Cell:       watchlistCell(busy, navigate, openEditFor, askDeleteRow),
										EmptyTitle: "没有自选股",
										EmptyHint:  func() string { return data.Get().Note },
									})
								})
								ui.Show(func() bool { return view.Get() == 1 }, func() {
									watchlistCards(rows, func() string { return data.Get().Note }, chosen, busy, navigate, openEditFor, askDeleteRow)
								})
							})
							ui.Show(func() bool { return len(data.Get().Rows) > 0 && data.Get().Note != "" }, func() {
								ui.Text(func() string { return data.Get().Note }).Style(shellMutedText)
							})
						})
					})
				})
			})
			watchlistAddDialog(addOpen, busy, code, newGroup, newNote, groupChoices(newGroup), add)
			editDialog()
			groupDialog()
			ui.Dialog(rowConfirmOpen, func(panel ui.Element) {
				ui.Text("移除自选股").Style(style.Of(
					style.FontSize(shell.FontSizeSection),
					style.FontWeight(style.Bold),
					style.TextColor(shell.Text),
				))
				ui.Text(func() string {
					return fmt.Sprintf("将 %s 从自选股中移除，此操作不可撤销。", rowDeleting.Get())
				}).Style(style.Of(
					style.FontSize(shell.FontSizeBody),
					style.TextColor(shell.TextMuted),
				))
				ui.Row().Style(style.Of(style.Gap(shell.Space8), style.Justify(style.End))).Children(func() {
					ui.Button("取消").OnClick(func() { rowConfirmOpen.Set(false) })
					ui.Button("确认移除").OnClick(func() {
						rowConfirmOpen.Set(false)
						deleteRow()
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
			ui.Dialog(groupConfirmOpen, func(panel ui.Element) {
				ui.Text("删除分组").Style(style.Of(
					style.FontSize(shell.FontSizeSection),
					style.FontWeight(style.Bold),
					style.TextColor(shell.Text),
				))
				ui.Text(func() string {
					target := deleting.Get()
					count := groupCount(target)
					if count > 0 {
						return fmt.Sprintf("分组「%s」中有 %d 只自选股，删除后它们将移入 default。", target, count)
					}
					return fmt.Sprintf("删除分组「%s」？还没有自选股在这个分组里。", target)
				}).Style(style.Of(
					style.FontSize(shell.FontSizeBody),
					style.TextColor(shell.TextMuted),
				))
				ui.Row().Style(style.Of(style.Gap(shell.Space8), style.Justify(style.End))).Children(func() {
					ui.Button("取消").OnClick(func() { groupConfirmOpen.Set(false) })
					ui.Button("确认删除").OnClick(func() {
						groupConfirmOpen.Set(false)
						deleteGroup()
					})
				})
			})
		})
	}
}

// watchlistGroupSelect is the group field of a dialog: the groups the
// page lists, chosen rather than typed, so a group is spelled the same
// way everywhere it is written.
func watchlistGroupSelect(value *ui.Signal[string], fieldName string, choices func() []string) ui.Element {
	return ui.Column().Style(style.Of(style.Width(style.Fill), style.Gap(shell.Space4))).Children(func() {
		ui.Text("分组").Style(shellMutedText)
		ui.Select(value, choices).Label(fieldName).Style(style.Width(style.Fill))
	})
}

// watchlistAddDialog is the dialog 自选股 adds a stock with: the code it
// takes — a stock code or its 简称 — the group it goes into, chosen from
// the list of groups, the note, and the two ways out of it. The name is
// not a field: the securities master gives the stock its own. It closes
// when the write lands, so the list the add refreshed is what the user
// reads.
func watchlistAddDialog(open, busy *ui.Signal[bool], code, group, note *ui.Signal[string], choices func() []string, submit func()) {
	FormDialog(open, "添加自选股", watchlistAddHint, func() {
		ui.Row().Style(style.Of(style.Width(style.Fill), style.Gap(shell.Space12))).Children(func() {
			watchlistField("代码", "股票代码", "600519 或 贵州茅台", code, submit)
			watchlistGroupSelect(group, "分组选择", choices)
		})
		ui.Row().Style(style.Of(style.Width(style.Fill), style.Gap(shell.Space12))).Children(func() {
			watchlistField("来源 / 备注", "备注输入", "如：长线观察 / 金叉突破（可空）", note, submit)
		})
	}, func() {
		FormDialogFoot(func() {
			ui.Button("取消").Disabled(func() bool { return busy.Get() }).OnClick(func() {
				// A cancelled add leaves nothing behind, so the
				// dialog opens clean the next time.
				code.Set("")
				note.Set("")
				open.Set(false)
			})
			ui.PrimaryButton("添加").Disabled(func() bool { return busy.Get() }).OnClick(submit)
		})
	})
}

// watchlistCell renders one cell of the 自选股 table. The operation column
// owns the edit and delete buttons of its row; a click on the code or the
// name opens the stock's detail page, while the other columns keep the row
// selection that the batch removal uses.
func watchlistCell(busy *ui.Signal[bool], navigate func(string), edit, remove func(string)) func(PageRow, PageColumn) {
	return func(row PageRow, col PageColumn) {
		code := row.Cells["code"]
		if col.Key == "op" {
			ui.Row().Style(style.Of(style.Gap(shell.Space4), style.Align(style.Center))).Children(func() {
				ui.Button("编辑").
					Label("编辑 " + code).
					Disabled(func() bool { return busy.Get() }).
					OnClick(func() { edit(code) })
				ui.Button("删除").
					Label("删除 " + code).
					Disabled(func() bool { return busy.Get() }).
					OnClick(func() { remove(code) })
			})
			return
		}
		if (col.Key == "code" || col.Key == "name") && code != "" {
			// ObserveInput hears the press without taking it, so a
			// click on the stock opens its detail page while the
			// table still chooses the row; a Cmd-click only chooses.
			cell := deskCell(deskRow{row: row}, col, "", nil)
			cell.Style(style.Cursor(style.CursorPointer))
			cell.ObserveInput(func(ev ui.InputEvent) {
				if ev.Kind == ui.InputPointerDown && ev.Button == 0 && ev.Clicks == 1 && ev.Mods == 0 {
					openStock(navigate, code)
				}
			})
			return
		}
		if col.Key == "price" {
			// 现价 takes the colour of the row's 涨跌幅, so the direction
			// of the move reads in the same glance as the price itself.
			cell := deskCell(deskRow{row: row}, col, "", nil)
			cell.Style(deskPriceStyle(row))
			return
		}
		deskCell(deskRow{row: row}, col, "", nil)
	}
}

// watchlistCards renders the card view of 自选股: one wide card per stock,
// in a wrapping row. The group, the search and the batch actions above work
// the same way here as in the table.
func watchlistCards(
	rows func() []PageRow,
	emptyHint func() string,
	chosen *ui.Set[string],
	busy *ui.Signal[bool],
	navigate func(string),
	edit, remove func(string),
) {
	ui.Column().Style(style.Of(style.Width(style.Fill), style.Gap(shell.Space12))).Children(func() {
		ui.Show(func() bool { return len(rows()) > 0 }, func() {
			ui.Row().Style(style.Of(
				style.Width(style.Fill),
				style.Gap(shell.Space12),
				style.Wrap(true),
				style.Align(style.Stretch),
			)).Children(func() {
				ui.For(rows, func(r PageRow) string { return r.Cells["code"] },
					watchlistCard(chosen, busy, navigate, edit, remove))
			})
			ui.Text(func() string { return fmt.Sprintf("共 %d 只", len(rows())) }).Style(shellMutedText)
		})
		ui.Show(func() bool { return len(rows()) == 0 }, func() {
			ui.Column().Style(shellCardStyle).Children(func() {
				EmptyState("没有自选股", emptyHint(), nil)
			})
		})
	})
}

// watchlistCard is one stock of the card view: its name and code open the
// detail page, its price and change share the colour of the move, and its
// figures, note and row actions stay within reach.
func watchlistCard(
	chosen *ui.Set[string],
	busy *ui.Signal[bool],
	navigate func(string),
	edit, remove func(string),
) func(PageRow) {
	return func(row PageRow) {
		code := row.Cells["code"]
		name := row.Cells["name"]
		if name == "" {
			name = code
		}
		moveColor := deskPriceColor(row)
		card := ui.Column().Style(style.Of(
			style.Width(340),
			style.MinWidth(280),
			style.MaxWidth(540),
			style.Grow(1),
			style.Background(shell.Surface),
			style.BorderColor(shell.Border),
			style.BorderWidth(1),
			style.Radius(shell.Radius12),
			style.Padding(shell.Space12),
			style.Gap(shell.Space8),
			style.Hover(style.BorderColor(shell.Primary)),
		)).Label("自选股 " + code)
		card.Children(func() {
			ui.Row().Style(style.Of(
				style.Width(style.Fill), style.Gap(shell.Space8), style.Align(style.Center),
			)).Children(func() {
				openDetail := func() { openStock(navigate, code) }
				ui.Text(name).Style(style.Of(
					style.FontSize(shell.FontSizeSection),
					style.FontWeight(style.Bold),
					style.TextColor(shell.Text),
					style.NoWrap(true),
					style.Cursor(style.CursorPointer),
				)).OnClick(openDetail)
				ui.Text(code).Style(style.Of(
					style.FontSize(shell.FontSizeMuted),
					style.TextColor(shell.TextMuted),
					style.Font(monoFont),
					style.Cursor(style.CursorPointer),
				)).OnClick(openDetail)
				ui.Spacer()
				if g := row.Cells["group"]; g != "" {
					ui.Text(g).Style(style.Of(
						style.FontSize(shell.FontSizeMuted),
						style.TextColor(shell.TextMuted),
						style.Background(shell.Border),
						style.Radius(shell.Radius6),
						style.Padding(2, shell.Space8),
					))
				}
			})
			ui.Row().Style(style.Of(
				style.Width(style.Fill), style.Gap(shell.Space12), style.Align(style.Baseline),
			)).Children(func() {
				// 现价与涨跌幅同用涨跌颜色，先看到价格和方向。
				ui.Text(row.Cells["price"]).Style(style.Of(
					style.FontSize(20),
					style.FontWeight(style.Bold),
					style.TextColor(moveColor),
					style.Font(monoFont),
				))
				ui.Text(row.Cells["change"]).Style(style.Of(
					style.FontSize(shell.FontSizeBody),
					style.FontWeight(style.Bold),
					style.TextColor(moveColor),
					style.Font(monoFont),
				))
				ui.Spacer()
				if added := row.Cells["added"]; added != "" {
					ui.Text(added).Style(shellMutedText)
				}
			})
			if figures := watchlistCardFigures(row); figures != "" {
				ui.Text(figures).Style(shellMutedText)
			}
			if note := strings.TrimSpace(row.Cells["note"]); note != "" {
				noteText := ui.Text("备注：" + note).Style(style.Of(shellMutedText, style.SingleLine(true)))
				noteText.Tooltip(note)
			}
			ui.Row().Style(style.Of(
				style.Width(style.Fill), style.Gap(shell.Space8), style.Align(style.Center),
			)).Children(func() {
				ui.Spacer()
				ui.Button(func() string {
					if chosen.Has(code) {
						return "已选中"
					}
					return "选中"
				}).Label("选择 " + code).OnClick(func() { chosen.Toggle(code) })
				ui.Button("编辑").Label("编辑 " + code).
					Disabled(func() bool { return busy.Get() }).
					OnClick(func() { edit(code) })
				ui.Button("删除").Label("删除 " + code).
					Disabled(func() bool { return busy.Get() }).
					OnClick(func() { remove(code) })
			})
		})
	}
}

// watchlistCardFigures is the line of secondary figures under the price of
// a watchlist card, with the units of the table's headers kept beside them.
func watchlistCardFigures(row PageRow) string {
	parts := make([]string, 0, 2)
	for _, item := range []struct{ key, label, unit string }{
		{"amount", "成交额", " 万元"},
		{"cap", "流通市值", " 亿元"},
	} {
		value := strings.TrimSpace(row.Cells[item.key])
		if value == "" || value == "—" {
			continue
		}
		parts = append(parts, item.label+" "+value+item.unit)
	}
	return strings.Join(parts, " · ")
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
