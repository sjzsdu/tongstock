package desktop

import (
	"context"
	"encoding/json"
	"fmt"
	"regexp"
	"strings"
	"time"

	"github.com/sjzsdu/tongstock/internal/adapter/automationrepo"
	"github.com/sjzsdu/tongstock/internal/adapter/dashboardrepo"
	"github.com/sjzsdu/tongstock/internal/adapter/marketsnapshotrepo"
	"github.com/sjzsdu/tongstock/internal/adapter/validationrepo"
	"github.com/sjzsdu/tongstock/internal/dblock"
	"github.com/sjzsdu/tongstock/internal/marketsnapshot"
	"github.com/sjzsdu/tongstock/internal/methodregistry"
	"github.com/sjzsdu/tongstock/internal/methodseed"
	"github.com/sjzsdu/tongstock/internal/positiondecision"
	"github.com/sjzsdu/tongstock/internal/quality"
	"github.com/sjzsdu/tongstock/internal/reconcile"
	"github.com/sjzsdu/tongstock/internal/selection"
	"github.com/sjzsdu/tongstock/pkg/stockpool"
	"github.com/sjzsdu/tongstock/pkg/watchlist"
)

// The write paths and the one-shot runs the CLI used to start: the watchlist
// and the pools the user edits in place, and the daily chain
// (snapshot → selection → position decision) plus the method seed. Each one
// delegates to the same engine the CLI calls; the lock the CLI takes for its
// whole process is taken here per action, so the two can run side by side.

// ActionResult is what a one-shot action says when it ends.
type ActionResult struct {
	Title   string `json:"title"`
	Summary string `json:"summary"`
	Detail  string `json:"detail,omitempty"`
}

// normalizeStockCode accepts 600519 / sh600519 / 600519.SH and returns the
// six-digit code, the same normalisation `watchlist add` applies.
func normalizeStockCode(raw string) (string, error) {
	code := strings.TrimSpace(raw)
	if code == "" {
		return "", fmt.Errorf("代码为空")
	}
	if idx := strings.IndexAny(code, ".~/"); idx > 0 {
		code = code[:idx]
	}
	lower := strings.ToLower(code)
	for _, prefix := range []string{"sh", "sz", "bj"} {
		if strings.HasPrefix(lower, prefix) && len(code) == len(prefix)+6 {
			code = code[len(prefix):]
			break
		}
	}
	if matched, _ := regexp.MatchString(`^\d{6}$`, code); !matched {
		return "", fmt.Errorf("无法识别的股票代码 %q（支持 600519 / sh600519 / 600519.SH）", raw)
	}
	return code, nil
}

// nameOf reads the name of a code from the local securities master.
func (f *Facade) nameOf(code string) string {
	if f.stockinfo == nil {
		return code
	}
	info, err := f.stockinfo.GetByCode(code)
	if err != nil || info == nil || strings.TrimSpace(info.Name) == "" {
		return code
	}
	return strings.TrimSpace(info.Name)
}

// AddWatchlist adds or updates one stock of the watchlist.
func (f *Facade) AddWatchlist(code, name, group, note string) (watchlist.WatchlistStock, error) {
	normalized, err := normalizeStockCode(code)
	if err != nil {
		return watchlist.WatchlistStock{}, err
	}
	if strings.TrimSpace(name) == "" {
		name = f.nameOf(normalized)
	}
	if strings.TrimSpace(group) == "" {
		group = "default"
	}
	stock := watchlist.WatchlistStock{
		Code: normalized, Name: strings.TrimSpace(name),
		Group: strings.TrimSpace(group), Note: strings.TrimSpace(note),
	}
	if err := f.watchlist.Upsert(stock); err != nil {
		return watchlist.WatchlistStock{}, fmt.Errorf("写入自选股失败: %w", err)
	}
	return stock, nil
}

