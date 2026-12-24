package desktop

import (
	"testing"

	"github.com/sjzsdu/tongstock/internal/dashboard"
	"github.com/sjzsdu/tongstock/internal/desktop/shell"
)

func TestShellFreshnessFollowsTheData(t *testing.T) {
	cases := []struct {
		name  string
		today *dashboard.Today
		want  string
	}{
		{"no data", &dashboard.Today{}, shell.FreshnessBlocked},
		{"stale data", &dashboard.Today{
			Data: dashboard.DataStatus{LatestKlineDate: "2026-12-16"},
		}, shell.FreshnessAttention},
		{"fresh data", &dashboard.Today{
			Data: dashboard.DataStatus{LatestKlineDate: "2026-12-18", Fresh: true},
		}, shell.FreshnessOK},
	}
	for _, c := range cases {
		if got := shellFreshness(c.today); got != c.want {
			t.Errorf("%s: shellFreshness = %q, want %q", c.name, got, c.want)
		}
	}
}

func TestTrackedSyncFollowsTheSync(t *testing.T) {
	// The sync holds on until it is cancelled, so that the flag is read
	// while it runs.
	tracked := NewTrackedSync(&fakeSync{hold: true})
	if tracked.Running().Get() {
		t.Fatal("the sync runs before it started")
	}

	progress, err := tracked.Start([]string{"000001"})
	if err != nil {
		t.Fatal(err)
	}
	if !tracked.Running().Get() {
		t.Fatal("the sync is not marked as running")
	}

	// The channel closes when the sync ends, after the flag is let go of.
	tracked.Cancel()
	for range progress {
	}
	if tracked.Running().Get() {
		t.Fatal("the sync still runs after it ended")
	}
}

func TestTrackedSyncKeepsTheProgressOfTheSync(t *testing.T) {
	inner := &fakeSync{}
	tracked := NewTrackedSync(inner)

	progress, err := tracked.Start([]string{"000001", "600519"})
	if err != nil {
		t.Fatal(err)
	}
	var got []SyncProgress
	for p := range progress {
		got = append(got, p)
	}
	if len(got) != 2 {
		t.Fatalf("the sync reported %d updates, want 2: %+v", len(got), got)
	}
	if got[1].Done != 2 || got[1].Total != 2 {
		t.Fatalf("the last update is %+v, want 2/2", got[1])
	}
}

func TestTrackedSyncPassesTheErrorOfTheSync(t *testing.T) {
	tracked := NewTrackedSync(&fakeSync{})
	if _, err := tracked.Start(nil); err == nil {
		t.Fatal("starting a sync without a code reported no error")
	}
	if tracked.Running().Get() {
		t.Fatal("the sync runs after it failed to start")
	}
}
