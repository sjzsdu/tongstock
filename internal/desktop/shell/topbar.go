package shell

import (
	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// offlineText is the banner the top bar shows while the app runs on
// cached data only (desktop-shell states.md).
const offlineText = "离线模式：当前只显示本地缓存，联网后重启可刷新"

// topBar is the bar at the top of the window: the search and command button,
// the date of the data with how fresh it is, and the offline banner.
//
// The title of the route is not here: every page shows its own header, and
// showing the same title twice only takes room away from the content.
func (s *Shell) topBar(c *ui.Context) {
	compact := func() bool { return narrow(c) }
	ui.Column().Style(style.Of(style.Width(style.Fill))).Children(func() {
		ui.Row().Style(style.Of(
			style.Width(style.Fill),
			style.Height(TopBarHeight),
			style.Padding(0, 20),
			style.Gap(12),
			style.Align(style.Center),
			style.Background(colorSurface),
		)).Children(func() {
			ui.Spacer()
			ui.Button("搜索 / 命令").OnClick(func() { s.OpenPalette("") })
			ui.Errored(func(err error, reset func()) {
				ui.Text("数据状态读取失败").Style(mutedStyle)
				ui.Button("重试").OnClick(reset)
			}, func() {
				ui.Loading(func() {
					ui.Text("正在读取数据状态…").Style(mutedStyle)
				}, func() {
					ui.Row().Style(style.Of(style.Gap(8), style.Align(style.Center))).Children(func() {
						ui.Text(func() string {
							return dataDateText(s.statusValue().DataDate, compact())
						}).Style(mutedStyle)
						freshnessBadge(func() string { return s.statusValue().Freshness })
					})
				})
			})
		})
		ui.Divider()
		ui.Show(func() bool { return s.backend.IsOffline() }, func() {
			ui.Text(offlineText).Style(style.Of(
				style.Width(style.Fill),
				style.Padding(6, 20),
				style.FontSize(fontSizeBody),
				style.TextColor(colorStatusAttention),
				style.Background(style.Hex("#1c1917")),
			))
		})
	})
}

// freshnessBadge shows how fresh the data is, in the three states of
// ADR-0001.
func freshnessBadge(freshness func() string) {
	ui.Text(func() string {
		switch freshness() {
		case FreshnessAttention:
			return "注意"
		case FreshnessBlocked:
			return "阻塞"
		default:
			return "新鲜"
		}
	}).Style(style.Of(
		style.FontSize(fontSizeMuted),
		style.FontWeight(style.Bold),
		style.TextColor(style.Hex("#0b1220")),
		style.Background(freshnessColor(freshness)),
		style.Radius(999),
		style.Padding(2, 8),
	))
}

// freshnessColor is the color of a freshness state.
func freshnessColor(freshness func() string) style.Color {
	switch freshness() {
	case FreshnessAttention:
		return colorStatusAttention
	case FreshnessBlocked:
		return colorStatusBlocked
	default:
		return colorStatusOK
	}
}

// dataDateText is the data date the top bar shows. A narrow window drops the
// label and keeps the value alone, so the bar stays on one line.
func dataDateText(date string, compact bool) string {
	if date == "" {
		return "暂无数据日期"
	}
	if compact {
		return date
	}
	return "数据日期 " + date
}

// mutedStyle is the style of the top bar's secondary text. It never wraps:
// the bar has one line, whatever the window's width.
var mutedStyle = style.Of(
	style.FontSize(fontSizeMuted),
	style.TextColor(colorTextMuted),
	style.NoWrap(true),
)