// RemoveWatchlist removes one stock from the watchlist.
func (f *Facade) RemoveWatchlist(code string) error {
	normalized, err := normalizeStockCode(code)
	if err != nil {
		return err
	}
	exists, err := f.watchlist.Exists(normalized)
	if err != nil {
		return fmt.Errorf("查询自选股失败: %w", err)
	}
	if !exists {
		return fmt.Errorf("%s 不在自选股中", normalized)
	}
	if err := f.watchlist.Delete(normalized); err != nil {
		return fmt.Errorf("移除自选股失败: %w", err)
	}
	return nil
}

// UpdateWatchlistNote changes the note of one watchlist stock.
func (f *Facade) UpdateWatchlistNote(code, note string) error {
	normalized, err := normalizeStockCode(code)
	if err != nil {
		return err
	}
	if err := f.watchlist.UpdateNote(normalized, strings.TrimSpace(note)); err != nil {
		return fmt.Errorf("更新备注失败: %w", err)
	}
	return nil
}

// UpdateWatchlistGroup changes the group of one watchlist stock.
func (f *Facade) UpdateWatchlistGroup(code, group string) error {
	normalized, err := normalizeStockCode(code)
	if err != nil {
		return err
	}
	if strings.TrimSpace(group) == "" {
		return fmt.Errorf("分组不能为空")
	}
	if err := f.watchlist.UpdateGroup(normalized, strings.TrimSpace(group)); err != nil {
		return fmt.Errorf("更新分组失败: %w", err)
	}
	return nil
}

// PoolInput is what the pool page submits. Filters is the JSON array of
// filter conditions, empty for a pool without conditions.
type PoolInput struct {
	ID          string `json:"id"`
	Name        string `json:"name"`
	Description string `json:"description"`
	Filters     string `json:"filters"`
}

// SavePool creates or updates a stock pool.
func (f *Facade) SavePool(in PoolInput) (stockpool.StockPool, error) {
	name := strings.TrimSpace(in.Name)
	if name == "" {
		return stockpool.StockPool{}, fmt.Errorf("请填写股票池名称")
	}
	pool := stockpool.StockPool{
		ID: strings.TrimSpace(in.ID), Name: name,
		Description: strings.TrimSpace(in.Description),
	}
	if raw := strings.TrimSpace(in.Filters); raw != "" {
		if err := json.Unmarshal([]byte(raw), &pool.Filters); err != nil {
			return stockpool.StockPool{}, fmt.Errorf("筛选条件不是合法的 JSON: %w", err)
		}
	}
	if pool.ID == "" {
		pool.ID = fmt.Sprintf("pool-%d", time.Now().UnixNano())
		pool.CreatedAt = time.Now()
	} else if existing, err := f.pools.GetByID(pool.ID); err == nil && existing != nil {
		pool.CreatedAt = existing.CreatedAt
	}
	if err := f.pools.Upsert(pool); err != nil {
		return stockpool.StockPool{}, fmt.Errorf("保存股票池失败: %w", err)
	}
	return pool, nil
}

// DeletePool removes a stock pool.
func (f *Facade) DeletePool(id string) error {
	id = strings.TrimSpace(id)
	if id == "" {
		return fmt.Errorf("缺少股票池 ID")
	}
	if err := f.pools.Delete(id); err != nil {
		return fmt.Errorf("删除股票池失败: %w", err)
	}
	return nil
}

// withWriteLock takes the same exclusive lock as the CLI writers for the
// duration of one action.
func (f *Facade) withWriteLock(ctx context.Context, fn func() error) error {
	lockCtx, cancel := context.WithTimeout(ctx, 30*time.Second)
	defer cancel()
	lock, err := dblock.Acquire(lockCtx, dblock.DefaultPath(), dblock.Exclusive)
	if err != nil {
		return fmt.Errorf("等待数据文件锁超时（另一进程可能正在写入）: %w", err)
	}
	defer lock.Release()
	return fn()
}

