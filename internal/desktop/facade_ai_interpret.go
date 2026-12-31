package desktop

// The AI reading of what a page shows.
//
// The reader looks at a tab — the auction of a stock, its financial
// figures — and asks the assistant what it means. The facade turns what
// the tab shows into the words the model reads, so that the answer is
// about the numbers the reader is actually looking at.

import (
	"context"
	"fmt"
	"strings"

	"github.com/sjzsdu/tongstock/internal/aisession"
	"github.com/sjzsdu/tongstock/internal/dailyreview"
	"github.com/sjzsdu/tongstock/internal/dashboard"
	"github.com/sjzsdu/tongstock/internal/selection"
)

// AIInterpretService is what the tab panels ask for a reading.
type AIInterpretService interface {
	// AIInterpret reads what the tab shows and says what it means. The
	// title is the name of the conversation the reading opens.
	AIInterpret(ctx context.Context, title, subject, instruction string) (aisession.Interpretation, error)
}

// AIInterpret asks the model to read what the user is looking at.
//
// The reading is kept as a conversation: the user sees the answer on the
// page, and can go on asking about the same data in the AI 助手.
func (f *Facade) AIInterpret(ctx context.Context, title, subject, instruction string) (aisession.Interpretation, error) {
	manager, err := f.aiManager()
	if err != nil {
		return aisession.Interpretation{}, err
	}
	out, err := manager.Interpret(ctx, subject, instruction)
	if err != nil {
		return aisession.Interpretation{}, err
	}
	sessionID, keepErr := manager.KeepReading(ctx, title, subject, instruction, out)
	if keepErr != nil {
		// The reading itself happened: the page shows it, and only the
		// conversation is missing.
		aiLogError("保存解读会话", keepErr)
		return out, nil
	}
	out.SessionID = sessionID
	return out, nil
}

// minuteSubject is the minute line of a day as the model reads it: the
// figures of the day, and the path the price took through them.
func minuteSubject(view MinuteView, lastClose float64) string {
	if len(view.Points) == 0 {
		return ""
	}
	sum := summarizeMinute(view, lastClose)
	var b strings.Builder
	kind := "历史分时"
	if view.Realtime {
		kind = "实时分时"
	}
	fmt.Fprintf(&b, "股票 %s 的分时（%s，%s）：\n", view.Code, view.Date, kind)
	fmt.Fprintf(&b, "  昨收价：%.3f\n", lastClose)
	fmt.Fprintf(&b, "  最新价：%.3f\n", sum.price)
	fmt.Fprintf(&b, "  相对昨收：%+.2f%%\n", sum.changePct)
	fmt.Fprintf(&b, "  当日均价：%.3f\n", sum.avg)
	fmt.Fprintf(&b, "  当日最高：%.3f\n", sum.high)
	fmt.Fprintf(&b, "  当日最低：%.3f\n", sum.low)
	fmt.Fprintf(&b, "  成交量：%d 手\n", sum.volume)
	fmt.Fprintf(&b, "  共 %d 个分钟，最后一分钟 %s\n", len(view.Points), sum.last)
	b.WriteString("\n分时走势（时间 / 成交价 / 均价 / 成交量）：\n")
	for i, point := range view.Points {
		if i >= 40 {
			fmt.Fprintf(&b, "  …… 其余 %d 个分钟略\n", len(view.Points)-40)
			break
		}
		avg := point.Price
		if i < len(view.AvgPrice) {
			avg = view.AvgPrice[i]
		}
		fmt.Fprintf(&b, "  %s  价 %.3f  均价 %.3f  量 %d\n", point.Time, point.Price, avg, point.Volume)
	}
	return b.String()
}

