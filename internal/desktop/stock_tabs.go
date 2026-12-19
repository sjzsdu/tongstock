package desktop

import (
	"context"
	"fmt"
	"strings"

	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/sjzsdu/tongstock/internal/desktop/shell"
)

// StockExtraService is what the tabs beside 概览 read. It is optional: the
// detail page of a stock shows 概览 alone when the service does not offer
// them, which keeps the page testable with a quote-only fake.
type StockExtraService interface {
	Finance(code string) (FinanceView, error)
	Xdxr(code string) ([]XdxrRow, error)
	Company(code string) ([]CompanyCategory, error)
	CompanyContent(code, block string) (string, error)
	StockNews(ctx context.Context, code string) (NewsView, error)
	Indicators(ctx context.Context, code, period string) (IndicatorView, error)
	Auction(code string) ([]AuctionRow, error)
	BlocksOfStock(code string) ([]BlockMemberRow, error)
}

// stockTabLabels are the tabs of the detail page: 概览 first, then the
// per-stock functions the CLI had as commands.
var stockTabLabels = []string{"概览", "财务", "除权除息", "F10 公司", "资讯", "技术指标", "集合竞价", "板块归属"}

// stockDetailTabs renders the tabs of the detail page: 概览 holds what the
// page always showed, the others read one more function of the stock.
func stockDetailTabs(svc StockDetailService, code string, detail *ui.Async[StockDetail], bars *ui.Async[KlineSeries], navigate func(string)) {
	extra, _ := svc.(StockExtraService)
	if extra == nil {
		stockOverviewPanel(nil, code, detail, bars, navigate)
		return
	}
	tab := ui.NewSignal(0)
	ui.Tabs(tab, stockTabLabels...)
	ui.TabPanels(tab,
		func() { stockOverviewPanel(extra, code, detail, bars, navigate) },
		func() { stockFinancePanel(extra, code) },
		func() { stockXdxrPanel(extra, code) },
		func() { stockCompanyPanel(extra, code) },
		func() { stockNewsPanel(extra, code) },
		func() { stockIndicatorPanel(extra, code) },
		func() { stockAuctionPanel(extra, code) },
		func() { stockBlocksPanel(extra, code, navigate) },
	)
}

// tabColumn is the content of one tab: full width, the rest of the window
// under the tab strip, with a little air under the strip.
func tabColumn(fn func()) {
	ui.Column().Style(style.Of(
		style.Width(style.Fill),
		style.Grow(1),
		style.MinWidth(0),
		style.MinHeight(0),
		style.PaddingTop(8),
		style.Gap(12),
	)).Children(fn)
}

// miniStat is one compact figure of a tab: its label above, its value in a
// mono face below.
func miniStat(label, value string) {
	ui.Column().Style(style.Of(
		style.Grow(1),
		style.MinWidth(120),
		style.Background(shell.Surface),
		style.BorderColor(shell.Border),
		style.BorderWidth(1),
		style.Radius(8),
		style.Padding(8, 12),
		style.Gap(4),
	)).Children(func() {
		ui.Text(label).Style(style.Of(
			style.FontSize(shell.FontLabel),
			style.TextColor(shell.TextMuted),
		))
		ui.Text(value).Style(shellMonoText)
	})
}

// stockOverviewPanel is what the page showed before the tabs: the quote, the
// daily chart, the key finance figures and — only when the engine had to
// explain a degraded read — the data note.
func stockOverviewPanel(extra StockExtraService, code string, detail *ui.Async[StockDetail], bars *ui.Async[KlineSeries], navigate func(string)) {
	tabColumn(func() {
		stockQuoteHeader(detail, code, navigate)
		stockSubDataError(detail)
		stockQuoteGrid(detail)
		stockDailyChart(detail, bars)
		stockFinanceSummary(extra, code, detail)
		ui.Show(func() bool {
			d := detail.Get()
			reason := strings.TrimSpace(d.Reason)
			if reason == "" {
				return false
			}
			switch d.Freshness {
			case "", "fresh":
				return strings.Contains(reason, "降级") || strings.Contains(reason, "回退") || strings.Contains(reason, "缓存")
			default:
				return true
			}
		}, func() {
			ui.Text(func() string { return "数据说明：" + detail.Get().Reason }).Style(shellMutedText)
		})
	})
}

