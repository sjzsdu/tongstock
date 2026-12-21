package desktop

import (
	"errors"
	"sync"
	"testing"
	"time"

	"github.com/sjzsdu/tongstock/pkg/storage"
)

// autoSyncProbe holds what one autoSyncer reads, so a test can flip the
// gates one at a time and record what the syncer asked to start. The
// records are locked because the loop test starts the syncer on its own
// goroutine while the test reads them.
type autoSyncProbe struct {
	mu       sync.Mutex
	offline  bool
	running  bool
	interval time.Duration
	now      time.Time
	codes    []string
	codesErr error
	refuse   bool
	started  [][]string
}

func newAutoSyncProbe(at time.Time) *autoSyncProbe {
	return &autoSyncProbe{
		interval: 5 * time.Minute,
		now:      at,
		codes:    []string{"000001"},
	}
}

// starts is how many syncs were asked for, and what they were for.
func (p *autoSyncProbe) starts() [][]string {
	p.mu.Lock()
	defer p.mu.Unlock()
	return append([][]string(nil), p.started...)
}

func (p *autoSyncProbe) syncer() *autoSyncer {
	return &autoSyncer{
		codes:    func() ([]string, error) { return p.codes, p.codesErr },
		interval: func() time.Duration { return p.interval },
		offline:  func() bool { return p.offline },
		running:  func() bool { return p.running },
		now:      func() time.Time { return p.now },
		start: func(codes []string) bool {
			p.mu.Lock()
			defer p.mu.Unlock()
			if p.refuse {
				return false
			}
			p.started = append(p.started, codes)
			return true
		},
	}
}

// chinaTime is the clock the trading window is defined on. The tests build
// their moments in it instead of time.Local so they read the same on a
// machine anywhere — a CI runner on UTC included.
var chinaTime = time.FixedZone("CST", 8*3600)

// inWindow is a moment the periodic sync is allowed to run in: a weekday
// inside 09:15–15:15, China time.
func inWindow() time.Time {
	return time.Date(2026, 12, 18, 10, 0, 0, 0, chinaTime)
}

// TestTheAutoSyncerOnlyRunsInTheTradingWindow checks the clock gate: the
// watched codes are synced on a weekday inside the window, and at no other
// time — not before the open call auction, not after the close, not on a
// weekend.
func TestTheAutoSyncerOnlyRunsInTheTradingWindow(t *testing.T) {
	cases := []struct {
		name string
		at   time.Time
		want bool
	}{
		{"盘中", time.Date(2026, 12, 18, 10, 0, 0, 0, chinaTime), true},
		{"午休", time.Date(2026, 12, 18, 12, 30, 0, 0, chinaTime), true},
		{"窗口前", time.Date(2026, 12, 18, 9, 0, 0, 0, chinaTime), false},
		{"窗口后", time.Date(2026, 12, 18, 16, 0, 0, 0, chinaTime), false},
		{"深夜", time.Date(2026, 12, 18, 3, 0, 0, 0, chinaTime), false},
		{"周六", time.Date(2026, 12, 19, 10, 0, 0, 0, chinaTime), false},
		{"周日", time.Date(2026, 12, 20, 10, 0, 0, 0, chinaTime), false},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			p := newAutoSyncProbe(tc.at)
			if got := p.syncer().tick(); got != tc.want {
				t.Fatalf("tick() at %v = %v, want %v (started %v)", tc.at, got, tc.want, p.starts())
			}
		})
	}
}

// TestTheAutoSyncerIsHeldByItsOtherGates checks every gate but the clock:
// an offline app, a sync already running, an interval turned off, no
// watched codes and a window that will not take the sync all keep it from
// starting one.
func TestTheAutoSyncerIsHeldByItsOtherGates(t *testing.T) {
	cases := []struct {
		name string
		hold func(*autoSyncProbe)
		want bool
	}{
		{"离线", func(p *autoSyncProbe) { p.offline = true }, false},
		{"已有同步在跑", func(p *autoSyncProbe) { p.running = true }, false},
		{"自动同步已关闭", func(p *autoSyncProbe) { p.interval = 0 }, false},
		{"读取关注代码失败", func(p *autoSyncProbe) { p.codesErr = errors.New("db is gone") }, false},
		{"没有关注代码", func(p *autoSyncProbe) { p.codes = nil }, false},
		{"窗口不接受", func(p *autoSyncProbe) { p.refuse = true }, false},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			p := newAutoSyncProbe(inWindow())
			tc.hold(p)
			if got := p.syncer().tick(); got != tc.want {
				t.Fatalf("tick() = %v, want %v", got, tc.want)
			}
			if started := p.starts(); len(started) != 0 {
				t.Fatalf("tick() started %v, want none", started)
			}
		})
	}
}

// TestTheAutoSyncerStartsOncePerInterval checks the rhythm: the first tick
// in the window starts one, the ticks inside the interval hold off, and
// the tick after the interval passes starts the next.
func TestTheAutoSyncerStartsOncePerInterval(t *testing.T) {
	p := newAutoSyncProbe(inWindow())
	a := p.syncer()

	if !a.tick() {
		t.Fatal("the first tick in the window did not start a sync")
	}
	started := p.starts()
	if len(started) != 1 || started[0][0] != "000001" {
		t.Fatalf("started = %v, want one sync of the watched codes", started)
	}

	p.now = p.now.Add(4 * time.Minute)
	if a.tick() {
		t.Fatal("a tick inside the interval started a second sync")
	}
	p.now = p.now.Add(59 * time.Second)
	if a.tick() {
		t.Fatal("a tick one second short of the interval started a second sync")
	}

	p.now = p.now.Add(time.Second)
	if !a.tick() {
		t.Fatal("a tick after the interval did not start the next sync")
	}
	if got := len(p.starts()); got != 2 {
		t.Fatalf("started %d syncs, want 2", got)
	}
}

