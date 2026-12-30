package shell

import (
	"fmt"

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
			// 返回 goes to the page before, as the keyboard shortcut does:
			// a stock opened from a list or the palette leaves no entry of
			// the sidebar behind, so the button is the way back.
			ui.Button("← 返回").
				Tooltip("返回上一页").
				Disabled(func() bool { return !s.router.CanGoBack() }).
				OnClick(func() { s.router.Back() })
			ui.Spacer()
			ui.Button("搜索 / 命令").OnClick(func() { s.OpenPalette("") })
			// The full refresh of the data, the same chain as 今日决策's
			// 一键初始化. It is disabled while a sync runs and while the
			// app is on cached data only, where there is nothing to ask.
			ui.Button("刷新数据").
				Disabled(func() bool { return s.backend.Syncing().Get() || s.backend.IsOffline() }).
				OnClick(s.startRefresh)
			ui.Errored(func(err error, reset func()) {
				ui.Text("数据状态读取失败").Style(mutedStyle)
				ui.Button("重试").OnClick(reset)
			}, func() {
				ui.Loading(func() {
					ui.Text("正在读取数据状态…").Style(mutedStyle)
				}, func() {
					ui.Row().Style(style.Of(style.Gap(8), style.Align(style.Center))).Children(func() {
						// A running refresh says where it is and how much is
						// left; a settled one gives the line back to the data
						// date and the time it was last refreshed. The two
						// states never share the bar, so no clock is said
						// twice.
						ui.Show(func() bool { return s.refreshValue().Active() }, func() {
							s.refreshProgress(compact)
						})
						ui.Show(func() bool { return !s.refreshValue().Active() }, func() {
							ui.Text(func() string {
								st := s.statusValue()
								return dataDateText(st.DataDate, st.Intraday, st.RefreshedAt, compact())
							}).Style(mutedStyle)
							freshnessBadge(func() string { return s.statusValue().Freshness })
						})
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
		// What a refresh refused is said under the bar, in the line the
		// offline banner uses, until the next attempt clears it.
		ui.Show(func() bool { return s.refreshError.Get() != "" }, func() {
			ui.Text(func() string { return "刷新失败：" + s.refreshError.Get() }).Style(style.Of(
				style.Width(style.Fill),
				style.Padding(6, 20),
				style.FontSize(fontSizeBody),
				style.TextColor(colorStatusAttention),
				style.Background(style.Hex("#1c1917")),
			))
		})
		// The same line carries the detailed step while a refresh runs. A
		// successful end is already represented by the refreshed-at time in
		// the status line, so it does not leave a second completion banner.
		ui.Show(func() bool { return s.refreshLine() != "" }, func() {
			ui.Text(func() string { return s.refreshLine() }).Style(style.Of(
				style.Width(style.Fill),
				style.Padding(6, 20),
				style.FontSize(fontSizeBody),
				style.TextColor(colorTextMuted),
				style.Background(style.Hex("#141414")),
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

// refreshValue is the newest step of the refresh, read from the bar.
func (s *Shell) refreshValue() Progress {
	if s.refresh == nil {
		return Progress{}
	}
	return s.refresh.Get()
}

// refreshProgress is the bar's own line while a refresh runs: how much of the
// work is done, in a bar and in numbers. A narrow window keeps the numbers and
// drops the bar, so the line does not push the buttons off it.
func (s *Shell) refreshProgress(compact func() bool) {
	ui.Text(func() string {
		p := s.refreshValue()
		if p.Total <= 0 {
			return "正在同步数据…"
		}
		return dataProgressText(p.Done, p.Total)
	}).Style(mutedStyle)
	ui.Show(func() bool { return s.refreshValue().Total > 0 && !compact() }, func() {
		ui.ProgressBar(func() float64 {
			p := s.refreshValue()
			if p.Total <= 0 {
				return 0
			}
			return float64(p.Done) / float64(p.Total)
		}).Style(style.Of(style.Width(140), style.Height(6)))
	})
}

// dataProgressText is the number form of the running refresh: what is done of
// what, and the share of it.
func dataProgressText(done, total int) string {
	if total <= 0 {
		return "正在同步数据…"
	}
	pct := done * 100 / total
	return fmt.Sprintf("同步中 %d/%d（%d%%）", done, total, pct)
}

// refreshLine is the detailed step shown under the bar while a refresh runs.
// It is empty before and after a successful refresh so completed syncs do not
// leave an extra transient message in the interface.
func (s *Shell) refreshLine() string {
	if s.refreshError != nil && s.refreshError.Get() != "" {
		return ""
	}
	if p := s.refreshValue(); p.Active() {
		if p.Message == "" {
			return "正在刷新数据…"
		}
		return "正在刷新数据：" + p.Message
	}
	return ""
}

// dataDateText is the one line the top bar says about the data: the date of
// the latest trading day, whether that day is still being traded, and when the
// data was last refreshed. An intraday print is marked as such, so the bar
// never passes the half-day off as a close. A narrow window drops the label
// and the refresh and keeps the date alone, so the bar stays on one line.
func dataDateText(date string, intraday bool, refreshedAt string, compact bool) string {
	if date == "" {
		return "暂无数据日期"
	}
	if compact {
		return date
	}
	text := "数据日期 " + date
	if intraday {
		text += "（盘中）"
	}
	if refreshedAt == "" {
		return text
	}
	return text + " · 刷新 " + refreshedAt
}

// mutedStyle is the style of the top bar's secondary text. It never wraps:
// the bar has one line, whatever the window's width.
var mutedStyle = style.Of(
	style.FontSize(fontSizeMuted),
	style.TextColor(colorTextMuted),
	style.NoWrap(true),
)