// stockFinanceSummary is the finance card of 概览: the figures themselves
// when the extra service can read them, otherwise the availability the quote
// read already knows.
func stockFinanceSummary(extra StockExtraService, code string, detail *ui.Async[StockDetail]) {
	if extra == nil {
		ui.Column().Style(shellCardStyle).Children(func() {
			ui.Text("财务摘要").Style(shellSectionTitle)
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
			}).Style(func() style.Attr {
				d := detail.Get()
				if d.FinanceError != "" {
					return shellErrorText
				}
				return shellBodyText
			}())
		})
		return
	}
	view := ui.NewAsync(func() string { return code }, func(ctx context.Context, c string) (FinanceView, error) {
		return extra.Finance(c)
	})
	ui.Column().Style(shellCardStyle).Children(func() {
		ui.Row().Style(style.Of(style.Width(style.Fill), style.Align(style.Center), style.Gap(8))).Children(func() {
			ui.Text("财务摘要").Style(shellSectionTitle)
			ui.Spacer()
			ui.Text(func() string {
				if view.Get().Code == "" {
					return ""
				}
				return "更新 " + orDash(view.Get().UpdatedDate)
			}).Style(shellMutedText)
		})
		ui.Errored(func(err error, reset func()) {
			ui.Text("财务数据读取失败：" + err.Error()).Style(shellErrorText)
		}, func() {
			ui.Loading(func() { ui.Text("正在读取财务数据…").Style(shellMutedText) }, func() {
				ui.Row().Style(style.Of(style.Width(style.Fill), style.Gap(8), style.Wrap(true))).Children(func() {
					ui.For(func() []financeStat { return keyFinanceStats(view.Get()) },
						func(stat financeStat) string { return stat.label },
						func(stat financeStat) { miniStat(stat.label, stat.value) })
				})
			})
		})
	})
}

