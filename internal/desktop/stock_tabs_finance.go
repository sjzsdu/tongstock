package desktop

import (
	"fmt"
	"math"

	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/sjzsdu/tongstock/internal/desktop/shell"
)

// financeStat is one figure of the finance grids. warn marks a risk
// figure, which is shown in amber; everything else stays neutral.
type financeStat struct {
	label, value, tooltip string
	warn                  bool
}

// financeGroup is one card of the 财务 tab: a title, its figures and an
// optional line under them.
type financeGroup struct {
	title, note string
	rows        []financeStat
}

// financeHeroItem is one large figure of a strip.
type financeHeroItem struct {
	label, value, note, tooltip string
	warn                        bool
}

// financeTone is the color of a finance figure: amber for a risk figure,
// neutral text for all the others. Red and green keep the direction of the
// price (ADR-0001).
func financeTone(warn bool) style.Color {
	if warn {
		return shell.StatusAttention
	}
	return shell.Text
}

func financeSourceLine(v FinanceView) string {
	source := v.Source
	if source == "" {
		source = "未知来源"
	}
	date := v.DataDate
	if date == "" {
		date = v.UpdatedDate
	}
	return "来源：" + source + " · 数据日期 " + orDash(date)
}

// stockFinanceSummary is the finance card of 概览. It reads the same page
// scoped Async as the 财务 tab, so the overview asks for finance once.
func stockFinanceSummary(data *stockTabData) {
	if data.extra == nil {
		ui.Column().Style(shellCardStyle).Children(func() {
			ui.Text("财务摘要").Style(shellSectionTitle)
			ui.Text(func() string {
				d := data.detail.Get()
				switch {
				case d.FinanceError != "":
					return "财务数据：读取失败（" + d.FinanceError + "）"
				case d.FinanceAvailable:
					return "财务数据：可用"
				default:
					return "财务数据：暂不可用"
				}
			}).Style(shellBodyText)
		})
		return
	}
	ui.Column().Style(shellCardStyle).Children(func() {
		ui.Row().Style(style.Of(style.Width(style.Fill), style.Align(style.Center), style.Gap(8))).Children(func() {
			ui.Text("财务摘要").Style(shellSectionTitle)
			ui.Spacer()
			ui.Text(func() string { return financeSourceLine(data.finance.Get()) }).Style(shellMutedText)
		})
		ui.Errored(func(err error, reset func()) {
			ErrorState(err, reset)
		}, func() {
			ui.Loading(func() { LoadingRows(2) }, func() {
				ui.Row().Style(style.Of(style.Width(style.Fill), style.Gap(8), style.Wrap(true))).Children(func() {
					ui.For(func() []financeStat { return keyFinanceStats(data.finance.Get(), data.detail.Get().Price) },
						func(stat financeStat) string { return stat.label },
						func(stat financeStat) {
							miniStatColored(stat.label, func() string { return stat.value }, financeTone(stat.warn))
						})
				})
			})
		})
	})
}

// stockFinancePanel is 财务: the four headline figures, then the same
// figures grouped the way they are read — shares, balance sheet, profit.
func stockFinancePanel(data *stockTabData) {
	tabColumn(func() {
		aiInterpretButton(data.interpreter, aiReadRequest{
			Tab:      "财务",
			Label:    "解读这些财务数据",
			Title:    func() string { return aiReadSessionTitle(data.sources.code, "财务") },
			Navigate: data.navigate,
			Subject:  func() string { return financeSubject(data.finance.Get()) },
			Instruction: func() string {
				return "这些财务数据说明公司什么状况？用户最该关注哪一项，为什么？"
			},
		}, &data.aiReads)
		ui.Row().Style(style.Of(style.Width(style.Fill), style.Align(style.Center), style.Gap(8))).Children(func() {
			ui.Text("财务摘要").Style(shellSectionTitle)
			ui.Spacer()
			ui.Text(func() string { return financeSourceLine(data.finance.Get()) }).Style(shellMutedText)
		})
		ui.Errored(func(err error, reset func()) {
			ErrorState(err, reset)
		}, func() {
			ui.Loading(func() { LoadingRows(3) }, func() {
				ui.Show(func() bool { return data.finance.Get().Code == "" }, func() {
					noteCard("没有这只股票的财务快照；联网后刷新会从通达信读取。")
				})
				ui.Show(func() bool { return data.finance.Get().Code != "" }, func() {
					ui.ScrollView().Style(style.Of(
						style.Width(style.Fill), style.Grow(1), style.MinHeight(0),
					)).Children(func() {
						ui.Column().Style(style.Of(style.Width(style.Fill), style.Gap(shell.Space12))).Children(func() {
							financeHero(financeHighlights(data.finance.Get(), data.detail.Get().Price))
							ui.Row().Style(style.Of(style.Width(style.Fill), style.Gap(shell.Space12), style.Wrap(true))).Children(func() {
								for _, group := range financeGroups(data.finance.Get(), data.detail.Get().Price) {
									financeCard(group)
								}
							})
							ui.Text("单位为交易所披露口径：股本为万股，金额为万元，每股指标为元。" +
								"比率由同一份快照计算；逐季明细见 F10 财务分析。").Style(shellMutedText)
						})
					})
				})
			})
		})
	})
}