// auctionSubject is the auction of a stock as the model reads it: the
// figures that decide the opening, and the path they took.
func auctionSubject(rows []AuctionRow, lastClose float64) string {
	if len(rows) == 0 {
		return ""
	}
	var b strings.Builder
	fmt.Fprintf(&b, "股票昨收价：%.3f\n", lastClose)
	fmt.Fprintf(&b, "集合竞价共 %d 笔记录（09:20–09:25 的竞价过程）：\n", len(rows))
	sum := summarizeAuction(rows, lastClose)
	b.WriteString("\n汇总：\n")
	fmt.Fprintf(&b, "  竞价成交价：%.3f\n", sum.price)
	fmt.Fprintf(&b, "  相对昨收：%+.2f%%\n", sum.changePct)
	fmt.Fprintf(&b, "  开盘价：%s\n", sum.open)
	fmt.Fprintf(&b, "  竞价成交量：%d 手\n", sum.match)
	fmt.Fprintf(&b, "  竞价成交金额：%.0f 元\n", float64(sum.match)*sum.price)
	fmt.Fprintf(&b, "  买单未匹配：%d 手\n", sum.buyUnmatch)
	fmt.Fprintf(&b, "  卖单未匹配：%d 手\n", sum.sellUnmatch)
	fmt.Fprintf(&b, "  占优方：%s\n", auctionBiasWord(sum))
	b.WriteString("\n竞价过程（时间 / 成交价 / 成交量 / 未匹配量 / 方向）：\n")
	for _, row := range rows {
		fmt.Fprintf(&b, "  %s  价 %.3f  量 %d  未匹配 %d  %s\n",
			row.Time, row.Price, row.Match, row.Unmatched, auctionSideWord(row.Side))
	}
	return b.String()
}

// auctionBiasWord says which side of the auction had the upper hand.
func auctionBiasWord(sum auctionSummary) string {
	switch {
	case sum.buyUnmatch > sum.sellUnmatch:
		return "买方占优"
	case sum.sellUnmatch > sum.buyUnmatch:
		return "卖方占优"
	default:
		return "买卖均衡"
	}
}

// auctionSideWord is the direction of one print, in the words the model
// reads.
func auctionSideWord(side string) string {
	switch strings.TrimSpace(side) {
	case "买":
		return "买方主动"
	case "卖":
		return "卖方主动"
	case "中性", "盘":
		return "中性"
	}
	if strings.TrimSpace(side) == "" {
		return ""
	}
	return side
}

// financeSubject is the financial figures of a stock as the model reads
// them.
func financeSubject(view FinanceView) string {
	if view.Code == "" {
		return ""
	}
	var b strings.Builder
	fmt.Fprintf(&b, "股票 %s 的财务数据（数据日期 %s，来源 %s）：\n", view.Code, view.DataDate, view.Source)
	fmt.Fprintf(&b, "  总股本：%.2f 亿股\n", view.ZongGuBen)
	fmt.Fprintf(&b, "  流通股本：%.2f 亿股\n", view.LiuTongGuBen)
	fmt.Fprintf(&b, "  净资产：%.2f 亿元\n", view.ZongZiChan)
	fmt.Fprintf(&b, "  净利润：%.2f 亿元\n", view.JingLiRun)
	fmt.Fprintf(&b, "  主营业务收入：%.2f 亿元\n", view.ZhuYingShouRu)
	fmt.Fprintf(&b, "  每股净资产：%.2f 元\n", view.MeiGuJingZiChan)
	fmt.Fprintf(&b, "  股东户数：%.0f 户\n", view.GuDongRenShu)
	return b.String()
}

// indicatorSubject is the technical indicators of a stock as the model
// reads them: the latest bars, with the signals they carry.
func indicatorSubject(view IndicatorView) string {
	if len(view.Rows) == 0 {
		return ""
	}
	var b strings.Builder
	fmt.Fprintf(&b, "股票 %s 的技术指标（周期 %s，数据日期 %s）：\n", view.Code, view.Period, view.DataDate)
	if strings.TrimSpace(view.Note) != "" {
		fmt.Fprintf(&b, "  备注：%s\n", view.Note)
	}
	b.WriteString("\n最近 10 根K线的指标（收盘价 / MA5 / MA10 / MA20 / MACD / KDJ / RSI6 / 信号）：\n")
	start := len(view.Rows) - 10
	if start < 0 {
		start = 0
	}
	for _, row := range view.Rows[start:] {
		fmt.Fprintf(&b, "  %s  收 %.2f  MA5 %.2f  MA10 %.2f  MA20 %.2f  MACD %.3f  K %.1f D %.1f J %.1f  RSI6 %.1f  %s\n",
			row.Date, row.Close, row.MA5, row.MA10, row.MA20, row.MACD,
			row.K, row.D, row.J, row.RSI6, strings.TrimSpace(row.Signals))
	}
	return b.String()
}

