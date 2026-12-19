package desktop

import (
	"fmt"

	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/sjzsdu/tongstock/internal/desktop/shell"
)

// narrowHiddenColumns is the column each list page drops in a narrow
// window, where the sidebar folds (desktop-shell states.md).
var narrowHiddenColumns = map[string]string{
	PageMethods:   "updated",
	PageParadigms: "updated",
	PageSelection: "date",
	PageWatchlist: "added",
	PageBlocks:    "desc",
	PageUniverse:  "updated",
	PageTopics:    "sources",
	PageMarket:    "universe",
}

// narrowHiddenColumn is the key of the column the page hides in a narrow
// window, "" when it hides none.
func narrowHiddenColumn(pageID string) string {
	return narrowHiddenColumns[pageID]
}

// drillCellKey is the cell of a row that names the stock its click drills
// into: the method row carries its ID, the signal and watchlist rows the
// stock code (desktop-shell spec §3). The rows of 范式库 and 股票池 have
// no stock behind them and do not drill down.
func drillCellKey(pageID string) string {
	switch pageID {
	case PageMethods:
		return "id"
	case PageSelection, PageWatchlist, PageUniverse, PageTopics:
		return "code"
	default:
		return ""
	}
}

// listColumnSpec is how one column of a list table lays out in both the
// header row and the data rows: the fixed width it takes, and whether its
// text is long enough that it truncates with the whole text on hover
// (desktop-shell states.md 超长文本列).
type listColumnSpec struct {
	width int
	long  bool
}

// listColumnSpecs are the fixed widths the five list pages share. A column
// outside this table takes listDefaultColumnWidth, so a read model that
// adds one still lines its header up with its rows.
var listColumnSpecs = map[string]listColumnSpec{
	"rank":        {width: 56},
	"code":        {width: 88},
	"action":      {width: 88},
	"score":       {width: 80},
	"version":     {width: 64},
	"health":      {width: 80},
	"side":        {width: 64},
	"status":      {width: 96},
	"reliability": {width: 104},
	"filters":     {width: 72},
	"group":       {width: 120},
	"updated":     {width: 110},
	"date":        {width: 110},
	"added":       {width: 110},
	"id":          {width: 140, long: true},
	"name":        {width: 200, long: true},
	"note":        {width: 220, long: true},
	"desc":        {width: 240, long: true},
	"close":       {width: 90},
	"ma5":         {width: 84},
	"ma10":        {width: 84},
	"ma20":        {width: 84},
	"ma60":        {width: 84},
	"dif":         {width: 84},
	"dea":         {width: 84},
	"macd":        {width: 84},
	"k":           {width: 70},
	"d":           {width: 70},
	"j":           {width: 70},
	"rsi6":        {width: 70},
}

// listDefaultColumnWidth is the width of a column the read model adds that
// listColumnSpecs does not name.
const listDefaultColumnWidth = 120

func listColumnSpecOf(key string) listColumnSpec {
	if spec, ok := listColumnSpecs[key]; ok {
		return spec
	}
	return listColumnSpec{width: listDefaultColumnWidth}
}

// listHeaderStyle is the style of one header label: the same fixed width
// and single-line rule as its cells, so the header and the rows line up.
func listHeaderStyle(key string) style.Attr {
	return style.Of(
		style.Width(listColumnSpecOf(key).width),
		style.SingleLine(true),
		style.FontSize(shell.FontLabel),
		style.FontWeight(style.Bold),
		style.TextColor(shell.TextMuted),
	)
}

// listCell renders one cell: the fixed width of its column, its value on a
// single line, and — for the long text columns states.md names — the whole
// value in a tooltip once the cell truncates it.
func listCell(row PageRow, key string) {
	value := row.Cells[key]
	cell := ui.Text(value).Style(listCellStyle(key))
	if listColumnSpecOf(key).long && value != "" {
		cell.Tooltip(value)
	}
}