// financeHighlights are the four headline figures of the tab.
func financeHighlights(v FinanceView, price float64) []financeHeroItem {
	if v.Code == "" {
		return nil
	}
	d := financeDerivedOf(v, price)
	return []financeHeroItem{
		{label: "净资产", value: formatYi(v.JingZiChan), note: "每股 " + formatYuan(v.MeiGuJingZiChan), warn: v.JingZiChan < 0},
		{label: "净利润", value: formatYi(v.JingLiRun), note: "每股收益 " + d.eps()},
		{label: "资产负债率", value: d.ratio(d.debtRatio), note: "总资产 " + formatYi(v.ZongZiChan), warn: v.ZongZiChan > 0 && d.debtRatio > 100},
		{label: "净利率", value: d.ratio(d.netMargin), note: "主营收入 " + formatYi(v.ZhuYingShouRu)},
	}
}

// financeDerived holds the ratios the tab works out of one snapshot.
type financeDerived struct {
	debtRatio, netMargin, epsValue, floatRatio, price, meiGuJingZiChan float64
}

func (d financeDerived) ratio(v float64) string {
	if v == math.MaxFloat64 || math.IsInf(v, 0) || math.IsNaN(v) {
		return "—"
	}
	return fmt.Sprintf("%.2f%%", v)
}

func (d financeDerived) eps() string {
	if math.IsInf(d.epsValue, 0) || math.IsNaN(d.epsValue) {
		return "—"
	}
	return formatYuan(d.epsValue)
}

// financeDerivedOf works the ratios out; a missing denominator becomes
// MaxFloat64 so the reader sees a dash, not a wrong zero.
func financeDerivedOf(v FinanceView, price float64) financeDerived {
	d := financeDerived{
		debtRatio: math.MaxFloat64, netMargin: math.MaxFloat64,
		epsValue: math.MaxFloat64, floatRatio: math.MaxFloat64,
		price: price, meiGuJingZiChan: v.MeiGuJingZiChan,
	}
	if v.ZongZiChan != 0 {
		d.debtRatio = (v.ZongZiChan - v.JingZiChan) / v.ZongZiChan * 100
	}
	if v.ZhuYingShouRu != 0 {
		d.netMargin = v.JingLiRun / v.ZhuYingShouRu * 100
	}
	if v.ZongGuBen != 0 {
		d.epsValue = v.JingLiRun / v.ZongGuBen
	}
	if v.ZongGuBen != 0 {
		d.floatRatio = v.LiuTongGuBen / v.ZongGuBen * 100
	}
	return d
}

// pe writes the 市盈率 (price to earnings) of the snapshot.
func (d financeDerived) pe() string {
	if d.price <= 0 || d.epsValue <= 0 || math.IsInf(d.epsValue, 0) || math.IsNaN(d.epsValue) || d.epsValue == math.MaxFloat64 {
		return "—"
	}
	return fmt.Sprintf("%.2f", d.price/d.epsValue)
}

// pb writes the 市净率 (price to book) of the snapshot.
func (d financeDerived) pb() string {
	if d.price <= 0 || d.meiGuJingZiChan <= 0 || math.IsInf(d.meiGuJingZiChan, 0) || math.IsNaN(d.meiGuJingZiChan) {
		return "—"
	}
	return fmt.Sprintf("%.2f", d.price/d.meiGuJingZiChan)
}