// RunSelection runs every trusted method on the newest frozen ready
// snapshot, which is what `tongstock select run` produces.
func (f *Facade) RunSelection(ctx context.Context) (ActionResult, error) {
	engine, err := selection.NewEngine(f.snapshots, f.methodRepo, f.selectionRepo)
	if err != nil {
		return ActionResult{}, fmt.Errorf("初始化选股引擎失败: %w", err)
	}
	engine.SetFeatureEnsurer(&marketsnapshot.FeatureEnsurer{
		Builder: &marketsnapshot.Builder{}, Snapshots: f.snapshots,
		Features: marketsnapshotrepo.NewSQLiteFeatureEngine(f.engine.Storage),
	})
	id, err := f.latestFrozenReady()
	if err != nil {
		return ActionResult{}, err
	}
	var run *selection.Run
	err = f.withWriteLock(ctx, func() error {
		var runErr error
		run, runErr = engine.Run(ctx, selection.Request{MarketSnapshotID: id})
		return runErr
	})
	if err != nil {
		return ActionResult{}, fmt.Errorf("运行选股失败: %w", err)
	}
	return ActionResult{
		Title: "选股完成",
		Summary: fmt.Sprintf("选股运行 %s：候选 %d，买入 %d（快照 %s）",
			run.ID, run.CandidateCount, run.BuyCount, run.SnapshotDate),
		Detail: fmt.Sprintf("方法 %d 个 · 扫描 %d 只 · 状态 %s",
			run.EligibleMethods, run.ScannedStocks, run.Status),
	}, nil
}

// RunPositionDecision runs the sell-side decision on the newest frozen ready
// snapshot, which is what `tongstock position decide` produces.
func (f *Facade) RunPositionDecision(ctx context.Context) (ActionResult, error) {
	engine, err := positiondecision.NewEngine(f.snapshots, f.holdings, f.methodRepo, f.positions)
	if err != nil {
		return ActionResult{}, fmt.Errorf("初始化持仓判断引擎失败: %w", err)
	}
	id, err := f.latestFrozenReady()
	if err != nil {
		return ActionResult{}, err
	}
	var run *positiondecision.Run
	err = f.withWriteLock(ctx, func() error {
		var runErr error
		run, runErr = engine.Run(ctx, positiondecision.Request{MarketSnapshotID: id})
		return runErr
	})
	if err != nil {
		return ActionResult{}, fmt.Errorf("运行持仓判断失败: %w", err)
	}
	return ActionResult{
		Title:   "持仓判断完成",
		Summary: fmt.Sprintf("决策运行 %s：决策 %d 条（快照 %s）", run.ID, len(run.Decisions), run.SnapshotDate),
		Detail:  fmt.Sprintf("引擎 %s", run.EngineVersion),
	}, nil
}

// BuildSnapshot builds the market snapshot of a date (the latest bar's date
// when empty), saves it and freezes it when it is ready, then builds its
// feature snapshot — the CLI's `market build` + `market features`.
func (f *Facade) BuildSnapshot(ctx context.Context, date string) (SnapshotResult, error) {
	date = strings.TrimSpace(date)
	builder := marketsnapshot.NewBuilder(
		marketsnapshotrepo.NewSQLiteUniverseProvider(f.engine.Storage),
		marketsnapshotrepo.NewSQLiteWatermarkProvider(f.engine.Storage),
		marketsnapshotrepo.NewSQLiteTradingCalendar(f.engine.Storage),
	)
	builder.CoverageThreshold = 0.99
	builder.MaxGappedCodes = 50
	builder.PriceAdjustment = "forward"
	dates, err := dashboardrepo.NewKlineDateReader(f.engine.Storage)
	if err != nil {
		return SnapshotResult{}, fmt.Errorf("初始化数据水位读取器失败: %w", err)
	}

	var snapshot *marketsnapshot.MarketSnapshot
	err = f.withWriteLock(ctx, func() error {
		if date == "" {
			var err error
			date, err = dates.LatestKlineDate()
			if err != nil {
				return err
			}
			if date == "" {
				return fmt.Errorf("库内还没有可用日线")
			}
		}
		var buildErr error
		snapshot, buildErr = builder.Build(date, marketsnapshot.DefaultUniverseUsable())
		if buildErr != nil {
			return fmt.Errorf("构建快照失败: %w", buildErr)
		}
		if err := f.snapshots.SaveMarketSnapshot(snapshot); err != nil {
			return fmt.Errorf("保存快照失败: %w", err)
		}
		if snapshot.Status != marketsnapshot.StatusReady {
			return nil
		}
		if err := f.snapshots.FreezeMarketSnapshot(snapshot.ID); err != nil {
			return fmt.Errorf("冻结快照失败: %w", err)
		}
		snapshot.Frozen = true
		if _, err := f.buildFeatures(snapshot); err != nil {
			return fmt.Errorf("构建特征快照失败: %w", err)
		}
		return nil
	})
	if err != nil {
		return SnapshotResult{}, err
	}
	note := "已冻结并构建特征快照。"
	if !snapshot.Frozen {
		note = "覆盖不足，未冻结：" + snapshot.ReadinessReason
	}
	return marketSnapshotSummary(snapshot, note), nil
}

