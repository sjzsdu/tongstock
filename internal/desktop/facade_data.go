package desktop

import (
	"context"
	"fmt"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/sjzsdu/tongstock/internal/marketsnapshot"
	"github.com/sjzsdu/tongstock/pkg/newsfeed"
	"github.com/sjzsdu/tongstock/pkg/newsfeed/sources"
	"github.com/sjzsdu/tongstock/pkg/param"
	"github.com/sjzsdu/tongstock/pkg/signal"
	"github.com/sjzsdu/tongstock/pkg/ta"
	"github.com/sjzsdu/tongstock/pkg/tdx"
)

// The read models of the pages that were the CLI's per-stock and market
// commands: finance / xdxr / company / news / indicator / auction / block,
// plus the securities master, the market snapshots and the ops gates. Every
// method delegates to the same service the CLI calls; nothing is recomputed
// here beyond turning the domain structs into rows a list page can show.

// upstream is the TDX service the per-stock reads share. It is nil in the
// cache-only fallback, where those reads are explicitly unavailable.
func (f *Facade) upstream() (*tdx.Service, error) {
	if f.engine.Data == nil {
		return nil, fmt.Errorf("离线模式只提供本地缓存；该功能需要联网后重启桌面端")
	}
	return f.engine.Data, nil
}

// FinanceView is what finance <code> prints, as fields.
type FinanceView struct {
	Code            string  `json:"code"`
	ZongGuBen       float64 `json:"zong_gu_ben"`
	LiuTongGuBen    float64 `json:"liu_tong_gu_ben"`
	ZongZiChan      float64 `json:"zong_zi_chan"`
	JingZiChan      float64 `json:"jing_zi_chan"`
	ZhuYingShouRu   float64 `json:"zhu_ying_shou_ru"`
	JingLiRun       float64 `json:"jing_li_run"`
	MeiGuJingZiChan float64 `json:"mei_gu_jing_zi_chan"`
	GuDongRenShu    float64 `json:"gu_dong_ren_shu"`
	UpdatedDate     string  `json:"updated_date"`
}

// Finance reads the finance snapshot of one stock.
func (f *Facade) Finance(code string) (FinanceView, error) {
	code = strings.TrimSpace(code)
	if code == "" {
		return FinanceView{}, fmt.Errorf("请输入股票代码")
	}
	up, err := f.upstream()
	if err != nil {
		return FinanceView{}, err
	}
	info, err := up.FetchFinance(code)
	if err != nil {
		return FinanceView{}, fmt.Errorf("获取财务数据失败: %w", err)
	}
	out := FinanceView{
		Code: code, ZongGuBen: info.ZongGuBen, LiuTongGuBen: info.LiuTongGuBen,
		ZongZiChan: info.ZongZiChan, JingZiChan: info.JingZiChan,
		ZhuYingShouRu: info.ZhuYingShouRu, JingLiRun: info.JingLiRun,
		MeiGuJingZiChan: info.MeiGuJingZiChan, GuDongRenShu: info.GuDongRenShu,
	}
	if info.UpdatedDate != 0 {
		// TDX gives the update date as YYYYMMDD; older payloads used a unix
		// stamp. Keep both readable.
		if info.UpdatedDate >= 19000101 {
			out.UpdatedDate = fmt.Sprintf("%d-%02d-%02d",
				info.UpdatedDate/10000, info.UpdatedDate/100%100, info.UpdatedDate%100)
		} else {
			out.UpdatedDate = time.Unix(int64(info.UpdatedDate), 0).Format(dateLayout)
		}
	}
	return out, nil
}

// XdxrRow is one dividend / split record.
type XdxrRow struct {
	Date        string  `json:"date"`
	Category    string  `json:"category"`
	FenHong     float64 `json:"fen_hong"`
	SongZhuanGu float64 `json:"song_zhuan_gu"`
	PeiGu       float64 `json:"pei_gu"`
	PeiGuJia    float64 `json:"pei_gu_jia"`
}

