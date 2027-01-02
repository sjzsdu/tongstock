// Package desktop is the MyGo native-UI frontend of TongStock.
//
// The Facade exposes pure struct methods over the shared kernel (internal/core)
// and the same read models/domain engines the CLI uses. It deliberately holds
// no business logic: views bind signals to these methods and render the result.
package desktop

import (
	"context"
	"fmt"
	"strings"
	"sync"
	"time"

	"github.com/sjzsdu/tongstock/internal/adapter/dashboardrepo"
	"github.com/sjzsdu/tongstock/internal/adapter/marketsnapshotrepo"
	"github.com/sjzsdu/tongstock/internal/adapter/methodregistryrepo"
	"github.com/sjzsdu/tongstock/internal/aisession"

	"github.com/sjzsdu/tongstock/internal/adapter/positiondecisionrepo"
	"github.com/sjzsdu/tongstock/internal/adapter/selectionrepo"
	"github.com/sjzsdu/tongstock/internal/adapter/universerepo"
	"github.com/sjzsdu/tongstock/internal/app/stockdata"
	"github.com/sjzsdu/tongstock/internal/background"
	"github.com/sjzsdu/tongstock/internal/core"
	"github.com/sjzsdu/tongstock/internal/dailyreview"
	"github.com/sjzsdu/tongstock/internal/dashboard"
	"github.com/sjzsdu/tongstock/internal/dblock"
	"github.com/sjzsdu/tongstock/internal/llm"
	"github.com/sjzsdu/tongstock/internal/marketsnapshot"
	"github.com/sjzsdu/tongstock/internal/paradigmalert"
	"github.com/sjzsdu/tongstock/internal/positiondecision"
	"github.com/sjzsdu/tongstock/internal/simtrading"
	"github.com/sjzsdu/tongstock/internal/universe"
	"github.com/sjzsdu/tongstock/pkg/config"
	"github.com/sjzsdu/tongstock/pkg/f10beautify"
	"github.com/sjzsdu/tongstock/pkg/newsfeed"
	"github.com/sjzsdu/tongstock/pkg/stockinfo"
	"github.com/sjzsdu/tongstock/pkg/stockpool"
	"github.com/sjzsdu/tongstock/pkg/storage"
	"github.com/sjzsdu/tongstock/pkg/tdx"
	"github.com/sjzsdu/tongstock/pkg/watchlist"
	"github.com/sjzsdu/tongstock/pkg/websearch"
)

const dateLayout = "2006-01-02"

// dateTimeLayout is the label of an intraday bar: the period chips go down to
// one minute, where a bare date would put 240 bars on the same tick.
const dateTimeLayout = "2006-01-02 15:04"

// StockDetail is the read model behind the 个股详情 window. Its fields are
// taken from the unified stockdata read path, the same one the CLI uses.
type StockDetail struct {
	Code      string  `json:"code"`
	Name      string  `json:"name"`
	Price     float64 `json:"price"`
	LastClose float64 `json:"last_close"`
	ChangePct float64 `json:"change_pct"`
	Open      float64 `json:"open"`
	High      float64 `json:"high"`
	Low       float64 `json:"low"`
	Volume    float64 `json:"volume"`
	// Profile fields come from the local securities master. A TDX quote
	// carries no name, so the master names the stock and adds the easy
	// facts of the header: 市场, 地域, 行业, 上市日期, 总市值 and ST.
	Board            string  `json:"board,omitempty"`
	Region           string  `json:"region,omitempty"`
	Industry         string  `json:"industry,omitempty"`
	IPODate          string  `json:"ipo_date,omitempty"`
	ST               bool    `json:"st,omitempty"`
	TotalMarketCap   float64 `json:"total_market_cap,omitempty"`
	DataDate         string  `json:"data_date"`
	Freshness        string  `json:"freshness"`
	Reason           string  `json:"reason"`
	KlineCount       int     `json:"kline_count"`
	FinanceAvailable bool    `json:"finance_available"`
	// KlineError / FinanceError keep a failed sub-read visible instead of
	// silently rendering it as 0 bars / no finance snapshot.
	KlineError   string `json:"kline_error,omitempty"`
	FinanceError string `json:"finance_error,omitempty"`
}

