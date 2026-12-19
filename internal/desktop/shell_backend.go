package desktop

import (
	"context"
	"fmt"
	"sync/atomic"

	"github.com/egoist/mygo/ui"
	"github.com/sjzsdu/tongstock/internal/dashboard"
	"github.com/sjzsdu/tongstock/internal/desktop/shell"
)

// ShellBackend adapts the facade and the sync service to the shell's
// backend. It reads only through what the facade already offers: the
// shell shows the facts, it never computes them.
type ShellBackend struct {
	facade *Facade
	sync   *TrackedSync
}

// NewShellBackend makes the backend of the desktop shell.
func NewShellBackend(facade *Facade, sync *TrackedSync) *ShellBackend {
	return &ShellBackend{facade: facade, sync: sync}
}

// IsOffline reports whether the kernel fell back to cache-only mode.
func (b *ShellBackend) IsOffline() bool { return b.facade.IsOffline() }

// Status returns the data state the shell's chrome shows: the date of the
// latest market data, how fresh it is, and how many positions wait for an
// urgent action.
func (b *ShellBackend) Status(ctx context.Context) (shell.Status, error) {
	today, err := b.facade.Today(ctx)
	if err != nil {
		return shell.Status{}, err
	}
	return shell.Status{
		DataDate:      today.Data.LatestKlineDate,
		Freshness:     shellFreshness(today),
		UrgentActions: today.Positions.UrgentActions,
	}, nil
}

// Syncing tells whether a sync task is running now.
func (b *ShellBackend) Syncing() ui.Reader[bool] { return b.sync.Running() }

// shellFreshness is the state of the data the chrome shows: blocked when
// there is no data at all, attention when the data is not fresh, ok
// otherwise.
func shellFreshness(today *dashboard.Today) string {
	switch {
	case today == nil || today.Data.LatestKlineDate == "":
		return shell.FreshnessBlocked
	case !today.Data.Fresh:
		return shell.FreshnessAttention
	default:
		return shell.FreshnessOK
	}
}

// TrackedSync is a SyncService that remembers whether a sync is running,
// so that the shell's sidebar can show it beside 今日决策.
type TrackedSync struct {
	inner   SyncService
	running *ui.Signal[bool]
	// ended is set when a sync ends where there is no window to write the
	// flag on its main thread: MyGo's signal is not safe to write from
	// another goroutine.
	ended atomic.Bool
}

// NewTrackedSync wraps a sync service and follows what it does.
func NewTrackedSync(inner SyncService) *TrackedSync {
	return &TrackedSync{inner: inner, running: ui.NewSignal(false)}
}

// Start starts the sync and follows it, so that the shell knows while it
// runs.
func (t *TrackedSync) Start(codes []string) (<-chan SyncProgress, error) {
	source, err := t.inner.Start(codes)
	if err != nil {
		return nil, err
	}
	return t.track(source), nil
}

// track follows a running sync for the shell's dot beside 今日决策.
func (t *TrackedSync) track(source <-chan SyncProgress) <-chan SyncProgress {
	c := currentContext()
	t.ended.Store(false)
	t.running.Set(true)
	progress := make(chan SyncProgress, 8)
	go func() {
		defer close(progress)
		for p := range source {
			progress <- p
		}
		if c != nil {
			// The flag is let go of on the main thread, where the shell
			// reads it.
			c.Post(func() { t.running.Set(false) })
			return
		}
		// Without a window there is no main thread to write the flag on:
		// the reader is told that the sync ended instead.
		t.ended.Store(true)
	}()
	return progress
}

// Cancel cancels the running sync task, if any.
func (t *TrackedSync) Cancel() { t.inner.Cancel() }

// StartAll runs the one-click bootstrap when the inner sync supports it.
func (t *TrackedSync) StartAll() (<-chan SyncProgress, error) {
	bulk, ok := t.inner.(BulkSyncService)
	if !ok {
		return nil, fmt.Errorf("当前内核不支持一键初始化")
	}
	source, err := bulk.StartAll()
	if err != nil {
		return nil, err
	}
	return t.track(source), nil
}

// StartStockInfo syncs only the securities master when the inner sync
// supports it.
func (t *TrackedSync) StartStockInfo() (<-chan SyncProgress, error) {
	master, ok := t.inner.(interface {
		StartStockInfo() (<-chan SyncProgress, error)
	})
	if !ok {
		return nil, fmt.Errorf("当前内核不支持证券主数据同步")
	}
	source, err := master.StartStockInfo()
	if err != nil {
		return nil, err
	}
	return t.track(source), nil
}

// Running tells whether a sync is running now. It is read as a signal is,
// so that the shell's dot follows the sync as it starts and as it ends.
func (t *TrackedSync) Running() ui.Reader[bool] { return &syncFlag{sync: t} }

// syncFlag reads whether a sync is running: the signal the shell watches,
// and the flag that a sync which ended without a window sets.
type syncFlag struct{ sync *TrackedSync }

func (f *syncFlag) Get() bool {
	if f.sync.ended.Load() {
		return false
	}
	return f.sync.running.Get()
}

// Peek reads the flag without subscribing anything to it.
func (f *syncFlag) Peek() bool {
	if f.sync.ended.Load() {
		return false
	}
	return f.sync.running.Peek()
}

// currentContext returns the window's context, nil outside a window.
func currentContext() (c *ui.Context) {
	defer func() {
		if recover() != nil {
			c = nil
		}
	}()
	return ui.Current()
}
