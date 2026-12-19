package desktop

import (
	"fmt"

	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// financeStat is one figure of the finance grids.
type financeStat struct{ label, value string }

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
			ui.Text(err.Error()).Style(shellErrorText)
			ui.Button("重试").OnClick(reset)
		}, func() {
			ui.Loading(func() { ui.Text("正在读取财务数据…").Style(shellMutedText) }, func() {
				ui.Row().Style(style.Of(style.Width(style.Fill), style.Gap(8), style.Wrap(true))).Children(func() {
					ui.For(func() []financeStat { return keyFinanceStats(data.finance.Get()) },
						func(stat financeStat) string { return stat.label },
						func(stat financeStat) { miniStat(stat.label, stat.value) })
				})
			})
		})
	})
}

// stockFinancePanel is 财务: the finance snapshot as a grid of figures.
func stockFinancePanel(data *stockTabData) {
	tabColumn(func() {
		ui.Errored(func(err error, reset func()) {
			ui.Text(err.Error()).Style(shellErrorText)
			ui.Button("重试").OnClick(reset)
		}, func() {
			ui.Loading(func() { ui.Text("正在读取财务数据…").Style(shellMutedText) }, func() {
				ui.Row().Style(style.Of(style.Width(style.Fill), style.Align(style.Center), style.Gap(8))).Children(func() {
					ui.Text("财务摘要").Style(shellSectionTitle)
					ui.Spacer()
					ui.Text(func() string { return financeSourceLine(data.finance.Get()) }).Style(shellMutedText)
				})
				ui.Row().Style(style.Of(style.Width(style.Fill), style.Gap(10), style.Wrap(true))).Children(func() {
					ui.For(func() []financeStat { return financeStats(data.finance.Get()) },
						func(stat financeStat) string { return stat.label },
						func(stat financeStat) { miniStat(stat.label, stat.value) })
				})
				ui.Text("单位为交易所披露口径（万股 / 万元 / 元）；逐季明细见 F10 财务分析。").Style(shellMutedText)
			})
		})
	})
}

// keyFinanceStats are the four figures of the 概览 summary.
func keyFinanceStats(v FinanceView) []financeStat {
	if v.Code == "" {
		return nil
	}
	return []financeStat{
		{"净资产", fmt.Sprintf("%.2f 万元", v.JingZiChan)},
		{"净利润", fmt.Sprintf("%.2f 万元", v.JingLiRun)},
		{"每股净资产", fmt.Sprintf("%.2f 元", v.MeiGuJingZiChan)},
		{"总股本", fmt.Sprintf("%.2f 万股", v.ZongGuBen)},
	}
}

// financeStats are the figures of the finance tab, in reading order.
func financeStats(v FinanceView) []financeStat {
	return []financeStat{
		{"总股本", fmt.Sprintf("%.2f 万股", v.ZongGuBen)},
		{"流通股本", fmt.Sprintf("%.2f 万股", v.LiuTongGuBen)},
		{"总资产", fmt.Sprintf("%.2f 万元", v.ZongZiChan)},
		{"净资产", fmt.Sprintf("%.2f 万元", v.JingZiChan)},
		{"主营收入", fmt.Sprintf("%.2f 万元", v.ZhuYingShouRu)},
		{"净利润", fmt.Sprintf("%.2f 万元", v.JingLiRun)},
		{"每股净资产", fmt.Sprintf("%.2f 元", v.MeiGuJingZiChan)},
		{"股东人数", fmt.Sprintf("%.0f 人", v.GuDongRenShu)},
	}
}