// newsSubject is the news of a stock as the model reads it.
func newsSubject(view NewsView) string {
	if len(view.Rows) == 0 {
		return ""
	}
	var b strings.Builder
	fmt.Fprintf(&b, "股票 %s 的资讯（共 %d 条）：\n", view.Code, len(view.Rows))
	for i, row := range view.Rows {
		if i >= 12 {
			fmt.Fprintf(&b, "  …… 其余 %d 条略\n", len(view.Rows)-12)
			break
		}
		fmt.Fprintf(&b, "  [%s] %s（%s）\n", row.Time, row.Title, row.Source)
		if strings.TrimSpace(row.Summary) != "" {
			fmt.Fprintf(&b, "      %s\n", row.Summary)
		}
	}
	return b.String()
}

// blocksSubject is the blocks a stock belongs to as the model reads them.
func blocksSubject(code string, rows []BlockMemberRow) string {
	if len(rows) == 0 {
		return ""
	}
	var b strings.Builder
	fmt.Fprintf(&b, "股票 %s 所属的板块（%d 个）：\n", code, len(rows))
	for _, row := range rows {
		fmt.Fprintf(&b, "  %s", row.Block)
		if strings.TrimSpace(row.Code) != "" {
			fmt.Fprintf(&b, "（%s）", row.Code)
		}
		b.WriteString("\n")
	}
	return b.String()
}

// overviewSubject is the basic information of a stock as the model reads
// it.
func overviewSubject(detail StockDetail) string {
	if detail.Code == "" {
		return ""
	}
	var b strings.Builder
	fmt.Fprintf(&b, "股票 %s %s 的基本信息：\n", detail.Code, detail.Name)
	fmt.Fprintf(&b, "  最新价：%.2f\n", detail.Price)
	fmt.Fprintf(&b, "  昨收：%.2f\n", detail.LastClose)
	fmt.Fprintf(&b, "  今开：%.2f  最高：%.2f  最低：%.2f\n", detail.Open, detail.High, detail.Low)
	fmt.Fprintf(&b, "  涨跌幅：%+.2f%%\n", detail.ChangePct)
	fmt.Fprintf(&b, "  成交量：%.0f 手\n", detail.Volume)
	if strings.TrimSpace(detail.Board) != "" {
		fmt.Fprintf(&b, "  市场板块：%s\n", detail.Board)
	}
	if strings.TrimSpace(detail.Region) != "" {
		fmt.Fprintf(&b, "  地域：%s\n", detail.Region)
	}
	if strings.TrimSpace(detail.Industry) != "" {
		fmt.Fprintf(&b, "  行业：%s\n", detail.Industry)
	}
	if detail.TotalMarketCap > 0 {
		fmt.Fprintf(&b, "  总市值：%.2f 亿元\n", detail.TotalMarketCap)
	}
	if detail.ST {
		b.WriteString("  该股为 ST（特别处理）股。\n")
	}
	fmt.Fprintf(&b, "  数据日期：%s\n", detail.DataDate)
	return b.String()
}

// xdxrSubject is the dividend and split history of a stock as the model
// reads it.
func xdxrSubject(rows []XdxrRow) string {
	if len(rows) == 0 {
		return ""
	}
	var b strings.Builder
	fmt.Fprintf(&b, "除权除息记录（%d 条）：\n", len(rows))
	for i, row := range rows {
		if i >= 20 {
			fmt.Fprintf(&b, "  …… 其余 %d 条略\n", len(rows)-20)
			break
		}
		fmt.Fprintf(&b, "  %s  %s\n", row.Date, xdxrText(row))
	}
	return b.String()
}

// xdxrText is one row of the dividend history in a sentence.
func xdxrText(row XdxrRow) string {
	parts := make([]string, 0, 4)
	if row.FenHong > 0 {
		parts = append(parts, fmt.Sprintf("送红股 %.4f", row.FenHong))
	}
	if row.SongZhuanGu > 0 {
		parts = append(parts, fmt.Sprintf("送转股 %.4f", row.SongZhuanGu))
	}
	if row.PeiGu > 0 {
		parts = append(parts, fmt.Sprintf("配股 %.4f（价 %.2f）", row.PeiGu, row.PeiGuJia))
	}
	if len(parts) == 0 {
		return "无分红送转"
	}
	return strings.Join(parts, "，")
}

