package desktop

import (
	"context"
	"fmt"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/sjzsdu/tongstock/internal/app/stockdata"
	"github.com/sjzsdu/tongstock/internal/methodregistry"
)

// Page identifiers used by the native UI. Each one maps to a read model built
// from the same domain repositories/services the CLI and the old Web UI use;
// the view never reads storage or computes business results itself.
const (
	PageMethods   = "methods"
	PageWatchlist = "watchlist"
	PageParadigms = "paradigms"
	PageSelection = "selection"
	PageBlocks    = "blocks"
	PageSettings  = "settings"
)

// PageColumn describes one visible column of a native list page.
type PageColumn struct {
	Key   string
	Label string
}

// PageRow is one record. Cells are keyed by PageColumn.Key.
type PageRow struct {
	Cells map[string]string
}

// PageData is the transport-neutral read model behind a migrated Web page.
// It carries the columns, rows, the data date, a status badge and an explicit
// note so empty/degraded states are rendered instead of silently shown as 0.
type PageData struct {
	Title    string
	Columns  []PageColumn
	Rows     []PageRow
	DataDate string
	Status   string
	Note     string
}

// PageService is the view-facing contract for migrated pages and charts.
// *Facade implements it; headless tests use an in-memory fake.
type PageService interface {
	Page(ctx context.Context, id string) (PageData, error)
	DailyKlines(ctx context.Context, code string) (KlineSeries, error)
}

func pageRow(cells map[string]string) PageRow { return PageRow{Cells: cells} }

func pageDate(t time.Time) string {
	if t.IsZero() {
		return ""
	}
	return t.Format(dateLayout)
}

// Page returns the read model for a migrated page. Every branch delegates to
// an existing repository/service; no business logic is duplicated here.
func (f *Facade) Page(ctx context.Context, id string) (PageData, error) {
	switch id {
	case PageMethods:
		return f.methodsPage(ctx)
	case PageWatchlist:
		return f.watchlistPage(ctx)
	case PageParadigms:
		return f.paradigmsPage()
	case PageSelection:
		return f.selectionPage(ctx)
	case PageBlocks:
		return f.blocksPage()
	case PageSettings:
		return f.settingsPage()
	default:
		return PageData{}, fmt.Errorf("未知的页面: %s", id)
	}
}

func (f *Facade) methodsPage(ctx context.Context) (PageData, error) {
	methods, err := f.methodRepo.Query(ctx, methodregistry.Query{Limit: 500})
	if err != nil {
		return PageData{}, fmt.Errorf("读取方法列表失败: %w", err)
	}
	p := PageData{
		Title:   "我的选股方法",
		Columns: []PageColumn{{"id", "ID"}, {"name", "名称"}, {"status", "状态"}, {"version", "版本"}, {"health", "健康分"}, {"updated", "更新时间"}},
	}
	dataDate := ""
	for _, m := range methods {
		health := ""
		if m.Health != nil {
			health = fmt.Sprintf("%.1f", m.Health.Score)
		}
		if d := pageDate(m.UpdatedAt); d > dataDate {
			dataDate = d
		}
		p.Rows = append(p.Rows, pageRow(map[string]string{
			"id": m.ID, "name": m.Name, "status": string(m.Status),
			"version": strconv.Itoa(m.CurrentVersion), "health": health,
			"updated": pageDate(m.UpdatedAt),
		}))
	}
	p.DataDate = dataDate
	if len(p.Rows) == 0 {
		p.Note = "还没有选股方法。方法由自动研究/挖掘生成后在列表中展示。"
	}
	return p, nil
}

func (f *Facade) watchlistPage(context.Context) (PageData, error) {
	items, err := f.watchlist.GetAll()
	if err != nil {
		return PageData{}, fmt.Errorf("读取自选股失败: %w", err)
	}
	p := PageData{
		Title:   "自选股",
		Columns: []PageColumn{{"code", "代码"}, {"name", "名称"}, {"group", "分组"}, {"note", "备注"}, {"added", "加入时间"}},
	}
	for _, s := range items {
		p.Rows = append(p.Rows, pageRow(map[string]string{
			"code": s.Code, "name": s.Name, "group": s.Group,
			"note": s.Note, "added": pageDate(s.AddedAt),
		}))
	}
	if len(p.Rows) == 0 {
		p.Note = "自选股为空。可在 CLI 中执行 `tongstock watchlist add` 添加。"
	}
	return p, nil
}

