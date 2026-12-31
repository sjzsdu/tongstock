package desktop

import (
	"fmt"
	"math"
	"strings"

	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/egoist/mygo/ui/chart"
	"github.com/sjzsdu/tongstock/internal/desktop/shell"
)

// fourierProcessTip explains how the decomposition is made, step by step:
// the chart shows its result, and a reader who does not know the method
// cannot tell what the red line really is.
const fourierProcessTip = "傅里叶分解怎么做：① 取所选窗口的日K收盘价（1 年约 242 根，见右上角）。" +
	"② 先用最小二乘法拟合一条直线趋势 y = a + b·i，并从收盘价里减掉：股票的长期涨跌会盖住周期，先去趋势才看得到波动。" +
	"③ 对剩下的残差做离散傅里叶变换，拆成 N/2 个正弦分量；第 k 个分量的周期 = N/k 个交易日，振幅 = 2|X[k]|/N，相位 = X[k] 的辐角。" +
	"④ 按振幅排序，保留前 K 个分量（上方「保留分量」可选 3/5/8/12），其余按噪声处理。" +
	"⑤ 红线 = 趋势 + 保留分量之和，是模型对收盘价的拟合；灰线是真实收盘价。" +
	"⑥ 打开「分量曲线」后，每条彩色细线 = 趋势 + 单个分量，红线就是这些细线相加的结果。" +
	"⑦ 能量占比 = 该分量的能量 ÷ 全部分量能量之和：占比越高越主导，低于约 10% 的分量多是噪声。" +
	"这是对历史的描述性分解，不是预测；周期会漂移，换一段窗口结论就会变。"

// fourierWindowTip is the advice of how long a window to read: the tab
// offers the choice because there is no one right answer.
const fourierWindowTip = "窗口怎么选：1 年（约 242 个交易日）对当下最敏感，能分辨 20–80 天左右的周期，适合判断现在处在周期的哪一段；" +
	"2 年、3 年能分辨 60–240 天的长周期，但会把不同行情阶段混在一起；" +
	"全部历史往往十几年，早年的牛熊结构与现在的波动早已不同，主导分量常是超长周期，算出的「当前阶段」基本没有参考价值。" +
	"建议：先用 1 年找驱动当下波动的周期，再切到 2 年看同一个周期还在不在，两个窗口都出现、长度相近，才比较可信。" +
	"软件会自动把当前窗口与更长的窗口对照（1 年、2 年对 3 年，3 年对全部），在「可信度」列标出：一致 / 相位不同 / 仅本窗口。" +
	"窗口内重复不到 3 次的分量（1 年窗口约 80 天以上）只有一两次循环，阶段只能当参考。"

// fourierComponentsTip explains the number of kept components.
const fourierComponentsTip = "保留几个分量：3 个最简洁，只留最强的周期；12 个最细，会把更多小波动也包进来，但也更容易把噪声当成周期。" +
	"一般 5 个足够看清结构；看重构红线与灰色真实价格贴合得怎样，再决定加减。"

// fourierPhaseTip explains what 当前阶段 means and how much to trust it.
const fourierPhaseTip = "当前阶段怎么读：每个分量都是一条正弦波，一个周期从谷底到峰顶再回到谷底。" +
	"软件按最后一根K线的相位算出它「从谷底走了多少」：0% 谷底、25% 上行中、50% 峰顶、75% 下行中。" +
	"「距下一高点 / 低点」是这个分量按自己的周期（N/k 个交易日）还需要走的交易日，只是这条正弦波的节拍，不等于股价一定在那天转向。" +
	"能量占比高的分量（≥20% 标为「强」）才是主导周期，值得看它的阶段；占比低的分量（<10% 标为「弱」）多是噪声，它的阶段不用当真。" +
	"「周期可信度」是当前窗口与更长窗口对照的结果：一致 = 周期与阶段都对得上；相位不同 = 周期存在但阶段差得多；仅本窗口 = 更长窗口里找不到这条周期。" +
	"「周期分量 vs 趋势」是保留分量之和相对趋势线的偏离：为正说明周期成分正把价格推到趋势之上，为负说明压到趋势之下。" +
	"提醒：相位由历史拟合而来，不是买卖信号；周期与阶段会随新数据变化，应结合趋势、成交量与基本面一起看。"