// SellDecision is the CLI's domain type itself, not a hand-copied subset:
// facts, counter-evidence, method lineage, cost and inferred stay intact.
type SellDecision = positiondecision.Decision

// SellQueue embeds the immutable CLI decision run verbatim, so run_hash,
// engine_version, snapshot_id and feature_snapshot_id are never dropped.
type SellQueue struct {
	positiondecision.Run
	Note string `json:"note,omitempty"`
}

// Facade is the bindable service for native UI. Every method is a thin struct
// method: it delegates to the kernel/read models and returns data, never
// business decisions.
type Facade struct {
	engine        *core.Engine
	today         *dashboard.Service
	positions     positiondecision.Repository
	cfg           *config.Config
	methodRepo    *methodregistryrepo.SQLiteRepository
	selectionRepo *selectionrepo.SQLiteRepository
	// universes 把「方法声明的股票池」解析成真实成分股：验证时方法在
	// 自己的池上回测，选股时也只在那个池里选。
	universes universe.Resolver
	snapshots *marketsnapshotrepo.SQLiteRepository
	sim       *simtrading.Service
	stockinfo *stockinfo.Store
	watchlist *watchlist.Store
	// reviews keeps the daily review records: one per trading day.
	reviews *dailyreview.Store
	// f10beauty keeps the beautification of the F10 columns, so that the
	// reader finds it again after the app is closed.
	f10beauty *f10beautify.Store
	pools     *stockpool.Store
	mode      stockdata.ConsistencyMode
	offline   bool
	// quotesMu serializes the live quote refresh of the pages and holds the
	// time and the answer of the last call, so pages opened together ask the
	// market once.
	quotesMu   sync.Mutex
	quotesKey  string
	quotesAt   time.Time
	quotesLast QuotesRefresh
	background *background.Services
	newsOnce   sync.Once
	newsSvc    *newsfeed.Service
	newsErr    error
	bgOnce     sync.Once
	bgErr      error
	closeOnce  sync.Once
	closeErr   error
	// aiApproverHolder holds the page's approver: the assistant asks it
	// before a destructive call, and the page is what asks the user.
	aiApproverHolder aiPendingHolder
	// llmProvider is the model the AI features ask. It is nil in the app:
	// the provider is built from the configuration when a feature needs it.
	// A test injects one to answer without a network.
	llmProvider llm.Provider
	// aiSessionOverride keeps the conversations somewhere else than the
	// app's own database. A test injects one to read them back.
	aiSessionOverride aisession.Store
	// webSearch is how the assistant looks things up on the internet.
	// It is built on the first use, so an app that never searches does
	// not look for a browser it does not need. A test injects one to
	// search without a network.
	webSearch     *websearch.Searcher
	webSearchOnce sync.Once
}

