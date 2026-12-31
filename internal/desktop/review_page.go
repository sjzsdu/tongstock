package desktop

import (
	"context"
	"fmt"
	"strconv"
	"strings"

	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/sjzsdu/tongstock/internal/dailyreview"
	"github.com/sjzsdu/tongstock/internal/desktop/shell"
)

// ReviewService is what the 每日复盘 page reads and writes.
type ReviewService interface {
	ReviewRecord(ctx context.Context, date string) (ReviewView, error)
	AddReviewStock(ctx context.Context, date, code string, price float64, note string) (dailyreview.Stock, error)
	RemoveReviewStock(ctx context.Context, date, code string) error
	ImportReviewCandidates(ctx context.Context, date string) (ReviewImportResult, error)
	SetReviewHorizons(ctx context.Context, spec string) error
}

// ReviewQuoteRefreshService refreshes the quotes of the stocks in the open record.
type ReviewQuoteRefreshService interface {
	RefreshReviewQuotes(ctx context.Context, date string) (QuotesRefresh, error)
}

// MountReviewPages mounts the 每日复盘 page.
func MountReviewPages(sh *shell.Shell, svc any) {
	if rs, ok := svc.(ReviewService); ok {
		sh.Register(shell.RouteReview, ReviewPage(rs, sh.Navigate))
	}
}

// reviewColumns builds the table columns from the configured forward days.
func reviewColumns(horizons []int) []PageColumn {
	cols := []PageColumn{
		{"code", "代码"}, {"name", "名称"}, {"note", "来源 / 备注"},
		{"added_price", "加入价"},
		{"latest", "最新价"}, {"latest_pct", "最新涨跌"}, {"today_pct", "今日涨跌"},
	}
	for _, h := range horizons {
		cols = append(cols, PageColumn{fmt.Sprintf("d%d", h), fmt.Sprintf("第%d日", h)})
	}
	return append(cols,
		PageColumn{"maxgain", "最高涨幅"},
		PageColumn{"maxdd", "最大回撤"},
		PageColumn{"op", "操作"},
	)
}

func reviewPctText(v *float64) string {
	if v == nil {
		return "—"
	}
	return fmt.Sprintf("%+.2f%%", *v)
}

func reviewRateText(v *float64) string {
	if v == nil {
		return "—"
	}
	return fmt.Sprintf("%.2f%%", *v)
}

func reviewPriceText(v *float64) string {
	if v == nil {
		return "—"
	}
	return fmt.Sprintf("%.2f", *v)
}

// reviewNoteText is the source / note a row shows: what the user or an
// automatic path wrote, falling back to the source of the row.
func reviewNoteText(r dailyreview.Row) string {
	if note := strings.TrimSpace(r.Note); note != "" {
		return note
	}
	switch r.Source {
	case dailyreview.SourceSelection:
		return "选股导入"
	case dailyreview.SourceManual:
		return "手动添加"
	}
	return ""
}

func reviewRows(view ReviewView) []PageRow {
	out := make([]PageRow, 0, len(view.Rows))
	for _, r := range view.Rows {
		cells := map[string]string{
			"code": r.Code, "name": r.Name, "note": reviewNoteText(r),
			"added_price": fmt.Sprintf("%.2f", r.AddedPrice),
			"latest":      reviewPriceText(r.LatestPrice),
			"latest_pct":  reviewPctText(r.LatestReturn),
			"today_pct":   reviewPctText(r.TodayReturn),
			"maxgain":     reviewPctText(r.MaxGain),
			"maxdd":       reviewPctText(r.MaxDrawdown),
			"op":          "",
		}
		for _, h := range view.Horizons {
			cells[fmt.Sprintf("d%d", h)] = reviewPctText(r.Returns[h])
		}
		out = append(out, pageRow(cells))
	}
	return out
}

// reviewCell renders one cell of the table: the operation column owns the
// remove button of its row, and a click on code or name opens the stock.
func reviewCell(busy *ui.Signal[bool], navigate func(string), remove func(string)) func(PageRow, PageColumn) {
	return func(row PageRow, col PageColumn) {
		code := row.Cells["code"]
		if col.Key == "op" {
			ui.Button("移除").
				Label("移除 " + code).
				Disabled(func() bool { return busy.Get() }).
				OnClick(func() { remove(code) })
			return
		}
		if (col.Key == "code" || col.Key == "name") && code != "" {
			cell := deskCell(deskRow{row: row}, col, "", nil)
			cell.Style(style.Cursor(style.CursorPointer))
			cell.ObserveInput(func(ev ui.InputEvent) {
				if ev.Kind == ui.InputPointerDown && ev.Button == 0 && ev.Clicks == 1 && ev.Mods == 0 {
					openStock(navigate, code)
				}
			})
			return
		}
		deskCell(deskRow{row: row}, col, "", nil)
	}
}