// watchlistSubject is the 自选股 page as the model reads it: what the
// user follows, and what the market did to it.
func watchlistSubject(rows []PageRow, dataDate string) string {
	if len(rows) == 0 {
		return ""
	}
	var b strings.Builder
	fmt.Fprintf(&b, "自选股（共 %d 只", len(rows))
	if strings.TrimSpace(dataDate) != "" {
		fmt.Fprintf(&b, "，数据日期 %s", dataDate)
	}
	b.WriteString("）：\n")
	for i, row := range rows {
		if i >= 30 {
			fmt.Fprintf(&b, "  …… 其余 %d 只略\n", len(rows)-30)
			break
		}
		fmt.Fprintf(&b, "  %s\n", watchlistRowText(row))
	}
	return b.String()
}

// watchlistRowText is one row of the watchlist in a sentence: the stock,
// what the market did to it, and why the user keeps it.
func watchlistRowText(row PageRow) string {
	code := strings.TrimSpace(row.Cells["code"])
	name := strings.TrimSpace(row.Cells["name"])
	head := code
	if name != "" {
		head = code + " " + name
	}
	parts := make([]string, 0, 5)
	for _, item := range []struct{ key, label string }{
		{"price", "现价"},
		{"change", "涨跌幅"},
		{"group", "分组"},
		{"note", "备注"},
		{"added", "加入时间"},
	} {
		value := strings.TrimSpace(row.Cells[item.key])
		if value == "" || value == "—" {
			continue
		}
		parts = append(parts, item.label+" "+value)
	}
	if len(parts) == 0 {
		return head
	}
	return head + "  " + strings.Join(parts, "  ")
}

// reviewSubject is the 每日复盘 record as the model reads it: what the
// user bought on the day, and what the market gave back.
func reviewSubject(view ReviewView) string {
	if len(view.Rows) == 0 {
		return ""
	}
	var b strings.Builder
	fmt.Fprintf(&b, "每日复盘记录 %s（共 %d 只股票）：\n", view.Date, len(view.Rows))
	for i, row := range view.Rows {
		if i >= 30 {
			fmt.Fprintf(&b, "  …… 其余 %d 只略\n", len(view.Rows)-30)
			break
		}
		fmt.Fprintf(&b, "  %s\n", reviewRowText(row, view.Horizons))
	}
	sum := view.Summary
	fmt.Fprintf(&b, "\n汇总：\n")
	fmt.Fprintf(&b, "  有行情 %d 只 · 上涨 %d · 下跌 %d · 平盘 %d\n",
		sum.WithData, sum.Up, sum.Down, sum.Flat)
	fmt.Fprintf(&b, "  最新平均涨跌 %s · 平均最高涨幅 %s · 平均最大回撤 %s\n",
		reviewPctText(sum.AvgLatest), reviewPctText(sum.AvgMaxGain), reviewPctText(sum.AvgMaxDrawdown))
	for _, stat := range sum.Horizons {
		fmt.Fprintf(&b, "  第%d日：样本 %d · 上涨 %d · 胜率 %s · 平均涨跌 %s\n",
			stat.Horizon, stat.Samples, stat.Up, reviewRateText(stat.WinRate), reviewPctText(stat.AvgReturn))
	}
	if sum.Quality != nil {
		fmt.Fprintf(&b, "  选股质量：%s · %.1f 分（胜率 %s · 平均涨跌 %s · 平均最大回撤 %s）\n",
			sum.Quality.Grade, sum.Quality.Score,
			reviewRateText(sum.Quality.WinRate), reviewPctText(sum.Quality.AvgReturn), reviewPctText(sum.Quality.AvgMaxDrawdown))
	}
	return b.String()
}