func (f *Facade) paradigmsPage() (PageData, error) {
	items, err := f.paradigms.LoadAll()
	if err != nil {
		return PageData{}, fmt.Errorf("读取范式库失败: %w", err)
	}
	p := PageData{
		Title:   "范式库",
		Columns: []PageColumn{{"id", "ID"}, {"name", "名称"}, {"side", "方向"}, {"status", "复核状态"}, {"reliability", "可靠性"}, {"updated", "更新时间"}},
	}
	dataDate := ""
	for _, item := range items {
		if d := pageDate(item.UpdatedAt); d > dataDate {
			dataDate = d
		}
		p.Rows = append(p.Rows, pageRow(map[string]string{
			"id": item.ID, "name": item.Name, "side": item.Side,
			"status": item.ReviewStatus, "reliability": item.Validation.ReliabilityLabel,
			"updated": pageDate(item.UpdatedAt),
		}))
	}
	p.DataDate = dataDate
	if len(p.Rows) == 0 {
		p.Note = "范式库为空。范式由 Agent 对话沉淀，复核状态与可靠性随回测更新。"
	}
	return p, nil
}

func (f *Facade) selectionPage(ctx context.Context) (PageData, error) {
	runs, err := f.selectionRepo.List(ctx, "", "", 1)
	if err != nil {
		return PageData{}, fmt.Errorf("读取选股结果失败: %w", err)
	}
	p := PageData{
		Title:   "信号筛选 / 选股结果",
		Columns: []PageColumn{{"rank", "排名"}, {"code", "代码"}, {"action", "动作"}, {"score", "得分"}, {"date", "数据日期"}},
	}
	if len(runs) == 0 || runs[0] == nil {
		p.Note = "还没有选股运行。先执行选股后再查看信号筛选结果。"
		return p, nil
	}
	run := runs[0]
	p.DataDate = run.SnapshotDate
	p.Status = run.Status
	for _, c := range run.Candidates {
		p.Rows = append(p.Rows, pageRow(map[string]string{
			"rank": strconv.Itoa(c.Rank), "code": c.Code, "action": c.Action,
			"score": fmt.Sprintf("%.1f", c.Score), "date": c.DataDate,
		}))
	}
	if len(p.Rows) == 0 {
		p.Note = fmt.Sprintf("选股运行 %s 没有候选。", run.ID)
	}
	return p, nil
}

func (f *Facade) blocksPage() (PageData, error) {
	pools, err := f.pools.GetAll()
	if err != nil {
		return PageData{}, fmt.Errorf("读取股票池失败: %w", err)
	}
	p := PageData{
		Title:   "股票池",
		Columns: []PageColumn{{"id", "ID"}, {"name", "名称"}, {"desc", "描述"}, {"filters", "条件数"}, {"updated", "更新时间"}},
	}
	dataDate := ""
	for _, pool := range pools {
		if d := pageDate(pool.UpdatedAt); d > dataDate {
			dataDate = d
		}
		p.Rows = append(p.Rows, pageRow(map[string]string{
			"id": pool.ID, "name": pool.Name, "desc": pool.Description,
			"filters": strconv.Itoa(len(pool.Filters)), "updated": pageDate(pool.UpdatedAt),
		}))
	}
	p.DataDate = dataDate
	if len(p.Rows) == 0 {
		p.Note = "还没有自定义股票池。板块浏览能力暂未迁移到原生 UI（见验收清单）。"
	}
	return p, nil
}

func (f *Facade) settingsPage() (PageData, error) {
	cfg := f.cfg
	if cfg == nil {
		return PageData{}, fmt.Errorf("配置不可用")
	}
	p := PageData{
		Title:   "配置",
		Columns: []PageColumn{{"key", "配置项"}, {"value", "值"}},
	}
	add := func(key, value string) {
		p.Rows = append(p.Rows, pageRow(map[string]string{"key": key, "value": value}))
	}
	add("数据库驱动", cfg.Database.Driver)
	add("数据库文件", cfg.Database.DSN)
	add("TDX 主机", strings.Join(cfg.TDX.Hosts, ", "))
	add("缓存后端", cfg.Cache.Backend)
	add("缓存目录", cfg.Cache.Dir)
	add("Agent 启用", strconv.FormatBool(cfg.Agent.Enabled))
	add("Agent Provider", cfg.Agent.Provider)
	add("Agent 模型", cfg.Agent.Model)
	add("Agent 会话", cfg.Agent.Session)
	add("Agent BaseURL", cfg.Agent.BaseURL)
	add("API Key 环境变量", cfg.Agent.APIKeyEnv)
	add("流式输出", strconv.FormatBool(cfg.Agent.Streaming))
	add("请求超时", cfg.Agent.Timeout)
	add("最大 Token", strconv.Itoa(cfg.Agent.MaxTokens))
	p.Note = "只读展示；密钥只读取环境变量名，不展示密钥值。HTTP 令牌相关配置已随传输层下线。"
	return p, nil
}