// Xdxr reads the dividend / split history of one stock.
func (f *Facade) Xdxr(code string) ([]XdxrRow, error) {
	code = strings.TrimSpace(code)
	if code == "" {
		return nil, fmt.Errorf("请输入股票代码")
	}
	up, err := f.upstream()
	if err != nil {
		return nil, err
	}
	items, err := up.FetchXdXr(code)
	if err != nil {
		return nil, fmt.Errorf("获取除权除息数据失败: %w", err)
	}
	out := make([]XdxrRow, 0, len(items))
	for _, item := range items {
		if item == nil {
			continue
		}
		out = append(out, XdxrRow{
			Date: item.Date.Format(dateLayout), Category: string(item.Category),
			FenHong: float64(item.FenHong), SongZhuanGu: float64(item.SongZhuanGu),
			PeiGu: float64(item.PeiGu), PeiGuJia: float64(item.PeiGuJia),
		})
	}
	return out, nil
}

// CompanyCategory is one entry of the F10 catalogue.
type CompanyCategory struct {
	Name     string `json:"name"`
	Filename string `json:"filename"`
}

// Company lists the F10 catalogue of one stock.
func (f *Facade) Company(code string) ([]CompanyCategory, error) {
	code = strings.TrimSpace(code)
	if code == "" {
		return nil, fmt.Errorf("请输入股票代码")
	}
	up, err := f.upstream()
	if err != nil {
		return nil, err
	}
	cats, err := up.FetchCompanyCategory(code)
	if err != nil {
		return nil, fmt.Errorf("获取 F10 目录失败: %w", err)
	}
	out := make([]CompanyCategory, 0, len(cats))
	for _, cat := range cats {
		out = append(out, CompanyCategory{Name: cat.Name, Filename: cat.Filename})
	}
	return out, nil
}

// CompanyContent reads one F10 block of one stock.
func (f *Facade) CompanyContent(code, block string) (string, error) {
	code = strings.TrimSpace(code)
	block = strings.TrimSpace(block)
	if code == "" {
		return "", fmt.Errorf("请输入股票代码")
	}
	if block == "" {
		return "", fmt.Errorf("请选择 F10 栏目")
	}
	up, err := f.upstream()
	if err != nil {
		return "", err
	}
	content, err := up.FetchCompanyBlock(code, block)
	if err != nil {
		return "", fmt.Errorf("获取 F10 内容失败: %w", err)
	}
	return content, nil
}

// newsService is the news application service, shared with the background
// news sync when it is running.
func (f *Facade) newsService() (*newsfeed.Service, error) {
	if f.background != nil && f.background.News != nil {
		return f.background.News, nil
	}
	f.newsOnce.Do(func() {
		store, err := newsfeed.NewStoreWithStorage(f.engine.Storage)
		if err != nil {
			f.newsErr = fmt.Errorf("初始化资讯存储失败: %w", err)
			return
		}
		svc, err := newsfeed.NewService(store, sources.NewAllSources(), newsfeed.NewDBDirectory(f.engine.Storage.DB()))
		if err != nil {
			f.newsErr = fmt.Errorf("初始化资讯服务失败: %w", err)
			return
		}
		f.newsSvc = svc
	})
	if f.newsErr != nil {
		return nil, f.newsErr
	}
	return f.newsSvc, nil
}

// newsMode maps the desktop's always-online read mode to the news
// consistency contract.
func (f *Facade) newsMode() newsfeed.ConsistencyMode {
	if f.offline {
		return newsfeed.NewsCacheOnly
	}
	return newsfeed.NewsRequireFresh
}

// NewsRow is one item of the news list of a stock.
type NewsRow struct {
	Time    string `json:"time"`
	Source  string `json:"source"`
	Type    string `json:"type"`
	Title   string `json:"title"`
	Summary string `json:"summary"`
	URL     string `json:"url"`
	Match   string `json:"match"`
}

// NewsView is the result of `tongstock news query <code>`.
type NewsView struct {
	Code      string    `json:"code"`
	Status    string    `json:"status"`
	Message   string    `json:"message"`
	WeakCount int       `json:"weak_count"`
	Rows      []NewsRow `json:"rows"`
}