// FreezeSnapshot freezes one market snapshot by ID.
func (f *Facade) FreezeSnapshot(ctx context.Context, id string) (SnapshotResult, error) {
	id = strings.TrimSpace(id)
	if id == "" {
		return SnapshotResult{}, fmt.Errorf("缺少快照 ID")
	}
	var snapshot *marketsnapshot.MarketSnapshot
	err := f.withWriteLock(ctx, func() error {
		if err := f.snapshots.FreezeMarketSnapshot(id); err != nil {
			return fmt.Errorf("冻结快照失败: %w", err)
		}
		s, err := f.snapshots.LoadMarketSnapshot(id, false)
		if err != nil {
			return err
		}
		snapshot = s
		return nil
	})
	if err != nil {
		return SnapshotResult{}, err
	}
	return marketSnapshotSummary(snapshot, "已冻结。"), nil
}

// BuildFeatures builds the feature snapshot of one ready market snapshot.
func (f *Facade) BuildFeatures(ctx context.Context, id string) (ActionResult, error) {
	id = strings.TrimSpace(id)
	if id == "" {
		return ActionResult{}, fmt.Errorf("缺少快照 ID")
	}
	var summary string
	err := f.withWriteLock(ctx, func() error {
		ms, err := f.snapshots.LoadMarketSnapshot(id, true)
		if err != nil {
			return err
		}
		if ms.Status != marketsnapshot.StatusReady {
			return fmt.Errorf("快照 %s 状态为 %s，只有 ready 才可构建特征", ms.ID, ms.Status)
		}
		fs, err := f.buildFeatures(ms)
		if err != nil {
			return err
		}
		summary = fmt.Sprintf("特征快照 %s：%d 行 / %d 个特征 / %d 只股票",
			fs.ID, fs.RowsWritten, fs.FeatureTotal, len(fs.Values))
		return nil
	})
	if err != nil {
		return ActionResult{}, err
	}
	return ActionResult{Title: "特征快照完成", Summary: summary}, nil
}

// buildFeatures materialises the feature snapshot of a ready market
// snapshot.
func (f *Facade) buildFeatures(ms *marketsnapshot.MarketSnapshot) (*marketsnapshot.FeatureSnapshot, error) {
	builder := &marketsnapshot.Builder{}
	features := marketsnapshotrepo.NewSQLiteFeatureEngine(f.engine.Storage)
	fs, err := builder.BuildFeatureSnapshot(ms, nil, features)
	if err != nil {
		return nil, err
	}
	if err := f.snapshots.SaveFeatureSnapshot(fs); err != nil {
		return nil, err
	}
	return fs, nil
}