// NewFacade assembles the kernel plus the read models the CLI/server use. When
// the requested kernel cannot be built (typically no TDX network at startup),
// it falls back to a cache-only kernel so the app still opens and shows cached
// data with an explicit offline state.
func NewFacade(cfg *config.Config, mode stockdata.ConsistencyMode, opts ...core.Option) (*Facade, error) {
	if cfg == nil {
		return nil, fmt.Errorf("nil config")
	}
	// The model's key is read from an environment variable. A process
	// that did not inherit the user's environment would say the
	// assistant is not configured, although it is: the login session
	// has the key, so it is taken from there.
	ensureAgentKeyEnv(cfg.Agent.APIKeyEnv)
	if mode == "" {
		mode = stockdata.RequireFresh
	}
	opts = append([]core.Option{core.WithConsistencyMode(mode)}, opts...)
	engine, err := core.New(context.Background(), cfg, opts...)
	offline := false
	if err != nil {
		engine, err = core.New(context.Background(), cfg, core.WithConsistencyMode(stockdata.CacheOnly))
		offline = true
	}
	if err != nil {
		return nil, err
	}

	store := engine.Storage
	snapshots, err := marketsnapshotrepo.New(store)
	if err != nil {
		_ = engine.Close()
		return nil, fmt.Errorf("初始化市场快照读取器失败: %w", err)
	}
	methods, err := methodregistryrepo.New(store)
	if err != nil {
		_ = engine.Close()
		return nil, fmt.Errorf("初始化方法库读取器失败: %w", err)
	}
	selections, err := selectionrepo.New(store)
	if err != nil {
		_ = engine.Close()
		return nil, fmt.Errorf("初始化选股读取器失败: %w", err)
	}
	universes, err := universerepo.New(store)
	if err != nil {
		_ = engine.Close()
		return nil, fmt.Errorf("初始化股票池解析器失败: %w", err)
	}
	pos, err := positiondecisionrepo.New(store)
	if err != nil {
		_ = engine.Close()
		return nil, fmt.Errorf("初始化持仓决策读取器失败: %w", err)
	}
	simStore, err := simtrading.NewStore(store)
	if err != nil {
		_ = engine.Close()
		return nil, fmt.Errorf("初始化模拟交易存储失败: %w", err)
	}
	simSvc := simtrading.NewService(simStore, store)
	dates, err := dashboardrepo.NewKlineDateReader(store)
	if err != nil {
		_ = engine.Close()
		return nil, fmt.Errorf("初始化数据水位读取器失败: %w", err)
	}
	wl, err := watchlist.New(store)
	if err != nil {
		_ = engine.Close()
		return nil, fmt.Errorf("初始化自选股读取器失败: %w", err)
	}
	reviewStore, err := dailyreview.NewStore(store)
	if err != nil {
		_ = engine.Close()
		return nil, fmt.Errorf("初始化每日复盘存储失败: %w", err)
	}
	poolStore, err := stockpool.New(store)
	if err != nil {
		_ = engine.Close()
		return nil, fmt.Errorf("初始化股票池读取器失败: %w", err)
	}
	beautyStore, err := f10beautify.New(store)
	if err != nil {
		_ = engine.Close()
		return nil, fmt.Errorf("初始化 F10 美化存储失败: %w", err)
	}
	today, err := dashboard.NewService(dashboard.Deps{
		Snapshots: snapshots, Methods: methods, Selections: selections,
		Positions: pos, Holdings: simSvc, DataDates: dates,
	})
	if err != nil {
		_ = engine.Close()
		return nil, fmt.Errorf("初始化今日状态服务失败: %w", err)
	}
	infoStore, err := stockinfo.New(store)
	if err != nil {
		_ = engine.Close()
		return nil, fmt.Errorf("初始化证券主数据读取器失败: %w", err)
	}

	if offline {
		mode = stockdata.CacheOnly
	}
	facade := &Facade{
		engine: engine, today: today, positions: pos, cfg: cfg,
		methodRepo: methods, selectionRepo: selections, snapshots: snapshots,
		universes: universes,
		stockinfo: infoStore,
		sim:       simSvc,
		watchlist: wl, pools: poolStore, reviews: reviewStore,
		f10beauty: beautyStore,
		mode:      mode, offline: offline,
	}
	universes.SetBlockCodes(func(file, name string) ([]string, error) {
		groups, err := facade.blockGroups(file)
		if err != nil {
			return nil, err
		}
		return groups[name], nil
	})
	return facade, nil
}

// Today returns the same read model as GET /api/dashboard/today and the CLI's
// dashboard data. It is the data source of the 今日决策 window.
func (f *Facade) Today(ctx context.Context) (*dashboard.Today, error) {
	return f.today.Today(ctx)
}