// StockNews reads the latest news of one stock.
func (f *Facade) StockNews(ctx context.Context, code string) (NewsView, error) {
	code = strings.TrimSpace(code)
	if code == "" {
		return NewsView{}, fmt.Errorf("请输入股票代码")
	}
	svc, err := f.newsService()
	if err != nil {
		return NewsView{}, err
	}
	result, err := svc.StockNews(ctx, newsfeed.StockNewsRequest{
		Code: code, Mode: f.newsMode(), Limit: 30, IncludeMentions: false,
	})
	if err != nil {
		return NewsView{}, fmt.Errorf("读取个股资讯失败: %w", err)
	}
	out := NewsView{Code: code, Status: result.Status, Message: result.Message, WeakCount: result.WeakCount}
	for _, item := range result.Items {
		match := ""
		if len(item.StockRefs) > 0 {
			switch item.StockRefs[0].MatchType {
			case newsfeed.MatchNative:
				match = "原生"
			case newsfeed.MatchCodeHit:
				match = "代码命中"
			case newsfeed.MatchNameHit:
				match = "名称命中"
			}
		}
		out.Rows = append(out.Rows, NewsRow{
			Time: item.PublishTime.Format(dateTimeLayout), Source: string(item.Source),
			Type: string(item.NewsType), Title: item.Title, Summary: item.Summary,
			URL: item.URL, Match: match,
		})
	}
	if len(out.Rows) == 0 && out.Message == "" {
		out.Message = "没有可用的资讯。"
	}
	return out, nil
}

// TopicRow is one stock of the hot list of a day.
type TopicRow struct {
	Rank     int    `json:"rank"`
	Code     string `json:"code"`
	Name     string `json:"name"`
	Mentions int    `json:"mentions"`
	HotScore int    `json:"hot_score"`
	Sources  string `json:"sources"`
}

// TopicView is the result of `tongstock topic [date]`.
type TopicView struct {
	Date        string     `json:"date"`
	TradingDate string     `json:"trading_date"`
	Fallback    bool       `json:"fallback"`
	Status      string     `json:"status"`
	Message     string     `json:"message"`
	SyncedCount int        `json:"synced_count"`
	Rows        []TopicRow `json:"rows"`
}

// HotTopics aggregates the news of a day into the hot stocks of the day.
func (f *Facade) HotTopics(ctx context.Context, date string) (TopicView, error) {
	svc, err := f.newsService()
	if err != nil {
		return TopicView{}, err
	}
	date = strings.TrimSpace(date)
	if date != "" {
		if _, err := time.Parse(dateLayout, date); err != nil {
			return TopicView{}, fmt.Errorf("日期格式应为 YYYY-MM-DD: %q", date)
		}
	}
	result, err := svc.HotStockTopics(ctx, newsfeed.HotTopicsRequest{
		Date: date, Top: 20, Mode: f.newsMode(),
	})
	if err != nil {
		return TopicView{}, fmt.Errorf("读取热门股票失败: %w", err)
	}
	out := TopicView{
		Date: result.Date, TradingDate: result.TradingDate, Fallback: result.Fallback,
		Status: result.Status, Message: result.Message, SyncedCount: result.SyncedCount,
	}
	for i, item := range result.Items {
		out.Rows = append(out.Rows, TopicRow{
			Rank: i + 1, Code: item.Code, Name: item.Name,
			Mentions: item.Mentions, HotScore: item.HotScore,
			Sources: strings.Join(item.Sources, "、"),
		})
	}
	if len(out.Rows) == 0 && out.Message == "" {
		out.Message = "该日期没有可用的资讯。"
	}
	return out, nil
}

// AuctionRow is one call-auction print.
type AuctionRow struct {
	Time      string  `json:"time"`
	Price     float64 `json:"price"`
	Match     int64   `json:"match"`
	Unmatched int64   `json:"unmatched"`
	Side      string  `json:"side"`
}

// Auction reads the call-auction prints of one stock.
func (f *Facade) Auction(code string) ([]AuctionRow, error) {
	code = strings.TrimSpace(code)
	if code == "" {
		return nil, fmt.Errorf("请输入股票代码")
	}
	up, err := f.upstream()
	if err != nil {
		return nil, err
	}
	resp, err := up.GetCallAuction(code)
	if err != nil {
		return nil, fmt.Errorf("获取集合竞价数据失败: %w", err)
	}
	out := make([]AuctionRow, 0, len(resp.List))
	for _, item := range resp.List {
		if item == nil {
			continue
		}
		side := "买"
		if item.Flag < 0 {
			side = "卖"
		}
		out = append(out, AuctionRow{
			Time: item.Time.Format("15:04:05"), Price: item.Price,
			Match: item.Match, Unmatched: item.Unmatched, Side: side,
		})
	}
	return out, nil
}

