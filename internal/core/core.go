// Package core is the shared, transport-free composition kernel of TongStock.
//
// It owns the long-lived low-level resources that both the CLI and the HTTP
// server (and, later, the MyGo desktop app) need:
//
//   - SQLite storage
//   - a TDX executor (connection pool / single client)
//   - the legacy *tdx.Service, reduced here to a pure upstream adapter
//   - the unified *stockdata.Service, the single read path for stock data
//   - a cancellable TaskRunner for background/long-running work
//
// The kernel deliberately imports no transport package (gin, net/http server
// code, OpenAPI/DTO packages). Transport layers depend on the kernel, never
// the other way around. All resources are closed in reverse construction order
// by Engine.Close, which is safe to call more than once.
package core

import (
	"context"
	"errors"
	"fmt"
	"sync"
	"time"

	"github.com/sjzsdu/tongstock/internal/app/stockdata"
	"github.com/sjzsdu/tongstock/pkg/config"
	"github.com/sjzsdu/tongstock/pkg/storage"
	"github.com/sjzsdu/tongstock/pkg/tdx"
)

// Option configures New.
type Option func(*options)

type options struct {
	consistency     stockdata.ConsistencyMode
	executorFactory func() (tdx.Executor, error)
	executorSize    int
	redial          bool
	dialOptions     []tdx.Option
}

// WithConsistencyMode selects the read mode for the unified stockdata service.
// CacheOnly skips all network construction: no executor, no tdx.Service and an
// OfflineProvider is installed, so a cache-only build is guaranteed offline.
func WithConsistencyMode(mode stockdata.ConsistencyMode) Option {
	return func(o *options) { o.consistency = mode }
}

// WithExecutorFactory overrides how the TDX executor is built. It is used by
// the server for test injection and by the CLI to keep its historical
// single-client, no-redial upstream behaviour.
func WithExecutorFactory(factory func() (tdx.Executor, error)) Option {
	return func(o *options) { o.executorFactory = factory }
}

// WithExecutorSize sets the pool size when the kernel builds the executor
// itself (ignored when WithExecutorFactory is supplied).
func WithExecutorSize(size int) Option {
	return func(o *options) { o.executorSize = size }
}

// WithRedial controls the TDX client's automatic redial behaviour when the
// kernel builds the executor itself. The server keeps the default (true); the
// CLI uses false to preserve its historical single-client behaviour.
func WithRedial(enabled bool) Option {
	return func(o *options) { o.redial = enabled }
}

// WithDialOptions appends options passed to tdx.DialHosts when the kernel
// builds the executor itself.
func WithDialOptions(opts ...tdx.Option) Option {
	return func(o *options) { o.dialOptions = append(o.dialOptions, opts...) }
}

// Engine is the shared kernel. Its exported fields are the shared instances
// that transport layers borrow; ownership and shutdown stay with the engine.
type Engine struct {
	Storage   *storage.Storage
	Executor  tdx.Executor
	Data      *tdx.Service
	StockData *stockdata.Service
	Tasks     *TaskRunner

	lifecycle context.Context
	cancel    context.CancelFunc
	closeOnce sync.Once
	closeErr  error
}