// StockDetail reads one stock through the unified stockdata service. The
// daily K-line, quote and finance snapshots use the same consistency mode and
// data date rules as the CLI.
func (f *Facade) StockDetail(ctx context.Context, code string) (StockDetail, error) {
	code = strings.TrimSpace(code)
	if code == "" {
		return StockDetail{}, fmt.Errorf("请输入股票代码")
	}
	// Share the exact spec constructors with the CLI so the same code lands
	// on the same freshness decision, watermark and diagnostics record.
	spec := stockdata.QuoteSpec(code)
	result, err := f.engine.StockData.Query(ctx, stockdata.DataRequest{Spec: spec, Mode: f.mode})
	if err != nil {
		return StockDetail{}, err
	}
	out := StockDetail{Code: code, DataDate: formatTime(result.Metadata.AsOf), Freshness: result.Metadata.Freshness, Reason: result.Metadata.Reason}
	if result.Quote != nil {
		out.Name = result.Quote.Name
		out.Code = result.Quote.Code
		out.Price = result.Quote.Price
		out.LastClose = result.Quote.LastClose
		out.Open = result.Quote.Open
		out.High = result.Quote.High
		out.Low = result.Quote.Low
		out.Volume = result.Quote.Volume
		if out.LastClose > 0 {
			out.ChangePct = (out.Price - out.LastClose) / out.LastClose * 100
		}
	}

	klineSpec := stockdata.DayKlineSpec(code)
	kline, err := f.engine.StockData.Query(ctx, stockdata.DataRequest{Spec: klineSpec, Mode: f.mode})
	if err != nil {
		out.KlineError = err.Error()
	} else {
		out.KlineCount = len(kline.Klines)
		if len(kline.Klines) > 0 {
			out.DataDate = formatTime(kline.Klines[len(kline.Klines)-1].Time)
		}
	}
	finance, err := f.engine.StockData.Query(ctx, stockdata.DataRequest{
		Spec: stockdata.FinanceSpec(code), Mode: f.mode,
	})
	if err != nil {
		out.FinanceError = err.Error()
	} else {
		out.FinanceAvailable = finance.Finance != nil
	}
	f.enrichStockDetail(&out)
	return out, nil
}

// SellQueue returns the newest immutable position-decision run, which is what
// `tongstock position decide` produces. An empty database is a normal empty
// state, not an error.
func (f *Facade) SellQueue(ctx context.Context) (SellQueue, error) {
	runs, err := f.positions.List(ctx, "", 1)
	if err != nil {
		return SellQueue{}, fmt.Errorf("读取持仓决策失败: %w", err)
	}
	if len(runs) == 0 || runs[0] == nil {
		return SellQueue{Run: positiondecision.Run{Decisions: []SellDecision{}}, Note: "还没有持仓决策运行；先运行持仓判断后再查看。"}, nil
	}
	return SellQueue{Run: *runs[0]}, nil
}

// BoundFacade exposes the read-only Facade methods through mygo.Bind. Native
// UI calls Facade directly; binding the same contract keeps a typed IPC surface
// available for a future web view without putting any logic in the transport.
type BoundFacade struct {
	facade *Facade
}

// NewBoundFacade wraps a Facade for mygo.Bind.
func NewBoundFacade(facade *Facade) *BoundFacade { return &BoundFacade{facade: facade} }

// Today returns the dashboard read model.
func (b *BoundFacade) Today(ctx context.Context) (*dashboard.Today, error) {
	return b.facade.Today(ctx)
}

// StockDetail returns one stock's unified read path snapshot.
func (b *BoundFacade) StockDetail(ctx context.Context, code string) (StockDetail, error) {
	return b.facade.StockDetail(ctx, code)
}

// SellQueue returns the latest position-decision run.
func (b *BoundFacade) SellQueue(ctx context.Context) (SellQueue, error) {
	return b.facade.SellQueue(ctx)
}

// IsOffline reports cache-only fallback.
func (b *BoundFacade) IsOffline() bool { return b.facade.IsOffline() }

// SyncController returns the long-task controller over the facade's kernel.
func (f *Facade) SyncController() *SyncController {
	return &SyncController{
		tasks:    f.engine.Tasks,
		syncer:   f.engine.Data,
		lockPath: dblock.DefaultPath(),
		store:    f.engine.Storage,
		source:   f.engine.Data,
	}
}

// IsOffline reports whether the kernel fell back to cache-only mode at
// startup. Views use it to render an explicit offline banner.
func (f *Facade) IsOffline() bool { return f.offline }

