package shell

import (
	"context"

	"github.com/egoist/mygo/ui"
)

// Freshness is the state of the data behind the pages, as the top bar's
// badge shows it. The three values are the ones of ADR-0001.
const (
	FreshnessOK        = "ok"
	FreshnessAttention = "attention"
	FreshnessBlocked   = "blocked"
)

// Status is what the shell's chrome shows about the data: the date of the
// latest market data, how fresh it is, and how many positions need an
// urgent action.
type Status struct {
	// DataDate is the date of the latest K-line the kernel has, "" when it
	// has none.
	DataDate string
	// Intraday says that date's bar is today's, still being formed: the top
	// bar marks it as 盘中 rather than passing an intraday print off as a
	// close.
	Intraday bool
	// Freshness is one of FreshnessOK, FreshnessAttention or
	// FreshnessBlocked.
	Freshness string
	// UrgentActions is how many positions the last decision run asks to
	// act on at once.
	UrgentActions int
	// RefreshedAt is when the data was last refreshed, as the top bar
	// shows it: the clock when it is today ("15:04"), the date and the
	// clock otherwise, "" when nothing has refreshed yet.
	RefreshedAt string
}

// Progress is one step of the refresh the top bar follows: how much of the
// work is done, what the sync is doing, and whether it has ended.
type Progress struct {
	Done    int
	Total   int
	Message string
	Error   string
	Ended   bool
}

// Active reports whether the step belongs to a refresh the bar should show:
// a refresh that is still running, or one whose first word has arrived.
func (p Progress) Active() bool { return p.Message != "" || p.Total > 0 }

// Backend is the shell's window onto the desktop kernel: the few facts the
// chrome shows, and nothing else. The shell never reads storage or computes
// anything of its own.
type Backend interface {
	// IsOffline reports whether the app runs on cached data only, as it
	// does when the kernel could not reach the network at startup.
	IsOffline() bool
	// Status returns the data state the chrome shows.
	Status(ctx context.Context) (Status, error)
	// Syncing tells whether a sync task is running now. It is read as a
	// signal is, so the dot beside 今日决策 follows the sync as it starts
	// and as it ends.
	Syncing() ui.Reader[bool]
	// Refresh starts the full refresh of the data — securities master,
	// full-market daily bars, today's snapshot — and returns the progress it
	// reports, closed when the sync ends. A non-nil error is what stopped it
	// from starting, said under the top bar.
	Refresh() (<-chan Progress, error)
}

// nopBackend is the backend of a shell with nothing to show: it keeps the
// shell usable without a kernel, as the design mockups do.
type nopBackend struct {
	syncing *ui.Signal[bool]
}

func newNopBackend() *nopBackend {
	return &nopBackend{syncing: ui.NewSignal(false)}
}

func (b *nopBackend) IsOffline() bool                        { return false }
func (b *nopBackend) Status(context.Context) (Status, error) { return Status{}, nil }
func (b *nopBackend) Syncing() ui.Reader[bool]               { return b.syncing }
func (b *nopBackend) Refresh() (<-chan Progress, error) {
	ch := make(chan Progress)
	close(ch)
	return ch, nil
}