// financeGroups are the three cards of the tab, in reading order: the
// shares, the balance sheet and the profit.
func financeGroups(v FinanceView, price float64) []financeGroup {
	if v.Code == "" {
		return nil
	}
	d := financeDerivedOf(v, price)
	negEquity := v.JingZiChan < 0
	highDebt := v.ZongZiChan > 0 && d.debtRatio > 100
	return []financeGroup{
		{title: "股本结构", rows: []financeStat{
			{label: "总股本", value: fmt.Sprintf("%.2f 万股", v.ZongGuBen)},
			{label: "流通股本", value: fmt.Sprintf("%.2f 万股", v.LiuTongGuBen)},
			{label: "流通比例", value: d.ratio(d.floatRatio)},
			{label: "股东人数", value: fmt.Sprintf("%.0f 人", v.GuDongRenShu)},
		}},
		{title: "资产负债", rows: []financeStat{
			{label: "总资产", value: formatYi(v.ZongZiChan)},
			{label: "净资产", value: formatYi(v.JingZiChan), warn: negEquity},
			{label: "资产负债率", value: d.ratio(d.debtRatio), warn: highDebt},
			{label: "每股净资产", value: formatYuan(v.MeiGuJingZiChan)},
			{label: "市净率", value: d.pb()},
		}},
		{title: "经营盈利", rows: []financeStat{
			{label: "主营收入", value: formatYi(v.ZhuYingShouRu)},
			{label: "净利润", value: formatYi(v.JingLiRun)},
			{label: "净利率", value: d.ratio(d.netMargin)},
			{label: "每股收益", value: d.eps()},
			{label: "市盈率", value: d.pe()},
		}},
	}
}

// financeHero is the strip of the headline figures.
func financeHero(items []financeHeroItem) {
	if len(items) == 0 {
		return
	}
	ui.Row().Style(style.Of(
		style.Width(style.Fill),
		style.Background(shell.Surface),
		style.BorderColor(shell.Border), style.BorderWidth(1),
		style.Radius(shell.Radius10),
		style.Padding(10, 14),
		style.Gap(shell.Space20),
		style.Wrap(true),
	)).Children(func() {
		for _, item := range items {
			ui.Column().Style(style.Of(style.Grow(1), style.MinWidth(150), style.Gap(2))).Children(func() {
				label := ui.Text(item.label).Style(style.Of(
					style.FontSize(shell.FontLabel), style.TextColor(shell.TextMuted),
				))
				if item.tooltip != "" {
					label.Tooltip(item.tooltip)
				}
				ui.Text(item.value).Style(style.Of(
					style.FontSize(shell.FontSection), style.FontWeight(style.Bold),
					style.TextColor(financeTone(item.warn)), style.Font(monoFont),
				))
				if item.note != "" {
					ui.Text(item.note).Style(shellMutedText)
				}
			})
		}
	})
}

// financeCard is one group of figures: the label on the left, the value on
// the right of the line.
func financeCard(group financeGroup) {
	ui.Column().Style(style.Of(
		style.Grow(1), style.MinWidth(260), style.MaxWidth(560),
		style.Background(shell.Surface),
		style.BorderColor(shell.Border), style.BorderWidth(1),
		style.Radius(shell.Radius10), style.Padding(12), style.Gap(6),
	)).Children(func() {
		ui.Text(group.title).Style(shellSectionTitle)
		for _, row := range group.rows {
			ui.Row().Style(style.Of(
				style.Width(style.Fill), style.Gap(shell.Space8), style.Align(style.Center),
			)).Children(func() {
				lbl := ui.Text(row.label).Style(shellMutedText)
				if row.tooltip != "" {
					lbl.Tooltip(row.tooltip)
				}
				ui.Spacer()
				ui.Text(row.value).Style(style.Of(shellMonoText, style.TextColor(financeTone(row.warn))))
			})
		}
		if group.note != "" {
			ui.Text(group.note).Style(shellMutedText)
		}
	})
}

// formatYi writes an amount given in 万元, in 亿元 once it is large.
func formatYi(wan float64) string {
	if wan == 0 {
		return "—"
	}
	if math.Abs(wan) >= 10000 {
		return fmt.Sprintf("%.2f 亿元", wan/10000)
	}
	return fmt.Sprintf("%.2f 万元", wan)
}

// formatYuan writes a price or a per-share figure.
func formatYuan(v float64) string {
	if math.IsInf(v, 0) || math.IsNaN(v) || v == 0 || v == math.MaxFloat64 {
		return "—"
	}
	return fmt.Sprintf("%.3f 元", v)
}

// keyFinanceStats are the four figures of the 概览 summary.
func keyFinanceStats(v FinanceView, price float64) []financeStat {
	if v.Code == "" {
		return nil
	}
	d := financeDerivedOf(v, price)
	return []financeStat{
		{label: "净资产", value: formatYi(v.JingZiChan), warn: v.JingZiChan < 0},
		{label: "净利润", value: formatYi(v.JingLiRun)},
		{label: "每股净资产", value: formatYuan(v.MeiGuJingZiChan)},
		{label: "市盈率", value: d.pe()},
		{label: "市净率", value: d.pb()},
		{label: "总股本", value: fmt.Sprintf("%.2f 万股", v.ZongGuBen)},
	}
}
