package desktop

// The pages of the functions the CLI still owns: the watchlist and the pools
// the user edits in place, the securities master, the market snapshots, the
// blocks, the news topics and the quality / acceptance gates. Every one reads
// and writes through the facade; the page only renders.

import (
	"strconv"
	"strings"

	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// pageTitle is static so no async read happens outside the error boundary.
func pageTitle(id string) string {
	switch id {
	case PageMethods:
		return "我的选股方法"
	case PageWatchlist:
		return "自选股"
	case PageParadigms:
		return "范式库"
	case PageSelection:
		return "信号筛选 / 选股结果"
	case PageBlocks:
		return "股票池"
	case PageSettings:
		return "配置"
	default:
		return "页面"
	}
}

// pageHead is the head of a page: its title and the refresh button.
func pageHead(title string, refresh func()) {
	ui.Row().Style(style.Of(
		style.Width(style.Fill),
		style.Gap(12),
		style.Align(style.Center),
	)).Children(func() {
		ui.Text(title).Style(shellSectionTitle)
		ui.Spacer()
		if refresh != nil {
			ui.Button("刷新").OnClick(refresh)
		}
	})
}

// feedbackLine is the line under a form: what the last action said.
func feedbackLine(message *ui.Signal[string], errText *ui.Signal[string]) {
	ui.Show(func() bool { return errText.Get() != "" }, func() {
		ui.Text(func() string { return errText.Get() }).Style(shellErrorText)
	})
	ui.Show(func() bool { return message.Get() != "" }, func() {
		ui.Text(func() string { return message.Get() }).Style(shellMutedText)
	})
}

// noteCard is the card that says why a table is empty or what a page means.
func noteCard(note string) {
	if strings.TrimSpace(note) == "" {
		return
	}
	ui.Column().Style(shellCardStyle).Children(func() {
		ui.Text(note).Style(shellBodyText)
	})
}

// formRow starts a row of a form: the fields the page submits.
func formCard(title, hint string, fields func()) {
	ui.Column().Style(shellCardStyle).Children(func() {
		ui.Text(title).Style(shellSectionTitle)
		if hint != "" {
			ui.Text(hint).Style(shellMutedText)
		}
		fields()
	})
}

// sellDecisionKey keeps For's keys unique when a code appears more than once.
func sellDecisionKey(d SellDecision) string {
	return d.Code + "|" + d.PriceTime + "|" + strconv.Itoa(d.Quantity)
}