// SeedMethods loads the built-in example methods: compile, backtest on the
// real live tables, register. It is the CLI's `method library seed` and runs
// as a long task because the backtest is expensive.
func (f *Facade) SeedMethods() (<-chan SyncProgress, error) {
	if f.engine.Tasks == nil {
		return nil, fmt.Errorf("任务调度不可用")
	}
	progress := make(chan SyncProgress, 8)
	f.engine.Tasks.Run("desktop-seed", func(taskCtx context.Context) {
		defer close(progress)
		send := func(p SyncProgress) {
			select {
			case progress <- p:
			case <-taskCtx.Done():
			}
		}
		send(SyncProgress{Message: "载入内置示例方法…"})
		err := f.withWriteLock(taskCtx, func() error {
			registry, err := methodregistry.New(f.methodRepo)
			if err != nil {
				return err
			}
			evidence, err := validationrepo.NewEvidenceRepository(f.engine.Storage)
			if err != nil {
				return err
			}
			live := validationrepo.NewLiveSource(f.engine.Storage)
			svc, err := methodseed.NewService(methodseed.Deps{
				Registry: registry, Snapshots: live, Bars: live,
				Benchmark: validationrepo.NewBenchmarkFor(live), Evidence: evidence, Universe: live,
			})
			if err != nil {
				return err
			}
			result, err := svc.Run(taskCtx, methodseed.Options{})
			if err != nil {
				return err
			}
			send(SyncProgress{
				Done: 1, Total: 1, Message: fmt.Sprintf(
					"方法载入完成：注册 %d，验证通过 %d（股票池 %d 只）",
					result.Registered, result.Verified, result.UniverseSize),
			})
			return nil
		})
		if err != nil {
			send(SyncProgress{Message: "方法载入失败：" + err.Error(), Err: err.Error(), Ended: true})
			return
		}
		send(SyncProgress{Done: 1, Total: 1, Message: "方法载入完成", Ended: true})
	})
	return progress, nil
}

// FetchNews syncs the global news feed now, the CLI's `news fetch`.
func (f *Facade) FetchNews(ctx context.Context) (ActionResult, error) {
	svc, err := f.newsService()
	if err != nil {
		return ActionResult{}, err
	}
	n, degraded := svc.GlobalSync(ctx)
	detail := ""
	if len(degraded) > 0 {
		parts := make([]string, 0, len(degraded))
		for _, d := range degraded {
			parts = append(parts, string(d.Source)+"："+d.Error)
		}
		detail = "降级数据源：" + strings.Join(parts, "；")
	}
	return ActionResult{
		Title:   "资讯抓取完成",
		Summary: fmt.Sprintf("本次抓取入库 %d 条", n),
		Detail:  detail,
	}, nil
}

// ReindexNews rebuilds the news → stock associations with the current
// entity rules, the CLI's `news reindex`.
func (f *Facade) ReindexNews(ctx context.Context) (ActionResult, error) {
	svc, err := f.newsService()
	if err != nil {
		return ActionResult{}, err
	}
	changed, pruned, err := svc.RebuildRefs(ctx)
	if err != nil {
		return ActionResult{}, fmt.Errorf("重建关联失败: %w", err)
	}
	return ActionResult{
		Title:   "关联重建完成",
		Summary: fmt.Sprintf("修改 %d 条新闻，清理 %d 条孤儿关联", changed, pruned),
	}, nil
}

// RunAutomation runs the daily closed loop (selection → position decision →
// reminders) on the newest frozen ready snapshot, the CLI's
// `automation run`.
func (f *Facade) RunAutomation(ctx context.Context) (ActionResult, error) {
	if f.background == nil || f.background.Automation == nil {
		return ActionResult{}, fmt.Errorf("后台任务服务未启动")
	}
	id, err := f.latestFrozenReady()
	if err != nil {
		return ActionResult{}, err
	}
	job, err := f.background.Automation.Run(ctx, id)
	if err != nil {
		return ActionResult{}, fmt.Errorf("运行每日闭环失败: %w", err)
	}
	return ActionResult{
		Title:   "每日闭环完成",
		Summary: fmt.Sprintf("任务 %s 状态 %s（快照 %s）", job.ID, job.Status, job.SnapshotID),
		Detail:  fmt.Sprintf("选股 %s · 持仓 %s", orDash(job.SelectionRunID), orDash(job.PositionRunID)),
	}, nil
}

