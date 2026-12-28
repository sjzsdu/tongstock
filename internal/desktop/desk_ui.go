package desktop

import (
	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/sjzsdu/tongstock/internal/desktop/shell"
)

// PageHeader is a page's header: its title, an optional subtitle and the
// actions that belong to it.
func PageHeader(title string, subtitle func() string, actions ...func()) {
	ui.Row().Style(style.Of(
		style.Width(style.Fill),
		style.Gap(shell.Space12),
		style.Align(style.Center),
	)).Children(func() {
		ui.Column().Style(style.Of(style.Gap(2))).Children(func() {
			ui.Text(title).Style(style.Of(
				style.FontSize(shell.FontSizeDisplay),
				style.FontWeight(style.Bold),
				style.TextColor(shell.Text),
			))
			if subtitle != nil {
				ui.Text(subtitle).Style(style.Of(
					style.FontSize(shell.FontSizeMuted),
					style.TextColor(shell.TextMuted),
				))
			}
		})
		ui.Spacer()
		for _, action := range actions {
			if action != nil {
				action()
			}
		}
	})
}

// helpMark is the small "!" beside the title of a card or a filter. The
// words that only explain the section show when the pointer rests on it,
// so the card keeps its title and its controls alone. Every page that
// explains a card uses this mark, so the help reads the same everywhere.
func helpMark(hint string) {
	if hint == "" {
		return
	}
	ui.Text("!").Style(style.Of(
		style.FontSize(shell.FontSizeMuted),
		style.FontWeight(style.Bold),
		style.TextColor(shell.TextMuted),
		style.Background(shell.Surface),
		style.BorderWidth(1),
		style.BorderColor(shell.Border),
		style.Radius(999),
		style.Padding(1, 7),
		style.Cursor(style.CursorPointer),
	)).Tooltip(hint).TooltipPlacement(ui.Placement{
		Side: ui.SideBottom, Align: style.Start, Offset: 6,
	})
}

// cardTitleRow is the title line of a card: the title, the help mark of the
// card when it has an explanation, and the controls the caller adds.
func cardTitleRow(title, hint string, extra func()) {
	ui.Row().Style(style.Of(style.Width(style.Fill), style.Gap(shell.Space8), style.Align(style.Center), style.Wrap(true))).Children(func() {
		if title != "" {
			ui.Text(title).Style(shellSectionTitle)
		}
		helpMark(hint)
		if extra != nil {
			ui.Spacer()
			extra()
		}
	})
}

// SectionCard is a card that holds a section: its title, an optional hint
// and the body the caller makes. The hint is the tooltip of the "!" beside
// the title, so the words that only explain the card do not take a line.
func SectionCard(title, hint string, body func()) {
	ui.Column().Style(shellCardStyle).Children(func() {
		if title != "" || hint != "" {
			cardTitleRow(title, hint, nil)
		}
		if body != nil {
			body()
		}
	})
}

// SectionCardTip is a card whose explanation is a tooltip: the page
// says what it does on hover, and the card keeps the room for the data.
func SectionCardTip(title, tip string, body func()) {
	SectionCard(title, tip, body)
}

// StatTile is a small tile that shows one number: its label, its value and
// the tone of the value. The card style is Fill by default, which would give
// every tile a line of its own inside a wrapping row. A modest base width
// plus Grow lets several tiles sit side by side and share the room their
// line leaves, edge to edge; MaxWidth stops a lone tile on a wrapped line
// from stretching across the whole window.
func StatTile(label, value string, tone func() string) {
	ui.Column().Style(style.Of(
		shellCardStyle,
		style.Width(180),
		style.MinWidth(150),
		style.MaxWidth(260),
		style.Grow(1),
	)).Label("stat:" + label).Children(func() {
		ui.Text(label).Style(style.Of(
			style.FontSize(shell.FontSizeMuted),
			style.TextColor(shell.TextMuted),
		))
		color := shell.Text
		if tone != nil {
			color = statTileColor(tone())
		}
		ui.Text(value).Style(style.Of(
			style.FontSize(shell.FontSizeDisplay),
			style.FontWeight(style.Bold),
			style.TextColor(color),
			// The numbers of a tile keep their place, so that the
			// tile does not jump when they change.
			style.Font(monoFont),
		))
	})
}

