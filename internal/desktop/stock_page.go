package desktop

import (
	"context"
	"fmt"
	"strings"

	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/sjzsdu/tongstock/internal/desktop/shell"
)

// StockDetailService is what the detail page of a stock reads: its quote
// and the availability of its finance snapshot, and the daily bars of its
// chart.
type StockDetailService interface {
	StockDetail(ctx context.Context, code string) (StockDetail, error)
	DailyKlines(ctx context.Context, code string) (KlineSeries, error)
}

// StockDetailPage mounts the detail page of one stock in the shell: its
// quote, the daily chart, what the finance snapshot holds and the note of
// the decision (desktop-shell spec §3). A sub-read that fails is said in
// its own line, in red: the page around it still shows.
func StockDetailPage(svc StockDetailService, navigate func(string)) shell.Page {
	return func(code string) {
		code = strings.TrimSpace(code)
		detail := ui.NewAsync(func() string { return code }, func(ctx context.Context, c string) (StockDetail, error) {
			return svc.StockDetail(ctx, c)
		})
		bars := ui.NewAsync(func() string { return code }, func(ctx context.Context, c string) (KlineSeries, error) {
			return svc.DailyKlines(ctx, c)
		})

		ui.Column().Style(shellPageStyle).Children(func() {
			ui.Errored(func(err error, reset func()) {
				ui.Text("查询失败：" + err.Error()).Style(shellErrorText)
				ui.Button("重试").OnClick(reset)
			}, func() {
				ui.Loading(func() {
					ui.Text("正在读取个股数据…").Style(shellMutedText)
				}, func() {
					stockQuoteHeader(detail, code, navigate)
					stockSubDataError(detail)
					stockQuoteGrid(detail)
					stockDailyChart(detail, bars)
					stockFinanceCard(detail)
					stockDecisionCard(detail)
				})
			})
		})
	}
}

// stockQuoteHeader is the head of the detail page: the name and the code
// of the stock, its price in large type and the change with its sign, in
// the color of the market (涨红跌绿, the rule of ADR-0001).
func stockQuoteHeader(detail *ui.Async[StockDetail], code string, navigate func(string)) {
	ui.Row().Style(style.Of(
		style.Width(style.Fill),
		style.Gap(14),
		style.Align(style.Center),
	)).Children(func() {
		ui.Text(func() string { return detail.Get().Name }).Style(style.Of(
			style.FontSize(18),
			style.FontWeight(style.Bold),
			style.TextColor(shell.Text),
		))
		ui.Text(func() string { return detail.Get().Code }).Style(style.Of(
			style.FontSize(shell.FontMuted),
			style.TextColor(shell.TextMuted),
			style.Font(monoFont),
		))
		ui.Text(func() string { d := detail.Get(); return fmt.Sprintf("%.2f", d.Price) }).Style(style.Of(
			style.FontSize(30),
			style.FontWeight(style.Bold),
			style.TextColor(func() style.Color { return quoteColor(detail.Get()) }),
			style.Font(monoFont),
		))
		ui.Text(func() string { d := detail.Get(); return fmt.Sprintf("%+.2f%%", d.ChangePct) }).Style(style.Of(
			style.FontSize(shell.FontBody),
			style.FontWeight(style.Bold),
			style.TextColor(func() style.Color { return quoteColor(detail.Get()) }),
			style.Font(monoFont),
		))
		ui.Text(func() string { d := detail.Get(); return fmt.Sprintf("%+.2f", d.Price-d.LastClose) }).Style(style.Of(
			style.FontSize(shell.FontBody),
			style.TextColor(func() style.Color { return quoteColor(detail.Get()) }),
			style.Font(monoFont),
		))
		ui.Spacer()
		ui.Show(func() bool { return windowWidth() >= shell.NarrowWidth }, func() {
			viewKLineButton(code, navigate)
		})
	})
	// In a narrow window the head has no room for the button: it goes
	// under the quote.
	ui.Show(func() bool { return windowWidth() < shell.NarrowWidth }, func() {
		ui.Row().Children(func() { viewKLineButton(code, navigate) })
	})
}

// viewKLineButton goes to the K-line page of the stock.
func viewKLineButton(code string, navigate func(string)) {
	if navigate == nil {
		return
	}
	ui.Button("查看 K 线").OnClick(func() { navigate(shell.ChartPath(code)) })
}

// quoteColor is the color of a price: red when it rose, green when it
// fell, the neutral color when it did not move (desktop-shell spec §4).
func quoteColor(d StockDetail) style.Color {
	switch {
	case d.ChangePct > 0:
		return shell.PriceUp
	case d.ChangePct < 0:
		return shell.PriceDown
	default:
		return shell.PriceFlat
	}
}

// stockSubDataError says which of the sub-reads of the quote failed, in
// its own line: the page around it still shows (desktop-shell states.md).
func stockSubDataError(detail *ui.Async[StockDetail]) {
	ui.Show(func() bool {
		d := detail.Get()
		return d.KlineError != "" || d.FinanceError != ""
	}, func() {
		ui.Text(func() string {
			d := detail.Get()
			return fmt.Sprintf("子数据读取失败：日K[%s] 财务[%s]", orDash(d.KlineError), orDash(d.FinanceError))
		}).Style(shellErrorText)
	})
}