// listCellStyle is the style of one cell: the fixed width of its column so
// it lines up with the header, and the keying columns (ID, code) keep their
// place in a mono face, as states.md asks.
func listCellStyle(key string) style.Attr {
	spec := listColumnSpecOf(key)
	s := style.Of(
		style.Width(spec.width),
		style.SingleLine(true),
		style.FontSize(shell.FontBody),
		style.TextColor(shell.Text),
	)
	if key == "id" || key == "code" {
		s = style.Of(
			style.Width(spec.width),
			style.SingleLine(true),
			style.FontSize(shell.FontBody),
			style.TextColor(shell.Text),
			style.Font(monoFont),
		)
	}
	return s
}

// listVisibleColumns drops the column the page hides in a narrow window
// (desktop-shell states.md) and keeps the rest in order.
func listVisibleColumns(pageID string, cols []PageColumn) []PageColumn {
	hidden := narrowHiddenColumn(pageID)
	if hidden == "" || windowWidth() >= shell.NarrowWidth {
		return cols
	}
	out := make([]PageColumn, 0, len(cols))
	for _, c := range cols {
		if c.Key != hidden {
			out = append(out, c)
		}
	}
	return out
}

// pageTable renders a table from a read model the page already holds. It is
// the same layout as the list pages, so a page that adds a tool above its
// table still lines up.
func pageTable(columns []PageColumn, rows func() []PageRow, pageID string, navigate func(string)) {
	pageTableWith(false, columns, rows, pageID, navigate)
}

// pageTableFill is pageTable in a card that takes the rest of the column, so
// that a long table scrolls inside the window instead of pushing the page
// past it. The tab panels use it.
func pageTableFill(columns []PageColumn, rows func() []PageRow, pageID string, navigate func(string)) {
	pageTableWith(true, columns, rows, pageID, navigate)
}

func pageTableWith(fill bool, columns []PageColumn, rows func() []PageRow, pageID string, navigate func(string)) {
	ui.Show(func() bool { return len(rows()) > 0 }, func() {
		card := ui.Column().Style(shellCardStyle)
		if fill {
			card = card.Style(style.Grow(1), style.MinHeight(0))
		}
		card.Children(func() {
			ui.Row().Style(style.Of(style.Width(style.Fill), style.Gap(12), style.Padding(0, 8))).Children(func() {
				ui.For(func() []PageColumn { return listVisibleColumns(pageID, columns) },
					func(c PageColumn) string { return c.Key },
					func(c PageColumn) {
						ui.Text(c.Label).Style(listHeaderStyle(c.Key))
					})
			})
			ui.ScrollView().Style(style.Of(style.Width(style.Fill), style.Grow(1), style.Gap(4))).Children(func() {
				ui.For(rows, func(r PageRow) string {
					return rowKey(r)
				}, func(r PageRow) {
					row := ui.Row().Style(style.Of(style.Width(style.Fill), style.Gap(12), style.Padding(4, 8)))
					if key := drillCellKey(pageID); key != "" && navigate != nil {
						if code := r.Cells[key]; code != "" {
							row = row.OnClick(func() { navigate(shell.StockPath(code)) })
						}
					}
					row.Children(func() {
						ui.For(func() []PageColumn { return listVisibleColumns(pageID, columns) },
							func(c PageColumn) string { return c.Key },
							func(c PageColumn) {
								listCell(r, c.Key)
							})
					})
				})
			})
		})
	})
}

// rowKey keys a row by the cell that names it: the block of a membership
// row, then the ID, the code or the date the page shows.
func rowKey(row PageRow) string {
	if block := row.Cells["block"]; block != "" {
		return "block:" + block + "/" + row.Cells["code"]
	}
	for _, key := range []string{"id", "code", "name", "check", "rank", "date"} {
		if value := row.Cells[key]; value != "" {
			return key + ":" + value
		}
	}
	return fmt.Sprintf("%v", row.Cells)
}