// stockFourierPanel is 周期分析: the close prices decomposed into a
// linear trend plus a handful of sinusoidal components, with the
// reconstructed curve and the dominant cycles. The tab scrolls: the chart
// and the components under it are taller than a short window.
func stockFourierPanel(data *stockTabData) {
	tabColumn(func() {
		ui.ScrollView().Style(style.Of(
			style.Width(style.Fill), style.Grow(1), style.MinHeight(0),
		)).Children(func() {
			ui.Column().Style(style.Of(style.Width(style.Fill), style.Gap(12))).Children(func() {
				fourierControls(data)
				aiInterpretButton(data.interpreter, aiReadRequest{
					Tab:      "周期分析",
					Label:    "解读周期分析",
					Title:    func() string { return aiReadSessionTitle(data.sources.code, "周期分析") },
					Navigate: data.navigate,
					Subject:  func() string { return fourierSubject(data.fourier.Get()) },
					Instruction: func() string {
						return "这些周期分量说明什么？当前处于周期的哪一个阶段，主导周期是几日，振幅多大，对判断这只股票现在偏强还是偏弱有什么帮助？"
					},
				}, &data.aiReads)
				ui.Errored(func(err error, reset func()) {
					ErrorState(err, reset)
				}, func() {
					ui.Loading(func() { LoadingRows(3) }, func() {
						ui.Dynamic(func() {
							v := data.fourier.Get()
							if !v.Ok {
								noteCard("K 线不足（至少 16 根）或数据未就绪，无法做周期分解。")
								return
							}
							fourierReadouts(v)
							fourierPhaseCard(v)
							fourierForecastCard(v)
							fourierChartCard(v, data.sources.fourierShowParts)
							fourierComponentsCard(v)
							fourierCaveat()
						})
					})
				})
			})
		})
	})
}

// fourierControls are the choices the decomposition is read under: the
// window of bars it looks at, how many components it keeps, and whether
// the pieces are drawn apart.
func fourierControls(data *stockTabData) {
	ui.Row().Style(style.Of(
		style.Width(style.Fill), style.Gap(shell.Space12),
		style.Align(style.Center), style.Wrap(true),
	)).Children(func() {
		ui.Text("窗口").Style(shellMutedText)
		ui.Segmented(data.sources.fourierWindow, "1年", "2年", "3年", "全部")
		helpMark(fourierWindowTip)
		ui.Text("保留分量").Style(shellMutedText)
		ui.Segmented(data.sources.fourierComponents, "3", "5", "8", "12")
		helpMark(fourierComponentsTip)
		ui.Spacer()
		ui.Switch(data.sources.fourierShowParts, "分量曲线")
		ui.Text(func() string {
			v := data.fourier.Get()
			if !v.Ok {
				return ""
			}
			return fmt.Sprintf("%d 根 K 线 · 周期单位：交易日", v.N)
		}).Style(shellMutedText)
	})
}

func fourierReadouts(v FourierView) {
	ui.Row().Style(style.Of(
		style.Width(style.Fill), style.Gap(shell.Space12),
		style.Align(style.Center), style.Wrap(true),
	)).Children(func() {
		if len(v.Top) > 0 {
			miniStat("主周期", fmt.Sprintf("%.1f 日", v.Top[0].Period))
			miniStat("主振幅", fmt.Sprintf("%.2f", v.Top[0].Amplitude))
			miniStat("主分量占比", fmt.Sprintf("%.1f%%", 100*v.Top[0].Share))
		}
		if len(v.Top) > 1 {
			miniStat("次周期", fmt.Sprintf("%.1f 日", v.Top[1].Period))
		}
	})
}

func fourierChartCard(v FourierView, showParts *ui.Signal[bool]) {
	ui.Column().Style(shellCardStyle).Children(func() {
		cardTitleRow("重构曲线 · 原价与保留分量之和", fourierProcessTip, func() {
			ui.Text(fmt.Sprintf("%s · %d 根K线 · %d 个分量", v.Window, v.N, len(v.Top))).Style(shellMutedText)
		})
		ui.Show(showParts, func() { fourierPlot(v, 220, true) })
		ui.Show(func() bool { return !showParts.Get() }, func() { fourierPlot(v, 220, false) })
		ui.Row().Style(style.Of(style.Width(style.Fill), style.Gap(shell.Space12), style.Wrap(true), style.Align(style.Center))).Children(func() {
			fourierLegendItem(shell.TextMuted, "原始收盘")
			fourierLegendItem(shell.PriceUp, "重构（趋势 + 分量）")
			ui.Show(showParts, func() {
				fourierLegendItem(shell.TextMuted, "趋势线")
				for i, c := range v.Top {
					fourierLegendItem(fourierPartColor(i), fmt.Sprintf("周期 %.0f 日", c.Period))
				}
			})
		})
	})
}