// blockFiles are the block files the CLI's `block` command knows.
var blockFiles = []struct {
	File string
	Name string
	Desc string
}{
	{"block.dat", "综合板块", "综合分类"},
	{"block_zs.dat", "指数板块", "主要指数成分股"},
	{"block_fg.dat", "行业板块", "行业分类"},
	{"block_gn.dat", "概念板块", "概念主题"},
}

// BlockFile is one selectable block file.
type BlockFile struct {
	File string `json:"file"`
	Name string `json:"name"`
	Desc string `json:"desc"`
}

// BlockFiles lists the block files.
func BlockFiles() []BlockFile {
	out := make([]BlockFile, 0, len(blockFiles))
	for _, item := range blockFiles {
		out = append(out, BlockFile{File: item.File, Name: item.Name, Desc: item.Desc})
	}
	return out
}

// BlockRow is one block with its member count.
type BlockRow struct {
	Name    string `json:"name"`
	Type    uint16 `json:"type"`
	Count   int    `json:"count"`
	Example string `json:"example"`
}

// Blocks lists the blocks of one block file. An empty file means the index
// blocks the CLI defaults to.
func (f *Facade) Blocks(file string) ([]BlockRow, error) {
	file = strings.TrimSpace(file)
	if file == "" {
		file = "block_zs.dat"
	}
	up, err := f.upstream()
	if err != nil {
		return nil, err
	}
	items, err := up.FetchBlock(file)
	if err != nil {
		return nil, fmt.Errorf("获取板块信息失败: %w", err)
	}
	type stat struct {
		typ   uint16
		codes []string
	}
	stats := map[string]*stat{}
	for _, item := range items {
		if item == nil || !validBlockName(item.BlockName) {
			continue
		}
		s, ok := stats[item.BlockName]
		if !ok {
			s = &stat{typ: item.BlockType}
			stats[item.BlockName] = s
		}
		s.codes = append(s.codes, item.StockCode)
	}
	out := make([]BlockRow, 0, len(stats))
	for name, s := range stats {
		example := strings.Join(s.codes, ", ")
		if len(s.codes) > 3 {
			example = strings.Join(s.codes[:3], ", ") + "..."
		}
		out = append(out, BlockRow{Name: name, Type: s.typ, Count: len(s.codes), Example: example})
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Count > out[j].Count })
	return out, nil
}

// validBlockName drops the numeric and blank names the block files carry.
func validBlockName(name string) bool {
	name = strings.TrimSpace(name)
	if name == "" {
		return false
	}
	if _, err := strconv.Atoi(name); err == nil {
		return false
	}
	return true
}

// BlockMemberRow is one member of one block.
type BlockMemberRow struct {
	Block string `json:"block"`
	Code  string `json:"code"`
	Name  string `json:"name"`
}

// BlockMembers lists the members of the blocks whose name contains the
// query, with the names resolved from the local securities master.
func (f *Facade) BlockMembers(file, query string) ([]BlockMemberRow, error) {
	file = strings.TrimSpace(file)
	if file == "" {
		file = "block_zs.dat"
	}
	query = strings.TrimSpace(query)
	if query == "" {
		return nil, fmt.Errorf("请输入板块名称")
	}
	up, err := f.upstream()
	if err != nil {
		return nil, err
	}
	items, err := up.FetchBlock(file)
	if err != nil {
		return nil, fmt.Errorf("获取板块信息失败: %w", err)
	}
	names := f.codeNames()
	var out []BlockMemberRow
	for _, item := range items {
		if item == nil || !validBlockName(item.BlockName) {
			continue
		}
		if !strings.Contains(item.BlockName, query) {
			continue
		}
		out = append(out, BlockMemberRow{
			Block: item.BlockName, Code: item.StockCode, Name: names[item.StockCode],
		})
	}
	if len(out) == 0 {
		return nil, fmt.Errorf("未找到板块: %s", query)
	}
	return out, nil
}

