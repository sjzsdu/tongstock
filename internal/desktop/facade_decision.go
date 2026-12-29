package desktop

// The write paths and the one-shot runs the CLI used to start: the watchlist
// and the pools the user edits in place, and the daily chain
// (snapshot → selection → position decision) plus the method seed. Each one
// delegates to the same engine the CLI calls; the lock the CLI takes for its
// whole process is taken here per action, so the two can run side by side.

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"
	"time"

	"github.com/sjzsdu/tongstock/internal/adapter/dashboardrepo"
	"github.com/sjzsdu/tongstock/internal/adapter/marketsnapshotrepo"
	"github.com/sjzsdu/tongstock/internal/adapter/validationrepo"
	"github.com/sjzsdu/tongstock/internal/marketsnapshot"
	"github.com/sjzsdu/tongstock/internal/methodregistry"
	"github.com/sjzsdu/tongstock/internal/methods"
	"github.com/sjzsdu/tongstock/internal/methodseed"
	"github.com/sjzsdu/tongstock/internal/positiondecision"
	"github.com/sjzsdu/tongstock/internal/selection"

	"github.com/sjzsdu/tongstock/pkg/tdx"
)

// prepareRunSnapshot makes the newest daily bar usable for a run: it builds,
// freezes and materialises that day's snapshot when there is none yet, and
// returns its ID. The user never sees the snapshot itself — a data problem
// is reported as a data problem, not as a snapshot.
func (f *Facade) prepareRunSnapshot(ctx context.Context) (string, error) {
	dates, err := dashboardrepo.NewKlineDateReader(f.engine.Storage)
	if err != nil {
		return "", fmt.Errorf("读取日线失败: %w", err)
	}
	date, err := dates.LatestKlineDate()
	if err != nil {
		return "", fmt.Errorf("读取日线失败: %w", err)
	}
	if date == "" {
		return "", fmt.Errorf("本地还没有日线，先在今日决策同步行情")
	}
	// 盘中：最新日线尚未收盘，决策链继续用上一个完整交易日的收盘快照，
	// 避免把半日价格冻结成不可变的行情基准。
	if tdx.IsDuringTradingWindow(time.Now()) && tdx.MarketDate(time.Now()) == date {
		if prev, err := dates.PreviousKlineDate(date); err == nil && prev != "" {
			date = prev
		}
	}
	var id string
	err = f.withWriteLock(ctx, func() error {
		items, err := f.snapshots.ListMarketSnapshots(date, date, "ready")
		if err != nil {
			return fmt.Errorf("读取行情基准失败: %w", err)
		}
		for _, item := range items {
			if item != nil && item.Frozen {
				id = item.ID
				return nil
			}
		}
		builder := marketsnapshot.NewBuilder(
			marketsnapshotrepo.NewSQLiteUniverseProvider(f.engine.Storage),
			marketsnapshotrepo.NewSQLiteWatermarkProvider(f.engine.Storage),
			marketsnapshotrepo.NewSQLiteTradingCalendar(f.engine.Storage),
		)
		builder.CoverageThreshold = 0.99
		builder.MaxGappedCodes = 50
		builder.PriceAdjustment = "forward"
		snapshot, err := builder.Build(date, marketsnapshot.DefaultUniverseUsable())
		if err != nil {
			return fmt.Errorf("准备 %s 的行情数据失败: %w", date, err)
		}
		if snapshot.Status != marketsnapshot.StatusReady {
			return fmt.Errorf("%s 的日线只有 %d/%d 只，数据不完整；先在今日决策同步全市场日线再运行",
				date, snapshot.ReadyKlineCodes, snapshot.ExpectedKlineCodes)
		}
		if err := f.snapshots.SaveMarketSnapshot(snapshot); err != nil {
			return fmt.Errorf("保存行情基准失败: %w", err)
		}
		if err := f.snapshots.FreezeMarketSnapshot(snapshot.ID); err != nil {
			return fmt.Errorf("锁定行情基准失败: %w", err)
		}
		snapshot.Frozen = true
		if _, err := f.buildFeatures(snapshot); err != nil {
			return fmt.Errorf("计算特征失败: %w", err)
		}
		id = snapshot.ID
		return nil
	})
	return id, err
}