// fourierLegendItem is one label of the chart: its colour and its name.
func fourierLegendItem(color style.Color, label string) {
	ui.Row().Style(style.Of(style.Gap(6), style.Align(style.Center))).Children(func() {
		fourierSwatch(color, false)
		ui.Text(label).Style(style.Of(style.FontSize(shell.FontLabel), style.TextColor(shell.TextMuted)))
	})
}

// fourierPartColors keep the component curves apart without borrowing the
// market colours: red and green would read as a rising or falling signal.
var fourierPartColors = []style.Color{
	style.Hex("#60a5fa"), // 蓝
	style.Hex("#a78bfa"), // 紫
	style.Hex("#facc15"), // 黄
	style.Hex("#38bdf8"), // 青
	style.Hex("#fb923c"), // 橙
	style.Hex("#f472b6"), // 粉
}

// fourierPartColor is the colour of the i-th component curve, cycled when
// the tab keeps more components than the palette has.
func fourierPartColor(i int) style.Color {
	if len(fourierPartColors) == 0 {
		return shell.TextMuted
	}
	return fourierPartColors[i%len(fourierPartColors)]
}

// fourierForecastTip explains what the five-day path is and what it is not:
// the reader will otherwise take a sine carried forward for a prediction.
const fourierForecastTip = "未来 5 日怎么算：把趋势线按拟合斜率继续外推，并把保留的每个正弦分量按自己的周期、振幅、相位继续往前算，两者相加得到 T+1…T+5 的价格。" +
	"价格以最后一根K线的实际收盘价为锚：模型在最后一根的拟合偏差会整体平移掉，避免 T+1 突然跳到模型自己的水平、像凭空跳空一样。" +
	"这不是预测：它假设周期在未来 5 天不变，而周期会漂移、振幅会变。" +
	"「拟合残差 σ」是模型对历史收盘价的平均误差，可以当作这条路径的误差量级；越往后越不可靠。" +
	"如果主周期的「可信度」不是「一致」，或强度为「弱」，这条路径只说明当前周期的方向，不要据此下单。"

// fourierForecastCard is the five days the model puts ahead: the trend and
// the kept cycles carried past the last close, with the fit error that says
// how much to trust the path.
func fourierForecastCard(v FourierView) {
	if len(v.Forecast) == 0 {
		return
	}
	main := v.Top[0]
	ui.Column().Style(shellCardStyle).Children(func() {
		cardTitleRow("未来 5 个交易日（周期外推）", fourierForecastTip, func() {
			ui.Text(fmt.Sprintf("窗口拟合残差 σ %.2f 元", v.ResidualStd)).Style(shellMutedText)
		})
		ui.Row().Style(style.Of(style.Width(style.Fill), style.Gap(8), style.Padding(0, 8))).Children(func() {
			for _, h := range []struct {
				label string
				width float32
			}{{"交易日", 90}, {"预期价", 100}, {"较现价", 100}} {
				ui.Text(h.label).Style(style.Of(
					style.Width(h.width), style.FontSize(shell.FontLabel),
					style.FontWeight(style.Bold), style.TextColor(shell.TextMuted), style.NoWrap(true),
				))
			}
		})
		for _, f := range v.Forecast {
			ui.Row().Style(style.Of(style.Width(style.Fill), style.Gap(8), style.Padding(4, 8))).Children(func() {
				ui.Text(fmt.Sprintf("T+%d", f.Offset)).Style(fourierForecastCell(90))
				ui.Text(fmt.Sprintf("%.2f", f.Price)).Style(fourierForecastCell(100))
				ui.Text(fmt.Sprintf("%+.2f%%", f.ChangePct)).Style(fourierForecastCell(100))
			})
		}
		ui.Text(fourierForecastNote(v, main)).Style(shellMutedText)
	})
}