// UnlockAutomation releases a stuck automation job lock, the CLI's
// `automation unlock`.
func (f *Facade) UnlockAutomation(ctx context.Context, snapshotID string) (ActionResult, error) {
	snapshotID = strings.TrimSpace(snapshotID)
	if snapshotID == "" {
		return ActionResult{}, fmt.Errorf("请输入快照 ID")
	}
	repo, err := automationrepo.New(f.engine.Storage)
	if err != nil {
		return ActionResult{}, err
	}
	unlocked, err := repo.Unlock(ctx, snapshotID)
	if err != nil {
		return ActionResult{}, fmt.Errorf("解锁失败: %w", err)
	}
	if !unlocked {
		return ActionResult{Title: "无需解锁", Summary: "快照 " + snapshotID + " 没有 running 中的任务锁"}, nil
	}
	return ActionResult{Title: "已解锁", Summary: "快照 " + snapshotID + " 的任务锁已释放，可重新运行"}, nil
}

// ReconcileAsOf compares the frozen snapshot path with the as-of read path
// for one trading day, the CLI's `reconcile asof`. It writes nothing.
func (f *Facade) ReconcileAsOf(ctx context.Context, date string) (ActionResult, error) {
	date = strings.TrimSpace(date)
	if date == "" {
		return ActionResult{}, fmt.Errorf("请输入交易日 YYYY-MM-DD")
	}
	report, err := reconcile.Run(ctx, reconcile.Deps{
		Store: f.engine.Storage, Snapshots: f.snapshots, Methods: f.methodRepo,
		Universe:   marketsnapshotrepo.NewSQLiteUniverseProvider(f.engine.Storage),
		StoredRuns: f.selectionRepo,
	}, date)
	if err != nil {
		return ActionResult{}, fmt.Errorf("对账失败: %w", err)
	}
	if report.NoSnapshot {
		return ActionResult{Title: "无可对账快照", Summary: report.Reason}, nil
	}
	status := "一致"
	if !report.Consistent {
		status = "有差异"
	}
	diffs := report.DiffSummary()
	detail := strings.Join(diffs, "；")
	if detail == "" {
		detail = "四项比对全部一致"
	}
	return ActionResult{
		Title:   "对账完成",
		Summary: fmt.Sprintf("对账日 %s：%s（快照 %s / as-of %s）", report.TradeDate, status, report.SnapshotID, report.AsOfPath),
		Detail:  detail,
	}, nil
}

// GateRow is one quality gate or acceptance check.
type GateRow struct {
	Name    string  `json:"name"`
	Status  string  `json:"status"`
	Score   float64 `json:"score"`
	Message string  `json:"message"`
}

// QualityGates returns the configured gates, which is what
// `tongstock quality status` prints.
func QualityGates() []GateRow {
	cfg := quality.DefaultUnifiedGateConfig()
	gates := []GateRow{
		{Name: "数据质量门", Status: enabledText(cfg.EnableDataQuality)},
		{Name: "回测黄金集门", Status: enabledText(cfg.EnableBacktestGolden)},
		{Name: "范式阶段门", Status: enabledText(cfg.EnableParadigmStage)},
		{Name: "AI 评测门", Status: enabledText(cfg.EnableAIEvaluation)},
		{Name: "前向监控门", Status: enabledText(cfg.EnableForwardMonitoring)},
		{Name: "恢复就绪门", Status: enabledText(cfg.EnableRecoveryReadiness)},
	}
	return gates
}

func enabledText(on bool) string {
	if on {
		return "启用"
	}
	return "停用"
}

// QualityVerify evaluates the data-quality and backtest gates, the CLI's
// `quality verify`. The other gates are turned off so the desktop can answer
// quickly without running the whole gate.
func (f *Facade) QualityVerify(ctx context.Context) ([]GateRow, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	cfg := quality.DefaultUnifiedGateConfig()
	cfg.EnableParadigmStage = false
	cfg.EnableAIEvaluation = false
	cfg.EnableForwardMonitoring = false
	cfg.EnableRecoveryReadiness = false
	gate := quality.NewUnifiedQualityGate(cfg)
	report := gate.Evaluate(quality.EvaluateOptions{
		SourceID:   fmt.Sprintf("desktop-verify-%d", time.Now().Unix()),
		SourceType: "system",
		RunID:      fmt.Sprintf("desktop-run-%d", time.Now().UnixNano()),
		AsOfDate:   time.Now(),
		HasBackup:  true,
		CanDegrade: true,
	})
	out := make([]GateRow, 0, len(report.Gates))
	for _, item := range report.Gates {
		out = append(out, GateRow{
			Name: item.Name, Status: string(item.Status),
			Score: item.Score, Message: item.Message,
		})
	}
	return out, nil
}