// BlocksOfStock lists the blocks one stock belongs to, across all block
// files — the CLI's `block show --code`.
func (f *Facade) BlocksOfStock(code string) ([]BlockMemberRow, error) {
	code = strings.TrimSpace(code)
	if code == "" {
		return nil, fmt.Errorf("请输入股票代码")
	}
	up, err := f.upstream()
	if err != nil {
		return nil, err
	}
	var out []BlockMemberRow
	for _, file := range blockFiles {
		items, err := up.FetchBlock(file.File)
		if err != nil {
			continue
		}
		for _, item := range items {
			if item == nil || item.StockCode != code {
				continue
			}
			out = append(out, BlockMemberRow{Block: item.BlockName, Code: code})
		}
	}
	return out, nil
}

// codeNames maps the local securities master's codes to names.
func (f *Facade) codeNames() map[string]string {
	if f.stockinfo == nil {
		return nil
	}
	infos, err := f.stockinfo.GetAll()
	if err != nil {
		return nil
	}
	names := make(map[string]string, len(infos))
	for _, info := range infos {
		names[info.Code] = info.Name
	}
	return names
}

// IndicatorRow is one bar with its indicators and the signals dated on it.
type IndicatorRow struct {
	Date    string  `json:"date"`
	Close   float64 `json:"close"`
	MA5     float64 `json:"ma5"`
	MA10    float64 `json:"ma10"`
	MA20    float64 `json:"ma20"`
	MA60    float64 `json:"ma60"`
	DIF     float64 `json:"dif"`
	DEA     float64 `json:"dea"`
	MACD    float64 `json:"macd"`
	K       float64 `json:"k"`
	D       float64 `json:"d"`
	J       float64 `json:"j"`
	RSI6    float64 `json:"rsi6"`
	RSI12   float64 `json:"rsi12"`
	Signals string  `json:"signals"`
}

// IndicatorView is the indicator table of one stock.
type IndicatorView struct {
	Code     string         `json:"code"`
	Period   string         `json:"period"`
	DataDate string         `json:"data_date"`
	Rows     []IndicatorRow `json:"rows"`
	Note     string         `json:"note"`
}

// indicatorRows is how many bars the indicator table keeps, the CLI's
// default count.
const indicatorRows = 120

// Indicators computes the indicators of one stock over its most recent bars.
// Daily bars go through the unified read model; the other periods come from
// the upstream, exactly as `kline --type` does.
func (f *Facade) Indicators(ctx context.Context, code, period string) (IndicatorView, error) {
	period = strings.ToLower(strings.TrimSpace(period))
	if period == "" {
		period = "day"
	}
	series, err := f.Klines(ctx, code, period)
	if err != nil {
		return IndicatorView{}, err
	}
	points := series.Points
	if len(points) > 250 {
		points = points[len(points)-250:]
	}
	inputs := make([]ta.KlineInput, 0, len(points))
	for _, p := range points {
		t, err := time.Parse(dateLayout, p.Time)
		if err != nil {
			t, _ = time.Parse(dateTimeLayout, p.Time)
		}
		inputs = append(inputs, ta.KlineInput{
			Time: t, Open: p.Open, High: p.High, Low: p.Low, Close: p.Close, Volume: p.Volume,
		})
	}
	out := IndicatorView{Code: series.Code, Period: period, DataDate: series.DataDate}
	if len(inputs) == 0 {
		out.Note = "没有可用于计算的 K 线。"
		return out, nil
	}
	_ = param.AutoInit()
	cfg := param.Resolve(series.Code, param.DetectCategory(series.Code))
	result := ta.Calculate(inputs, cfg)
	signals := signal.Detect(series.Code, inputs, result, nil)

	start := 0
	if len(inputs) > indicatorRows {
		start = len(inputs) - indicatorRows
	}
	for i := start; i < len(inputs); i++ {
		row := IndicatorRow{
			Date: inputs[i].Time.Format(dateLayout), Close: inputs[i].Close,
			MA5: at(result.MA["5"], i), MA10: at(result.MA["10"], i), MA20: at(result.MA["20"], i),
			MA60: at(result.MA["60"], i), RSI6: at(result.RSI["6"], i), RSI12: at(result.RSI["12"], i),
		}
		if result.MACD != nil {
			row.DIF, row.DEA, row.MACD = at(result.MACD.DIF, i), at(result.MACD.DEA, i), at(result.MACD.Hist, i)
		}
		if result.KDJ != nil {
			row.K, row.D, row.J = at(result.KDJ.K, i), at(result.KDJ.D, i), at(result.KDJ.J, i)
		}
		var labels []string
		for _, sig := range signals {
			if sig.Date.Equal(inputs[i].Time) {
				labels = append(labels, sig.Indicator+string(sig.Type))
			}
		}
		row.Signals = strings.Join(labels, ", ")
		out.Rows = append(out.Rows, row)
	}
	return out, nil
}