// fourierForecastCell is one figure of the forecast table.
func fourierForecastCell(width float32) style.Attr {
	return style.Of(
		style.Width(width), style.FontSize(shell.FontBody),
		style.TextColor(shell.Text), style.Font(monoFont), style.NoWrap(true),
	)
}

// fourierForecastNote says in words how far the path can be trusted.
func fourierForecastNote(v FourierView, main FourierComponent) string {
	note := fmt.Sprintf("这是把当前周期按原节拍延续的路径，不是预测；已锚定最新收盘价。窗口内拟合残差 σ 约 %.2f 元（现价的 %.2f%%），实际偏离通常在此量级，越往后越不可靠。",
		v.ResidualStd, 100*v.ResidualStd/math.Max(v.Original[len(v.Original)-1], 1e-9))
	if main.Consistency != fourierConsistent {
		note += fmt.Sprintf(" 主周期可信度为「%s」，相位不可靠，这条路径只当参考。", fourierReliabilityText(main.Consistency))
	}
	if fourierStrengthLabel(main.Share) == "弱" {
		note += " 主周期能量占比偏低，方向说明力有限。"
	}
	return note
}

// fourierPhaseCard is where the price stands in its dominant cycle: the
// stage of the cycle now, how many trading days are left to the next peak
// and trough, and whether the cyclical part is pushing the price above the
// trend. It is the card a reader acts on, so it says what the figures mean
// rather than leaving them to be decoded.
func fourierPhaseCard(v FourierView) {
	if len(v.Top) == 0 {
		return
	}
	main := v.Top[0]
	ui.Column().Style(shellCardStyle).Children(func() {
		cardTitleRow("当前周期阶段", fourierPhaseTip, func() {
			ui.Text(fmt.Sprintf("主周期 %.1f 个交易日 · 能量占比 %.0f%% · %s周期",
				main.Period, 100*main.Share, fourierStrengthWord(main.Share))).Style(shellMutedText)
		})
		ui.Row().Style(style.Of(
			style.Width(style.Fill), style.Gap(shell.Space12),
			style.Align(style.Center), style.Wrap(true),
		)).Children(func() {
			fourierStageTrail(main.Stage.Label)
			ui.Spacer()
			miniStat("周期可信度", fourierReliabilityText(main.Consistency))
			miniStat("距下一高点", fourierDaysText(main.Stage.DaysToPeak))
			miniStat("距下一低点", fourierDaysText(main.Stage.DaysToTrough))
			miniStat("周期分量 vs 趋势", fmt.Sprintf("%+.2f%%", v.CycleOffsetPct))
		})
		ui.Text(fourierPhaseSentence(v)).Style(shellMutedText)
		ui.Row().Style(style.Of(style.Width(style.Fill), style.Gap(shell.Space8), style.Align(style.Center))).Children(func() {
			helpMark(fourierPhaseTip)
			ui.Text("阶段说明").Style(shellMutedText).Tooltip(fourierPhaseTip)
		})
	})
}

// fourierStageTrail is the four stages of a cycle with the one of the
// price now set apart: a reader sees in one look where in the cycle the
// price is, instead of converting a percentage to a word.
func fourierStageTrail(current string) {
	ui.Row().Style(style.Of(style.Gap(4), style.Align(style.Center))).Children(func() {
		for _, stage := range []string{"谷底", "上行", "峰顶", "下行"} {
			on := stage == current
			ui.Text(stage).Style(style.Of(
				style.FontSize(shell.FontLabel),
				style.Padding(3, 9),
				style.Radius(999),
				style.BorderWidth(1),
				style.BorderColor(func() style.Color {
					if on {
						return shell.Primary
					}
					return shell.Border
				}),
				style.Background(func() style.Color {
					if on {
						return shell.Primary
					}
					return style.Transparent
				}),
				style.TextColor(func() style.Color {
					if on {
						return style.Palette.AccentText
					}
					return shell.TextMuted
				}),
			))
		}
	})
}

// fourierDaysText is a count of trading days to a turning point: a whole
// bar is as precise as the cycle deserves, so the figure is rounded.
func fourierDaysText(days float64) string {
	if days < 0 {
		return "—"
	}
	return fmt.Sprintf("约 %d 个交易日", int(math.Round(days)))
}