// reviewRowText is one stock of the record: what it was bought at, and
// what it did since.
func reviewRowText(row dailyreview.Row, horizons []int) string {
	head := row.Code
	if strings.TrimSpace(row.Name) != "" {
		head = row.Code + " " + row.Name
	}
	parts := []string{fmt.Sprintf("加入价 %.2f", row.AddedPrice)}
	if row.LatestPrice != nil {
		parts = append(parts, fmt.Sprintf("最新价 %.2f", *row.LatestPrice))
	}
	if row.LatestReturn != nil {
		parts = append(parts, fmt.Sprintf("最新涨跌 %+.2f%%", *row.LatestReturn))
	}
	if row.TodayReturn != nil {
		parts = append(parts, fmt.Sprintf("今日涨跌 %+.2f%%", *row.TodayReturn))
	}
	for _, horizon := range horizons {
		value, ok := row.Returns[horizon]
		if !ok || value == nil {
			continue
		}
		parts = append(parts, fmt.Sprintf("第%d日 %+.2f%%", horizon, *value))
	}
	if row.MaxDrawdown != nil {
		parts = append(parts, fmt.Sprintf("最大回撤 %+.2f%%", *row.MaxDrawdown))
	}
	if note := strings.TrimSpace(row.Note); note != "" {
		parts = append(parts, "备注 "+note)
	}
	return head + "  " + strings.Join(parts, "  ")
}

// todaySubject is the 今日决策 page as the model reads it: what the day
// looks like, what it picked, and what the user still has to do.
func todaySubject(today *dashboard.Today) string {
	if today == nil {
		return ""
	}
	var b strings.Builder
	dataDate := strings.TrimSpace(today.Data.LatestSnapshotDate)
	if dataDate == "" {
		dataDate = strings.TrimSpace(today.Data.LatestKlineDate)
	}
	if dataDate == "" {
		b.WriteString("今日决策（数据日期未知）：\n")
	} else {
		fmt.Fprintf(&b, "今日决策（数据日期 %s）：\n", dataDate)
	}
	if title := strings.TrimSpace(today.Brief.Title); title != "" {
		fmt.Fprintf(&b, "  结论：%s\n", title)
	}
	if detail := strings.TrimSpace(today.Brief.Detail); detail != "" {
		fmt.Fprintf(&b, "  依据：%s\n", detail)
	}
	fmt.Fprintf(&b, "  方法：共 %d 个 · 通过资格 %d 个\n", today.Methods.Total, today.Methods.Verified)
	if sel := today.Selection; sel != nil {
		fmt.Fprintf(&b, "  选股：扫描 %d 只 · 合格方法 %d 个 · 候选 %d 只 · 可买 %d 只\n",
			sel.ScannedStocks, sel.EligibleMethods, sel.CandidateCount, sel.BuyCount)
		for i, candidate := range sel.Candidates {
			if i >= 20 {
				fmt.Fprintf(&b, "    …… 其余 %d 只略\n", len(sel.Candidates)-20)
				break
			}
			fmt.Fprintf(&b, "    %s\n", todayCandidateText(candidate))
		}
	}
	fmt.Fprintf(&b, "  持仓：%d 只 · 需处理 %d 只", today.Positions.HoldingCount, today.Positions.UrgentActions)
	if run := strings.TrimSpace(today.Positions.LatestRunDate); run != "" {
		fmt.Fprintf(&b, " · 最近判断 %s", run)
	}
	b.WriteString("\n")
	if today.Health.Overall != "" {
		fmt.Fprintf(&b, "  系统健康：%s\n", today.Health.Overall)
		for _, signal := range today.Health.Signals {
			fmt.Fprintf(&b, "    %s %s %s\n", signal.Label, signal.Value, signal.Status)
		}
	}
	if today.WorkLog.Available {
		for _, line := range today.WorkLog.Lines {
			fmt.Fprintf(&b, "  %s：%d · %s\n", line.Label, line.Value, line.Detail)
		}
	}
	return b.String()
}

// todayCandidateText is one candidate of the day in a sentence.
func todayCandidateText(candidate selection.Candidate) string {
	head := fmt.Sprintf("%d %s %s %s 评分 %.1f",
		candidate.Rank, candidate.Code, candidate.Action, candidate.DataDate, candidate.Score)
	parts := make([]string, 0, 3)
	if window := strings.TrimSpace(candidate.BuyWindow); window != "" {
		parts = append(parts, "买入窗口 "+window)
	}
	if candidate.PositionCapPct > 0 {
		parts = append(parts, fmt.Sprintf("仓位上限 %.0f%%", candidate.PositionCapPct))
	}
	if len(candidate.Triggers) > 0 {
		parts = append(parts, fmt.Sprintf("触发 %d 个", len(candidate.Triggers)))
	}
	if len(parts) == 0 {
		return head
	}
	return head + "  " + strings.Join(parts, "  ")
}