// reviewField is one labelled field of a dialog.
func reviewField(name, fieldName, placeholder string, value *ui.Signal[string], submit func()) {
	ui.Column().Style(style.Of(style.Width(style.Fill), style.Gap(shell.Space4))).Children(func() {
		ui.Text(name).Style(shellMutedText)
		input := ui.TextInput(value).Placeholder(placeholder)
		if submit != nil {
			input = input.OnSubmit(submit)
		}
		input.Style(style.Width(style.Fill)).Label(fieldName)
	})
}

// ReviewPage is 每日复盘: one record per trading day. The user picks the day,
// adds stocks by hand or imports the day's selection candidates, and the page
// shows the forward moves and the statistics of the record.
func ReviewPage(svc ReviewService, navigate func(string)) shell.Page {
	return func(string) {
		revision := ui.NewSignal(0)
		selected := ui.NewSignal("")
		view := ui.NewAsync(func() string {
			return fmt.Sprintf("%d|%s", revision.Get(), selected.Get())
		}, func(ctx context.Context, key string) (ReviewView, error) {
			date := key[strings.Index(key, "|")+1:]
			return svc.ReviewRecord(ctx, date)
		})
		dateInput := ui.NewSignal("")
		busy := ui.NewSignal(false)
		addOpen := ui.NewSignal(false)
		code := ui.NewSignal("")
		price := ui.NewSignal("")
		note := ui.NewSignal("")
		horizonOpen := ui.NewSignal(false)
		horizonInput := ui.NewSignal("")
		refresh := func() { revision.Update(func(n int) int { return n + 1 }) }
		// The AI reading of the record: the page asks about the stocks
		// the user kept that day. Without a model there is no button.
		interpreter, _ := svc.(AIInterpretService)
		reads := &aiReadStates{}
		quoteNote := ui.NewSignal("")

		c := currentContext()
		post := func(fn func()) {
			if c == nil {
				fn()
				return
			}
			c.Post(fn)
		}
		write := func(fn func() (string, bool, func())) {
			if busy.Peek() {
				return
			}
			busy.Set(true)
			go func() {
				message, isErr, done := fn()
				post(func() {
					busy.Set(false)
					if done != nil {
						done()
					}
					if message != "" {
						Toast(ui.Current(), message, isErr)
					}
					refresh()
				})
			}()
		}

		openDate := func() {
			selected.Set(strings.TrimSpace(dateInput.Peek()))
			refresh()
		}
		pickDate := func(date string) {
			dateInput.Set(date)
			selected.Set(date)
			refresh()
		}
		addStock := func() {
			rawCode := strings.TrimSpace(code.Peek())
			if rawCode == "" {
				return
			}
			rawPrice := strings.TrimSpace(price.Peek())
			var priceValue float64
			if rawPrice != "" {
				parsed, err := strconv.ParseFloat(rawPrice, 64)
				if err != nil || parsed <= 0 {
					Toast(ui.Current(), "加入价格式不正确（示例：10.50）", true)
					return
				}
				priceValue = parsed
			}
			noteValue := strings.TrimSpace(note.Peek())
			targetDate := view.Get().Date
			write(func() (string, bool, func()) {
				stock, err := svc.AddReviewStock(context.Background(), targetDate, rawCode, priceValue, noteValue)
				if err != nil {
					return "添加失败：" + err.Error(), true, nil
				}
				return fmt.Sprintf("已加入 %s %s（%s，加入价 %.2f）", stock.Code, stock.Name, targetDate, stock.AddedPrice), false, func() {
					code.Set("")
					price.Set("")
					note.Set("")
					addOpen.Set(false)
				}
			})
		}
		removeStock := func(codeValue string) {
			targetDate := view.Get().Date
			write(func() (string, bool, func()) {
				if err := svc.RemoveReviewStock(context.Background(), targetDate, codeValue); err != nil {
					return "移除失败：" + err.Error(), true, nil
				}
				return "已移除 " + codeValue, false, nil
			})
		}
		importCandidates := func() {
			targetDate := view.Get().Date
			write(func() (string, bool, func()) {
				result, err := svc.ImportReviewCandidates(context.Background(), targetDate)
				if err != nil {
					return "导入失败：" + err.Error(), true, nil
				}
				return result.Message, false, nil
			})
		}
		saveHorizons := func() {
			spec := strings.TrimSpace(horizonInput.Peek())
			write(func() (string, bool, func()) {
				if err := svc.SetReviewHorizons(context.Background(), spec); err != nil {
					return "保存失败：" + err.Error(), true, nil
				}
				return "已保存统计天数：" + spec, false, func() { horizonOpen.Set(false) }
			})
		}
		openHorizons := func() {
			d := view.Get()
			horizonInput.Set(dailyreview.FormatHorizons(d.Horizons))
			horizonOpen.Set(true)
		}

		ui.Column().Style(style.Of(shellPageStyle, style.Grow(1), style.MinHeight(0))).Children(func() {
			followData(refresh)
			// Entering the page asks for the open record's quotes immediately;
			// while the market trades, later ticks keep the figures current.
			if live, ok := svc.(ReviewQuoteRefreshService); ok {
				startQuotePolling(func(ctx context.Context) (QuotesRefresh, error) {
					return live.RefreshReviewQuotes(ctx, selected.Peek())
				}, quoteNote, refresh)
			}
			PageHeader("每日复盘", func() string { return quoteNote.Get() }, func() {
				ui.Button("统计天数").Disabled(func() bool { return busy.Get() }).OnClick(openHorizons)
				ui.Button("导入当天选股候选").Disabled(func() bool { return busy.Get() || view.Get().Date == "" }).OnClick(importCandidates)
				ui.PrimaryButton("添加股票").Disabled(func() bool { return busy.Get() || view.Get().Date == "" }).OnClick(func() { addOpen.Set(true) })
			})
			ui.ScrollView().Style(style.Of(style.Width(style.Fill), style.Grow(1), style.MinHeight(0))).Children(func() {
				ui.Column().Style(style.Of(style.Width(style.Fill), style.Gap(16))).Children(func() {
					OfflineBanner(svc)
					ui.Errored(func(err error, reset func()) {
						ErrorState(err, reset)
					}, func() {
						ui.Loading(func() {
							LoadingRows(3)
						}, func() {
							SectionCard("记录与操作", "", func() {
								ui.Row().Style(style.Of(
									style.Width(style.Fill),
									style.Gap(shell.Space8),
									style.Align(style.Center),
									style.Wrap(true),
								)).Children(func() {
									ui.Text(func() string { return "当前记录：" + view.Get().Date }).Style(shellMutedText)
									ui.Spacer()
									ui.TextInput(dateInput).Placeholder("YYYY-MM-DD").OnSubmit(openDate).Label("记录日期").Style(style.Width(150))
									ui.Button("打开记录").Disabled(func() bool { return busy.Get() }).OnClick(openDate)
									ui.Button("最新交易日").Disabled(func() bool { return busy.Get() }).OnClick(func() {
										dateInput.Set("")
										selected.Set("")
										refresh()
									})
								})
								ui.Show(func() bool { return len(view.Get().Dates) > 0 }, func() {
									ui.Row().Style(style.Of(
										style.Width(style.Fill),
										style.Gap(shell.Space8),
										style.Align(style.Center),
										style.Wrap(true),
									)).Children(func() {
										ui.For(func() []dailyreview.Record { return view.Get().Dates },
											func(r dailyreview.Record) string { return r.Date },
											func(r dailyreview.Record) {
												date := r.Date
												count := r.StockCount
												for _, cur := range view.Get().Dates {
													if cur.Date == date {
														count = cur.StockCount
														break
													}
												}
												label := fmt.Sprintf("%s（%d）", date, count)
												// The record that is open now is lit, so the
												// user can see which day they are looking at.
												ui.Show(func() bool { return view.Get().Date == date }, func() {
													ui.PrimaryButton(label).
														Label("记录 " + date).
														OnClick(func() { pickDate(date) })
												})
												ui.Show(func() bool { return view.Get().Date != date }, func() {
													ui.Button(label).
														Label("记录 " + date).
														OnClick(func() { pickDate(date) })
												})
											},
										)
									})
								})
							})
							aiInterpretButton(interpreter, aiReadRequest{
								Tab:   "每日复盘",
								Label: "解读这次复盘",
								Title: func() string {
									return "解读 · 复盘 " + strings.TrimSpace(view.Get().Date)
								},
								Navigate: navigate,
								Subject: func() string {
									return reviewSubject(view.Get())
								},
								Instruction: func() string {
									return "这次复盘说明什么？这些选股的质量如何，用户最该注意什么？"
								},
							}, reads)
							SectionCard("选股质量", "评分 0-100：胜率占 40 分，平均涨跌占 30 分（±10% 封顶），平均最大回撤占 30 分（-20% 封底）；没有后续行情时不评价。", func() {
								ui.Text(func() string {
									q := view.Get().Summary.Quality
									if q == nil {
										return "还没有后续行情，暂时无法评价选股质量。"
									}
									return fmt.Sprintf("%s · %.1f 分（胜率 %s · 平均涨跌 %s · 平均最大回撤 %s）",
										q.Grade, q.Score,
										reviewRateText(q.WinRate), reviewPctText(q.AvgReturn), reviewPctText(q.AvgMaxDrawdown))
								}).Style(shellBodyText)
							})
							SectionCard("记录内统计", "", func() {
								ui.Text(func() string {
									s := view.Get().Summary
									return fmt.Sprintf("股票 %d 只 · 有行情 %d 只 · 上涨 %d · 下跌 %d · 平盘 %d",
										s.Count, s.WithData, s.Up, s.Down, s.Flat)
								}).Style(shellBodyText)
								ui.Text(func() string {
									s := view.Get().Summary
									return fmt.Sprintf("最新平均涨跌 %s · 平均最高涨幅 %s · 平均最大回撤 %s",
										reviewPctText(s.AvgLatest), reviewPctText(s.AvgMaxGain), reviewPctText(s.AvgMaxDrawdown))
								}).Style(shellBodyText)
								ui.For(func() []int { return view.Get().Horizons },
									func(h int) string { return strconv.Itoa(h) },
									func(h int) {
										horizon := h
										ui.Text(func() string {
											for _, stat := range view.Get().Summary.Horizons {
												if stat.Horizon == horizon {
													return fmt.Sprintf("第%d日：样本 %d · 上涨 %d · 胜率 %s · 平均涨跌 %s",
														stat.Horizon, stat.Samples, stat.Up,
														reviewRateText(stat.WinRate), reviewPctText(stat.AvgReturn))
												}
											}
											return fmt.Sprintf("第%d日：—", horizon)
										}).Style(shellMutedText)
									},
								)
							})
							ui.DynamicOn(
								func() string { return dailyreview.FormatHorizons(view.Get().Horizons) },
								func(key string) {
									ui.Column().Style(style.Of(style.Width(style.Fill), style.MinHeight(320))).Children(func() {
										DeskTable(DeskTableOptions{
											PageID:     "review",
											Columns:    reviewColumns(view.Get().Horizons),
											Rows:       func() []PageRow { return reviewRows(view.Get()) },
											RowKey:     func(r PageRow) string { return r.Cells["code"] },
											Cell:       reviewCell(busy, navigate, removeStock),
											EmptyTitle: "还没有股票",
											EmptyHint:  func() string { return view.Get().Note },
										})
									})
								},
							)
							ui.Show(func() bool { return len(view.Get().Rows) > 0 && view.Get().Note != "" }, func() {
								ui.Text(func() string { return view.Get().Note }).Style(shellMutedText)
							})
						})
					})
				})
			})
			formDialog(addOpen, "添加股票", "代码可填 600519 / sh600519 / 600519.SH，也可填股票简称；加入价留空时取当天（或此前最近）收盘价；来源或备注留空时不填写。", 640, func() {
				ui.Row().Style(style.Of(style.Width(style.Fill), style.Gap(shell.Space12), style.Wrap(true))).Children(func() {
					reviewField("代码或名称", "添加股票代码", "600519 / 贵州茅台", code, addStock)
					reviewField("加入价（可选）", "添加股票加入价", "留空取收盘价", price, addStock)
					reviewField("来源 / 备注（可选）", "添加股票备注", "如：金叉突破 / 朋友推荐", note, addStock)
				})
			}, func() {
				FormDialogFoot(func() {
					ui.Button("取消").Disabled(func() bool { return busy.Get() }).OnClick(func() { addOpen.Set(false) })
					ui.PrimaryButton("添加").Disabled(func() bool { return busy.Get() }).OnClick(addStock)
				})
			})
			formDialog(horizonOpen, "统计天数", "设置打开记录时计算后续第几个交易日，用逗号分隔，最多 8 个（示例：1,3,5,10,20）。", 560, func() {
				reviewField("后续交易日", "统计天数输入", "1,3,5,10,20", horizonInput, saveHorizons)
			}, func() {
				FormDialogFoot(func() {
					ui.Button("取消").Disabled(func() bool { return busy.Get() }).OnClick(func() { horizonOpen.Set(false) })
					ui.PrimaryButton("保存").Disabled(func() bool { return busy.Get() }).OnClick(saveHorizons)
				})
			})
		})
	}
}
