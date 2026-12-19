package desktop

import (
	"context"
	"fmt"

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
func WatchlistPage(svc WatchlistFormService) shell.Page {
	return func(string) {
		revision := ui.NewSignal(0)
		data := ui.NewAsync(func() int { return revision.Get() }, func(ctx context.Context, _ int) (PageData, error) {
			return svc.Page(ctx, PageWatchlist)
		})
		code := ui.NewSignal("")
		name := ui.NewSignal("")
		group := ui.NewSignal("default")
		note := ui.NewSignal("")
		message := ui.NewSignal("")
		errText := ui.NewSignal("")
		refresh := func() { revision.Update(func(n int) int { return n + 1 }) }

		add := func() {
			stock, err := svc.AddWatchlist(code.Peek(), name.Peek(), group.Peek(), note.Peek())
			if err != nil {
				errText.Set(err.Error())
				return
			}
			errText.Set("")
			message.Set(fmt.Sprintf("已添加 %s %s（分组 %s）", stock.Code, stock.Name, group.Peek()))
			code.Set("")
			name.Set("")
			note.Set("")
			refresh()
		}
		remove := func() {
			if err := svc.RemoveWatchlist(code.Peek()); err != nil {
				errText.Set(err.Error())
				return
			}
			errText.Set("")
			message.Set("已移除 " + code.Peek())
			refresh()
		}
		saveNote := func() {
			if err := svc.UpdateWatchlistNote(code.Peek(), note.Peek()); err != nil {
				errText.Set(err.Error())
				return
			}
			errText.Set("")
			message.Set("备注已更新")
			refresh()
		}
		saveGroup := func() {
			if err := svc.UpdateWatchlistGroup(code.Peek(), group.Peek()); err != nil {
				errText.Set(err.Error())
				return
			}
			errText.Set("")
			message.Set("分组已更新")
			refresh()
		}

		ui.Column().Style(shellPageStyle).Children(func() {
			pageHead("自选股", refresh)
			formCard("添加 / 维护自选股", "代码支持 600519 / sh600519 / 600519.SH；名称留空时从本地证券主数据补全。", func() {
				ui.Row().Style(style.Of(style.Width(style.Fill), style.Gap(8), style.Wrap(true), style.Align(style.Center))).Children(func() {
					ui.TextInput(code).Placeholder("600519").Label("代码")
					ui.TextInput(name).Placeholder("名称（可空）").Label("名称")
					ui.TextInput(group).Placeholder("default").Label("分组")
					ui.TextInput(note).Placeholder("备注").Label("备注")
				})
				ui.Row().Style(style.Of(style.Width(style.Fill), style.Gap(8), style.Wrap(true))).Children(func() {
					ui.PrimaryButton("添加").OnClick(add)
					ui.Button("保存备注").OnClick(saveNote)
					ui.Button("保存分组").OnClick(saveGroup)
					ui.Button("移除").OnClick(remove)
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
					listTable(data, PageWatchlist, nil)
				})
			})
		})
	}
}