// AcceptanceRow is one line of the acceptance report.
type AcceptanceRow struct {
	Check  string `json:"check"`
	Value  string `json:"value"`
	Status string `json:"status"`
}

// Acceptance verifies the lineage of the formal database, the CLI's
// `acceptance verify`, but as rows so the page can show what is missing
// instead of failing on the first gap.
func (f *Facade) Acceptance(ctx context.Context) ([]AcceptanceRow, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	db := f.engine.Storage.DB()
	var snapshotID string
	_ = db.QueryRow(`SELECT snapshot_id FROM automation_job_run WHERE status='completed' ORDER BY started_at_ns DESC LIMIT 1`).Scan(&snapshotID)
	out := make([]AcceptanceRow, 0, 8)
	add := func(check, value string, ok bool) {
		status := "缺"
		if ok {
			status = "有"
		}
		out = append(out, AcceptanceRow{Check: check, Value: value, Status: status})
	}
	var snapshot *marketsnapshot.MarketSnapshot
	if snapshotID != "" {
		snapshot, _ = f.snapshots.LoadMarketSnapshot(snapshotID, true)
	}
	if snapshot == nil {
		add("市场快照", "没有 frozen + ready 的市场快照", false)
	} else {
		hash, _ := marketsnapshot.ComputeContentHash(snapshot)
		add("市场快照", fmt.Sprintf("%s（%s）", snapshot.ID, snapshot.SnapshotDate), hash == snapshot.ContentHash)
		var features int
		_ = db.QueryRow(`SELECT COUNT(*) FROM feature_snapshot WHERE market_snapshot_id = ?`, snapshot.ID).Scan(&features)
		add("特征快照", fmt.Sprintf("%d 个", features), features > 0)
	}
	var discovery, named, evidence, methods, eligible int
	_ = db.QueryRow(`SELECT COUNT(*) FROM discovery_research_trace`).Scan(&discovery)
	_ = db.QueryRow(`SELECT COUNT(*) FROM method_research_artifact`).Scan(&named)
	_ = db.QueryRow(`SELECT COUNT(*) FROM validation_evidence_artifact`).Scan(&evidence)
	_ = db.QueryRow(`SELECT COUNT(*) FROM investment_method_registry`).Scan(&methods)
	_ = db.QueryRow(`SELECT COUNT(*) FROM investment_method_registry WHERE status IN ('verified','observing')`).Scan(&eligible)
	add("发现研究", fmt.Sprintf("%d 条", discovery), discovery > 0)
	add("命名研究", fmt.Sprintf("%d 条", named), named > 0)
	add("验证证据", fmt.Sprintf("%d 条", evidence), evidence > 0)
	add("注册方法", fmt.Sprintf("%d 个（可信 %d）", methods, eligible), methods > 0)
	var selectionRun string
	var candidates int
	_ = db.QueryRow(`SELECT run_id,candidate_count FROM daily_selection_run ORDER BY created_at_ns DESC LIMIT 1`).Scan(&selectionRun, &candidates)
	add("选股运行", fmt.Sprintf("%s（候选 %d）", orDash(selectionRun), candidates), selectionRun != "")
	var positionRun string
	_ = db.QueryRow(`SELECT run_id FROM position_decision_run ORDER BY created_at_ns DESC LIMIT 1`).Scan(&positionRun)
	add("持仓决策", orDash(positionRun), positionRun != "")
	var jobStatus string
	_ = db.QueryRow(`SELECT status FROM automation_job_run ORDER BY started_at_ns DESC LIMIT 1`).Scan(&jobStatus)
	add("自动任务", orDash(jobStatus), jobStatus == "completed")
	return out, nil
}
