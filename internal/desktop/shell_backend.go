package desktop

import (
	"context"
	"fmt"
	"log"
	"sync/atomic"
	"time"

	"github.com/egoist/mygo/ui"
	"github.com/sjzsdu/tongstock/internal/dashboard"
	"github.com/sjzsdu/tongstock/internal/desktop/shell"
	"github.com/sjzsdu/tongstock/pkg/tdx"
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
		DataTime:      b.facade.LatestDataTime(today.Data.LatestKlineDate),
		Freshness:     shellFreshness(today),
		UrgentActions: today.Positions.UrgentActions,
		RefreshedAt:   refreshLabel(b.sync.lastRefresh()),
	}, nil
}

// Syncing tells whether a sync task is running now.
func (b *ShellBackend) Syncing() ui.Reader[bool] { return b.sync.Running() }

// Refresh starts the full refresh of the data — securities master →
// full-market daily bars → today's snapshot, the same chain as 今日决策's
// 一键初始化 — and returns at once; the chrome follows it through Syncing.
func (b *ShellBackend) Refresh() error {
	if b.facade.IsOffline() {
		return fmt.Errorf("离线模式下不能刷新数据；请联网后重启桌面端")
	}
	if b.sync == nil {
		return fmt.Errorf("同步服务不可用")
	}
	ch, err := b.sync.StartAll()
	if err != nil {
		return err
	}
	// The progress channel has to be drained, or the tracker blocks on it
	// and the shell never hears that the sync ended.
	go func() {
		for range ch {
		}
	}()
	return nil
}

// refreshLayout is how the time of the last refresh is stored: in the
// app's own cache table, so the top bar still knows it after a restart.
const refreshLayout = "2006-01-02 15:04"

// refreshLabel is the last refresh time as the top bar shows it: the
// clock of it when it is today, the date and the clock otherwise, and ""
// when nothing has refreshed yet or what is stored cannot be read.
func refreshLabel(raw string) string {
	when, err := time.ParseInLocation(refreshLayout, raw, time.Local)
	if err != nil {
		return ""
	}
	if when.Format(dateLayout) == time.Now().Format(dateLayout) {
		return when.Format("15:04")
	}
	return when.Format("01-02 15:04")
}

// The last refresh time is kept in the app's own cache table, under a
// bucket of its own: one row, so the top bar still knows when the data
// was last refreshed after a restart.
const (
	refreshBucket = "shell"
	refreshKey    = "refreshed_at"
)

// LastRefresh returns when a sync last finished, as an earlier session
// stored it: refreshLayout shaped, "" when none has or the row cannot be
// read.
func (f *Facade) LastRefresh() string {
	if f == nil || f.engine == nil || f.engine.Storage == nil {
		return ""
	}
	var raw []byte
	err := f.engine.Storage.DB().QueryRow(
		`SELECT value FROM cache WHERE bucket = ? AND key = ?`,
		refreshBucket, refreshKey,
	).Scan(&raw)
	if err != nil {
		return ""
	}
	return string(raw)
}

// SetLastRefresh records when a sync finished, for the top bar to show
// after a restart. It is best effort: a write that fails leaves the
// session's own record, which the bar still reads.
func (f *Facade) SetLastRefresh(at string) {
	if f == nil || f.engine == nil || f.engine.Storage == nil || at == "" {
		return
	}
	_, err := f.engine.Storage.DB().Exec(
		`INSERT INTO cache (bucket, key, value, created_at) VALUES (?, ?, ?, ?)
		 ON CONFLICT(bucket, key) DO UPDATE SET value = excluded.value, created_at = excluded.created_at`,
		refreshBucket, refreshKey, at, time.Now().Unix(),
	)
	if err != nil {
		log.Printf("写入上次刷新时间失败，忽略：%v", err)
	}
}