// offlineReporter is what a service that knows whether the kernel runs
// on cached data only implements. The facade does.
type offlineReporter interface {
	IsOffline() bool
}

// OfflineBanner tells the user that the page shows cached data only. It
// says nothing when the kernel is online, so a page may call it without
// asking.
func OfflineBanner(svc any) {
	reporter, ok := svc.(offlineReporter)
	if !ok || !reporter.IsOffline() {
		return
	}
	StatusBanner("attention", func() string {
		return "离线模式：仅显示本地缓存，联网后重启可刷新"
	})
}

func statTileColor(tone string) style.Color {
	switch tone {
	case "ok", "success", "good":
		return shell.StatusOK
	case "attention", "warning":
		return shell.StatusAttention
	case "blocked", "error", "danger":
		return shell.StatusBlocked
	default:
		if tone != "" {
			return style.Hex(tone)
		}
		return shell.Text
	}
}

// StatusBanner is a banner that states a status: its level sets the color,
// its text the words.
func StatusBanner(level string, text func() string) {
	color, textColor := statusBannerColors(level)
	ui.Text(text).Style(style.Of(
		style.Width(style.Fill),
		style.Padding(shell.Space8, shell.Space12),
		style.Radius(shell.Radius8),
		style.FontSize(shell.FontSizeBody),
		style.FontWeight(style.Bold),
		style.TextColor(textColor),
		style.Background(color),
	))
}

func statusBannerColors(level string) (style.Color, style.Color) {
	switch level {
	case "ok", "success", "info":
		return shell.StatusOK, style.Hex("#0b1220")
	case "attention", "warning":
		return shell.StatusAttention, style.Hex("#0b1220")
	case "blocked", "error", "danger":
		return shell.StatusBlocked, style.Hex("#ffffff")
	default:
		return shell.Surface, shell.Text
	}
}

// EmptyState is what a page shows when it has nothing to show.
func EmptyState(title, hint string, action func()) {
	ui.Column().Style(style.Of(
		style.Width(style.Fill),
		style.Align(style.Center),
		style.Justify(style.Center),
		style.Gap(shell.Space8),
		style.Padding(shell.Space24),
	)).Children(func() {
		ui.Text(title).Style(style.Of(
			style.FontSize(shell.FontSizeSection),
			style.FontWeight(style.Bold),
			style.TextColor(shell.Text),
		))
		if hint != "" {
			ui.Text(hint).Style(style.Of(
				style.FontSize(shell.FontSizeBody),
				style.TextColor(shell.TextMuted),
			))
		}
		if action != nil {
			action()
		}
	})
}

// ErrorState is what a page shows when it could not read its data.
func ErrorState(err error, retry func()) {
	ui.Column().Style(style.Of(
		style.Width(style.Fill),
		style.Gap(shell.Space8),
		style.Padding(shell.Space12),
	)).Children(func() {
		message := "读取失败"
		if err != nil {
			message = err.Error()
		}
		ui.Text(message).Style(style.Of(
			style.FontSize(shell.FontSizeBody),
			style.TextColor(shell.StatusBlocked),
		))
		if retry != nil {
			ui.Button("重试").OnClick(retry)
		}
	})
}

// SkeletonRows draws n rows that stand in for content still loading: grey
// bars without the "加载中" wording, so the page keeps its shape while the
// data is on its way.
func SkeletonRows(n int) {
	if n < 0 {
		n = 0
	}
	ui.Column().Style(style.Of(
		style.Width(style.Fill),
		style.Gap(shell.Space8),
	)).Children(func() {
		for i := 0; i < n; i++ {
			ui.Row().Style(style.Of(
				style.Width(style.Fill),
				style.Height(16),
				style.Radius(shell.Radius6),
				style.Background(shell.Surface),
				style.BorderColor(shell.Border),
				style.BorderWidth(1),
			)).Children(func() {
				// An empty bar: no text, so it reads as a placeholder.
			})
		}
	})
}

