package qualityscope

import (
	"context"
	"fmt"
	"path/filepath"
	"testing"
	"time"

	"github.com/sjzsdu/tongstock/pkg/storage"
)

// testStore builds a database with the real schema.
func testStore(t *testing.T) *storage.Storage {
	t.Helper()
	store, err := storage.New(storage.Config{
		Driver: "sqlite3",
		DSN:    filepath.Join(t.TempDir(), "qualityscope.db"),
	})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = store.Close() })
	return store
}

// seedMarket writes a small market: ten stocks over ten days, one of them
// missing its last days the way a broken sync leaves it. It returns the
// latest day of the market.
func seedMarket(t *testing.T, store *storage.Storage, missingDays int) string {
	t.Helper()
	db := store.DB()
	start := time.Now().AddDate(0, 0, -10)
	latest := ""
	for i := 0; i < 10; i++ {
		date := start.AddDate(0, 0, i).Format(dateLayout)
		for s := 0; s < 10; s++ {
			code := fmt.Sprintf("%06d", 600000+s)
			if _, err := db.Exec(`INSERT OR IGNORE INTO stockinfo(code,name) VALUES(?,?)`, code, "测试"+code); err != nil {
				t.Fatal(err)
			}
			if s == 0 && i >= 10-missingDays {
				continue
			}
			if _, err := db.Exec(
				`INSERT INTO kline(code,ktype,date,open,high,low,close,volume,amount) VALUES(?,9,?,10,11,9,10.5,1000,10500)`,
				code, date); err != nil {
				t.Fatal(err)
			}
			latest = date
		}
	}
	for s := 0; s < 10; s++ {
		code := fmt.Sprintf("%06d", 600000+s)
		last := latest
		if s == 0 {
			last = start.AddDate(0, 0, 10-missingDays-1).Format(dateLayout)
		}
		if _, err := db.Exec(
			`INSERT OR REPLACE INTO kline_sync_state(code,ktype,first_date,last_date,row_count,last_sync_at,status) VALUES(?,9,?,?,?,0,'ok')`,
			code, start.Format(dateLayout), last, 10); err != nil {
			t.Fatal(err)
		}
	}
	return latest
}

// The collection must read the real bars, not an empty input: the gates can
// only answer when the database holds something.
func TestCollectReadsTheRealBars(t *testing.T) {
	store := testStore(t)
	latest := seedMarket(t, store, 6)

	scope, err := Collect(context.Background(), store.DB(), Options{MaxCodes: 200, LookbackDays: 60})
	if err != nil {
		t.Fatal(err)
	}
	if scope.Empty() {
		t.Fatal("the scope is empty although the database holds bars")
	}
	if scope.LatestDate != latest {
		t.Errorf("latest date = %q, want %q", scope.LatestDate, latest)
	}
	if scope.TotalCodes != 9 {
		t.Errorf("total codes = %d, want 9", scope.TotalCodes)
	}
	if scope.CalendarDays != 10 {
		t.Errorf("calendar days = %d, want 10", scope.CalendarDays)
	}
	if got := len(scope.KlineData["600001"]); got != 10 {
		t.Errorf("bars of 600001 = %d, want 10", got)
	}
	if got := len(scope.KlineData["600000"]); got != 4 {
		t.Errorf("bars of the stale stock = %d, want 4", got)
	}
	// The stale stock is expected to have a bar on every trading day of the
	// window, and it is checked even though it has no bar on the latest day.
	if got := len(scope.ExpectedDays["600000"]); got != 10 {
		t.Errorf("expected days of the stale stock = %d, want 10", got)
	}
	found := false
	for _, code := range scope.Codes {
		if code == "600000" {
			found = true
		}
	}
	if !found {
		t.Errorf("the stale stock was left out of the sample: %v", scope.Codes)
	}
}

// A suspended day is not a missing day.
func TestCollectExcludesSuspendedDays(t *testing.T) {
	store := testStore(t)
	seedMarket(t, store, 0)
	db := store.DB()
	day := time.Now().AddDate(0, 0, -9).Format("2006-01-02")
	if _, err := db.Exec(
		`INSERT INTO security_status_history(code,effective_from,effective_to,status,reason,source,created_at) VALUES(?,?,?,'suspended','测试','test',0)`,
		"600001", day, day); err != nil {
		t.Fatal(err)
	}

	scope, err := Collect(context.Background(), store.DB(), Options{MaxCodes: 200, LookbackDays: 60})
	if err != nil {
		t.Fatal(err)
	}
	if got := len(scope.ExpectedDays["600001"]); got != 9 {
		t.Errorf("expected days of the suspended stock = %d, want 9", got)
	}
}

// The gates must run on the real data and name the stock that is behind.
func TestVerifyRunsTheGatesOnRealData(t *testing.T) {
	store := testStore(t)
	seedMarket(t, store, 6)

	result, err := Verify(context.Background(), store.DB(), Options{MaxCodes: 200, LookbackDays: 60})
	if err != nil {
		t.Fatal(err)
	}
	if result.Report == nil {
		t.Fatal("the report is nil although the database holds bars")
	}
	if len(result.Report.Gates) != 2 {
		t.Fatalf("gates = %d, want 2", len(result.Report.Gates))
	}
	var dataGate, goldenGate string
	for _, gate := range result.Report.Gates {
		switch gate.Name {
		case "数据质量门":
			dataGate = string(gate.Status)
		case "回测黄金集门":
			goldenGate = string(gate.Status)
		}
	}
	if goldenGate != "pass" {
		t.Errorf("the backtest golden gate = %q, want pass", goldenGate)
	}
	if dataGate != "block" {
		t.Errorf("the data quality gate = %q, want block for a stock with a six day gap", dataGate)
	}
	if result.Breakdown.MissingDays["600000"] != 6 {
		t.Errorf("missing days of 600000 = %d, want 6", result.Breakdown.MissingDays["600000"])
	}
	if len(result.Breakdown.Critical) == 0 {
		t.Error("the breakdown names no problem at all")
	}
	if !result.Breakdown.PipelineClean {
		t.Error("the pipeline is reported as broken although only one stock is behind")
	}
}

// An empty database has nothing to verify: the caller has to say so instead
// of reporting a gate that never ran.
func TestVerifyOnAnEmptyDatabase(t *testing.T) {
	store := testStore(t)
	result, err := Verify(context.Background(), store.DB(), Options{MaxCodes: 200, LookbackDays: 60})
	if err != nil {
		t.Fatal(err)
	}
	if !result.Scope.Empty() {
		t.Error("the scope is not empty although the database holds no bars")
	}
	if result.Report != nil {
		t.Error("a report was built although the database holds no bars")
	}
}
