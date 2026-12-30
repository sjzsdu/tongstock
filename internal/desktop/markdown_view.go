package desktop

// The Markdown an assistant writes, drawn as the page knows how to draw
// it.
//
// The words a model writes are Markdown: headings, lists, tables, code
// and emphasis. Shown as they are, the reader reads the markup instead
// of the words, so the words are read as blocks and drawn here: a
// heading as a heading, a list as a list, a table as a table.

import (
	"strings"

	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/sjzsdu/tongstock/internal/desktop/shell"
	"github.com/sjzsdu/tongstock/internal/markdown"
)

// The look of a Markdown text. The colors are the shell's own, a shade
// darker for the code, so that a block of code reads as code inside a
// card of the same surface.
var (
	// markdownCodeBG is the background of a block of code and of the
	// code in a line of words.
	markdownCodeBG = style.Hex("#0b1220")
	// markdownCodeText is the color of the code.
	markdownCodeText = style.Hex("#9dc4ff")
	// markdownTableHeadBG is the background of the header row of a table.
	markdownTableHeadBG = style.Hex("#16202e")
)

// markdownHeadingSizes are the sizes of the headings of a text: the
// biggest heading stays below the title of the page, so that a long
// answer does not shout over the page it is on.
var markdownHeadingSizes = []float32{17, 15, 14, 13, 13, 13}

// markdownBodyStyle is the look of the words of a paragraph.
var markdownBodyStyle = style.Of(
	style.FontSize(shell.FontSizeBody),
	style.TextColor(shell.Text),
	style.LineHeight(1.4),
)

// markdownView draws the Markdown of a text as the blocks it is made of.
func markdownView(text string) {
	for _, block := range markdown.Parse(text) {
		switch block.Kind {
		case markdown.KindHeading:
			markdownHeading(block)
		case markdown.KindParagraph:
			markdownSpans(block.Spans, markdownBodyStyle)
		case markdown.KindList:
			markdownList(block.Items, 0)
		case markdown.KindQuote:
			markdownQuote(block.Items)
		case markdown.KindCode:
			markdownCode(block)
		case markdown.KindTable:
			markdownTable(block)
		case markdown.KindRule:
			ui.Divider()
		}
	}
}

// markdownHeading draws a heading: the words of it, bigger than the rest.
func markdownHeading(block markdown.Block) {
	size := float32(shell.FontSizeBody)
	if block.Level >= 1 && block.Level <= len(markdownHeadingSizes) {
		size = markdownHeadingSizes[block.Level-1]
	}
	markdownSpans(block.Spans, style.Of(
		style.FontSize(size),
		style.FontWeight(style.Bold),
		style.TextColor(shell.Text),
		style.LineHeight(1.35),
	))
}

// markdownSpans draws the words of a line with the marks on them: the
// bold, the italic and the code are looks of the words, and a link is a
// link the reader can open.
func markdownSpans(spans []markdown.Span, base style.Attr) {
	if len(spans) == 0 {
		return
	}
	ui.RichText(func() {
		var run []ui.Span
		flush := func() {
			if len(run) == 0 {
				return
			}
			ui.Spans(run)
			run = nil
		}
		for _, span := range spans {
			if span.Link != "" {
				flush()
				ui.Link(span.Text, span.Link)
				continue
			}
			run = append(run, ui.Span{Text: span.Text, Style: markdownSpanStyle(span, base)})
		}
		flush()
	})
}

// markdownSpanStyle is the look of a run of words: what the marks on it
// make of it, over the look of the line it is in.
func markdownSpanStyle(span markdown.Span, base style.Attr) style.Attr {
	attrs := []style.Attr{base}
	if span.Bold {
		attrs = append(attrs, style.FontWeight(style.Bold))
	}
	if span.Italic {
		attrs = append(attrs, style.Italic(true))
	}
	if span.Strike {
		attrs = append(attrs, style.Strikethrough(true))
	}
	if span.Code {
		attrs = append(attrs,
			style.Font(monoFont),
			style.FontSize(shell.FontSizeBody),
			style.TextColor(markdownCodeText),
			style.Background(markdownCodeBG),
			style.Padding(0, 4),
			style.Radius(4),
		)
	}
	return style.Of(attrs...)
}