// RunSelection runs every trusted method on the newest daily bar, preparing
// that day's data first, which is what `tongstock select run` produces.
func (f *Facade) RunSelection(ctx context.Context) (ActionResult, error) {
	engine, err := selection.NewEngine(f.snapshots, f.methodRepo, f.selectionRepo)
	if err != nil {
		return ActionResult{}, fmt.Errorf("初始化选股引擎失败: %w", err)
	}
	engine.SetFeatureEnsurer(&marketsnapshot.FeatureEnsurer{
		Builder: &marketsnapshot.Builder{}, Snapshots: f.snapshots,
		Features: marketsnapshotrepo.NewSQLiteFeatureEngine(f.engine.Storage),
	})
	// 方法声明了哪个股票池，它就只在那个池里选。
	engine.SetPools(f.universes)
	id, err := f.prepareRunSnapshot(ctx)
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
		Title:   "选股完成",
		Summary: fmt.Sprintf("选股完成：候选 %d，买入 %d（行情日 %s）", run.CandidateCount, run.BuyCount, run.SnapshotDate),
		Detail:  selectionRunDetail(run),
	}, nil
}

// selectionRunDetail is the line under the summary of a whole-market run:
// how many methods took part, how many stocks were scanned, and the state.
// A run with zero methods says why: the method library has no method that
// passed validation, so the market data could not produce a candidate.
func selectionRunDetail(run *selection.Run) string {
	methods := fmt.Sprintf("参与方法 %d 个", run.EligibleMethods)
	if run.EligibleMethods == 0 {
		methods = "参与方法 0 个（方法库里没有通过验证的方法）"
	}
	return fmt.Sprintf("%s · 扫描 %d 只 · 状态 %s",
		methods, run.ScannedStocks, deskSelectionStatusLabel(run.Status))
}

// RunPositionDecision runs the sell-side decision on the newest daily bar,
// preparing that day's data first, which is what `tongstock position decide`
// produces.
func (f *Facade) RunPositionDecision(ctx context.Context) (ActionResult, error) {
	engine, err := positiondecision.NewEngine(f.snapshots, f.sim, f.methodRepo, f.positions)
	if err != nil {
		return ActionResult{}, fmt.Errorf("初始化持仓判断引擎失败: %w", err)
	}
	id, err := f.prepareRunSnapshot(ctx)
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
		Summary: fmt.Sprintf("决策运行 %s：决策 %d 条（行情日 %s）", run.ID, len(run.Decisions), run.SnapshotDate),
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
	return f.seedMethodsTask("desktop-seed", methodseed.Options{})
}

// AddMethod validates one custom method definition, given as the candidate
// JSON of `tongstock method library seed --candidate`, and registers it with
// the verdict of the same real backtest. It returns the progress channel of
// the long task; a definition that cannot compile is refused before the task
// starts, with the diagnostics of the compiler.
func (f *Facade) AddMethod(candidateJSON string) (<-chan SyncProgress, error) {
	raw := strings.TrimSpace(candidateJSON)
	if raw == "" {
		return nil, fmt.Errorf("方法定义 JSON 为空")
	}
	var candidate methods.Candidate
	dec := json.NewDecoder(strings.NewReader(raw))
	dec.UseNumber()
	dec.DisallowUnknownFields()
	if err := dec.Decode(&candidate); err != nil {
		return nil, fmt.Errorf("解析方法定义 JSON 失败: %w", err)
	}
	if strings.TrimSpace(candidate.Name) == "" {
		return nil, fmt.Errorf("方法定义缺少 name（名称）")
	}
	compiled, diags, err := methods.Compile(&candidate)
	if err != nil {
		return nil, fmt.Errorf("编译方法失败: %w", err)
	}
	if compiled == nil || !compiled.IsExecutable() {
		return nil, fmt.Errorf("方法定义不可执行: %s", methodDiagSummary(diags))
	}
	return f.seedMethodsTask("desktop-add-method", methodseed.Options{Candidates: []*methods.Candidate{&candidate}})
}

