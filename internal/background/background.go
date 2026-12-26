// Package background assembles the long-lived domain services that used to be
// owned by the HTTP composition root (internal/serverapp) and registers their
// schedulers on the shared kernel TaskRunner. The MyGo desktop app is the only
// long-lived process after WAN-418, so this is where those tasks run.
package background

import (
	"context"
	"fmt"
	"log"
	"time"

	"github.com/sjzsdu/tongstock/internal/adapter/automationrepo"
	"github.com/sjzsdu/tongstock/internal/adapter/marketsnapshotrepo"
	"github.com/sjzsdu/tongstock/internal/adapter/methodregistryrepo"
	"github.com/sjzsdu/tongstock/internal/adapter/paradigmrepo"
	"github.com/sjzsdu/tongstock/internal/adapter/positiondecisionrepo"
	"github.com/sjzsdu/tongstock/internal/adapter/selectionrepo"
	"github.com/sjzsdu/tongstock/internal/adapter/universerepo"
	"github.com/sjzsdu/tongstock/internal/automation"
	"github.com/sjzsdu/tongstock/internal/core"
	"github.com/sjzsdu/tongstock/internal/ledger"
	"github.com/sjzsdu/tongstock/internal/methodhealth"
	"github.com/sjzsdu/tongstock/internal/methodregistry"
	"github.com/sjzsdu/tongstock/internal/paradigmalert"
	"github.com/sjzsdu/tongstock/internal/paradigms"
	"github.com/sjzsdu/tongstock/internal/positiondecision"
	"github.com/sjzsdu/tongstock/internal/selection"
	"github.com/sjzsdu/tongstock/internal/simtrading"
	"github.com/sjzsdu/tongstock/pkg/newsfeed"
	"github.com/sjzsdu/tongstock/pkg/newsfeed/sources"
	"github.com/sjzsdu/tongstock/pkg/storage"
	"github.com/sjzsdu/tongstock/pkg/watchlist"
)

// Services are the domain services kept alive by the desktop process. They are
// borrowed from the engine and shut down with it; none of them closes storage.
type Services struct {
	Observations   *ledger.ObservationService
	Automation     *automation.Orchestrator
	MethodHealth   *methodhealth.Evaluator
	ParadigmAlerts *paradigmalert.Scanner
	News           *newsfeed.Service
}

// Start assembles the services from the kernel and schedules their background
// loops on engine.Tasks. It is safe to call once per engine; later calls
// return the already-started services.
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
	simStore, err := simtrading.NewStore(store)
	if err != nil {
		return nil, fmt.Errorf("初始化模拟交易存储失败: %w", err)
	}
	holdings := simtrading.NewService(simStore, store)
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
	// 方法声明了哪个股票池，它就只在那个池里选。
	if pools, err := universerepo.New(store); err == nil {
		selectionEngine.SetPools(pools)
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

	// News sync was previously owned by serverapp. Keep it as part of the
	// long-lived desktop process so 快讯 does not go stale when nobody clicks
	// "fetch" in the CLI. A failure here degrades news only.
	newsService := startNewsSync(engine, store)

	// Background loops run on the kernel TaskRunner and inherit its lifecycle.
	engine.ScheduleObservations(observations, engine.Data, 0)
	engine.ScheduleAutomation(automationRunner, &readySnapshots{repo: snapshots}, 0)
	engine.ScheduleMethodHealth(health, 0)
	engine.ScheduleParadigmAlerts(scanner, 0)

	return &Services{
		Observations: observations, Automation: automationRunner,
		MethodHealth: health, ParadigmAlerts: scanner, News: newsService,
	}, nil
}

// startNewsSync migrates serverapp.startNewsBackgroundSync. The aggregator's
// own StartBackgroundFetch had no callers, so wiring it to the kernel
// lifecycle is what keeps global 快讯 fresh; the hotspot cluster is rebuilt on
// every pass so 「热点TOP10」 has data too.
func startNewsSync(engine *core.Engine, store *storage.Storage) *newsfeed.Service {
	newsStore, err := newsfeed.NewStoreWithStorage(store)
	if err != nil {
		log.Printf("news: 初始化存储降级，跳过后台同步: %v", err)
		return nil
	}
	feeds := make([]newsfeed.Feed, 0, 2)
	for _, feed := range sources.NewAllSources() {
		if feed != nil {
			feeds = append(feeds, feed)
		}
	}
	service, err := newsfeed.NewService(newsStore, feeds, newsfeed.NewDBDirectory(store.DB()))
	if err != nil {
		log.Printf("news: 初始化服务降级，跳过后台同步: %v", err)
		return nil
	}
	service.SetClusterer(newsfeed.NewClusterer(newsStore, newsfeed.DefaultClusterConfig()))
	if wl, err := watchlist.New(store); err == nil {
		service.SetStockPoolProvider(func(ctx context.Context) ([]string, error) {
			stocks, err := wl.GetAll()
			if err != nil {
				return nil, err
			}
			codes := make([]string, 0, len(stocks))
			for _, stock := range stocks {
				codes = append(codes, stock.Code)
			}
			return codes, nil
		})
	} else {
		log.Printf("news: 自选股池降级（仅全局快讯）: %v", err)
	}
	engine.Tasks.RunPeriodic("news-sync", 10*time.Minute, func(ctx context.Context) {
		ctx, cancel := context.WithTimeout(ctx, 60*time.Second)
		defer cancel()
		n, degraded := service.GlobalSync(ctx)
		if n > 0 {
			log.Printf("news: 后台同步写入 %d 条", n)
		}
		for _, d := range degraded {
			log.Printf("news: 数据源 %s 降级 - %s", d.Source, d.Error)
		}
	})
	return service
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
