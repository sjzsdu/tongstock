package desktop

import (
	"context"
	"encoding/json"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/sjzsdu/tongstock/internal/adapter/marketsnapshotrepo"
	"github.com/sjzsdu/tongstock/internal/app/stockdata"
	"github.com/sjzsdu/tongstock/internal/core"
	"github.com/sjzsdu/tongstock/internal/dblock"
	"github.com/sjzsdu/tongstock/internal/positiondecision"
	"github.com/sjzsdu/tongstock/pkg/config"
	"github.com/sjzsdu/tongstock/pkg/storage"
	"github.com/sjzsdu/tongstock/pkg/tdx"
)

func newCacheOnlyFacade(t *testing.T, seed func(*storage.Storage)) *Facade {
	t.Helper()
	cfg := config.DefaultConfig()
	cfg.Database.Driver = "sqlite3"
	cfg.Database.DSN = filepath.Join(t.TempDir(), "desktop-test.db")
	store, err := storage.New(storage.Config{Driver: cfg.Database.Driver, DSN: cfg.Database.DSN})
	if err != nil {
		t.Fatal(err)
	}
	if seed != nil {
		seed(store)
	}
	_ = store.Close()
	facade, err := NewFacade(cfg, stockdata.CacheOnly)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = facade.Close() })
	return facade
}

func seedOneStock(s *storage.Storage) {
	db := s.DB()
	_, _ = db.Exec(`INSERT INTO kline(code,ktype,date,open,high,low,close,volume,amount) VALUES
		('000001',9,'20261215',11,12,10,11.5,1000,11000),
		('000001',9,'20261216',11.5,13,11,12.3,1200,14000)`)
	quote, _ := json.Marshal(map[string]any{
		"Code": "000001", "Name": "平安银行", "Price": 12.3, "LastClose": 11.5,
		"Open": 11.6, "High": 12.5, "Low": 11.4, "Volume": 1200,
	})
	_, _ = db.Exec(`INSERT INTO quote_snapshot(code,payload,source_updated_at,updated_at) VALUES('000001',?,?,?)`,
		string(quote), 1765800000, 1765800000)
	_, _ = db.Exec(`INSERT INTO finance_snapshot(code,payload,source_updated_at,updated_at) VALUES('000001','{}',?,?)`,
		1765800000, 1765800000)
}

// The desktop and CLI must build byte-identical DataSpecs for the same code,
// otherwise freshness decisions and watermarks split into two records.
func TestDesktopDataSpecMatchesCLI(t *testing.T) {
	spec := stockdata.DayKlineSpec("000001")
	want := stockdata.DataSpec{
		Type: stockdata.DataKline, Market: "SZ", Code: "000001",
		Granularity: "day", KType: tdx.ParseKlineType("day"),
	}
	if spec != want {
		t.Fatalf("DayKlineSpec = %+v, want %+v", spec, want)
	}
	if want.KType != 9 {
		t.Fatalf("day KType = %d, want 9", want.KType)
	}
	if got := stockdata.QuoteSpec("600519").Market; got != "SH" {
		t.Fatalf("quote market for 600519 = %s, want SH", got)
	}
	if got := stockdata.FinanceSpec("830001").Market; got != "BJ" {
		t.Fatalf("finance market for 830001 = %s, want BJ", got)
	}
}

func TestStockDetailReadsSeededCacheWithCLISpec(t *testing.T) {
	facade := newCacheOnlyFacade(t, seedOneStock)
	d, err := facade.StockDetail(context.Background(), "000001")
	if err != nil {
		t.Fatal(err)
	}
	if d.KlineError != "" {
		t.Fatalf("kline read errored: %s", d.KlineError)
	}
	if d.KlineCount != 2 {
		t.Fatalf("KlineCount = %d, want 2", d.KlineCount)
	}
	if d.DataDate != "2026-12-16" {
		t.Fatalf("DataDate = %q, want last kline date 2026-12-16", d.DataDate)
	}
	if !d.FinanceAvailable || d.FinanceError != "" {
		t.Fatalf("finance: available=%t err=%q", d.FinanceAvailable, d.FinanceError)
	}
	if d.Name != "平安银行" || d.Price != 12.3 {
		t.Fatalf("quote: name=%q price=%v", d.Name, d.Price)
	}
}

func TestStockDetailKeepsSubReadErrorsVisible(t *testing.T) {
	// Seed quote only: the kline sub-read must surface cache_miss, not 0/false.
	facade := newCacheOnlyFacade(t, func(s *storage.Storage) {
		quote, _ := json.Marshal(map[string]any{"Code": "000001", "Name": "平安银行", "Price": 12.3})
		_, _ = s.DB().Exec(`INSERT INTO quote_snapshot(code,payload,source_updated_at,updated_at) VALUES('000001',?,?,?)`,
			string(quote), 1765800000, 1765800000)
	})
	d, err := facade.StockDetail(context.Background(), "000001")
	if err != nil {
		t.Fatal(err)
	}
	if d.KlineError == "" {
		t.Fatal("kline cache miss was silently swallowed")
	}
	if d.KlineCount != 0 {
		t.Fatalf("kline fallback must stay empty, got count=%d", d.KlineCount)
	}
}

