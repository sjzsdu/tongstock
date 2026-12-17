// Package background assembles the long-lived domain services that used to be
// owned by the HTTP composition root (internal/serverapp) and registers the
// four schedulers on the shared kernel TaskRunner. The MyGo desktop app is the
// only long-lived process after WAN-418, so this is where those tasks run.
package background

import (
	"context"
	"fmt"

	"github.com/sjzsdu/tongstock/internal/adapter/automationrepo"
	"github.com/sjzsdu/tongstock/internal/adapter/marketsnapshotrepo"
	"github.com/sjzsdu/tongstock/internal/adapter/methodregistryrepo"
	"github.com/sjzsdu/tongstock/internal/adapter/paradigmrepo"
	"github.com/sjzsdu/tongstock/internal/adapter/positiondecisionrepo"
	"github.com/sjzsdu/tongstock/internal/adapter/selectionrepo"
	"github.com/sjzsdu/tongstock/internal/automation"
	"github.com/sjzsdu/tongstock/internal/core"
	"github.com/sjzsdu/tongstock/internal/ledger"
	"github.com/sjzsdu/tongstock/internal/methodhealth"
	"github.com/sjzsdu/tongstock/internal/methodregistry"
	"github.com/sjzsdu/tongstock/internal/paradigmalert"
	"github.com/sjzsdu/tongstock/internal/paradigms"
	"github.com/sjzsdu/tongstock/internal/positiondecision"
	"github.com/sjzsdu/tongstock/internal/selection"
	"github.com/sjzsdu/tongstock/pkg/trading"
)

// Services are the domain services kept alive by the desktop process. They are
// borrowed from the engine and shut down with it; none of them closes storage.
type Services struct {
	Observations   *ledger.ObservationService
	Automation     *automation.Orchestrator
	MethodHealth   *methodhealth.Evaluator
	ParadigmAlerts *paradigmalert.Scanner
}

// Start assembles the services from the kernel and schedules the four
// background loops on engine.Tasks. It is safe to call once per engine; later
// calls return the already-started services.
func Start(engine *core.Engine) (*Services, error) {
	if engine == nil {
		return nil, fmt.Errorf("nil kernel")
	}
	store := engine.Storage
	methods, err := methodregistryrepo.New(store)
	if err != nil {
		return nil, fmt.Errorf("初始化方法库失败: %w", err)
	}
	snapshots, err := marketsnapshotrepo.New(store)
	if err != nil {
		return nil, fmt.Errorf("初始化快照仓库失败: %w", err)
	}
	selections, err := selectionrepo.New(store)
	if err != nil {
		return nil, fmt.Errorf("初始化选股仓库失败: %w", err)
	}
	positions, err := positiondecisionrepo.New(store)
	if err != nil {
		return nil, fmt.Errorf("初始化持仓仓库失败: %w", err)
	}
	holdings, err := trading.New(store)
	if err != nil {
		return nil, fmt.Errorf("初始化交易记录失败: %w", err)
	}
	automationRuns, err := automationrepo.New(store)
	if err != nil {
		return nil, fmt.Errorf("初始化自动任务仓库失败: %w", err)
	}
	forwardLedger, err := ledger.NewSQLiteSignalLedger(store)
	if err != nil {
		return nil, fmt.Errorf("初始化前向账本失败: %w", err)
	}

	selectionEngine, err := selection.NewEngine(snapshots, methods, selections)
	if err != nil {
		return nil, fmt.Errorf("初始化选股引擎失败: %w", err)
	}
	positionEngine, err := positiondecision.NewEngine(snapshots, holdings, methods, positions)
	if err != nil {
		return nil, fmt.Errorf("初始化持仓判断引擎失败: %w", err)
	}
	automationRunner, err := automation.New(selectionEngine, positionEngine, snapshots, forwardLedger, automationRuns)
	if err != nil {
		return nil, fmt.Errorf("初始化自动任务引擎失败: %w", err)
	}
	observations, err := ledger.NewObservationService(store, selections, methods, snapshots)
	if err != nil {
		return nil, fmt.Errorf("初始化走势验证服务失败: %w", err)
	}
	registry, err := methodregistry.New(methods)
	if err != nil {
		return nil, fmt.Errorf("初始化方法注册库失败: %w", err)
	}
	health, err := methodhealth.New(registry, forwardLedger, true, nil)
	if err != nil {
		return nil, fmt.Errorf("初始化前向健康评估失败: %w", err)
	}

	paradigmRepo, err := paradigmrepo.NewSQLiteRepository(store)
	if err != nil {
		return nil, fmt.Errorf("初始化范式仓库失败: %w", err)
	}
	paradigmStore, err := paradigms.NewStoreWithRepository(paradigmRepo)
	if err != nil {
		return nil, fmt.Errorf("初始化范式库失败: %w", err)
	}
	scanner := paradigmalert.New(engine.Data, paradigmStore)

	// Background loops run on the kernel TaskRunner and inherit its lifecycle.
	engine.ScheduleObservations(observations, engine.Data, 0)
	engine.ScheduleAutomation(automationRunner, &readySnapshots{repo: snapshots}, 0)
	engine.ScheduleMethodHealth(health, 0)
	engine.ScheduleParadigmAlerts(scanner, 0)

	return &Services{
		Observations: observations, Automation: automationRunner,
		MethodHealth: health, ParadigmAlerts: scanner,
	}, nil
}

type readySnapshots struct {
	repo *marketsnapshotrepo.SQLiteRepository
}

func (r *readySnapshots) ListReadySnapshotIDs(ctx context.Context) ([]string, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	items, err := r.repo.ListMarketSnapshots("", "", "ready")
	if err != nil {
		return nil, err
	}
	ids := make([]string, 0, len(items))
	for _, item := range items {
		if item != nil && item.Frozen {
			ids = append(ids, item.ID)
		}
	}
	return ids, nil
}
