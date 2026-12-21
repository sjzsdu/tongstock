package desktop

import (
	"testing"
	"time"

	"github.com/sjzsdu/tongstock/internal/dashboard"
	"github.com/sjzsdu/tongstock/internal/desktop/shell"
	"github.com/sjzsdu/tongstock/pkg/storage"
	"github.com/sjzsdu/tongstock/pkg/tdx"
)

// TestLatestDataTimeIsWhenTheBarsOfTheDateWereWritten checks the time the
// top bar puts beside the data date: the write of that date's bars in the
// local store, and nothing at all when the store does not carry the date.
func TestLatestDataTimeIsWhenTheBarsOfTheDateWereWritten(t *testing.T) {
	day := int(tdx.ParseKlineType("day"))
	newest := time.Date(2026, 12, 18, 15, 4, 0, 0, time.Local).Unix()
	older := time.Date(2026, 12, 17, 9, 31, 0, 0, time.Local).Unix()
	facade := newCacheOnlyFacade(t, func(s *storage.Storage) {
		for _, row := range []struct {
			code string
			last string
			at   int64
		}{
			{"000001", "2026-12-18", newest},
			{"600519", "2026-12-17", older},
		} {
			if _, err := s.DB().Exec(
				`INSERT INTO kline_sync_state (code, ktype, first_date, last_date, row_count, last_sync_at, status, error)
				 VALUES (?, ?, '2026-01-02', ?, 240, ?, 'ok', '')`,
				row.code, day, row.last, row.at,
			); err != nil {
				t.Fatal(err)
			}
		}
	})

	if got := facade.LatestDataTime("2026-12-18"); got != "15:04" {
		t.Fatalf("LatestDataTime of the newest date = %q, want 15:04", got)
	}
	// The clock of the date belongs to the rows that carry it: the code
	// still on the 17th does not date the 18th.
	if got := facade.LatestDataTime("2026-12-17"); got != "09:31" {
		t.Fatalf("LatestDataTime of the older date = %q, want 09:31", got)
	}
	if got := facade.LatestDataTime("2026-12-16"); got != "" {
		t.Fatalf("LatestDataTime of a date no bar carries = %q, want empty", got)
	}
	if got := facade.LatestDataTime(""); got != "" {
		t.Fatalf("LatestDataTime of no date = %q, want empty", got)
	}
}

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