// fourierReliabilityText is the consistency label as a card figure: a view
// without a longer window to be checked against has no label.
func fourierReliabilityText(consistency string) string {
	if consistency == "" {
		return "—"
	}
	return consistency
}

// fourierStrengthWord is what the share of the leading component means:
// a cycle that carries little energy is not one to act on.
func fourierStrengthWord(share float64) string {
	switch {
	case share >= 0.2:
		return "强势（主导）"
	case share >= 0.1:
		return "中等"
	default:
		return "弱势（噪声偏大）"
	}
}

// fourierPhaseSentence says in words what the figures of the card mean:
// the stage of the leading cycle, and which side of the trend the
// cyclical part is on.
func fourierPhaseSentence(v FourierView) string {
	if len(v.Top) == 0 {
		return ""
	}
	main := v.Top[0]
	side := "贴近趋势线"
	switch {
	case v.CycleOffsetPct > 0.5:
		side = "在趋势线之上，周期成分正偏强"
	case v.CycleOffsetPct < -0.5:
		side = "在趋势线之下，周期成分正偏弱"
	}
	return fmt.Sprintf("主周期约 %.0f 个交易日，能量占比 %.0f%%，属于%s周期，当前处于%s。"+
		"按这条正弦波自己的节拍，距下一个周期高点%s、下一个周期低点%s；周期分量合计%s。",
		main.Period, 100*main.Share, fourierStrengthWord(main.Share), main.Stage.Word,
		fourierDaysPhrase(main.Stage.DaysToPeak), fourierDaysPhrase(main.Stage.DaysToTrough), side)
}

// fourierDaysPhrase is a count of trading days inside a sentence.
func fourierDaysPhrase(days float64) string {
	if days < 0 {
		return "未知"
	}
	return fmt.Sprintf("还有 %d 个交易日", int(math.Round(days)))
}

func fourierSwatch(color style.Color, dashed bool) {
	if !dashed {
		ui.Box().Style(style.Of(style.Width(14), style.Height(2), style.Background(color)))
		return
	}
	ui.Row().Style(style.Of(style.Gap(3), style.Align(style.Center))).Children(func() {
		ui.Box().Style(style.Of(style.Width(6), style.Height(2), style.Background(color)))
		ui.Box().Style(style.Of(style.Width(6), style.Height(2), style.Background(color)))
	})
}

func fourierPlot(v FourierView, height int, parts bool) {
	n := len(v.Original)
	if n == 0 {
		return
	}
	all := append([]float64{}, v.Original...)
	all = append(all, v.Reconstructed...)
	all = append(all, v.Trend...)
	curves := make([][]float64, 0, len(v.Top))
	if parts {
		for _, c := range v.Top {
			series := v.ComponentSeries(c)
			curves = append(curves, series)
			all = append(all, series...)
		}
	}
	y := linearOf(all)
	bottom := fourierTicks(n)
	chart.Plot(chart.Axes{
		Label:  chartAxisLabel,
		Right:  y.Ticks(chartTickCount),
		Bottom: bottom,
	}, func(area ui.Element) {
		area.Style(style.Height(height)).Label("傅里叶重构")
		area.Draw(func(p *ui.Painter, r ui.Rect) {
			for _, tick := range y.Ticks(chartTickCount) {
				py := chart.Y(r, tick.At)
				p.Line(r.X, py, r.X+r.W, py, 1, shell.Border)
			}
			for _, tick := range bottom {
				px := chart.X(r, tick.At)
				p.Line(px, r.Y, px, r.Y+r.H, 1, shell.Border)
			}
			xs := make([]float32, n)
			for i := 0; i < n; i++ {
				if n > 1 {
					xs[i] = float32(i) / float32(n-1)
				} else {
					xs[i] = 0.5
				}
			}
			// The trend the components swing around, and the components
			// themselves: thin lines behind the two series that matter.
			if parts {
				trendY := make([]float32, n)
				for i := 0; i < n; i++ {
					trendY[i] = y.At(v.Trend[i])
				}
				p.StrokePath(chart.Line(r, xs, trendY, chart.CurveLinear), 1, shell.TextMuted)
				for ci, series := range curves {
					partY := make([]float32, n)
					for i := 0; i < n; i++ {
						partY[i] = y.At(series[i])
					}
					p.StrokePath(chart.Line(r, xs, partY, chart.CurveLinear), 1.2, fourierPartColor(ci))
				}
			}
			// Original closes.
			ys := make([]float32, n)
			for i := 0; i < n; i++ {
				ys[i] = y.At(v.Original[i])
			}
			p.StrokePath(chart.Line(r, xs, ys, chart.CurveLinear), 1.2, shell.TextMuted)
			// Reconstructed: the sum of the curves above.
			ys2 := make([]float32, n)
			for i := 0; i < n; i++ {
				ys2[i] = y.At(v.Reconstructed[i])
			}
			p.StrokePath(chart.Line(r, xs, ys2, chart.CurveLinear), 2, shell.PriceUp)
		})
	}).Style(style.MinWidth(chartMinWidth))
}