// stockQuoteGrid is the grid of the quote: 今开 / 最高 / 最低 / 昨收 /
// 成交量 / 数据日期.
func stockQuoteGrid(detail *ui.Async[StockDetail]) {
	ui.For(func() [][]quoteCell {
		return chunkQuoteCells(quoteCells(detail.Get()), quoteGridColumns(windowWidth()))
	}, func(row []quoteCell) string { return row[0].label },
		func(row []quoteCell) {
			ui.Row().Style(style.Of(style.Width(style.Fill), style.Gap(10))).Children(func() {
				for _, cell := range row {
					ui.Column().Style(style.Of(
						style.Grow(1),
						style.Background(shell.Surface),
						style.BorderColor(shell.Border),
						style.BorderWidth(1),
						style.Radius(8),
						style.Padding(10, 12),
						style.Gap(4),
					)).Children(func() {
						ui.Text(cell.label).Style(style.Of(
							style.FontSize(shell.FontLabel),
							style.TextColor(shell.TextMuted),
						))
						ui.Text(cell.value).Style(shellMonoText)
					})
				}
			})
		})
}

// quoteCell is one field of the quote grid.
type quoteCell struct {
	label string
	value string
}

// quoteCells are the fields of the quote grid, in the order the design
// shows them.
func quoteCells(d StockDetail) []quoteCell {
	return []quoteCell{
		{"今开", fmt.Sprintf("%.2f", d.Open)},
		{"最高", fmt.Sprintf("%.2f", d.High)},
		{"最低", fmt.Sprintf("%.2f", d.Low)},
		{"昨收", fmt.Sprintf("%.2f", d.LastClose)},
		{"成交量", formatVolume(d.Volume)},
		{"数据日期", orDash(d.DataDate)},
	}
}

// chunkQuoteCells splits the fields of the grid into the rows of the
// columns the window has room for.
func chunkQuoteCells(cells []quoteCell, columns int) [][]quoteCell {
	if columns < 1 {
		columns = 1
	}
	var rows [][]quoteCell
	for i := 0; i < len(cells); i += columns {
		rows = append(rows, cells[i:min(i+columns, len(cells))])
	}
	return rows
}

// quoteGridColumns is the number of columns the quote grid shows: six in a
// window wide enough for them, three in a middle one and two in a narrow
// one, where the sidebar folds into an icon column as well
// (desktop-shell states.md: the grid goes from three columns to two when
// the window narrows).
func quoteGridColumns(windowWidth float32) int {
	switch {
	case windowWidth >= 1280:
		return 6
	case windowWidth >= shell.NarrowWidth:
		return 3
	default:
		return 2
	}
}

// formatVolume writes the volume of a stock in 手, in 万手 when there are
// many of them.
func formatVolume(volume float64) string {
	if volume >= 10000 {
		return fmt.Sprintf("%.2f 万手", volume/10000)
	}
	return fmt.Sprintf("%.0f 手", volume)
}

// stockDailyChart is the daily chart of the stock, with the date of the
// data and how fresh it is above it.
func stockDailyChart(detail *ui.Async[StockDetail], bars *ui.Async[KlineSeries]) {
	hint := ui.NewSignal("")
	ui.Column().Style(shellCardStyle).Children(func() {
		periodChips(hint)
		ui.Text(func() string {
			d := detail.Get()
			return "数据日期 " + orDash(d.DataDate) + " · 新鲜度 " + freshnessText(d.Freshness)
		}).Style(shellMutedText)
		ui.Show(func() bool { return hint.Get() != "" }, func() {
			ui.Text(func() string { return hint.Get() }).Style(shellMutedText)
		})
		ui.Errored(func(err error, reset func()) {
			ui.Text("日K 读取失败：" + err.Error()).Style(shellErrorText)
			ui.Button("重试").OnClick(reset)
		}, func() {
			ui.Loading(func() {
				ui.Text("正在读取日K…").Style(shellMutedText)
			}, func() {
				klinePlot(bars, 300, false)
			})
		})
	})
}

// stockFinanceCard says what the finance snapshot holds: the read model
// knows only whether it is there (desktop-shell spec §3: the amounts are a
// later stage).
func stockFinanceCard(detail *ui.Async[StockDetail]) {
	ui.Column().Style(shellCardStyle).Children(func() {
		ui.Text("财务快照").Style(shellSectionTitle)
		ui.Text(func() string {
			d := detail.Get()
			switch {
			case d.FinanceError != "":
				return "财务数据：读取失败（" + d.FinanceError + "）"
			case d.FinanceAvailable:
				return "财务数据：可用"
			default:
				return "财务数据：暂不可用"
			}
		}).Style(style.Of(
			style.FontSize(shell.FontBody),
			style.TextColor(func() style.Color { return financeColor(detail.Get()) }),
		))
		ui.Text("金额明细（营收 / 净利 / ROE 等）需扩展 StockDetail 读模型，属后续阶段。").Style(shellMutedText)
	})
}

// financeColor is the color of the state of the finance snapshot.
func financeColor(d StockDetail) style.Color {
	switch {
	case d.FinanceError != "":
		return shell.StatusBlocked
	case d.FinanceAvailable:
		return shell.StatusOK
	default:
		return shell.TextMuted
	}
}

// stockDecisionCard is the note of the decision: why the data is what it
// is, in the words of the engine.
func stockDecisionCard(detail *ui.Async[StockDetail]) {
	ui.Column().Style(shellCardStyle).Children(func() {
		ui.Text("决策说明").Style(shellSectionTitle)
		ui.Text(func() string {
			reason := strings.TrimSpace(detail.Get().Reason)
			if reason == "" {
				return "暂无决策说明。"
			}
			return reason
		}).Style(shellBodyText)
	})
}

// freshnessText is the state of the data in the words of the design.
func freshnessText(freshness string) string {
	switch freshness {
	case "fresh":
		return "新鲜"
	case "stale":
		return "注意"
	default:
		return orDash(freshness)
	}
}

// orDash is the text of a value that is not there.
func orDash(text string) string {
	if text == "" {
		return "—"
	}
	return text
}

// windowWidth is the width of the window the page shows in.
func windowWidth() float32 {
	return ui.Current().Size().Get().Width
}