// at reads one value of an indicator series, 0 when the series is shorter.
func at(series []float64, i int) float64 {
	if i < 0 || i >= len(series) {
		return 0
	}
	return series[i]
}

// ScreenRow is one stock of the signal screen.
type ScreenRow struct {
	Code    string  `json:"code"`
	Date    string  `json:"date"`
	Close   float64 `json:"close"`
	MA5     float64 `json:"ma5"`
	MA10    float64 `json:"ma10"`
	MA20    float64 `json:"ma20"`
	DIF     float64 `json:"dif"`
	K       float64 `json:"k"`
	J       float64 `json:"j"`
	Signals string  `json:"signals"`
	Err     string  `json:"err,omitempty"`
}

// signalKinds are the signal filters the screen accepts, the CLI's names.
var signalKinds = map[string]signal.SignalType{
	"golden_cross": signal.SignalGoldenCross,
	"death_cross":  signal.SignalDeathCross,
	"overbought":   signal.SignalOverbought,
	"oversold":     signal.SignalOversold,
}

// SignalKinds lists the screen filters.
func SignalKinds() []string {
	return []string{"", "golden_cross", "death_cross", "overbought", "oversold"}
}

// Screen computes the indicators of the given codes and keeps those whose
// latest bar carries the requested signal (all when signal is empty).
func (f *Facade) Screen(ctx context.Context, codes []string, period, kind string) ([]ScreenRow, error) {
	period = strings.ToLower(strings.TrimSpace(period))
	if period == "" {
		period = "day"
	}
	kind = strings.ToLower(strings.TrimSpace(kind))
	var want signal.SignalType
	if kind != "" {
		t, ok := signalKinds[kind]
		if !ok {
			return nil, fmt.Errorf("未知的信号类型 %q", kind)
		}
		want = t
	}
	out := make([]ScreenRow, 0, len(codes))
	for _, code := range codes {
		code = strings.TrimSpace(code)
		if code == "" {
			continue
		}
		view, err := f.Indicators(ctx, code, period)
		row := ScreenRow{Code: code}
		if err != nil {
			row.Err = err.Error()
			out = append(out, row)
			continue
		}
		if len(view.Rows) == 0 {
			row.Err = "没有 K 线"
			out = append(out, row)
			continue
		}
		last := view.Rows[len(view.Rows)-1]
		row.Date, row.Close, row.MA5, row.MA10, row.MA20 = last.Date, last.Close, last.MA5, last.MA10, last.MA20
		row.DIF, row.K, row.J, row.Signals = last.DIF, last.K, last.J, last.Signals
		if want != "" {
			found := false
			for _, r := range view.Rows {
				if strings.Contains(r.Signals, string(want)) {
					found = true
					row.Signals = r.Signals
					break
				}
			}
			if !found {
				continue
			}
		}
		out = append(out, row)
	}
	return out, nil
}

// MarketSnapshotRow is one row of the market snapshot list.
type MarketSnapshotRow struct {
	ID        string  `json:"id"`
	Date      string  `json:"date"`
	Universe  string  `json:"universe"`
	Status    string  `json:"status"`
	Frozen    bool    `json:"frozen"`
	Coverage  float64 `json:"coverage"`
	Ready     int     `json:"ready"`
	Expected  int     `json:"expected"`
	Scannable bool    `json:"scannable"`
	Reason    string  `json:"reason"`
}