func fourierTicks(n int) []chart.Tick {
	if n <= 1 {
		return nil
	}
	k := 5
	if k > n {
		k = n
	}
	out := make([]chart.Tick, 0, k)
	for j := 0; j < k; j++ {
		i := j * (n - 1) / (k - 1)
		if k == 1 {
			i = 0
		}
		at := float32(0)
		if n > 1 {
			at = float32(i) / float32(n-1)
		}
		out = append(out, chart.Tick{At: at, Label: fmt.Sprintf("%d", i+1)})
	}
	return out
}

// fourierComponentColumn is one column of the components table: its
// header, its width, the cell of a component, the words the header
// carries on hover, and the words a row of it carries.
type fourierComponentColumn struct {
	header  string
	width   float32
	cell    func(idx int, c FourierComponent) string
	tip     string
	cellTip func(c FourierComponent) string
}

// fourierComponentColumns are the columns of the table: what the component
// is, how strong it is, where it stands now, and how far its next turning
// points are.
func fourierComponentColumns() []fourierComponentColumn {
	return []fourierComponentColumn{
		{"#", 36, func(idx int, c FourierComponent) string { return fmt.Sprintf("%d", idx+1) }, "", nil},
		{"周期(日)", 78, func(_ int, c FourierComponent) string { return fmt.Sprintf("%.1f", c.Period) },
			"该分量的周期：N/k 个交易日，即这条正弦波走完一圈所需的交易日数。", nil},
		{"振幅", 70, func(_ int, c FourierComponent) string { return fmt.Sprintf("%.3f", c.Amplitude) },
			"该分量在价格上的振幅（元）：正弦波上下摆动的幅度。", nil},
		{"能量占比", 82, func(_ int, c FourierComponent) string { return fmt.Sprintf("%.1f%%", 100*c.Share) },
			"该分量的能量占全部分量能量之和的比例：越高越主导。低于约 10% 多是噪声。", nil},
		{"强度", 56, func(_ int, c FourierComponent) string { return fourierStrengthLabel(c.Share) },
			"能量占比 ≥20% 为强，10%~20% 为中，<10% 为弱（噪声偏大）。", nil},
		{"可信度", 76, func(_ int, c FourierComponent) string {
			if c.Consistency == "" {
				return "—"
			}
			return c.Consistency
		}, "当前窗口与更长的窗口对照的结果：一致 = 周期与阶段都对得上；相位不同 = 周期对得上但阶段差得多；" +
			"仅本窗口 = 更长窗口里找不到相近周期。长窗口见上方「窗口」说明。",
			func(c FourierComponent) string {
				if c.ConsistencyTip == "" {
					return "已是最长窗口，没有更长的窗口可对照。"
				}
				return c.ConsistencyTip
			}},
		{"当前阶段", 76, func(_ int, c FourierComponent) string { return c.Stage.Label },
			"该分量在最后一根K线上的位置：谷底 / 上行 / 峰顶 / 下行。", nil},
		{"距高点(日)", 86, func(_ int, c FourierComponent) string { return fmt.Sprintf("%d", int(math.Round(c.Stage.DaysToPeak))) },
			"按该分量自己的周期，距下一个周期高点约还有多少交易日。", nil},
		{"距低点(日)", 86, func(_ int, c FourierComponent) string {
			return fmt.Sprintf("%d", int(math.Round(c.Stage.DaysToTrough)))
		},
			"按该分量自己的周期，距下一个周期低点约还有多少交易日。", nil},
	}
}