// StartBackground assembles the long-lived domain services and registers the
// four schedulers (observation / automation / method-health / paradigm-alert)
// on the kernel TaskRunner. Called once by the desktop entrypoint; tests that
// only exercise views do not spawn background loops.
func (f *Facade) StartBackground() error {
	f.bgOnce.Do(func() {
		f.background, f.bgErr = background.Start(f.engine)
	})
	return f.bgErr
}

// ParadigmAlerts returns the latest paradigm alert scan for native UI views.
// The scan itself runs on the kernel TaskRunner; this method only reads cache.
func (f *Facade) ParadigmAlerts() ([]paradigmalert.Alert, time.Time) {
	if f.background == nil || f.background.ParadigmAlerts == nil {
		return nil, time.Time{}
	}
	return f.background.ParadigmAlerts.Alerts()
}

// Close releases the kernel resources. It is safe to call more than once.
func (f *Facade) Close() error {
	f.closeOnce.Do(func() {
		if f.engine != nil {
			f.closeErr = f.engine.Close()
		}
	})
	return f.closeErr
}

func formatTime(t time.Time) string {
	if t.IsZero() {
		return ""
	}
	return t.Format(dateLayout)
}

// dailySyncer is the one operation the long task needs; *tdx.Service
// implements it and tests can supply a fake.
type dailySyncer interface {
	SyncDailyKlines(codes []string, mode tdx.SyncMode, concurrency int) tdx.KlineBatchSyncResult
}

// SyncController runs a long sync task on the shared kernel's TaskRunner.
// Progress is delivered on a channel and cancellation goes through Cancel.
type SyncController struct {
	tasks    *core.TaskRunner
	syncer   dailySyncer
	lockPath string
	store    *storage.Storage
	source   stockinfo.Source
}

// SyncProgress is one update from a running sync task.
type SyncProgress struct {
	Done    int
	Total   int
	Code    string
	Message string
	Err     string
	Ended   bool
}

// Start starts a cancellable sync of the given codes and returns immediately.
// The returned channel is closed when the task ends. Progress is emitted after
// each code so the UI can show a real progress bar without blocking a frame.
func (c *SyncController) Start(codes []string) (<-chan SyncProgress, error) {
	if c.syncer == nil || c.tasks == nil {
		return nil, fmt.Errorf("缓存离线模式不支持同步；请联网后重启桌面端")
	}
	if len(codes) == 0 {
		return nil, fmt.Errorf("请先输入要同步的股票代码")
	}
	progress := make(chan SyncProgress, len(codes)+2)
	lockPath := c.lockPath
	if lockPath == "" {
		lockPath = dblock.DefaultPath()
	}
	c.tasks.Run(syncTaskName, func(taskCtx context.Context) {
		defer close(progress)
		// Take the same exclusive lock as CLI write commands, but only for
		// the duration of this sync. The desktop session itself holds no
		// session-wide lock, so both processes can stay open together.
		lockCtx, cancelLock := context.WithTimeout(taskCtx, 30*time.Second)
		defer cancelLock()
		lock, err := dblock.Acquire(lockCtx, lockPath, dblock.Exclusive)
		if err != nil {
			progress <- SyncProgress{Done: 0, Total: len(codes), Message: "等待数据文件锁超时", Err: err.Error(), Ended: true}
			return
		}
		defer lock.Release()
		svc := c.syncer
		for i, code := range codes {
			select {
			case <-taskCtx.Done():
				progress <- SyncProgress{Done: i, Total: len(codes), Message: "已取消", Err: "canceled", Ended: true}
				return
			default:
			}
			code = strings.TrimSpace(code)
			if code == "" {
				continue
			}
			result := svc.SyncDailyKlines([]string{code}, tdx.SyncModeAuto, 1)
			msg := fmt.Sprintf("%s 成功 %d / 失败 %d", code, result.Success, result.Failed)
			errText := ""
			if result.Failed > 0 && len(result.Results) > 0 {
				errText = result.Results[0].Error
			}
			progress <- SyncProgress{Done: i + 1, Total: len(codes), Code: code, Message: msg, Err: errText}
		}
		// The bars are in; refresh the snapshot they feed so the decision
		// pages have an input without anyone opening 市场快照.
		summary, snapErr := c.ensureSnapshot()
		if snapErr != nil {
			progress <- SyncProgress{Done: len(codes), Total: len(codes), Message: "同步完成，但行情基准未更新：" + snapErr.Error(), Err: snapErr.Error(), Ended: true}
			return
		}
		progress <- SyncProgress{Done: len(codes), Total: len(codes), Message: "同步完成；" + summary, Ended: true}
	})
	return progress, nil
}