// All fields of the CLI decision run must survive into the desktop read model.
func TestSellQueueKeepsEveryCLIField(t *testing.T) {
	run := positiondecision.Run{
		ID: "run-1", RunHash: "hash", EngineVersion: positiondecision.EngineVersion,
		SnapshotID: "snap", FeatureSnapshotID: "feat", SnapshotDate: "2026-12-16",
		Decisions: []positiondecision.Decision{{
			Code: "600519", Inferred: true, Cost: 1000, SnapshotID: "snap",
			SelectionRunID: "sel", MethodID: "m", MethodVersionID: "v1",
			Facts:           []positiondecision.Fact{{Kind: "f", Detail: "d"}},
			CounterEvidence: []string{"ce"},
		}},
	}
	q := SellQueue{Run: run}
	runJSON, _ := json.Marshal(run)
	queueJSON, _ := json.Marshal(q)
	var runMap, queueMap map[string]json.RawMessage
	if err := json.Unmarshal(runJSON, &runMap); err != nil {
		t.Fatal(err)
	}
	if err := json.Unmarshal(queueJSON, &queueMap); err != nil {
		t.Fatal(err)
	}
	for key := range runMap {
		if _, ok := queueMap[key]; !ok {
			t.Errorf("SellQueue dropped CLI field %q", key)
		}
	}
	for _, key := range []string{"inferred", "cost", "snapshot_id", "selection_run_id", "method_id", "method_version_id", "facts", "counter_evidence"} {
		if _, ok := queueMap["decisions"]; !ok {
			t.Fatalf("SellQueue dropped decisions")
		}
		var got []map[string]json.RawMessage
		if err := json.Unmarshal(queueMap["decisions"], &got); err != nil {
			t.Fatal(err)
		}
		if len(got) == 0 {
			t.Fatal("no decision serialized")
		}
		if _, ok := got[0][key]; !ok {
			t.Errorf("SellDecision dropped CLI field %q", key)
		}
	}
}

type fakeSyncer struct {
	calls int
}

func (f *fakeSyncer) SyncDailyKlines(codes []string, _ tdx.SyncMode, _ int) tdx.KlineBatchSyncResult {
	f.calls++
	// Slow enough that Cancel lands between two codes, like a real TDX sync.
	time.Sleep(50 * time.Millisecond)
	return tdx.KlineBatchSyncResult{Total: len(codes), Success: len(codes)}
}

func TestSyncControllerCancelAndLockRelease(t *testing.T) {
	path := filepath.Join(t.TempDir(), "sync.lock")
	runner := core.NewTaskRunner(context.Background())
	defer runner.Wait()
	syncer := &fakeSyncer{}
	controller := &SyncController{tasks: runner, syncer: syncer, lockPath: path}

	ch, err := controller.Start([]string{"000001", "600519", "830001"})
	if err != nil {
		t.Fatal(err)
	}
	first := <-ch
	if first.Err != "" || first.Done != 1 {
		t.Fatalf("first progress = %+v", first)
	}
	controller.Cancel()
	var last SyncProgress
	for p := range ch {
		last = p
	}
	if !last.Ended || last.Err != "canceled" {
		t.Fatalf("last progress = %+v, want canceled", last)
	}
	if syncer.calls >= 3 {
		t.Fatalf("syncer called %d times; cancel must stop it before all codes", syncer.calls)
	}

	// The lock must be released when the task ends, so a CLI writer can run.
	ctx, cancel := context.WithTimeout(context.Background(), time.Second)
	defer cancel()
	lock, err := dblock.Acquire(ctx, path, dblock.Exclusive)
	if err != nil {
		t.Fatalf("sync lock not released: %v", err)
	}
	lock.Release()
}

// seedSnapshotUniverse seeds what a snapshot needs: two securities and their
// daily bars at 2026-12-18, so the universe is covered 100%.
func seedSnapshotUniverse(t *testing.T, s *storage.Storage) {
	t.Helper()
	db := s.DB()
	if _, err := db.Exec(`INSERT INTO stockinfo(code,name,exchange,ipo_date_txt) VALUES
		('000001','平安银行','SZ','2020-01-01'),
		('600519','贵州茅台','SH','2020-01-01')`); err != nil {
		t.Fatal(err)
	}
	if _, err := db.Exec(`INSERT INTO kline(code,ktype,date,open,high,low,close,volume,amount) VALUES
		('000001',9,'20261217',11,12,10,11.5,1000,11000),
		('000001',9,'20261218',11.5,13,11,12.3,1200,14000),
		('600519',9,'20261217',100,110,99,105,1000,11000),
		('600519',9,'20261218',105,115,104,110,1200,14000)`); err != nil {
		t.Fatal(err)
	}
}

