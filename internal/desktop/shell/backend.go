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
	// DataTime is when the bars of that date were last written to the
	// local store — the clock of the write ("15:04"), "" when the store
	// does not know. Beside the date it says how fresh the data of the
	// day is, which on a trading day is what the date alone cannot.
	DataTime string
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
	// full-market daily bars, today's snapshot — and returns at once. The
	// chrome follows the sync through Syncing; a non-nil error is what
	// stopped it from starting, said under the top bar.
	Refresh() error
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
func (b *nopBackend) Refresh() error                         { return nil }
