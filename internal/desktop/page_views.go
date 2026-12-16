package desktop

import (
	"context"
	"fmt"
	"strconv"
	"strings"

	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/egoist/mygo/ui/chart"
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

// PageView renders one migrated page as a native MyGo view. It reads only
// through PageService (the Facade in production); error, empty, loading and
// data-date states are explicit so no failure is silently shown as zero rows.
func PageView(svc PageService, pageID string) func() {
	return func() {
		revision := ui.NewSignal(0)
		data := ui.NewAsync(func() int { return revision.Get() }, func(ctx context.Context, _ int) (PageData, error) {
			return svc.Page(ctx, pageID)
		})
		refresh := func() { revision.Update(func(n int) int { return n + 1 }) }

		ui.Column().Style(pageStyle).Children(func() {
			ui.Row().Style(style.Gap(12)).Children(func() {
				ui.Text(pageTitle(pageID)).Style(titleStyle)
				ui.Button("刷新").OnClick(refresh)
			})
			ui.Errored(func(err error, reset func()) {
				ui.Text("加载失败：" + err.Error()).Style(dangerStyle)
				ui.Button("重试").OnClick(reset)
			}, func() {
				ui.Loading(func() {
					ui.Text("正在加载…").Style(labelStyle)
				}, func() {
					line(func() string {
						d := data.Get().DataDate
						if d == "" {
							return ""
						}
						return "数据日期 " + d
					}).Style(labelStyle)
					line(func() string { return data.Get().Status }).Style(labelStyle)
					line(func() string { return data.Get().Note }).Style(labelStyle)

					// Header row: one label per column, in the Facade's order.
					ui.Row().Style(style.Gap(12)).Children(func() {
						ui.For(func() []PageColumn { return data.Get().Columns },
							func(c PageColumn) string { return c.Key },
							func(c PageColumn) {
								line(func() string { return c.Label }).Style(style.FontWeight(style.Bold))
							})
					})

					// Data rows: keyed by index so duplicate field values stay distinct.
					type keyedRow struct {
						idx int
						row PageRow
					}
					ui.ScrollView().Style(style.Grow(1), style.Gap(4)).Children(func() {
						ui.For(func() []keyedRow {
							rows := data.Get().Rows
							out := make([]keyedRow, len(rows))
							for i, r := range rows {
								out[i] = keyedRow{idx: i, row: r}
							}
							return out
						}, func(kr keyedRow) string { return strconv.Itoa(kr.idx) }, func(kr keyedRow) {
							ui.Row().Style(rowStyle).Children(func() {
								ui.For(func() []PageColumn { return data.Get().Columns },
									func(c PageColumn) string { return c.Key },
									func(c PageColumn) {
										line(func() string { return kr.row.Cells[c.Key] })
									})
							})
						})
					})
				})
			})
		})
	}
}

// klineScale builds the y scale shared by the axis ticks and the candle
// painter so both agree on the visible price range.
func klineScale(s KlineSeries) chart.Linear {
	values := make([]float64, 0, len(s.Points)*2)
	for _, p := range s.Points {
		values = append(values, p.Low, p.High)
	}
	lo, hi := chart.Extent(values...)
	if lo == hi {
		lo, hi = lo-1, hi+1
	}
	return chart.NewLinear(lo, hi).Nice(5)
}

// KlineView draws a daily candlestick chart with the mygo ui/chart package.
// It reads daily bars through the unified stockdata service. Zoom and a
// crosshair are not implemented yet (see the acceptance checklist): the chart
// renders the full returned range and the data date/freshness are shown above.
func KlineView(svc PageService) func() {
	return func() {
		code := ui.NewSignal("000001")
		revision := ui.NewSignal(0)
		key := func() string { return strings.TrimSpace(code.Get()) + "|" + strconv.Itoa(revision.Get()) }
		series := ui.NewAsync(key, func(ctx context.Context, k string) (KlineSeries, error) {
			c, _, _ := strings.Cut(k, "|")
			return svc.DailyKlines(ctx, c)
		})
		query := func() { revision.Update(func(n int) int { return n + 1 }) }

		ui.Column().Style(pageStyle).Children(func() {
			ui.Text("K 线与指标图").Style(titleStyle)
			ui.Row().Style(style.Gap(8)).Children(func() {
				ui.TextInput(code).Placeholder("股票代码").OnSubmit(query).Label("K线代码")
				ui.PrimaryButton("查询").OnClick(query)
			})
			ui.Errored(func(err error, reset func()) {
				ui.Text("加载失败：" + err.Error()).Style(dangerStyle)
				ui.Button("重试").OnClick(reset)
			}, func() {
				ui.Loading(func() {
					ui.Text("正在读取日K…").Style(labelStyle)
				}, func() {
					line(func() string {
						s := series.Get()
						return fmt.Sprintf("%s · 数据日期 %s · %d 根日K", s.Code, s.DataDate, len(s.Points))
					})
					line(func() string {
						s := series.Get()
						return fmt.Sprintf("新鲜度 %s", s.Freshness)
					}).Style(labelStyle)
					line(func() string {
						r := series.Get().Reason
						if r == "" {
							return ""
						}
						return "决策说明：" + r
					}).Style(labelStyle)

					chart.Plot(chart.Axes{
						Ticks: func(side chart.Side) []chart.Tick {
							if side != chart.Left {
								return nil
							}
							s := series.Get()
							if len(s.Points) == 0 {
								return nil
							}
							return klineScale(s).Ticks(5)
						},
					}, func(area ui.Element) {
						area.Style(style.Height(360))
						area.Draw(func(p *ui.Painter, r ui.Rect) {
							s := series.Get()
							n := len(s.Points)
							if n == 0 {
								return
							}
							y := klineScale(s)
							for _, tick := range y.Ticks(5) {
								py := chart.Y(r, tick.At)
								p.Line(r.X, py, r.X+r.W, py, 1, style.Palette.Border)
							}
							band := r.W / float32(n)
							for i, pt := range s.Points {
								cx := r.X + float32(i)*band + band/2
								color := style.Palette.Success
								if pt.Close < pt.Open {
									color = style.Palette.Danger
								}
								p.Line(cx, chart.Y(r, y.At(pt.High)), cx, chart.Y(r, y.At(pt.Low)), 1, color)
								top := chart.Y(r, y.At(max(pt.Open, pt.Close)))
								bottom := chart.Y(r, y.At(min(pt.Open, pt.Close)))
								h := max(bottom-top, 1)
								bodyW := max(band*0.6, 1)
								p.Fill(ui.Rect{X: cx - bodyW/2, Y: top, W: bodyW, H: h}, color, 1)
							}
						})
					})
					ui.Text("交互：完整区间静态绘制；缩放与十字光标暂未实现，按可达成范围以静态图替代。").Style(labelStyle)
				})
			})
		})
	}
}