// LatestDataTime returns when the bars of the given trading day were last
// written to the local store, as the top bar's 数据日期 shows it: the
// clock of that write ("15:04"). It is "" when the store does not know —
// no daily bars yet, or nothing has written that date.
func (f *Facade) LatestDataTime(date string) string {
	if f == nil || f.engine == nil || f.engine.Storage == nil || date == "" {
		return ""
	}
	var at int64
	err := f.engine.Storage.DB().QueryRow(
		`SELECT COALESCE(MAX(last_sync_at), 0) FROM kline_sync_state
		 WHERE ktype = ? AND last_date = ?`,
		int(tdx.ParseKlineType("day")), date,
	).Scan(&at)
	if err != nil || at <= 0 {
		return ""
	}
	return time.Unix(at, 0).Format("15:04")
}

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
// so that the shell's sidebar can show it beside 今日决策. It also
// remembers when a sync last finished, for the top bar's 上次刷新时间.
type TrackedSync struct {
	inner   SyncService
	running *ui.Signal[bool]
	// ended is set when a sync ends where there is no window to write the
	// flag on its main thread: MyGo's signal is not safe to write from
	// another goroutine.
	ended atomic.Bool
	// refreshedAt is the time of the last finished sync, in refreshLayout
	// shape. It is written by the tracker's goroutine and read by the
	// status fetch, so it is kept as an atomic.
	refreshedAt atomic.Value
	// refreshLoad and refreshSave keep that time across restarts: the
	// load answers what an earlier session saved, the save records what
	// this one did. Both may be nil; the time is then this session's.
	refreshLoad func() string
	refreshSave func(string)
	// fullSyncDone 是「全市场数据同步结束」之后要做的事。桌面端用它接上
	// 「数据更新后自动重验」：数据换了，方法的证据就该按新数据重算。
	fullSyncDone func()
}

// NewTrackedSync wraps a sync service and follows what it does.
func NewTrackedSync(inner SyncService) *TrackedSync {
	return &TrackedSync{inner: inner, running: ui.NewSignal(false)}
}

// SetRefreshPersistence tells the tracker where the last refresh time is
// kept: read when the top bar first asks, written when a sync ends. It is
// called once at startup, before any sync runs.
func (t *TrackedSync) SetRefreshPersistence(load func() string, save func(string)) {
	t.refreshLoad, t.refreshSave = load, save
}

// SetFullSyncHook tells the tracker what to do when a full-market sync
// ends without an error. It is called once at startup, before any sync runs.
func (t *TrackedSync) SetFullSyncHook(fn func()) { t.fullSyncDone = fn }

// lastRefresh is when a sync last finished: what this session recorded,
// or what an earlier one persisted, "" when neither has an answer.
func (t *TrackedSync) lastRefresh() string {
	if v, ok := t.refreshedAt.Load().(string); ok && v != "" {
		return v
	}
	if t.refreshLoad != nil {
		if v := t.refreshLoad(); v != "" {
			t.refreshedAt.Store(v)
			return v
		}
	}
	return ""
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
	return t.trackWith(source, false)
}

// trackWith follows a running sync; full says it is a full-market sync, so
// the hook that re-validates the methods runs once it ends.
func (t *TrackedSync) trackWith(source <-chan SyncProgress, full bool) <-chan SyncProgress {
	c := currentContext()
	t.ended.Store(false)
	t.running.Set(true)
	progress := make(chan SyncProgress, 8)
	go func() {
		defer close(progress)
		failed := false
		for p := range source {
			if p.Err != "" {
				failed = true
			}
			progress <- p
		}
		// The sync is over: record when, for the top bar's 上次刷新时间,
		// before the shell is told to ask for its state again.
		now := time.Now().Format(refreshLayout)
		t.refreshedAt.Store(now)
		if t.refreshSave != nil {
			t.refreshSave(now)
		}
		// The data really changed: this is where the methods get their
		// evidence recomputed. A failed sync changed nothing, so the hook
		// does not run then.
		if full && !failed && t.fullSyncDone != nil {
			t.fullSyncDone()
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
	return t.trackWith(source, true), nil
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