// Cancel cancels the running sync task, if any.
func (c *SyncController) Cancel() {
	if c.tasks != nil {
		c.tasks.Cancel(syncTaskName)
	}
}

// syncTaskName is the name every sync task runs under, so that the one
// sync at a time can be seen — and cancelled — through the task runner.
const syncTaskName = "desktop-sync"

// syncAllChunk bounds how many codes go to one SyncDailyKlines call, so that
// progress lands between them and a cancel is noticed quickly.
const syncAllChunk = 50

// StartAll is the one-click bootstrap of a half-initialized database:
// securities master (stockinfo) → full-market daily K-lines → today's frozen
// market snapshot. Without the first two the universe is empty and every
// decision page renders blank; without the snapshot 今日决策 shows
// "行情数据尚未就绪" even when the bars are there.
func (c *SyncController) StartAll() (<-chan SyncProgress, error) {
	if c.syncer == nil || c.tasks == nil || c.store == nil || c.source == nil {
		return nil, fmt.Errorf("缓存离线模式不支持同步；请联网后重启桌面端")
	}
	progress := make(chan SyncProgress, 8)
	c.tasks.Run(syncTaskName, func(taskCtx context.Context) {
		defer close(progress)
		send := func(p SyncProgress) {
			select {
			case progress <- p:
			case <-taskCtx.Done():
			}
		}
		lock, err := c.acquireLock(taskCtx)
		if err != nil {
			send(SyncProgress{Message: "等待数据文件锁超时", Err: err.Error(), Ended: true})
			return
		}
		defer lock.Release()

		send(SyncProgress{Message: "同步证券主数据…"})
		// 证券主数据的进度是它自己的总量（多少条证券），和下面全市场日线的
		// 几千只不是一个量级：把它报成比例，进度条会先冲到 100% 再从 0 开始
		// 走一遍。这一阶段只说在做什么，比例留给全市场日线。
		master := func(p SyncProgress) {
			p.Done, p.Total = 0, 0
			send(p)
		}
		if err := c.syncStockInfo(taskCtx, master); err != nil {
			send(SyncProgress{Message: "同步证券主数据失败：" + err.Error(), Err: err.Error(), Ended: true})
			return
		}

		codes, err := c.universeCodes()
		if err != nil {
			send(SyncProgress{Message: "读取证券主数据失败：" + err.Error(), Err: err.Error(), Ended: true})
			return
		}
		if len(codes) == 0 {
			send(SyncProgress{Message: "证券主数据为空，无法同步全市场日线", Ended: true})
			return
		}
		for start := 0; start < len(codes); start += syncAllChunk {
			select {
			case <-taskCtx.Done():
				send(SyncProgress{Done: start, Total: len(codes), Message: "已取消", Err: "canceled", Ended: true})
				return
			default:
			}
			end := start + syncAllChunk
			if end > len(codes) {
				end = len(codes)
			}
			result := c.syncer.SyncDailyKlines(codes[start:end], tdx.SyncModeAuto, 8)
			send(SyncProgress{
				Done: end, Total: len(codes),
				Message: fmt.Sprintf("日线 %d/%d（本批成功 %d 失败 %d）", end, len(codes), result.Success, result.Failed),
			})
		}

		send(SyncProgress{Done: len(codes), Total: len(codes), Message: "准备选股用的行情基准…"})
		summary, err := c.ensureSnapshot()
		if err != nil {
			send(SyncProgress{Done: len(codes), Total: len(codes), Message: "行情基准更新失败：" + err.Error(), Err: err.Error(), Ended: true})
			return
		}
		send(SyncProgress{Done: len(codes), Total: len(codes), Message: "初始化完成：" + summary, Ended: true})
	})
	return progress, nil
}

