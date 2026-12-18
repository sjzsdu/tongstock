package desktop

import (
	"context"
	"strconv"
	"strings"

	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/sjzsdu/tongstock/internal/desktop/shell"
)

// ChartService is what the K-line page reads.
type ChartService interface {
	DailyKlines(ctx context.Context, code string) (KlineSeries, error)
}

// ChartPage mounts the K-line page of a stock in the shell: the code, the
// periods, the chart with the volume under it, and the button that opens
// the chart in a window of its own (desktop-shell spec §3).
//
// The page of a route without a code asks for one: the K-line page is
// reached through the sidebar and through the detail page of a stock.
func ChartPage(svc ChartService, opener ChartWindowOpener, navigate func(string)) shell.Page {
	return func(code string) {
		code = strings.TrimSpace(code)
		input := ui.NewSignal("")
		hint := ui.NewSignal("")
		bars := ui.NewAsync(func() string { return code }, func(ctx context.Context, c string) (KlineSeries, error) {
			return svc.DailyKlines(ctx, c)
		})
		goTo := func(target string) {
			target = strings.TrimSpace(target)
			if target == "" {
				hint.Set("请输入股票代码")
				return
			}
			hint.Set("")
			if navigate != nil {
				navigate(shell.ChartPath(target))
			}
		}

		ui.Column().Style(shellPageStyle).Children(func() {
			ui.Text(func() string { return "K 线 · " + code }).Style(shellSectionTitle)
			ui.Row().Style(style.Of(
				style.Width(style.Fill),
				style.Gap(8),
				style.Align(style.Center),
			)).Children(func() {
				ui.TextInput(input).Placeholder("股票代码").OnSubmit(func() { goTo(input.Peek()) }).Label("K线代码")
				ui.PrimaryButton("查询").OnClick(func() { goTo(input.Peek()) })
				ui.Spacer()
				if opener != nil && code != "" {
					ui.Button("在独立窗口打开").OnClick(func() { opener.OpenChart(code) })
				}
			})
			ui.Show(func() bool { return hint.Get() != "" }, func() {
				ui.Text(func() string { return hint.Get() }).Style(shellMutedText)
			})
			if code == "" {
				ui.Text("输入代码查看 K 线。").Style(shellMutedText)
				return
			}
			ui.Column().Style(shellCardStyle).Children(func() {
				periodChips(hint)
				ui.Errored(func(err error, reset func()) {
					ui.Text("读取 K 线失败：" + err.Error()).Style(shellErrorText)
					ui.Button("重试").OnClick(reset)
				}, func() {
					ui.Loading(func() {
						ui.Text("正在读取日K…").Style(shellMutedText)
					}, func() {
						klinePlot(bars, 360, true)
						ui.Text(func() string {
							s := bars.Get()
							return "数据日期 " + orDash(s.DataDate) +
								" · 新鲜度 " + freshnessText(s.Freshness) +
								" · " + strconv.Itoa(len(s.Points)) + " 根日K"
						}).Style(shellMutedText)
					})
				})
			})
		})
	}
}

// chartPeriods are the periods the K-line page offers. Only the daily bars
// are in the read model; the others say that they are not there yet
// (desktop-shell states.md).
var chartPeriods = []string{"日K", "周K", "月K", "60分", "30分", "15分", "5分", "1分"}

// periodChips is the row of the periods: the daily one is chosen, the
// others say that they are not migrated to the desktop yet. The row
// scrolls sideways when the window is too narrow for it.
func periodChips(hint *ui.Signal[string]) {
	ui.Row().Style(style.Of(
		style.Width(style.Fill),
		style.Gap(8),
		style.Overflow(style.ScrollX),
	)).Children(func() {
		for _, period := range chartPeriods {
			name := period
			if name == "日K" {
				ui.Text(name).Style(style.Of(
					style.FontSize(shell.FontMuted),
					style.TextColor(shell.Primary),
					style.BorderColor(shell.Primary),
					style.BorderWidth(1),
					style.Radius(999),
					style.Padding(3, 10),
				)).Label("周期 日K")
				continue
			}
			ui.Button(name).Style(style.Of(
				style.FontSize(shell.FontMuted),
				style.TextColor(shell.TextMuted),
			)).OnClick(func() {
				if hint != nil {
					hint.Set(name + " 尚未迁移到桌面端，当前只有日K数据。")
				}
			})
		}
	})
}
