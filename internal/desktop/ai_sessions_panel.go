package desktop

// The list of the conversations the reader has had with the assistant:
// the panel beside the conversation, where a conversation is picked to
// go back to.
//
// The panel is a column of its own, as tall as the window: the list of
// the conversations grows and scrolls, the one that is open is marked,
// and every one of them says when it was last used, so that the reader
// finds the conversation of yesterday without opening every one of them.

import (
	"fmt"
	"strings"

	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/sjzsdu/tongstock/internal/desktop/shell"
)

// aiSessionsPanel draws the conversations of the reader: every one of
// them with its name and when it was last used, the one that is open
// marked, and a way to remove the ones that are not wanted.
func aiSessionsPanel(sessions *ui.Signal[[]AISessionView], current *ui.Signal[string], open func(string), remove func(string)) {
	ui.Column().Style(style.Of(
		style.Width(260),
		style.NoShrink(true),
		style.Height(style.Fill),
		style.Background(shell.Surface),
		style.BorderColor(shell.Border),
		style.BorderWidth(1),
		style.Radius(shell.Radius12),
		style.Padding(12),
		style.Gap(10),
	)).Children(func() {
		ui.Row().Style(style.Of(style.Width(style.Fill), style.Gap(8), style.Align(style.Center))).Children(func() {
			ui.Text("历史会话").Style(shellSectionTitle)
			helpMark("会话保存在本地，关掉软件也在。")
			ui.Spacer()
			ui.Text(func() string { return fmt.Sprintf("%d 个", len(sessions.Get())) }).Style(shellMutedText)
		})
		ui.ScrollView().Style(style.Of(style.Width(style.Fill), style.Grow(1), style.MinHeight(0))).Children(func() {
			ui.Show(func() bool { return len(sessions.Get()) == 0 }, func() {
				ui.Text("还没有历史会话").Style(shellMutedText)
			})
			ui.For(func() []AISessionView { return sessions.Get() },
				func(s AISessionView) string { return s.ID },
				func(s AISessionView) {
					aiSessionRow(s, current, open, remove)
				})
		})
	})
}

// aiSessionRow draws one conversation: its name, when it was last used
// and how much was said in it, and the way to remove it.
func aiSessionRow(s AISessionView, current *ui.Signal[string], open func(string), remove func(string)) {
	label := strings.TrimSpace(s.Title)
	if label == "" {
		label = "未命名会话"
	}
	selected := func() bool { return current.Get() == s.ID }
	ui.Row().Style(style.Of(style.Width(style.Fill), style.Gap(4), style.Align(style.Center))).Children(func() {
		ui.Column().Style(style.Of(
			style.Width(style.Fill),
			style.Grow(1),
			style.Padding(8, 10),
			style.Gap(2),
			style.Radius(shell.Radius8),
			// The conversation that is open is the one the reader is
			// in: it is marked, so that the list says where they are.
			style.Background(func() style.Color {
				if selected() {
					return style.Hex("#16202e")
				}
				return style.Color{}
			}),
			style.Cursor(style.CursorPointer),
		)).Children(func() {
			ui.Text(label).Style(style.Of(
				style.FontSize(shell.FontSizeBody),
				style.FontWeight(func() style.Weight {
					if selected() {
						return style.Bold
					}
					return style.Regular
				}),
				style.TextColor(func() style.Color {
					if selected() {
						return shell.Primary
					}
					return shell.Text
				}),
				style.SingleLine(true),
			))
			ui.Text(aiSessionMeta(s)).Style(style.Of(
				style.FontSize(shell.FontSizeMuted),
				style.TextColor(shell.TextMuted),
				style.SingleLine(true),
			))
		}).OnClick(func() { open(s.ID) })
		ui.Button("✕").
			Label("删除会话 " + label).
			Tooltip("删除这个会话").
			Style(style.Of(
				style.FontSize(shell.FontSizeMuted),
				style.TextColor(shell.TextMuted),
			)).
			OnClick(func() { remove(s.ID) })
	})
}

// aiSessionAge says when a conversation was last used, in the words a
// reader scans a list with.
func aiSessionAge(session AISessionView) string {
	if session.UpdatedAt.IsZero() {
		return ""
	}
	return session.UpdatedAt.Format("01-02 15:04")
}

// aiSessionMeta says when a conversation was last used and how much was
// said in it, in the words a reader scans a list with.
func aiSessionMeta(s AISessionView) string {
	meta := aiSessionAge(s)
	if n := len(s.Messages); n > 0 {
		if meta != "" {
			meta += " · "
		}
		meta += fmt.Sprintf("%d 条消息", n)
	}
	return meta
}