// DeleteMethod removes one method from the library. The audit trail keeps
// the deletion event, in the same transaction as the removal.
func (f *Facade) DeleteMethod(ctx context.Context, id string) error {
	id = strings.TrimSpace(id)
	if id == "" {
		return fmt.Errorf("缺少方法 ID")
	}
	registry, err := methodregistry.New(f.methodRepo)
	if err != nil {
		return err
	}
	return f.withWriteLock(ctx, func() error {
		return registry.Delete(ctx, id, "用户在桌面端主动删除", "desktop")
	})
}

// seedMethodsTask runs the compile → backtest → register pipeline of the
// seed service as a long task, for the built-in seeds and for one custom
// method alike.
func (f *Facade) seedMethodsTask(taskName string, opts methodseed.Options) (<-chan SyncProgress, error) {
	if f.engine.Tasks == nil {
		return nil, fmt.Errorf("任务调度不可用")
	}
	progress := make(chan SyncProgress, 8)
	f.engine.Tasks.Run(taskName, func(taskCtx context.Context) {
		defer close(progress)
		send := func(p SyncProgress) {
			select {
			case progress <- p:
			case <-taskCtx.Done():
			}
		}
		send(SyncProgress{Message: "正在编译并在真实数据上回测验证…"})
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
				// Pools 让每个方法在自己的股票池上回测，而不是所有方法都
				// 摊在整个市场上。
				Pools: f.universes,
			})
			if err != nil {
				return err
			}
			result, err := svc.Run(taskCtx, opts)
			if err != nil {
				return err
			}
			msg := fmt.Sprintf(
				"方法载入完成：注册 %d，验证通过 %d（股票池 %d 只）",
				result.Registered, result.Verified, result.UniverseSize)
			if len(opts.Revalidations) > 0 {
				failed := 0
				for _, out := range result.Outcomes {
					if out.MethodID == "" {
						failed++
					}
				}
				if failed > 0 {
					msg = fmt.Sprintf("重验完成：%d 个方法重新验证，%d 个没能完成", len(result.Outcomes)-failed, failed)
				} else {
					msg = fmt.Sprintf("重验完成：%d 个方法按当前数据重新验证", len(result.Outcomes))
				}
			} else if len(opts.Candidates) > 0 && len(result.Outcomes) > 0 {
				out := result.Outcomes[len(result.Outcomes)-1]
				switch {
				case out.Status == "skipped_registered":
					msg = "同内容方法已登记过，未重复验证"
				case out.MethodID == "":
					msg = "未加入方法库：" + out.Error
				default:
					label, _ := deskMethodStatus(out.Status)
					msg = fmt.Sprintf("「%s」验证完成，状态：%s；原因见表格「验证结论」列", out.Name, label)
				}
			}
			send(SyncProgress{Done: 1, Total: 1, Message: msg})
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

// methodDiagSummary joins the error and ambiguity diagnostics of the
// compiler into one line for the form.
func methodDiagSummary(diags []methods.Diagnostic) string {
	parts := make([]string, 0, len(diags))
	for _, d := range diags {
		if d.Level == "error" || d.Level == "ambiguous" {
			if d.Detail != "" {
				parts = append(parts, d.Code+": "+d.Detail)
			} else {
				parts = append(parts, d.Code)
			}
		}
	}
	if len(parts) == 0 {
		return "编译没有产出可执行规则"
	}
	return strings.Join(parts, "；")
}

// marketSnapshotSummary turns a snapshot into the action's result.
func marketSnapshotSummary(s *marketsnapshot.MarketSnapshot, note string) SnapshotResult {
	return SnapshotResult{
		ID: s.ID, Date: s.SnapshotDate, Status: s.Status, Frozen: s.Frozen,
		Coverage: fmt.Sprintf("%.1f%%（%d/%d）", s.CoveragePct*100, s.ReadyKlineCodes, s.ExpectedKlineCodes),
		Note:     note,
	}
}
