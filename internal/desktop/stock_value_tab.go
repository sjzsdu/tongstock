package desktop

import (
	"fmt"
	"math"

	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/sjzsdu/tongstock/internal/desktop/shell"
)

// stockValuePanel is 价值分析: valuation, quality and structure metrics of
// the stock, plus a side-by-side comparison of several valuation methods'
// per-share estimates against the current price.
func stockValuePanel(data *stockTabData) {
	tabColumn(func() {
		ui.ScrollView().Style(style.Of(
			style.Width(style.Fill), style.Grow(1), style.MinHeight(0),
		)).Children(func() {
			ui.Column().Style(style.Of(style.Width(style.Fill), style.Gap(12))).Children(func() {
				valueIntro()
				aiInterpretButton(data.interpreter, aiReadRequest{
					Tab:      "价值分析",
					Label:    "解读这份价值分析",
					Title:    func() string { return aiReadSessionTitle(data.sources.code, "价值分析") },
					Navigate: data.navigate,
					Subject:  func() string { return valueSubject(data.finance.Get(), data.detail.Get(), data.xdxr.Get()) },
					Instruction: func() string {
						return "这份价值分析说明什么？当前价格相对内在价值处于什么位置，用户最该关注哪一项？"
					},
				}, &data.aiReads)
				ui.Errored(func(err error, reset func()) {
					ErrorState(err, reset)
				}, func() {
					ui.Loading(func() { LoadingRows(3) }, func() {
						ui.Dynamic(func() {
							v := data.finance.Get()
							d := data.detail.Get()
							price := d.Price
							rows := data.xdxr.Get()
							valueHero(v, price)
							valueMetricsCards(v, price, rows)
							valueMethodsCard(v, price, rows)
							valueCaveat()
						})
					})
				})
			})
		})
	})
}

// valueIntro is the one-line framing of the tab, shown as a tooltip.
func valueIntro() {
	ui.Row().Style(style.Of(style.Width(style.Fill), style.Gap(shell.Space8), style.Align(style.Center))).Children(func() {
		helpMark("价值分析：把财务数据、盈利能力和价格放在一起读，并用多种估值方法估算每股内在价值，与现价对比。")
	})
}

// valueHero is the strip of the headline figures of the value reading.
func valueHero(v FinanceView, price float64) {
	d := financeDerivedOf(v, price)
	graham := valueGraham(d)
	margin := valueMarginOfSafety(graham, price)
	hero := []financeHeroItem{
		{label: "现价", value: formatYuan(price), tooltip: "当前交易价格"},
		{label: "市盈率 PE", value: d.pe(), tooltip: "价格 / 每股收益"},
		{label: "市净率 PB", value: d.pb(), tooltip: "价格 / 每股净资产"},
		{label: "盈利收益率", value: valueEarningsYield(d), tooltip: "每股收益 / 价格"},
	}
	if graham > 0 {
		hero = append(hero, financeHeroItem{
			label: "格雷厄姆数", value: formatYuan(graham),
			tooltip: "sqrt(22.5 × EPS × BVPS)",
		})
	}
	if margin != math.MaxFloat64 {
		warn := margin < 0
		hero = append(hero, financeHeroItem{
			label: "安全边际", value: fmt.Sprintf("%+.2f%%", margin),
			tooltip: "相对格雷厄姆数", warn: warn,
		})
	}
	financeHero(hero)
}

// valueMetricsCards are the three cards of the tab: valuation, quality
// and structure.
func valueMetricsCards(v FinanceView, price float64, rows []XdxrRow) {
	if v.Code == "" {
		noteCard("没有这只股票的财务快照；联网后刷新会从通达信读取。")
		return
	}
	d := financeDerivedOf(v, price)
	roe := valueROE(v)
	ui.Row().Style(style.Of(style.Width(style.Fill), style.Gap(shell.Space12), style.Wrap(true))).Children(func() {
		financeCard(financeGroup{title: "估值指标", rows: []financeStat{
			{label: "市盈率 PE", value: d.pe(), tooltip: "价格 / 每股收益"},
			{label: "市净率 PB", value: d.pb(), tooltip: "价格 / 每股净资产"},
			{label: "盈利收益率", value: valueEarningsYield(d), tooltip: "每股收益 / 价格"},
			{label: "每股收益", value: d.eps(), tooltip: "净利润 / 总股本"},
			{label: "每股净资产", value: formatYuan(v.MeiGuJingZiChan), tooltip: "净资产 / 总股本"},
			{label: "股息率", value: valueDividendYield(v, price, latestDividendPerShare(rows)), tooltip: "每股分红 / 现价"},
		}})
		financeCard(financeGroup{title: "质量指标", rows: []financeStat{
			{label: "净资产收益率 ROE", value: roe, tooltip: "净利润 / 净资产"},
			{label: "净利率", value: d.ratio(d.netMargin), tooltip: "净利润 / 主营收入"},
			{label: "资产负债率", value: d.ratio(d.debtRatio), warn: v.ZongZiChan > 0 && d.debtRatio > 100, tooltip: "(总资产 - 净资产) / 总资产"},
			{label: "净利润", value: formatYi(v.JingLiRun), tooltip: "报告期净利润"},
			{label: "主营收入", value: formatYi(v.ZhuYingShouRu), tooltip: "报告期主营收入"},
		}})
		financeCard(financeGroup{title: "结构与价格", rows: []financeStat{
			{label: "现价", value: formatYuan(price), tooltip: "当前交易价格"},
			{label: "总市值", value: formatYi(v.ZongGuBen * price), tooltip: "总股本 × 现价"}, // 万股 × 元 = 万元
			{label: "总股本", value: fmt.Sprintf("%.2f 万股", v.ZongGuBen), tooltip: "总股本"},
			{label: "流通股本", value: fmt.Sprintf("%.2f 万股", v.LiuTongGuBen), tooltip: "流通股本"},
			{label: "股东人数", value: fmt.Sprintf("%.0f 人", v.GuDongRenShu), tooltip: "股东人数"},
			{label: "格雷厄姆数", value: func() string {
				g := valueGraham(d)
				if g <= 0 {
					return "—"
				}
				return formatYuan(g)
			}(), tooltip: "sqrt(22.5 × EPS × BVPS)"},
		}})
	})
	ui.Row().Style(style.Of(style.Width(style.Fill), style.Gap(shell.Space8), style.Align(style.Center))).Children(func() {
		helpMark("单位为交易所披露口径：股本为万股，金额为万元，每股指标为元。比率由同一份快照计算；逐季明细与多年趋势见「财务」与 F10。")
	})
}

