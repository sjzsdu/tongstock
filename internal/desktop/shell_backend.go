package desktop

import (
	"context"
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
//
// The state lives in an atomic flag any goroutine may read or write; the
// signal is a mirror the shell subscribes to, written only where a signal
// may be written: on the main thread.
type TrackedSync struct {
	inner   SyncService
	state   atomic.Bool
	running *ui.Signal[bool]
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
	c := currentContext()
	t.setState(true, c)
	progress := make(chan SyncProgress, len(codes)+2)
	go func() {
		defer close(progress)
		for p := range source {
			progress <- p
		}
		// The flag is let go of before the channel closes, and the
		// signal learns of it where signals are written: the main
		// thread, when there is one.
		t.setState(false, c)
	}()
	return progress, nil
}

// Cancel cancels the running sync task, if any.
func (t *TrackedSync) Cancel() { t.inner.Cancel() }

// Running tells whether a sync is running now. It is read as a signal is,
// so that the shell's dot follows the sync as it starts and as it ends:
// it subscribes to the signal the main thread mirrors the state into, and
// reads the state itself, which any goroutine keeps.
func (t *TrackedSync) Running() ui.Reader[bool] { return syncState{t} }

// setState records the sync's state, and mirrors it into the signal when
// a signal may be written: at once on the main thread, by a post from
// elsewhere, never from a bare goroutine.
func (t *TrackedSync) setState(v bool, c *ui.Context) {
	t.state.Store(v)
	if c == nil {
		// Outside a window the truth is all there is; nothing reads
		// the signal from another thread.
		return
	}
	if v {
		// Start runs where the shell asked for the sync: the main
		// thread.
		t.running.Set(true)
		return
	}
	c.Post(func() { t.running.Set(false) })
}

// syncState reads the sync's running state as a reader does: subscribed
// to the signal for what follows it, and answered from the atomic state
// so that no read races the goroutine that ends the sync.
type syncState struct{ t *TrackedSync }

func (s syncState) Get() bool {
	s.t.running.Get() // subscribe what the shell shows to the mirror
	return s.t.state.Load()
}

func (s syncState) Peek() bool { return s.t.state.Load() }

// currentContext returns the window's context, nil outside a window.
func currentContext() (c *ui.Context) {
	defer func() {
		if recover() != nil {
			c = nil
		}
	}()
	return ui.Current()
}