// TestTheAutoSyncerTriesAgainWhenTheWindowWasNotThere checks that a sync
// the main thread refused is not counted as done: the next tick asks again
// instead of waiting a whole interval for nothing.
func TestTheAutoSyncerTriesAgainWhenTheWindowWasNotThere(t *testing.T) {
	p := newAutoSyncProbe(inWindow())
	p.refuse = true
	a := p.syncer()

	if a.tick() {
		t.Fatal("tick() reported a sync that the window refused")
	}
	p.refuse = false
	if !a.tick() {
		t.Fatal("the next tick did not try again after the window refused")
	}
	if got := len(p.starts()); got != 1 {
		t.Fatalf("started %d syncs, want 1", got)
	}
}

// TestTheAutoSyncerTicksUntilStopped checks the loop itself: it keeps
// looking at the clock and stops when its caller says so.
func TestTheAutoSyncerTicksUntilStopped(t *testing.T) {
	p := newAutoSyncProbe(inWindow())
	a := p.syncer()

	stop := make(chan struct{})
	done := make(chan struct{})
	go func() {
		a.run(5*time.Millisecond, stop)
		close(done)
	}()

	deadline := time.Now().Add(2 * time.Second)
	for len(p.starts()) == 0 && time.Now().Before(deadline) {
		time.Sleep(time.Millisecond)
	}
	close(stop)
	select {
	case <-done:
	case <-time.After(2 * time.Second):
		t.Fatal("the periodic sync did not stop")
	}
	if len(p.starts()) == 0 {
		t.Fatal("the periodic sync never started one")
	}
}

// TestWatchedCodesCollectsTheWatchlistAndTheOpenPositions checks what the
// periodic sync keeps fresh: the watchlist and the positions still held,
// without duplicates, and not the positions that were sold out of.
func TestWatchedCodesCollectsTheWatchlistAndTheOpenPositions(t *testing.T) {
	facade := newCacheOnlyFacade(t, func(s *storage.Storage) {
		db := s.DB()
		for _, row := range [][]any{
			{"000001", "平安银行"},
			{"601318", "中国平安"},
		} {
			if _, err := db.Exec(
				`INSERT INTO watchlist (code, name, "group", note, added_at, updated_at) VALUES (?, ?, 'default', '', 1, 1)`,
				row[0], row[1],
			); err != nil {
				t.Fatal(err)
			}
		}
		trade := func(code, action string, qty int) {
			if _, err := db.Exec(
				`INSERT INTO trades (code, name, action, price, quantity, signal, ktype, reason, created_at)
				 VALUES (?, 'x', ?, 10, ?, '', 'day', '', 1)`,
				code, action, qty,
			); err != nil {
				t.Fatal(err)
			}
		}
		trade("000001", "buy", 100) // 已在自选里：只算一次
		trade("600519", "buy", 100)
		trade("600519", "sell", 100) // 已清仓：不在关注范围内
	})

	codes, err := facade.WatchedCodes()
	if err != nil {
		t.Fatalf("WatchedCodes: %v", err)
	}
	got := make(map[string]bool, len(codes))
	for _, code := range codes {
		if got[code] {
			t.Fatalf("WatchedCodes repeats %q: %v", code, codes)
		}
		got[code] = true
	}
	for _, want := range []string{"000001", "601318"} {
		if !got[want] {
			t.Errorf("WatchedCodes = %v, want %q", codes, want)
		}
	}
	if got["600519"] {
		t.Errorf("WatchedCodes = %v, want the sold-out 600519 out", codes)
	}
}

// TestTheLastRefreshIsKeptAcrossRestarts checks that the time the top bar
// shows as 上次刷新时间 is written to the app's own cache table and read
// back, so a restart still knows when the data was last refreshed.
func TestTheLastRefreshIsKeptAcrossRestarts(t *testing.T) {
	facade := newCacheOnlyFacade(t, nil)
	if got := facade.LastRefresh(); got != "" {
		t.Fatalf("LastRefresh() = %q, want empty before anything refreshed", got)
	}
	facade.SetLastRefresh("2026-12-18 15:04")
	if got := facade.LastRefresh(); got != "2026-12-18 15:04" {
		t.Fatalf("LastRefresh() = %q, want what was written", got)
	}
	// The newest record is the one the bar shows.
	facade.SetLastRefresh("2026-12-19 09:31")
	if got := facade.LastRefresh(); got != "2026-12-19 09:31" {
		t.Fatalf("LastRefresh() = %q, want the newest record", got)
	}
}

// TestRefreshLabelIsTheTimeTheBarShows checks how a stored refresh time is
// written into the top bar: the clock when it is today, the date and the
// clock otherwise, and nothing at all when there is nothing to read.
func TestRefreshLabelIsTheTimeTheBarShows(t *testing.T) {
	if got := refreshLabel(""); got != "" {
		t.Fatalf("refreshLabel(%q) = %q, want empty", "", got)
	}
	if got := refreshLabel("not a time"); got != "" {
		t.Fatalf("refreshLabel(%q) = %q, want empty", "not a time", got)
	}
	today := time.Now().Format(refreshLayout)
	if got := refreshLabel(today); got != time.Now().Format("15:04") {
		t.Fatalf("refreshLabel(%q) = %q, want today's clock", today, got)
	}
	if got := refreshLabel("2000-01-02 15:04"); got != "01-02 15:04" {
		t.Fatalf("refreshLabel of another day = %q, want the date and the clock", got)
	}
}