// TestSyncEnsuresAFrozenSnapshotWithFeatures checks what a finished daily
// sync leaves behind: a frozen, ready snapshot of the latest bar with its
// feature values — without anyone opening 市场快照. A second run reuses it.
func TestSyncEnsuresAFrozenSnapshotWithFeatures(t *testing.T) {
	cfg := config.DefaultConfig()
	cfg.Database.Driver = "sqlite3"
	cfg.Database.DSN = filepath.Join(t.TempDir(), "sync-snapshot.db")
	store, err := storage.New(storage.Config{Driver: cfg.Database.Driver, DSN: cfg.Database.DSN})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = store.Close() })
	seedSnapshotUniverse(t, store)

	controller := &SyncController{store: store}
	summary, err := controller.ensureSnapshot()
	if err != nil {
		t.Fatalf("ensureSnapshot: %v (%s)", err, summary)
	}

	repo, err := marketsnapshotrepo.New(store)
	if err != nil {
		t.Fatal(err)
	}
	items, err := repo.ListMarketSnapshots("2026-12-18", "2026-12-18", "")
	if err != nil {
		t.Fatal(err)
	}
	if len(items) != 1 {
		t.Fatalf("the sync left %d snapshots for 2026-12-18, want one", len(items))
	}
	if !items[0].IsReady() {
		t.Fatalf("the snapshot is not frozen+ready: %+v", items[0])
	}
	features, err := repo.ListFeatureSnapshots(items[0].ID)
	if err != nil {
		t.Fatal(err)
	}
	if len(features) != 1 {
		t.Fatalf("the sync left %d feature snapshots, want one", len(features))
	}

	// A second sync of the same day must reuse the frozen snapshot instead of
	// rebuilding it, and must not duplicate the features.
	again, err := controller.ensureSnapshot()
	if err != nil {
		t.Fatalf("second ensureSnapshot: %v", err)
	}
	if !strings.Contains(again, "已是最新") {
		t.Fatalf("the second run reads %q, want it to reuse the prepared data", again)
	}
	items, _ = repo.ListMarketSnapshots("2026-12-18", "2026-12-18", "")
	features, _ = repo.ListFeatureSnapshots(items[0].ID)
	if len(items) != 1 || len(features) != 1 {
		t.Fatalf("the second run duplicated data: %d snapshots, %d feature snapshots", len(items), len(features))
	}
}

// TestARunPreparesItsOwnSnapshot checks the precondition of 运行选股: the
// newest bar's snapshot is built, frozen and materialised on demand, and a
// second run reuses it instead of rebuilding.
func TestARunPreparesItsOwnSnapshot(t *testing.T) {
	facade := newCacheOnlyFacade(t, func(s *storage.Storage) { seedSnapshotUniverse(t, s) })

	first, err := facade.prepareRunSnapshot(context.Background())
	if err != nil {
		t.Fatalf("prepareRunSnapshot: %v", err)
	}
	if first == "" {
		t.Fatal("the run got no snapshot to work on")
	}
	repo, err := marketsnapshotrepo.New(facade.engine.Storage)
	if err != nil {
		t.Fatal(err)
	}
	ms, err := repo.LoadMarketSnapshot(first, false)
	if err != nil {
		t.Fatal(err)
	}
	if !ms.IsReady() || ms.SnapshotDate != "2026-12-18" {
		t.Fatalf("the run prepared %+v, want a frozen ready snapshot of 2026-12-18", ms)
	}
	if features, err := repo.ListFeatureSnapshots(first); err != nil || len(features) != 1 {
		t.Fatalf("the run left %d feature snapshots (err=%v), want one", len(features), err)
	}

	second, err := facade.prepareRunSnapshot(context.Background())
	if err != nil {
		t.Fatalf("second prepareRunSnapshot: %v", err)
	}
	if second != first {
		t.Fatalf("the second run prepared %q, want the reused %q", second, first)
	}
}

// TestARunSaysWhenTheDaysBarsAreIncomplete keeps the failure in data terms:
// one of two bars missing must read as an incomplete day, not as a snapshot.
func TestARunSaysWhenTheDaysBarsAreIncomplete(t *testing.T) {
	facade := newCacheOnlyFacade(t, func(s *storage.Storage) {
		seedSnapshotUniverse(t, s)
		if _, err := s.DB().Exec(`DELETE FROM kline WHERE code='600519' AND date='20261218'`); err != nil {
			t.Fatal(err)
		}
	})

	_, err := facade.prepareRunSnapshot(context.Background())
	if err == nil {
		t.Fatal("the run accepted a day with half its bars")
	}
	if !strings.Contains(err.Error(), "1/2") || !strings.Contains(err.Error(), "日线") {
		t.Fatalf("the error reads %q, want it to name the missing bars", err)
	}
	if strings.Contains(err.Error(), "快照") {
		t.Fatalf("the error exposes the snapshot concept: %q", err)
	}
}