func fourierComponentsCard(v FourierView) {
	ui.Column().Style(shellCardStyle).Children(func() {
		cardTitleRow("主导周期分量", "按振幅从大到小排列。"+
			"「周期」「振幅」「能量占比」说明这条周期有多强；「可信度」是它与更长窗口对照的结果；"+
			"「当前阶段」「距高点」「距低点」说明它现在处在哪一段；"+
			"「强度」是能量占比的档位，弱分量的阶段多为噪声，不必当真。", nil)
		ui.Row().Style(style.Of(style.Width(style.Fill), style.Gap(8), style.Padding(0, 8))).Children(func() {
			for _, col := range fourierComponentColumns() {
				header := ui.Text(col.header).Style(style.Of(
					style.Width(col.width), style.FontSize(shell.FontLabel),
					style.FontWeight(style.Bold), style.TextColor(shell.TextMuted),
					style.NoWrap(true),
				))
				if col.tip != "" {
					header.Tooltip(col.tip)
				}
			}
		})
		for idx, c := range v.Top {
			ui.Row().Style(style.Of(style.Width(style.Fill), style.Gap(8), style.Padding(4, 8))).Children(func() {
				for _, col := range fourierComponentColumns() {
					cell := ui.Text(col.cell(idx, c)).Style(style.Of(
						style.Width(col.width), style.FontSize(shell.FontBody),
						style.TextColor(shell.Text), style.Font(monoFont), style.NoWrap(true),
					))
					if col.cellTip != nil {
						cell.Tooltip(col.cellTip(c))
					}
				}
			})
		}
	})
}

func fourierCaveat() {
	ui.Row().Style(style.Of(style.Width(style.Fill), style.Gap(shell.Space8), style.Align(style.Center))).Children(func() {
		helpMark(fourierProcessTip)
		ui.Text("分解说明").Style(shellMutedText).Tooltip(fourierProcessTip)
	})
}

func fourierSubject(v FourierView) string {
	if !v.Ok {
		return "周期分析：数据不足。"
	}
	lines := []string{fmt.Sprintf("分析窗口：%s（最近 %d 根日K）", v.Window, v.N)}
	if len(v.Top) > 0 {
		main := v.Top[0]
		lines = append(lines, fmt.Sprintf("主周期：%.1f 日，振幅 %.3f，能量占比 %.1f%%（%s周期）",
			main.Period, main.Amplitude, 100*main.Share, fourierStrengthWord(main.Share)))
		lines = append(lines, fmt.Sprintf("当前阶段：%s，周期进度 %.0f%%，距下一高点约 %d 个交易日，距下一低点约 %d 个交易日，跨窗口可信度：%s",
			main.Stage.Word, 100*main.Stage.Progress,
			int(math.Round(main.Stage.DaysToPeak)), int(math.Round(main.Stage.DaysToTrough)),
			fourierReliabilityText(main.Consistency)))
		lines = append(lines, fmt.Sprintf("周期分量合计相对趋势线：%+.2f%%（趋势线在最后一根K线为 %.2f）",
			v.CycleOffsetPct, v.TrendEnd))
	}
	for idx, c := range v.Top {
		lines = append(lines, fmt.Sprintf("分量 %d：周期 %.1f 日，振幅 %.3f，占比 %.1f%%，强度 %s，可信度 %s，当前阶段 %s（距高点 %d 日，距低点 %d 日）",
			idx+1, c.Period, c.Amplitude, 100*c.Share, fourierStrengthLabel(c.Share),
			fourierReliabilityText(c.Consistency),
			c.Stage.Label, int(math.Round(c.Stage.DaysToPeak)), int(math.Round(c.Stage.DaysToTrough))))
	}
	if len(v.Forecast) > 0 {
		parts := make([]string, 0, len(v.Forecast))
		for _, f := range v.Forecast {
			parts = append(parts, fmt.Sprintf("T+%d %.2f（%+.2f%%）", f.Offset, f.Price, f.ChangePct))
		}
		lines = append(lines, "未来5日周期外推："+strings.Join(parts, "、")+
			fmt.Sprintf("；窗口拟合残差 σ %.2f 元（仅趋势+周期延续的参考路径，不是预测）", v.ResidualStd))
	}
	return strings.Join(lines, "\n")
}