// New assembles the kernel. The parent context controls the lifecycle of the
// stockdata service and all tasks; callers cancel it (or call Close) to stop
// background work.
func New(parent context.Context, cfg *config.Config, opts ...Option) (*Engine, error) {
	if cfg == nil {
		return nil, errors.New("nil config")
	}
	if parent == nil {
		parent = context.Background()
	}
	o := options{consistency: stockdata.RequireFresh, executorSize: 3, redial: true}
	for _, opt := range opts {
		opt(&o)
	}

	ctx, cancel := context.WithCancel(parent)
	e := &Engine{lifecycle: ctx, cancel: cancel, Tasks: NewTaskRunner(ctx)}
	cleanup := true
	defer func() {
		if cleanup {
			_ = e.Close()
		}
	}()

	store, err := storage.New(storage.Config{Driver: cfg.Database.Driver, DSN: cfg.Database.DSN})
	if err != nil {
		return nil, fmt.Errorf("初始化存储失败: %w", err)
	}
	e.Storage = store

	var provider stockdata.Provider
	if o.consistency == stockdata.CacheOnly {
		provider = stockdata.NewOfflineProvider()
	} else {
		exec, err := buildExecutor(cfg, o)
		if err != nil {
			return nil, err
		}
		e.Executor = exec

		data, err := tdx.NewServiceWithExecutor(exec, store)
		if err != nil {
			_ = exec.Close()
			return nil, fmt.Errorf("创建股票数据服务失败: %w", err)
		}
		e.Data = data

		tdxProvider, err := stockdata.NewTDXProvider(data)
		if err != nil {
			_ = data.Close()
			return nil, fmt.Errorf("创建 TDX 数据 Provider 失败: %w", err)
		}
		provider = tdxProvider
	}

	repository, err := stockdata.NewSQLiteRepository(store)
	if err != nil {
		return nil, fmt.Errorf("创建股票数据仓库失败: %w", err)
	}
	calendar, err := stockdata.NewSQLiteTradingCalendar(store)
	if err != nil {
		return nil, fmt.Errorf("创建交易日历失败: %w", err)
	}
	service, err := stockdata.NewServiceWithContext(
		ctx, repository, provider,
		stockdata.NewMarketFreshnessPolicy(calendar, time.Local),
		stockdata.SystemClock{},
	)
	if err != nil {
		return nil, fmt.Errorf("创建统一股票数据服务失败: %w", err)
	}
	e.StockData = service

	cleanup = false
	return e, nil
}

func buildExecutor(cfg *config.Config, o options) (tdx.Executor, error) {
	if o.executorFactory != nil {
		exec, err := o.executorFactory()
		if err != nil {
			return nil, fmt.Errorf("创建 TDX 执行器失败: %w", err)
		}
		if exec == nil {
			return nil, errors.New("TDX 执行器 factory 返回 nil")
		}
		return exec, nil
	}
	hosts := cfg.TDX.Hosts
	dialOpts := make([]tdx.Option, 0, len(o.dialOptions)+1)
	if o.redial {
		dialOpts = append(dialOpts, tdx.WithRedial(true))
	}
	dialOpts = append(dialOpts, o.dialOptions...)
	exec, err := tdx.NewExecutor(func() (*tdx.Client, error) {
		return tdx.DialHosts(hosts, dialOpts...)
	}, o.executorSize)
	if err != nil {
		return nil, fmt.Errorf("创建 TDX 执行器失败: %w", err)
	}
	return exec, nil
}

// Close stops background tasks and releases every resource in reverse order
// of construction. It is idempotent.
func (e *Engine) Close() error {
	e.closeOnce.Do(func() {
		e.cancel()
		e.Tasks.Wait()
		if e.Data != nil {
			e.closeErr = errors.Join(e.closeErr, e.Data.Close())
		}
		if e.Executor != nil {
			e.closeErr = errors.Join(e.closeErr, e.Executor.Close())
		}
		if e.Storage != nil {
			e.closeErr = errors.Join(e.closeErr, e.Storage.Close())
		}
	})
	return e.closeErr
}

// NewUpstreamService builds a self-contained legacy *tdx.Service for the CLI
// commands that have not yet migrated to the unified stockdata read path
// (minute/aggregate K-line, F10, block, codes, XDXR, company, ...).
//
// The returned service owns both its client and its storage: the existing
// `defer service.Close()` call sites keep working unchanged. New code should
// prefer New + Engine.StockData.
func NewUpstreamService(cfg *config.Config) (*tdx.Service, error) {
	if cfg == nil {
		return nil, errors.New("nil config")
	}
	// The CLI historically dials a single client without redial; preserve that
	// exact behaviour for the still-unmigrated upstream-only commands.
	client, err := tdx.DialHosts(cfg.TDX.Hosts)
	if err != nil {
		return nil, err
	}
	store, err := storage.New(storage.Config{Driver: cfg.Database.Driver, DSN: cfg.Database.DSN})
	if err != nil {
		_ = client.Close()
		return nil, err
	}
	svc, err := tdx.NewOwnedService(client, store)
	if err != nil {
		_ = client.Close()
		_ = store.Close()
		return nil, err
	}
	return svc, nil
}