// valueMethodsCard compares several valuation methods' per-share estimates.
func valueMethodsCard(v FinanceView, price float64, rows []XdxrRow) {
	if v.Code == "" {
		return
	}
	d := financeDerivedOf(v, price)
	eps := d.epsValue
	if math.IsInf(eps, 0) || math.IsNaN(eps) || eps == math.MaxFloat64 {
		eps = 0
	}
	bvps := v.MeiGuJingZiChan
	div := latestDividendPerShare(rows)

	type method struct {
		name  string
		note  string
		value float64
	}
	var methods []method
	if g := valueGraham(d); g > 0 {
		methods = append(methods, method{"格雷厄姆数", "sqrt(22.5 × EPS × BVPS)", g})
	}
	if bvps > 0 {
		methods = append(methods, method{"每股净资产", "资产法：每股净资产", bvps})
		methods = append(methods, method{"资产价值 (PB=1.5)", "资产法：BVPS × 1.5", bvps * 1.5})
	}
	if eps > 0 {
		methods = append(methods, method{"盈利价值 (PE=15)", "盈利法：EPS × 15", eps * 15})
		methods = append(methods, method{"盈利价值 (PE=20)", "盈利法：EPS × 20", eps * 20})
	}
	if div > 0 {
		methods = append(methods, method{"股息折现 (DDM)", "股息法：D / 8%", div / 0.08})
	}

	ui.Column().Style(shellCardStyle).Children(func() {
		ui.Text("估值方法对比").Style(shellSectionTitle)
		if len(methods) == 0 {
			noteCard("缺少盈利或净资产数据，无法计算估值。")
			return
		}
		// header
		ui.Row().Style(style.Of(style.Width(style.Fill), style.Gap(8), style.Padding(0, 4))).Children(func() {
			ui.Text("方法").Style(style.Of(style.Width(160), style.FontSize(shell.FontLabel), style.FontWeight(style.Bold), style.TextColor(shell.TextMuted)))
			ui.Text("估算价值").Style(style.Of(style.Width(120), style.FontSize(shell.FontLabel), style.FontWeight(style.Bold), style.TextColor(shell.TextMuted)))
			ui.Text("相对现价").Style(style.Of(style.Width(120), style.FontSize(shell.FontLabel), style.FontWeight(style.Bold), style.TextColor(shell.TextMuted)))
		})
		var minV, maxV float64
		first := true
		for _, m := range methods {
			premium := math.MaxFloat64
			if price > 0 {
				premium = (m.value - price) / price * 100
			}
			color := shell.Text
			premStr := "—"
			if premium != math.MaxFloat64 {
				premStr = fmt.Sprintf("%+.2f%%", premium)
				if premium >= 0 {
					color = shell.PriceUp
				} else {
					color = shell.PriceDown
				}
			}
			ui.Row().Style(style.Of(style.Width(style.Fill), style.Gap(8), style.Padding(4, 4), style.Align(style.Center))).Children(func() {
				name := ui.Text(m.name).Style(style.Of(style.Width(160), style.FontSize(shell.FontBody), style.FontWeight(style.Bold), style.TextColor(shell.Text)))
				name.Tooltip(m.note)
				ui.Text(formatYuan(m.value)).Style(style.Of(style.Width(120), style.FontSize(shell.FontBody), style.TextColor(shell.Text), style.Font(monoFont)))
				ui.Text(premStr).Style(style.Of(style.Width(120), style.FontSize(shell.FontBody), style.TextColor(color), style.Font(monoFont)))
			})
			if first || m.value < minV {
				minV = m.value
			}
			if first || m.value > maxV {
				maxV = m.value
			}
			first = false
		}
		if minV > 0 && maxV > 0 {
			ui.Text(fmt.Sprintf("各方法估算区间：%.3f – %.3f 元；现价 %.3f 元。", minV, maxV, price)).Style(shellMutedText)
		}
		if div <= 0 {
			ui.Row().Style(style.Of(style.Width(style.Fill), style.Gap(shell.Space8), style.Align(style.Center))).Children(func() {
				helpMark("股息折现未计算：缺少分红记录。")
			})
		}
	})
}