// MarketSnapshots lists the market snapshots, newest first.
func (f *Facade) MarketSnapshots(ctx context.Context, status string) ([]MarketSnapshotRow, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	items, err := f.snapshots.ListMarketSnapshots("", "", strings.TrimSpace(status))
	if err != nil {
		return nil, fmt.Errorf("读取市场快照失败: %w", err)
	}
	out := make([]MarketSnapshotRow, 0, len(items))
	for _, item := range items {
		if item == nil {
			continue
		}
		out = append(out, MarketSnapshotRow{
			ID: item.ID, Date: item.SnapshotDate, Universe: item.Universe.Name,
			Status: item.Status, Frozen: item.Frozen,
			Coverage: item.CoveragePct * 100, Ready: item.ReadyKlineCodes,
			Expected: item.ExpectedKlineCodes, Scannable: item.IsReady(),
			Reason: item.ReadinessReason,
		})
	}
	return out, nil
}

// latestFrozenReady returns the newest frozen ready snapshot, the one the
// decision engines run on.
func (f *Facade) latestFrozenReady() (string, error) {
	items, err := f.snapshots.ListMarketSnapshots("", "", "ready")
	if err != nil {
		return "", err
	}
	for _, item := range items {
		if item != nil && item.Frozen {
			return item.ID, nil
		}
	}
	return "", fmt.Errorf("没有 frozen + ready 的市场快照；先构建并冻结快照")
}

// UniverseRow is one security of the local master.
type UniverseRow struct {
	Code      string  `json:"code"`
	Name      string  `json:"name"`
	Exchange  string  `json:"exchange"`
	Price     float64 `json:"price"`
	ChangePct float64 `json:"change_pct"`
	MarketCap float64 `json:"market_cap"`
	Updated   string  `json:"updated"`
}

// UniverseView is the securities master page's read model.
type UniverseView struct {
	Total     int            `json:"total"`
	Exchanges map[string]int `json:"exchanges"`
	Rows      []UniverseRow  `json:"rows"`
	Note      string         `json:"note"`
}

// universeRows caps what the page renders; the search filters before this.
const universeRows = 500

// Universe lists the securities master, filtered by a code/name query.
func (f *Facade) Universe(query string) (UniverseView, error) {
	if f.stockinfo == nil {
		return UniverseView{}, fmt.Errorf("证券主数据不可用")
	}
	infos, err := f.stockinfo.GetAll()
	if err != nil {
		return UniverseView{}, fmt.Errorf("读取证券主数据失败: %w", err)
	}
	query = strings.TrimSpace(query)
	out := UniverseView{Total: len(infos), Exchanges: map[string]int{}}
	for _, info := range infos {
		out.Exchanges[info.Exchange]++
		if query != "" && !strings.Contains(info.Code, query) && !strings.Contains(info.Name, query) {
			continue
		}
		if len(out.Rows) >= universeRows {
			continue
		}
		row := UniverseRow{
			Code: info.Code, Name: info.Name, Exchange: info.Exchange,
			Price: info.Price, ChangePct: info.ChangePct, MarketCap: info.MarketCap,
		}
		if info.UpdatedAt > 0 {
			row.Updated = time.Unix(info.UpdatedAt, 0).Format(dateLayout)
		}
		out.Rows = append(out.Rows, row)
	}
	if out.Total == 0 {
		out.Note = "证券主数据为空。回 今日决策 点「一键初始化」，或在同步卡片里执行证券主数据同步。"
	} else if len(out.Rows) == 0 {
		out.Note = fmt.Sprintf("没有匹配 %q 的证券。", query)
	}
	return out, nil
}

// FuturesSnapshot is the read model of the snapshot freeze action's result.
type SnapshotResult struct {
	ID       string `json:"id"`
	Date     string `json:"date"`
	Status   string `json:"status"`
	Frozen   bool   `json:"frozen"`
	Coverage string `json:"coverage"`
	Note     string `json:"note"`
}

// marketSnapshotSummary turns a snapshot into the action's result.
func marketSnapshotSummary(s *marketsnapshot.MarketSnapshot, note string) SnapshotResult {
	return SnapshotResult{
		ID: s.ID, Date: s.SnapshotDate, Status: s.Status, Frozen: s.Frozen,
		Coverage: fmt.Sprintf("%.1f%%（%d/%d）", s.CoveragePct*100, s.ReadyKlineCodes, s.ExpectedKlineCodes),
		Note:     note,
	}
}