// StartStockInfo syncs only the securities master, which is what makes the
// universe (and therefore every list page) non-empty.
func (c *SyncController) StartStockInfo() (<-chan SyncProgress, error) {
	if c.source == nil || c.tasks == nil || c.store == nil {
		return nil, fmt.Errorf("缓存离线模式不支持同步；请联网后重启桌面端")
	}
	progress := make(chan SyncProgress, 8)
	c.tasks.Run(syncTaskName, func(taskCtx context.Context) {
		defer close(progress)
		send := func(p SyncProgress) {
			select {
			case progress <- p:
			case <-taskCtx.Done():
			}
		}
		lock, err := c.acquireLock(taskCtx)
		if err != nil {
			send(SyncProgress{Message: "等待数据文件锁超时", Err: err.Error(), Ended: true})
			return
		}
		defer lock.Release()
		if err := c.syncStockInfo(taskCtx, send); err != nil {
			send(SyncProgress{Message: "同步证券主数据失败：" + err.Error(), Err: err.Error(), Ended: true})
			return
		}
		send(SyncProgress{Done: 1, Total: 1, Message: "证券主数据已就绪", Ended: true})
	})
	return progress, nil
}

// Running reports whether a sync task runs now. It reads the task
// runner's own state, which carries a lock and may be read from any
// goroutine — unlike the shell's signal, which belongs to the main
// thread. The periodic sync asks it from its own ticker.
func (c *SyncController) Running() bool {
	if c.tasks == nil {
		return false
	}
	for _, status := range c.tasks.Status() {
		if status.Name == syncTaskName && status.Running {
			return true
		}
	}
	return false
}

// acquireLock takes the same exclusive file lock as the CLI writers, for the
// duration of one sync task.
func (c *SyncController) acquireLock(taskCtx context.Context) (*dblock.Lock, error) {
	lockPath := c.lockPath
	if lockPath == "" {
		lockPath = dblock.DefaultPath()
	}
	ctx, cancel := context.WithTimeout(taskCtx, 30*time.Second)
	defer cancel()
	return dblock.Acquire(ctx, lockPath, dblock.Exclusive)
}

// syncStockInfo refreshes the securities master and reports its progress.
func (c *SyncController) syncStockInfo(taskCtx context.Context, send func(SyncProgress)) error {
	store, err := stockinfo.New(c.store)
	if err != nil {
		return fmt.Errorf("初始化证券主数据存储失败: %w", err)
	}
	_, err = stockinfo.SyncAll(taskCtx, store, c.source, false, func(p stockinfo.SyncProgress) {
		send(SyncProgress{
			Done: p.Done, Total: p.Total,
			Message: fmt.Sprintf("证券主数据 %d/%d（成功 %d 跳过 %d 失败 %d）", p.Done, p.Total, p.Success, p.Skipped, p.Failed),
		})
	})
	return err
}

// universeCodes is the code list the daily sync walks: the local master, not
// the exchange, so the two stay in step.
func (c *SyncController) universeCodes() ([]string, error) {
	store, err := stockinfo.New(c.store)
	if err != nil {
		return nil, err
	}
	infos, err := store.GetAll()
	if err != nil {
		return nil, err
	}
	seen := make(map[string]bool, len(infos))
	codes := make([]string, 0, len(infos))
	for _, info := range infos {
		if info.Code == "" || seen[info.Code] {
			continue
		}
		seen[info.Code] = true
		codes = append(codes, info.Code)
	}
	return codes, nil
}

