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
	"github.com/sjzsdu/tongstock/internal/adapter/paradigmrepo"
	"github.com/sjzsdu/tongstock/internal/adapter/positiondecisionrepo"
	"github.com/sjzsdu/tongstock/internal/adapter/selectionrepo"
	"github.com/sjzsdu/tongstock/internal/app/stockdata"
	"github.com/sjzsdu/tongstock/internal/background"
	"github.com/sjzsdu/tongstock/internal/core"
	"github.com/sjzsdu/tongstock/internal/dashboard"
	"github.com/sjzsdu/tongstock/internal/dblock"
	"github.com/sjzsdu/tongstock/internal/paradigmalert"
	"github.com/sjzsdu/tongstock/internal/positiondecision"
	"github.com/sjzsdu/tongstock/pkg/config"
	"github.com/sjzsdu/tongstock/pkg/stockpool"
	"github.com/sjzsdu/tongstock/pkg/tdx"
	"github.com/sjzsdu/tongstock/pkg/trading"
	"github.com/sjzsdu/tongstock/pkg/watchlist"
)

const dateLayout = "2006-01-02"

// StockDetail is the read model behind the 个股详情 window. Its fields are
// taken from the unified stockdata read path, the same one the CLI uses.
type StockDetail struct {
	Code             string  `json:"code"`
	Name             string  `json:"name"`
	Price            float64 `json:"price"`
	LastClose        float64 `json:"last_close"`
	ChangePct        float64 `json:"change_pct"`
	Open             float64 `json:"open"`
	High             float64 `json:"high"`
	Low              float64 `json:"low"`
	Volume           float64 `json:"volume"`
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
	watchlist     *watchlist.Store
	paradigms     *paradigmrepo.SQLiteRepository
	pools         *stockpool.Store
	mode          stockdata.ConsistencyMode
	offline       bool
	background    *background.Services
	bgOnce        sync.Once
	bgErr         error
	closeOnce     sync.Once
	closeErr      error
}

// NewFacade assembles the kernel plus the read models the CLI/server use. When
// the requested kernel cannot be built (typically no TDX network at startup),
// it falls back to a cache-only kernel so the app still opens and shows cached
// data with an explicit offline state.
func NewFacade(cfg *config.Config, mode stockdata.ConsistencyMode, opts ...core.Option) (*Facade, error) {
	if cfg == nil {
		return nil, fmt.Errorf("nil config")
	}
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
	pos, err := positiondecisionrepo.New(store)
	if err != nil {
		_ = engine.Close()
		return nil, fmt.Errorf("初始化持仓决策读取器失败: %w", err)
	}
	holdings, err := trading.New(store)
	if err != nil {
		_ = engine.Close()
		return nil, fmt.Errorf("初始化持仓读取器失败: %w", err)
	}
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
	paradigmStore, err := paradigmrepo.NewSQLiteRepository(store)
	if err != nil {
		_ = engine.Close()
		return nil, fmt.Errorf("初始化范式库读取器失败: %w", err)
	}
	poolStore, err := stockpool.New(store)
	if err != nil {
		_ = engine.Close()
		return nil, fmt.Errorf("初始化股票池读取器失败: %w", err)
	}
	today, err := dashboard.NewService(dashboard.Deps{
		Snapshots: snapshots, Methods: methods, Selections: selections,
		Positions: pos, Holdings: holdings, DataDates: dates,
	})
	if err != nil {
		_ = engine.Close()
		return nil, fmt.Errorf("初始化今日状态服务失败: %w", err)
	}

	if offline {
		mode = stockdata.CacheOnly
	}
	return &Facade{
		engine: engine, today: today, positions: pos, cfg: cfg,
		methodRepo: methods, selectionRepo: selections,
		watchlist: wl, paradigms: paradigmStore, pools: poolStore,
		mode: mode, offline: offline,
	}, nil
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
	return &SyncController{tasks: f.engine.Tasks, syncer: f.engine.Data, lockPath: dblock.DefaultPath()}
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
	c.tasks.Run("desktop-sync", func(taskCtx context.Context) {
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
		progress <- SyncProgress{Done: len(codes), Total: len(codes), Message: "同步完成", Ended: true}
	})
	return progress, nil
}

// Cancel cancels the running sync task, if any.
func (c *SyncController) Cancel() {
	if c.tasks != nil {
		c.tasks.Cancel("desktop-sync")
	}
}