// markdownList draws a list: its items, and the items under them.
func markdownList(items []markdown.Item, depth int) {
	ui.Column().Style(style.Of(
		style.Width(style.Fill),
		style.Gap(4),
		style.PaddingLeft(float32(depth*16)),
	)).Children(func() {
		for _, item := range items {
			markdownItem(item)
		}
	})
}

// markdownItem draws one item of a list: what stands for it, and its words.
func markdownItem(item markdown.Item) {
	ui.Row().Style(style.Of(
		style.Width(style.Fill),
		style.Gap(8),
		style.Align(style.Start),
	)).Children(func() {
		ui.Text(item.Marker).Style(style.Of(
			style.FontSize(shell.FontSizeBody),
			style.TextColor(shell.TextMuted),
			style.MinWidth(18),
			style.TextAlign(style.End),
		))
		ui.Column().Style(style.Of(style.Width(style.Fill), style.Gap(4))).Children(func() {
			markdownSpans(item.Spans, markdownBodyStyle)
			if len(item.Children) > 0 {
				markdownList(item.Children, 1)
			}
		})
	})
}

// markdownQuote draws a quoted passage: a bar beside it, and its words.
func markdownQuote(items []markdown.Item) {
	ui.Row().Style(style.Of(
		style.Width(style.Fill),
		style.Gap(10),
		style.Align(style.Start),
	)).Children(func() {
		ui.Column().Style(style.Of(
			style.Width(3),
			style.Background(shell.Border),
			style.AlignSelf(style.Stretch),
		)).Children(func() {})
		ui.Column().Style(style.Of(style.Width(style.Fill), style.Gap(4))).Children(func() {
			for _, item := range items {
				markdownSpans(item.Spans, style.Of(
					style.FontSize(shell.FontSizeBody),
					style.TextColor(shell.TextMuted),
					style.Italic(true),
					style.LineHeight(1.4),
				))
				if len(item.Children) > 0 {
					markdownList(item.Children, 1)
				}
			}
		})
	})
}

// markdownCode draws a block of code: its language, and its lines.
func markdownCode(block markdown.Block) {
	ui.Column().Style(style.Of(
		style.Width(style.Fill),
		style.Background(markdownCodeBG),
		style.BorderColor(shell.Border),
		style.BorderWidth(1),
		style.Radius(shell.Radius8),
		style.Padding(10, 12),
		style.Gap(6),
	)).Children(func() {
		if block.Lang != "" {
			ui.Text(block.Lang).Style(style.Of(
				style.FontSize(shell.FontSizeMuted),
				style.TextColor(shell.TextMuted),
			))
		}
		for _, line := range strings.Split(strings.TrimRight(block.Code, "\n"), "\n") {
			if line == "" {
				line = " "
			}
			ui.Text(line).Style(style.Of(
				style.Font(monoFont),
				style.FontSize(shell.FontSizeBody),
				style.TextColor(shell.Text),
			))
		}
	})
}

// markdownTable draws a table: its header, and its rows under it.
func markdownTable(block markdown.Block) {
	ui.Column().Style(style.Of(
		style.Width(style.Fill),
		style.BorderColor(shell.Border),
		style.BorderWidth(1),
		style.Radius(shell.Radius8),
	)).Children(func() {
		for i, row := range block.Rows {
			head := i == 0
			ui.Row().Style(style.Of(
				style.Width(style.Fill),
				style.Gap(12),
				style.Align(style.Start),
				style.Padding(8, 10),
				style.Background(markdownTableHeadBG),
			)).Children(func() {
				for _, cell := range row {
					cellStyle := style.Of(
						style.FontSize(shell.FontSizeBody),
						style.TextColor(shell.Text),
					)
					if head {
						cellStyle = style.Of(cellStyle, style.FontWeight(style.Bold))
					}
					ui.Column().Style(style.Of(style.Grow(1))).Children(func() {
						markdownSpans(cell.Spans, cellStyle)
					})
				}
			})
			if i < len(block.Rows)-1 {
				ui.Divider()
			}
		}
	})
}