// stockFinancePanel is 财务: the finance snapshot as a grid of figures.
func stockFinancePanel(svc StockExtraService, code string) {
	view := ui.NewAsync(func() string { return code }, func(ctx context.Context, c string) (FinanceView, error) {
		return svc.Finance(c)
	})
	tabColumn(func() {
		ui.Errored(func(err error, reset func()) {
			ui.Text("财务数据读取失败：" + err.Error()).Style(shellErrorText)
			ui.Button("重试").OnClick(reset)
		}, func() {
			ui.Loading(func() { ui.Text("正在读取财务数据…").Style(shellMutedText) }, func() {
				ui.Row().Style(style.Of(style.Width(style.Fill), style.Align(style.Center), style.Gap(8))).Children(func() {
					ui.Text("财务摘要").Style(shellSectionTitle)
					ui.Spacer()
					ui.Text(func() string { return "更新日期 " + orDash(view.Get().UpdatedDate) }).Style(shellMutedText)
				})
				ui.Row().Style(style.Of(style.Width(style.Fill), style.Gap(10), style.Wrap(true))).Children(func() {
					ui.For(func() []financeStat { return financeStats(view.Get()) },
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

// financeStat is one figure of the finance grid.
type financeStat struct{ label, value string }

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

// stockXdxrPanel is 除权除息: the history in a table that scrolls.
func stockXdxrPanel(svc StockExtraService, code string) {
	rows := ui.NewAsync(func() string { return code }, func(ctx context.Context, c string) ([]XdxrRow, error) {
		return svc.Xdxr(c)
	})
	tabColumn(func() {
		ui.Text(func() string {
			return fmt.Sprintf("共 %d 条除权除息记录", len(rows.Get()))
		}).Style(shellMutedText)
		ui.Errored(func(err error, reset func()) {
			ui.Text("除权除息读取失败：" + err.Error()).Style(shellErrorText)
			ui.Button("重试").OnClick(reset)
		}, func() {
			ui.Loading(func() { ui.Text("正在读取除权除息…").Style(shellMutedText) }, func() {
				pageTableFill(
					[]PageColumn{{"date", "日期"}, {"category", "类型"}, {"fenhong", "分红(元/股)"}, {"song", "送转(股/10股)"}, {"peigu", "配股(股/10股)"}, {"price", "配股价(元)"}},
					func() []PageRow {
						out := make([]PageRow, 0, len(rows.Get()))
						for _, row := range rows.Get() {
							out = append(out, pageRow(map[string]string{
								"date": row.Date, "category": row.Category,
								"fenhong": fmt.Sprintf("%.4f", row.FenHong),
								"song":    fmt.Sprintf("%.2f", row.SongZhuanGu),
								"peigu":   fmt.Sprintf("%.2f", row.PeiGu),
								"price":   fmt.Sprintf("%.2f", row.PeiGuJia),
							}))
						}
						return out
					}, "", nil)
				ui.Show(func() bool { return len(rows.Get()) == 0 }, func() { noteCard("没有除权除息记录。") })
			})
		})
	})
}

// stockCompanyPanel is F10 公司: the catalogue as buttons and the text of the
// chosen block below.
func stockCompanyPanel(svc StockExtraService, code string) {
	cats := ui.NewAsync(func() string { return code }, func(ctx context.Context, c string) ([]CompanyCategory, error) {
		return svc.Company(c)
	})
	block := ui.NewSignal("")
	revision := ui.NewSignal(0)
	content := ui.NewAsync(func() string {
		return fmt.Sprintf("%d|%s", revision.Get(), block.Peek())
	}, func(ctx context.Context, key string) (string, error) {
		_, name, _ := strings.Cut(key, "|")
		if strings.TrimSpace(name) == "" {
			return "", nil
		}
		return svc.CompanyContent(code, name)
	})
	tabColumn(func() {
		ui.Text("点一个栏目查看公司资料。").Style(shellMutedText)
		ui.Errored(func(err error, reset func()) {
			ui.Text("F10 目录读取失败：" + err.Error()).Style(shellErrorText)
			ui.Button("重试").OnClick(reset)
		}, func() {
			ui.Loading(func() { ui.Text("正在读取 F10 目录…").Style(shellMutedText) }, func() {
				ui.Row().Style(style.Of(style.Width(style.Fill), style.Gap(6), style.Wrap(true))).Children(func() {
					ui.For(func() []CompanyCategory { return cats.Get() },
						func(c CompanyCategory) string { return c.Filename + "/" + c.Name },
						func(c CompanyCategory) {
							name := c.Name
							ui.Button(name).Style(style.Background(func() style.Color {
								if block.Get() == name {
									return shell.Primary
								}
								return style.Transparent
							})).OnClick(func() {
								block.Set(name)
								revision.Update(func(n int) int { return n + 1 })
							})
						})
				})
			})
		})
		ui.Show(func() bool { return block.Get() != "" }, func() {
			ui.Column().Style(style.Of(style.Width(style.Fill), style.Grow(1), style.MinHeight(0), shellCardStyle)).Children(func() {
				ui.Text(func() string { return block.Get() }).Style(shellSectionTitle)
				ui.Errored(func(err error, reset func()) {
					ui.Text("F10 内容读取失败：" + err.Error()).Style(shellErrorText)
				}, func() {
					ui.Loading(func() { ui.Text("正在读取栏目内容…").Style(shellMutedText) }, func() {
						ui.ScrollView().Style(style.Of(style.Width(style.Fill), style.Grow(1))).Children(func() {
							ui.Text(func() string { return content.Get() }).Style(shellBodyText)
						})
					})
				})
			})
		})
		ui.Show(func() bool { return block.Get() == "" }, func() {
			noteCard("选择一个栏目后在这里阅读正文。")
		})
	})
}

// stockNewsPanel is 资讯: the list scrolls and a click shows the whole item.
func stockNewsPanel(svc StockExtraService, code string) {
	view := ui.NewAsync(func() string { return code }, func(ctx context.Context, c string) (NewsView, error) {
		return svc.StockNews(ctx, c)
	})
	selected := ui.NewSignal(0)
	tabColumn(func() {
		ui.Errored(func(err error, reset func()) {
			ui.Text("资讯读取失败：" + err.Error()).Style(shellErrorText)
			ui.Button("重试").OnClick(reset)
		}, func() {
			ui.Loading(func() { ui.Text("正在读取资讯…").Style(shellMutedText) }, func() {
				ui.Text(func() string {
					v := view.Get()
					line := fmt.Sprintf("共 %d 条 · 状态 %s", len(v.Rows), orDash(v.Status))
					if v.Message != "" {
						line += " · " + v.Message
					}
					if v.WeakCount > 0 {
						line += fmt.Sprintf(" · 另有 %d 条正文提及已过滤", v.WeakCount)
					}
					return line
				}).Style(shellMutedText)
				ui.Column().Style(style.Of(style.Width(style.Fill), style.Grow(1), style.MinHeight(0), shellCardStyle)).Children(func() {
					ui.ScrollView().Style(style.Of(style.Width(style.Fill), style.Grow(1))).Children(func() {
						ui.For(func() []NewsRow { return view.Get().Rows },
							func(row NewsRow) string { return row.Time + "/" + row.Title },
							func(row NewsRow) {
								idx := indexOfNews(view.Get().Rows, row)
								ui.Column().Style(style.Of(
									style.Width(style.Fill), style.Padding(6, 8), style.Gap(2),
									style.Radius(6), style.Cursor(style.CursorPointer),
									style.Background(func() style.Color {
										if selected.Get() == idx {
											return style.Palette.SurfaceHover
										}
										return style.Transparent
									}),
								)).OnClick(func() {
									selected.Set(idx)
								}).Children(func() {
									ui.Text(row.Title).Style(style.Of(
										style.FontSize(shell.FontBody), style.FontWeight(style.Bold), style.TextColor(shell.Text),
									))
									ui.Text(fmt.Sprintf("%s · %s · %s · 关联 %s", row.Time, row.Source, row.Type, orDash(row.Match))).Style(shellMutedText)
								})
							})
					})
				})
				ui.Show(func() bool { return len(view.Get().Rows) > 0 }, func() {
					ui.Column().Style(style.Of(style.Width(style.Fill), style.MinHeight(0), shellCardStyle)).Children(func() {
						ui.Text(func() string {
							rows := view.Get().Rows
							if selected.Get() < 0 || selected.Get() >= len(rows) {
								return ""
							}
							return rows[selected.Get()].Title
						}).Style(shellSectionTitle)
						ui.Text(func() string {
							rows := view.Get().Rows
							if selected.Get() < 0 || selected.Get() >= len(rows) {
								return ""
							}
							if strings.TrimSpace(rows[selected.Get()].Summary) == "" {
								return "（这条资讯没有摘要，点标题可复制链接后查看原文。）"
							}
							return rows[selected.Get()].Summary
						}).Style(shellBodyText)
						ui.Text(func() string {
							rows := view.Get().Rows
							if selected.Get() < 0 || selected.Get() >= len(rows) {
								return ""
							}
							return rows[selected.Get()].URL
						}).Style(shellMutedText)
					})
				})
			})
		})
	})
}

// indexOfNews finds a row's place in the list, -1 when it is not there.
func indexOfNews(rows []NewsRow, row NewsRow) int {
	for i := range rows {
		if rows[i].Time == row.Time && rows[i].Title == row.Title {
			return i
		}
	}
	return -1
}

// stockIndicatorPanel is 技术指标: the latest values as figures, the signals
// of the window, then the history in a table that scrolls.
func stockIndicatorPanel(svc StockExtraService, code string) {
	periods := []string{"day", "week", "month", "60m", "30m", "15m", "5m"}
	labels := []string{"日K", "周K", "月K", "60分", "30分", "15分", "5分"}
	periodIndex := ui.NewSignal(0)
	period := func() string {
		i := periodIndex.Get()
		if i < 0 || i >= len(periods) {
			return "day"
		}
		return periods[i]
	}
	view := ui.NewAsync(func() string { return code + "|" + period() }, func(ctx context.Context, key string) (IndicatorView, error) {
		_, p, _ := strings.Cut(key, "|")
		return svc.Indicators(ctx, code, p)
	})
	tabColumn(func() {
		ui.Tabs(periodIndex, labels...)
		ui.Errored(func(err error, reset func()) {
			ui.Text("技术指标读取失败：" + err.Error()).Style(shellErrorText)
			ui.Button("重试").OnClick(reset)
		}, func() {
			ui.Loading(func() { ui.Text("正在计算技术指标…").Style(shellMutedText) }, func() {
				ui.Text(func() string {
					v := view.Get()
					return fmt.Sprintf("数据日期 %s · %d 个交易日", orDash(v.DataDate), len(v.Rows))
				}).Style(shellMutedText)
				ui.Row().Style(style.Of(style.Width(style.Fill), style.Gap(8), style.Wrap(true))).Children(func() {
					ui.For(func() []financeStat { return latestIndicatorStats(view.Get()) },
						func(stat financeStat) string { return stat.label },
						func(stat financeStat) { miniStat(stat.label, stat.value) })
				})
				ui.Show(func() bool { return latestSignals(view.Get()) != "" }, func() {
					ui.Column().Style(shellCardStyle).Children(func() {
						ui.Text("最近信号").Style(shellSectionTitle)
						ui.Text(func() string { return latestSignals(view.Get()) }).Style(shellBodyText)
					})
				})
				pageTableFill(
					[]PageColumn{
						{"date", "日期"}, {"close", "收盘"}, {"ma5", "MA5"}, {"ma10", "MA10"},
						{"ma20", "MA20"}, {"ma60", "MA60"}, {"dif", "DIF"}, {"dea", "DEA"},
						{"macd", "MACD"}, {"k", "K"}, {"d", "D"}, {"j", "J"}, {"rsi6", "RSI6"},
					},
					func() []PageRow {
						out := make([]PageRow, 0, len(view.Get().Rows))
						for _, row := range view.Get().Rows {
							out = append(out, pageRow(map[string]string{
								"date": row.Date, "close": fmt.Sprintf("%.2f", row.Close),
								"ma5": fmt.Sprintf("%.2f", row.MA5), "ma10": fmt.Sprintf("%.2f", row.MA10),
								"ma20": fmt.Sprintf("%.2f", row.MA20), "ma60": fmt.Sprintf("%.2f", row.MA60),
								"dif": fmt.Sprintf("%.3f", row.DIF), "dea": fmt.Sprintf("%.3f", row.DEA),
								"macd": fmt.Sprintf("%.3f", row.MACD), "k": fmt.Sprintf("%.1f", row.K),
								"d": fmt.Sprintf("%.1f", row.D), "j": fmt.Sprintf("%.1f", row.J),
								"rsi6": fmt.Sprintf("%.1f", row.RSI6),
							}))
						}
						return out
					}, "", nil)
			})
		})
	})
}

// latestIndicatorStats are the figures of the newest bar.
func latestIndicatorStats(v IndicatorView) []financeStat {
	if len(v.Rows) == 0 {
		return nil
	}
	last := v.Rows[len(v.Rows)-1]
	return []financeStat{
		{"收盘", fmt.Sprintf("%.2f", last.Close)},
		{"MA5", fmt.Sprintf("%.2f", last.MA5)},
		{"MA10", fmt.Sprintf("%.2f", last.MA10)},
		{"MA20", fmt.Sprintf("%.2f", last.MA20)},
		{"MA60", fmt.Sprintf("%.2f", last.MA60)},
		{"DIF", fmt.Sprintf("%.3f", last.DIF)},
		{"DEA", fmt.Sprintf("%.3f", last.DEA)},
		{"MACD", fmt.Sprintf("%.3f", last.MACD)},
		{"K", fmt.Sprintf("%.1f", last.K)},
		{"D", fmt.Sprintf("%.1f", last.D)},
		{"J", fmt.Sprintf("%.1f", last.J)},
		{"RSI6", fmt.Sprintf("%.1f", last.RSI6)},
	}
}

// latestSignals is the signals of the newest bars, newest first.
func latestSignals(v IndicatorView) string {
	var parts []string
	for i := len(v.Rows) - 1; i >= 0 && len(parts) < 6; i-- {
		if strings.TrimSpace(v.Rows[i].Signals) == "" {
			continue
		}
		parts = append(parts, v.Rows[i].Date+" "+v.Rows[i].Signals)
	}
	return strings.Join(parts, "；")
}

// stockAuctionPanel is 集合竞价: the prints scroll and the side is colored
// 涨红跌绿.
func stockAuctionPanel(svc StockExtraService, code string) {
	rows := ui.NewAsync(func() string { return code }, func(ctx context.Context, c string) ([]AuctionRow, error) {
		return svc.Auction(c)
	})
	tabColumn(func() {
		ui.Text(func() string {
			return fmt.Sprintf("共 %d 条集合竞价记录", len(rows.Get()))
		}).Style(shellMutedText)
		ui.Errored(func(err error, reset func()) {
			ui.Text("集合竞价读取失败：" + err.Error()).Style(shellErrorText)
			ui.Button("重试").OnClick(reset)
		}, func() {
			ui.Loading(func() { ui.Text("正在读取集合竞价…").Style(shellMutedText) }, func() {
				ui.Show(func() bool { return len(rows.Get()) > 0 }, func() {
					ui.Column().Style(style.Of(style.Width(style.Fill), style.Grow(1), style.MinHeight(0), shellCardStyle)).Children(func() {
						auctionHeader()
						ui.ScrollView().Style(style.Of(style.Width(style.Fill), style.Grow(1))).Children(func() {
							ui.For(func() []AuctionRow { return rows.Get() },
								func(row AuctionRow) string {
									return fmt.Sprintf("%s/%.3f/%s", row.Time, row.Price, row.Side)
								},
								func(row AuctionRow) { auctionRow(row) })
						})
					})
				})
				ui.Show(func() bool { return len(rows.Get()) == 0 }, func() { noteCard("没有集合竞价记录。") })
			})
		})
	})
}

// auctionHeader is the header row of the auction table.
func auctionHeader() {
	ui.Row().Style(style.Of(style.Width(style.Fill), style.Gap(12), style.Padding(0, 8))).Children(func() {
		for _, label := range []string{"时间", "价格", "匹配量", "未匹配量", "方向"} {
			ui.Text(label).Style(style.Of(
				style.Width(120), style.FontSize(shell.FontLabel),
				style.FontWeight(style.Bold), style.TextColor(shell.TextMuted),
			))
		}
	})
}

// auctionRow is one print: the price and the side in the color of the
// market, red for the buy side and green for the sell side.
func auctionRow(row AuctionRow) {
	color := shell.PriceUp
	if row.Side == "卖" {
		color = shell.PriceDown
	}
	ui.Row().Style(style.Of(style.Width(style.Fill), style.Gap(12), style.Padding(4, 8))).Children(func() {
		ui.Text(row.Time).Style(style.Of(style.Width(120), style.FontSize(shell.FontBody), style.TextColor(shell.Text), style.Font(monoFont)))
		ui.Text(fmt.Sprintf("%.3f", row.Price)).Style(style.Of(style.Width(120), style.FontSize(shell.FontBody), style.TextColor(color), style.Font(monoFont)))
		ui.Text(fmt.Sprintf("%d", row.Match)).Style(style.Of(style.Width(120), style.FontSize(shell.FontBody), style.TextColor(shell.Text), style.Font(monoFont)))
		ui.Text(fmt.Sprintf("%d", row.Unmatched)).Style(style.Of(style.Width(120), style.FontSize(shell.FontBody), style.TextColor(shell.Text), style.Font(monoFont)))
		ui.Text(row.Side).Style(style.Of(style.Width(120), style.FontSize(shell.FontBody), style.FontWeight(style.Bold), style.TextColor(color)))
	})
}

// stockBlocksPanel is 板块归属: the blocks as chips, then the membership
// list that drills into the stock.
func stockBlocksPanel(svc StockExtraService, code string, navigate func(string)) {
	rows := ui.NewAsync(func() string { return code }, func(ctx context.Context, c string) ([]BlockMemberRow, error) {
		return svc.BlocksOfStock(c)
	})
	tabColumn(func() {
		ui.Errored(func(err error, reset func()) {
			ui.Text("板块归属读取失败：" + err.Error()).Style(shellErrorText)
			ui.Button("重试").OnClick(reset)
		}, func() {
			ui.Loading(func() { ui.Text("正在读取板块归属…").Style(shellMutedText) }, func() {
				ui.Text(func() string {
					return fmt.Sprintf("共 %d 个板块", len(rows.Get()))
				}).Style(shellMutedText)
				ui.Show(func() bool { return len(rows.Get()) > 0 }, func() {
					ui.Row().Style(style.Of(style.Width(style.Fill), style.Gap(6), style.Wrap(true))).Children(func() {
						ui.For(func() []BlockMemberRow { return rows.Get() },
							func(row BlockMemberRow) string { return row.Block },
							func(row BlockMemberRow) {
								ui.Badge(row.Block).Style(style.Of(
									style.FontSize(shell.FontLabel), style.TextColor(shell.Text),
								))
							})
					})
				})
				pageTableFill(
					[]PageColumn{{"block", "板块"}, {"code", "代码"}},
					func() []PageRow {
						out := make([]PageRow, 0, len(rows.Get()))
						for _, row := range rows.Get() {
							out = append(out, pageRow(map[string]string{"block": row.Block, "code": row.Code}))
						}
						return out
					}, "", navigate)
				ui.Show(func() bool { return len(rows.Get()) == 0 }, func() { noteCard("该股票不在任何板块文件中。") })
			})
		})
	})
}
