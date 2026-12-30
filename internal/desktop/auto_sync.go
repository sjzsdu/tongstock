package desktop

import (
	"fmt"
	"strings"
	"time"

	"github.com/sjzsdu/tongstock/pkg/config"
	"github.com/sjzsdu/tongstock/pkg/tdx"
)

// autoSyncTick is how often the periodic sync looks at the clock. It is
// shorter than any interval worth configuring, so a change on the 配置
// page takes effect on the next tick instead of a tick of the old one.
const autoSyncTick = 30 * time.Second

// autoSyncer decides, on its own tick, whether the watched codes should
// be synced now: the app online, no sync running, the interval since the
// last one passed, and the clock inside the trading window. Every
// dependency is a function so a test can hold the clock, the codes and
// the start instead of waiting for them.
type autoSyncer struct {
	codes    func() ([]string, error)
	interval func() time.Duration
	offline  func() bool
	running  func() bool
	now      func() time.Time
	// start schedules a sync on the window's main thread and reports
	// whether the window was there to take it.
	start func([]string) bool
	// last is when a sync was last scheduled. Only the tick goroutine
	// reads and writes it, which is why it is a plain field.
	last time.Time
}

// tick runs one check and reports whether it scheduled a sync.
func (a *autoSyncer) tick() bool {
	if a.offline() || a.running() {
		return false
	}
	interval := a.interval()
	if interval <= 0 {
		return false
	}
	now := a.now()
	if !tdx.IsDuringTradingWindow(now) {
		return false
	}
	if !a.last.IsZero() && now.Sub(a.last) < interval {
		return false
	}
	codes, err := a.codes()
	if err != nil || len(codes) == 0 {
		return false
	}
	if !a.start(codes) {
		return false
	}
	a.last = now
	return true
}

// run ticks until stop is closed. One goroutine owns the tick, so last is
// never written from two places. The first tick happens at start-up, so that
// opening the app syncs the watched codes right away instead of waiting a
// whole interval for the first one — the same "run once on boot" behaviour
// the other schedulers have.
func (a *autoSyncer) run(every time.Duration, stop <-chan struct{}) {
	select {
	case <-stop:
		return
	default:
	}
	a.tick()
	ticker := time.NewTicker(every)
	defer ticker.Stop()
	for {
		select {
		case <-stop:
			return
		case <-ticker.C:
			a.tick()
		}
	}
}

// StartAutoSync runs the periodic sync of the watched codes while the app
// is open: the watchlist and the open positions, only inside the trading
// window (09:15–15:15 on weekdays), only while no other sync runs, and
// only as often as sync.auto_interval_minutes asks (five minutes by
// default). Stock pools are criteria over the whole market rather than a
// list of codes to keep fresh, so they are covered by the daily full sync
// and by the top bar's 刷新数据 instead.
//
// post runs a function on the window's main thread: the sync is started
// there because the shell's signals may only be written there. Until the
// window exists it reports false and the next tick tries again. The
// returned function stops the periodic sync.
func StartAutoSync(facade *Facade, sync *TrackedSync, post func(func()) bool) func() {
	a := &autoSyncer{
		codes:    facade.WatchedCodes,
		interval: facade.autoSyncInterval,
		offline:  facade.IsOffline,
		running:  facade.SyncRunning,
		now:      time.Now,
		start: func(codes []string) bool {
			return post(func() {
				// Back on the main thread: look once more, in case a
				// sync started while this one waited its turn, then
				// start and let a goroutine drain the progress the
				// tracker forwards — it blocks on the channel otherwise.
				if sync.Running().Peek() {
					return
				}
				ch, err := sync.Start(codes)
				if err != nil {
					return
				}
				go func() {
					for range ch {
					}
				}()
			})
		},
	}
	stop := make(chan struct{})
	go a.run(autoSyncTick, stop)
	return func() { close(stop) }
}

// WatchedCodes returns the codes the periodic sync keeps fresh: the
// watchlist and the open positions — the rows the user owns, without
// duplicates and in a stable order.
func (f *Facade) WatchedCodes() ([]string, error) {
	seen := make(map[string]bool)
	codes := make([]string, 0)
	add := func(code string) {
		code = strings.TrimSpace(code)
		if code == "" || seen[code] {
			return
		}
		seen[code] = true
		codes = append(codes, code)
	}
	if f.watchlist != nil {
		watched, err := f.watchlist.GetAll()
		if err != nil {
			return nil, fmt.Errorf("读取自选股失败: %w", err)
		}
		for _, stock := range watched {
			add(stock.Code)
		}
	}
	if f.sim != nil {
		positions, err := f.sim.GetAllPositions()
		if err != nil {
			return nil, fmt.Errorf("读取持仓失败: %w", err)
		}
		for _, trade := range positions {
			add(trade.Code)
		}
	}
	return codes, nil
}

// SyncRunning reports whether a sync task runs now. It reads the task
// runner's state, which is locked and may be read from any goroutine —
// unlike the shell's signal, which belongs to the main thread.
func (f *Facade) SyncRunning() bool {
	return f.SyncController().Running()
}

// autoSyncInterval is how often the periodic sync runs, read from the
// configuration file each tick so a change on the 配置 page takes effect
// without a restart.
func (f *Facade) autoSyncInterval() time.Duration {
	if cfg := f.editableConfig(); cfg != nil {
		return cfg.Sync.AutoInterval()
	}
	return time.Duration(config.DefaultAutoSyncMinutes) * time.Minute
}