// LoadingRows draws n rows that stand in for content still loading.
func LoadingRows(n int) {
	if n < 0 {
		n = 0
	}
	ui.Column().Style(style.Of(
		style.Width(style.Fill),
		style.Gap(shell.Space8),
	)).Children(func() {
		for i := 0; i < n; i++ {
			ui.Row().Style(style.Of(
				style.Width(style.Fill),
				style.Height(16),
				style.Radius(shell.Radius6),
				style.Background(shell.Surface),
			)).Children(func() {
				ui.Text("正在加载…").Style(style.Of(
					style.FontSize(shell.FontSizeMuted),
					style.TextColor(shell.TextMuted),
				))
			})
		}
	})
}

// ConfirmDialog is a dialog that asks the user to confirm an action.
func ConfirmDialog(open *ui.Signal[bool], title, detail string, confirm func()) {
	confirmDialogOf(open, title, func() string { return detail }, confirm)
}

// confirmDialogOf is ConfirmDialog with a detail read when the dialog shows:
// a confirmation that names what it will delete takes the name from the same
// signal the button that opened it wrote.
func confirmDialogOf(open *ui.Signal[bool], title string, detail func() string, confirm func()) {
	ui.Dialog(open, func(panel ui.Element) {
		ui.Text(title).Style(style.Of(
			style.FontSize(shell.FontSizeSection),
			style.FontWeight(style.Bold),
			style.TextColor(shell.Text),
		))
		ui.Show(func() bool { return detail != nil && detail() != "" }, func() {
			ui.Text(func() string { return detail() }).Style(style.Of(
				style.FontSize(shell.FontSizeBody),
				style.TextColor(shell.TextMuted),
			))
		})
		ui.Row().Style(style.Of(style.Gap(shell.Space8), style.Justify(style.End))).Children(func() {
			ui.Button("取消").OnClick(func() { open.Set(false) })
			ui.Button("确认").OnClick(func() {
				if confirm != nil {
					confirm()
				}
				open.Set(false)
			})
		})
	})
}

// FormDialog is the dialog every add and the edit of a desktop page
// happens in: a title, the words that say what the fields take, the
// fields the caller makes, and the buttons that leave or keep it. The
// panel is one look for all of them, so an add on one page reads as an
// add on the next.
func FormDialog(open *ui.Signal[bool], title, hint string, body, foot func()) {
	formDialog(open, title, hint, 560, body, foot)
}

// formDialog is FormDialog with the width of its panel chosen by the caller:
// a form whose rows carry several controls side by side takes more room.
func formDialog(open *ui.Signal[bool], title, hint string, width float32, body, foot func()) {
	ui.Dialog(open, func(panel ui.Element) {
		panel.Style(style.Of(
			style.Width(width),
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
				ui.Text(title).Style(shellSectionTitle)
				if hint != "" {
					ui.Text(hint).Style(shellMutedText)
				}
			})
			if body != nil {
				body()
			}
			if foot != nil {
				foot()
			}
		})
	})
}

// FormDialogFoot is the foot of a form dialog: its buttons, kept to the
// right, so that leaving a form is where a reader looks for it.
func FormDialogFoot(body func()) {
	ui.Row().Style(style.Of(
		style.Width(style.Fill),
		style.Gap(shell.Space8),
		style.Justify(style.End),
	)).Children(body)
}

// Toast shows a toast: an error toast when isErr is true, a normal one
// otherwise.
func Toast(c *ui.Context, text string, isErr bool) {
	if isErr {
		c.AddToast(ui.Toast{ID: text, Title: text, Type: "error"})
		return
	}
	c.Toast(text)
}
