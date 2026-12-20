package desktop

// The write paths and the one-shot runs the CLI used to start: the watchlist
// and the pools the user edits in place, and the daily chain
// (snapshot → selection → position decision) plus the method seed. Each one
// delegates to the same engine the CLI calls; the lock the CLI takes for its
// whole process is taken here per action, so the two can run side by side.

import (
	"context"
	"fmt"
	"strings"

	"github.com/sjzsdu/tongstock/internal/adapter/dashboardrepo"
	"github.com/sjzsdu/tongstock/internal/adapter/marketsnapshotrepo"
	"github.com/sjzsdu/tongstock/internal/adapter/validationrepo"
	"github.com/sjzsdu/tongstock/internal/marketsnapshot"
	"github.com/sjzsdu/tongstock/internal/methodregistry"
	"github.com/sjzsdu/tongstock/internal/methodseed"
	"github.com/sjzsdu/tongstock/internal/positiondecision"
	"github.com/sjzsdu/tongstock/internal/selection"
)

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
			run.EligibleMethods, run.ScannedStocks, deskSelectionStatusLabel(run.Status)),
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
			return fmt.Errorf("快照 %s 状态为「%s」，只有「可用」才可构建特征", ms.ID, deskSnapshotStatusLabel(ms.Status))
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

// marketSnapshotSummary turns a snapshot into the action's result.
func marketSnapshotSummary(s *marketsnapshot.MarketSnapshot, note string) SnapshotResult {
	return SnapshotResult{
		ID: s.ID, Date: s.SnapshotDate, Status: s.Status, Frozen: s.Frozen,
		Coverage: fmt.Sprintf("%.1f%%（%d/%d）", s.CoveragePct*100, s.ReadyKlineCodes, s.ExpectedKlineCodes),
		Note:     note,
	}
}