// KlinePoint is one daily bar for the native K-line chart.
type KlinePoint struct {
	Time   string
	Open   float64
	High   float64
	Low    float64
	Close  float64
	Volume float64
}

// KlineSeries carries the daily bars plus the freshness metadata so the chart
// can show the data date and an explicit degraded/offline reason.
type KlineSeries struct {
	Code      string
	Points    []KlinePoint
	DataDate  string
	Freshness string
	Reason    string
}

// DailyKlines reads daily bars through the unified stockdata service, the
// exact same read path the CLI uses, so freshness/watermark/diagnostics match.
func (f *Facade) DailyKlines(ctx context.Context, code string) (KlineSeries, error) {
	code = strings.TrimSpace(code)
	if code == "" {
		return KlineSeries{}, fmt.Errorf("请输入股票代码")
	}
	result, err := f.engine.StockData.Query(ctx, stockdata.DataRequest{
		Spec: stockdata.DayKlineSpec(code), Mode: f.mode,
	})
	if err != nil {
		return KlineSeries{}, err
	}
	out := KlineSeries{
		Code: code, Freshness: result.Metadata.Freshness, Reason: result.Metadata.Reason,
	}
	for _, k := range result.Klines {
		if k == nil {
			continue
		}
		out.Points = append(out.Points, KlinePoint{
			Time: k.Time.Format(dateLayout), Open: k.Open, High: k.High,
			Low: k.Low, Close: k.Close, Volume: k.Volume,
		})
	}
	if len(out.Points) > 0 {
		out.DataDate = out.Points[len(out.Points)-1].Time
	}
	return out, nil
}

// chartPeriodTypes maps the period chips of the K-line page to the TDX ktype.
// 日K is read from the shared read model; the rest are upstream-only, because
// the SQLite read model stores day precision (same split as `kline --type`).
var chartPeriodTypes = map[string]uint8{
	"day": 9, "week": 5, "month": 6,
	"60m": 3, "30m": 2, "15m": 1, "5m": 0, "1m": 7,
}

// upstreamKlineLimit caps what an intraday/aggregate period brings into the
// window: the upstream returns the full history, and a phone-sized chart of
// 60,000 five-minute bars is unreadable.
const upstreamKlineLimit = 800

// Klines reads the bars of one period for the K-line page and its own window.
// Daily bars go through the unified read model so freshness/watermark and the
// offline mode match the CLI; the other periods come straight from the
// upstream, the same way `tongstock kline --type week` does.
func (f *Facade) Klines(ctx context.Context, code, period string) (KlineSeries, error) {
	period = strings.ToLower(strings.TrimSpace(period))
	if period == "" || period == "day" {
		return f.DailyKlines(ctx, code)
	}
	ktype, ok := chartPeriodTypes[period]
	if !ok {
		return KlineSeries{}, fmt.Errorf("不支持的周期 %q", period)
	}
	code = strings.TrimSpace(code)
	if code == "" {
		return KlineSeries{}, fmt.Errorf("请输入股票代码")
	}
	if f.offline {
		return KlineSeries{}, fmt.Errorf("离线模式只提供日K，%s 需要联网", periodLabel(period))
	}
	items, err := f.engine.Data.FetchKlineAll(code, ktype)
	if err != nil {
		return KlineSeries{}, err
	}
	sort.SliceStable(items, func(i, j int) bool {
		if items[i] == nil || items[j] == nil {
			return false
		}
		return items[i].Time.Before(items[j].Time)
	})
	out := KlineSeries{Code: code, Freshness: "fresh", Reason: "direct_upstream"}
	// Only the intraday kinds carry a meaningful time; weekly and monthly bars
	// would print the same 15:00 on every tick.
	layout := dateLayout
	switch ktype {
	case 0, 1, 2, 3, 7:
		layout = dateTimeLayout
	}
	for _, k := range items {
		if k == nil {
			continue
		}
		out.Points = append(out.Points, KlinePoint{
			Time: k.Time.Format(layout), Open: k.Open, High: k.High,
			Low: k.Low, Close: k.Close, Volume: k.Volume,
		})
	}
	if n := len(out.Points); n > upstreamKlineLimit {
		out.Points = out.Points[n-upstreamKlineLimit:]
	}
	if len(out.Points) > 0 {
		out.DataDate = out.Points[len(out.Points)-1].Time
	}
	return out, nil
}