// ensureSnapshot makes sure the freshest daily bar has a usable snapshot,
// frozen, with its feature values materialised — what 今日决策 / 选股 /
// 持仓判断 read. It runs at the end of every daily sync, so nobody has to
// open 市场快照 to keep the decision chain fed. A frozen snapshot is never
// rebuilt; one that is not ready is saved with its reason, so the page can
// still say what is missing. The caller already holds the write lock.
func (c *SyncController) ensureSnapshot() (string, error) {
	if c.store == nil {
		return "", fmt.Errorf("没有可用的数据存储")
	}
	reader, err := dashboardrepo.NewKlineDateReader(c.store)
	if err != nil {
		return "", err
	}
	date, err := reader.LatestKlineDate()
	if err != nil {
		return "", err
	}
	if date == "" {
		return "", fmt.Errorf("库内还没有可用日线")
	}
	repo, err := marketsnapshotrepo.New(c.store)
	if err != nil {
		return "", err
	}
	// A snapshot of that date that is already frozen is the answer: the data
	// cannot change any more, so only its features may still be missing.
	items, err := repo.ListMarketSnapshots(date, date, "")
	if err != nil {
		return "", err
	}
	for _, existing := range items {
		if existing == nil || !existing.Frozen {
			continue
		}
		if !existing.IsReady() {
			return fmt.Sprintf("最新交易日 %s 的行情覆盖不足（%s），本次未更新行情基准", existing.SnapshotDate, existing.ReadinessReason), nil
		}
		ms, err := repo.LoadMarketSnapshot(existing.ID, true)
		if err != nil {
			return "", err
		}
		if err := c.ensureFeatureSnapshot(ms, repo); err != nil {
			return fmt.Sprintf("行情基准已是最新（%s），但选股指标未生成：%v", ms.SnapshotDate, err), nil
		}
		return fmt.Sprintf("行情基准已是最新（%s，覆盖 %.1f%%，%d/%d 只有日线）",
			existing.SnapshotDate, existing.CoveragePct*100,
			existing.ReadyKlineCodes, existing.ExpectedKlineCodes), nil
	}
	builder := marketsnapshot.NewBuilder(
		marketsnapshotrepo.NewSQLiteUniverseProvider(c.store),
		marketsnapshotrepo.NewSQLiteWatermarkProvider(c.store),
		marketsnapshotrepo.NewSQLiteTradingCalendar(c.store),
	)
	builder.Now = time.Now()
	snapshot, err := builder.Build(date, marketsnapshot.DefaultUniverseUsable())
	if err != nil {
		return "", err
	}
	// 未就绪的快照不落库：它只会在列表里制造失败行，用户该看到的是
	//「行情没同步」，而不是一个叫快照的内部概念。
	if snapshot.Status != marketsnapshot.StatusReady {
		return fmt.Sprintf("最新交易日的日线不完整（%d/%d 只），本次未更新行情基准",
			snapshot.ReadyKlineCodes, snapshot.ExpectedKlineCodes), nil
	}
	// 同一交易日的快照 ID 稳定，未封存的那份按幂等覆盖重写。
	if err := repo.SaveMarketSnapshot(snapshot); err != nil {
		return "", err
	}
	if err := repo.FreezeMarketSnapshot(snapshot.ID); err != nil {
		return "", err
	}
	if err := c.ensureFeatureSnapshot(snapshot, repo); err != nil {
		return fmt.Sprintf("行情基准已更新（%s），但选股指标未生成：%v", snapshot.SnapshotDate, err), nil
	}
	return fmt.Sprintf("行情基准已更新（%s，覆盖 %.1f%%，%d/%d 只有日线）",
		snapshot.SnapshotDate, snapshot.CoveragePct*100, snapshot.ReadyKlineCodes, snapshot.ExpectedKlineCodes), nil
}

// ensureFeatureSnapshot materialises the feature values of a frozen, ready
// snapshot unless they are already there; it is idempotent.
func (c *SyncController) ensureFeatureSnapshot(ms *marketsnapshot.MarketSnapshot, repo *marketsnapshotrepo.SQLiteRepository) error {
	if ms == nil {
		return nil
	}
	existing, err := repo.ListFeatureSnapshots(ms.ID)
	if err != nil {
		return err
	}
	if len(existing) > 0 {
		return nil
	}
	builder := &marketsnapshot.Builder{}
	fs, err := builder.BuildFeatureSnapshot(ms, nil, marketsnapshotrepo.NewSQLiteFeatureEngine(c.store))
	if err != nil {
		return err
	}
	return repo.SaveFeatureSnapshot(fs)
}
