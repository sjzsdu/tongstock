package desktop

import (
	"github.com/egoist/mygo/style"
	"github.com/sjzsdu/tongstock/internal/desktop/shell"
)

// The styles the pages of the shell use (desktop-shell spec §4). They are
// the shell's own tokens, so that a page and the chrome around it look
// alike.
var (
	// shellPageStyle is the column of a page: the content of the window.
	shellPageStyle = style.Of(
		style.Width(style.Fill),
		style.Padding(shell.Space20),
		style.Gap(16),
	)
	// shellCardStyle is a card of a page.
	shellCardStyle = style.Of(
		style.Width(style.Fill),
		style.Background(shell.Surface),
		style.BorderColor(shell.Border),
		style.BorderWidth(1),
		style.Radius(shell.Radius10),
		style.Padding(12),
		style.Gap(8),
	)
	// shellSectionTitle is the title of a section of a page.
	shellSectionTitle = style.Of(
		style.FontSize(shell.FontSection),
		style.FontWeight(style.Bold),
		style.TextColor(shell.Text),
	)
	// shellBodyText is the text of a page.
	shellBodyText = style.Of(
		style.FontSize(shell.FontBody),
		style.TextColor(shell.Text),
	)
	// shellMutedText is the secondary text of a page.
	shellMutedText = style.Of(
		style.FontSize(shell.FontMuted),
		style.TextColor(shell.TextMuted),
	)
	// shellErrorText is what a page could not read.
	shellErrorText = style.Of(
		style.FontSize(shell.FontBody),
		style.TextColor(shell.StatusBlocked),
	)
	// shellMonoText is a number of a page: it keeps its place as it
	// changes (desktop-shell states.md).
	shellMonoText = style.Of(
		style.FontSize(shell.FontBody),
		style.TextColor(shell.Text),
		style.Font(monoFont),
	)
)