// valueCaveat is the closing note of the tab.
func valueCaveat() {
	ui.Row().Style(style.Of(style.Width(style.Fill), style.Gap(shell.Space8), style.Align(style.Center))).Children(func() {
		helpMark("价值分析是基于单期财务快照的估算，不是预测，也不是投资建议。")
		ui.Text("分析说明").Style(shellMutedText).Tooltip("价值分析是基于单期财务快照的估算，不是预测，也不是投资建议。")
	})
}

// --- helpers ---

func valueGraham(d financeDerived) float64 {
	if d.epsValue <= 0 || d.meiGuJingZiChan <= 0 ||
		math.IsInf(d.epsValue, 0) || math.IsNaN(d.epsValue) ||
		d.epsValue == math.MaxFloat64 {
		return 0
	}
	return math.Sqrt(22.5 * d.epsValue * d.meiGuJingZiChan)
}

func valueMarginOfSafety(graham, price float64) float64 {
	if graham <= 0 {
		return math.MaxFloat64
	}
	return (graham - price) / graham * 100
}

func valueEarningsYield(d financeDerived) string {
	if d.price <= 0 || d.epsValue <= 0 || math.IsInf(d.epsValue, 0) || math.IsNaN(d.epsValue) || d.epsValue == math.MaxFloat64 {
		return "—"
	}
	return fmt.Sprintf("%.2f%%", d.epsValue/d.price*100)
}

func valueROE(v FinanceView) string {
	if v.JingZiChan == 0 {
		return "—"
	}
	return fmt.Sprintf("%.2f%%", v.JingLiRun/v.JingZiChan*100)
}

func valueDividendYield(v FinanceView, price float64, div float64) string {
	if price <= 0 || div <= 0 {
		return "—"
	}
	return fmt.Sprintf("%.2f%%", div/price*100)
}

func latestDividendPerShare(rows []XdxrRow) float64 {
	var best XdxrRow
	found := false
	for _, row := range rows {
		if row.FenHong > 0 && (!found || row.Date >= best.Date) {
			best = row
			found = true
		}
	}
	if !found {
		return 0
	}
	return best.FenHong
}

func valueSubject(v FinanceView, d StockDetail, rows []XdxrRow) string {
	price := d.Price
	dd := financeDerivedOf(v, price)
	graham := valueGraham(dd)
	margin := valueMarginOfSafety(graham, price)
	div := latestDividendPerShare(rows)
	lines := []string{
		fmt.Sprintf("现价：%.2f", price),
		fmt.Sprintf("市盈率 PE：%s", dd.pe()),
		fmt.Sprintf("市净率 PB：%s", dd.pb()),
		fmt.Sprintf("盈利收益率：%s", valueEarningsYield(dd)),
		fmt.Sprintf("净资产收益率 ROE：%s", valueROE(v)),
		fmt.Sprintf("资产负债率：%s", dd.ratio(dd.debtRatio)),
	}
	if graham > 0 {
		lines = append(lines, fmt.Sprintf("格雷厄姆数：%.2f", graham))
	}
	if margin != math.MaxFloat64 {
		lines = append(lines, fmt.Sprintf("安全边际：%+.2f%%", margin))
	}
	if div > 0 {
		lines = append(lines, fmt.Sprintf("最近分红：%.4f 元/股", div))
	}
	eps := dd.epsValue
	if math.IsInf(eps, 0) || math.IsNaN(eps) || eps == math.MaxFloat64 {
		eps = 0
	}
	bvps := v.MeiGuJingZiChan
	if eps > 0 {
		lines = append(lines, fmt.Sprintf("盈利价值(PE=15)：%.2f", eps*15))
		lines = append(lines, fmt.Sprintf("盈利价值(PE=20)：%.2f", eps*20))
	}
	if bvps > 0 {
		lines = append(lines, fmt.Sprintf("每股净资产：%.2f", bvps))
		lines = append(lines, fmt.Sprintf("资产价值(PB=1.5)：%.2f", bvps*1.5))
	}
	if div > 0 {
		lines = append(lines, fmt.Sprintf("股息折现(DDM)：%.2f", div/0.08))
	}
	return joinLines(lines)
}

func joinLines(lines []string) string {
	out := ""
	for i, l := range lines {
		if i > 0 {
			out += "\n"
		}
		out += l
	}
	return out
}
