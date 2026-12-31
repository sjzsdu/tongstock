package selection_test

import (
	"context"
	"fmt"
	"path/filepath"
	"testing"
	"time"

	"github.com/sjzsdu/tongstock/internal/adapter/marketsnapshotrepo"
	"github.com/sjzsdu/tongstock/internal/adapter/methodregistryrepo"
	"github.com/sjzsdu/tongstock/internal/adapter/selectionrepo"
	"github.com/sjzsdu/tongstock/internal/marketsnapshot"
	"github.com/sjzsdu/tongstock/internal/methodregistry"
	"github.com/sjzsdu/tongstock/internal/methods"
	"github.com/sjzsdu/tongstock/internal/selection"
	"github.com/sjzsdu/tongstock/pkg/storage"
)

// fakePools 是股票池解析器的替身：按池 ID 给出成分股。
type fakePools struct{ pools map[string][]string }

func (f fakePools) Resolve(_ context.Context, poolID, _ string, _ bool) ([]string, error) {
	codes, ok := f.pools[poolID]
	if !ok {
		return nil, fmt.Errorf("未知股票池 %s", poolID)
	}
	return codes, nil
}

// 方法声明了股票池，就只在那个池里选：池外的股票不参与这个方法。
func TestSelectionOnlyScansTheMethodOwnPool(t *testing.T) {
	ctx := context.Background()
	store, err := storage.New(storage.Config{Driver: "sqlite3", DSN: filepath.Join(t.TempDir(), "pool.db")})
	if err != nil {
		t.Fatal(err)
	}
	defer store.Close()
	if err := store.Migrate(); err != nil {
		t.Fatal(err)
	}
	snapshots, _ := marketsnapshotrepo.New(store)
	methodsRepo, _ := methodregistryrepo.New(store)
	runs, _ := selectionrepo.New(store)

	members := []marketsnapshot.UniverseMember{
		{Code: "000001", Board: "main", Selected: true, Status: "normal"},
		{Code: "300001", Board: "gem", Selected: true, Status: "normal"},
	}
	market := &marketsnapshot.MarketSnapshot{ID: "pool-snapshot", SnapshotDate: "2024-01-02", Universe: marketsnapshot.UniverseDefinition{Name: "universe_usable"}, Market: "CN-A", PriceAdjustment: "forward", ExpectedKlineCodes: 2, ReadyKlineCodes: 2, CoveragePct: 1, Status: marketsnapshot.StatusReady, Frozen: false, UniverseMembers: members, Codes: []marketsnapshot.CodeStatus{{Code: "000001", UniverseMember: true, KlineLastDate: "2024-01-02", KlineRowCount: 260}, {Code: "300001", UniverseMember: true, KlineLastDate: "2024-01-02", KlineRowCount: 260}}}
	market.UniverseHash = marketsnapshot.ComputeUniverseHash(members)
	market.ContentHash, _ = marketsnapshot.ComputeContentHash(market)
	if err := snapshots.SaveMarketSnapshot(market); err != nil {
		t.Fatal(err)
	}
	if err := snapshots.FreezeMarketSnapshot(market.ID); err != nil {
		t.Fatal(err)
	}
	feature := &marketsnapshot.FeatureSnapshot{ID: "pool-features", MarketSnapshotID: market.ID, SnapshotDate: market.SnapshotDate, FeatureIDs: []string{"close", "ma20", "amount"}, FeatureTotal: 3, RowsWritten: 2, LeakChecked: true, PriceAdjustment: "forward", Status: marketsnapshot.StatusReady, AsOfNs: time.Date(2024, 1, 2, 15, 0, 0, 0, time.Local).UnixNano(), Values: map[string]map[string]float64{
		"000001": {"close": 10.5, "ma20": 10, "amount": 100000000},
		"300001": {"close": 12.5, "ma20": 10, "amount": 120000000},
	}}
	feature.ContentHash, _ = marketsnapshot.ComputeFeatureContentHash(feature)
	if err := snapshots.SaveFeatureSnapshot(feature); err != nil {
		t.Fatal(err)
	}
	pct, stop, take := .08, -.05, .1
	compiled, _, err := methods.Compile(&methods.Candidate{Name: "收盘站上20日均线", Universe: "universe_gem", Entry: map[string]any{"type": "compare", "left": map[string]any{"type": "indicator", "indicator": "close"}, "right": map[string]any{"type": "indicator", "indicator": "ma20"}, "op": "gt"}, HoldingMaxDays: 10, StopLossPct: &stop, TakeProfitPct: &take, PositionMode: "pct_equity", PositionPct: &pct})
	if err != nil {
		t.Fatal(err)
	}
	now := time.Now().UTC()
	method := &methodregistry.Method{ID: "method-pool", FamilyID: "family-pool", VariantID: "v1", Name: compiled.Name, Status: methodregistry.StatusVerified, Market: "A", Universe: "universe_gem", HoldingMaxDays: 10, CurrentVersion: 1, Versions: []methodregistry.MethodVersion{{ID: "method-pool-v1", Version: 1, MethodHash: compiled.ContentHash, Method: compiled, Evidence: &methodregistry.EvidenceSummary{ResultHash: "evidence-pool", SnapshotID: "validation-pool", Confidence: "strong", Passable: true, OOSTrades: 120, OOSWinRate: testWinRate(), OOSMaxDrawdown: -.1}, CreatedAt: now}}, CreatedAt: now, UpdatedAt: now}
	if err := methodsRepo.Save(ctx, method, methodregistry.AuditEvent{ID: "audit-pool", MethodID: method.ID, From: methodregistry.StatusCandidate, To: methodregistry.StatusVerified, Action: "policy", Automatic: true, CreatedAt: now}); err != nil {
		t.Fatal(err)
	}
	engine, err := selection.NewEngine(snapshots, methodsRepo, runs)
	if err != nil {
		t.Fatal(err)
	}
	engine.SetPools(fakePools{pools: map[string][]string{"universe_gem": {"300001"}}})
	run, err := engine.Run(ctx, selection.Request{MarketSnapshotID: market.ID, FeatureSnapshotID: feature.ID})
	if err != nil {
		t.Fatal(err)
	}
	if len(run.Candidates) != 1 || run.Candidates[0].Code != "300001" {
		t.Fatalf("only the pool's stock may be a candidate, got %+v", run.Candidates)
	}
	var poolExclusion bool
	for _, ex := range run.Exclusions {
		if ex.ReasonCode == "method_universe_pool" && ex.MethodID == method.ID {
			poolExclusion = true
		}
	}
	if !poolExclusion {
		t.Fatalf("the run must record why the other stock was left out: %+v", run.Exclusions)
	}
}

// 池不在目录里（老的、只带标签的方法）：不限制，整个快照宇宙都参与。
func TestSelectionKeepsScanningForMethodsWithAnUnknownPool(t *testing.T) {
	ctx := context.Background()
	store, err := storage.New(storage.Config{Driver: "sqlite3", DSN: filepath.Join(t.TempDir(), "pool2.db")})
	if err != nil {
		t.Fatal(err)
	}
	defer store.Close()
	if err := store.Migrate(); err != nil {
		t.Fatal(err)
	}
	snapshots, _ := marketsnapshotrepo.New(store)
	methodsRepo, _ := methodregistryrepo.New(store)
	runs, _ := selectionrepo.New(store)
	members := []marketsnapshot.UniverseMember{{Code: "000001", Board: "main", Selected: true, Status: "normal"}}
	market := &marketsnapshot.MarketSnapshot{ID: "legacy-snapshot", SnapshotDate: "2024-01-02", Universe: marketsnapshot.UniverseDefinition{Name: "universe_usable"}, Market: "CN-A", PriceAdjustment: "forward", ExpectedKlineCodes: 1, ReadyKlineCodes: 1, CoveragePct: 1, Status: marketsnapshot.StatusReady, Frozen: false, UniverseMembers: members, Codes: []marketsnapshot.CodeStatus{{Code: "000001", UniverseMember: true, KlineLastDate: "2024-01-02", KlineRowCount: 260}}}
	market.UniverseHash = marketsnapshot.ComputeUniverseHash(members)
	market.ContentHash, _ = marketsnapshot.ComputeContentHash(market)
	if err := snapshots.SaveMarketSnapshot(market); err != nil {
		t.Fatal(err)
	}
	if err := snapshots.FreezeMarketSnapshot(market.ID); err != nil {
		t.Fatal(err)
	}
	feature := &marketsnapshot.FeatureSnapshot{ID: "legacy-features", MarketSnapshotID: market.ID, SnapshotDate: market.SnapshotDate, FeatureIDs: []string{"close", "ma20", "amount"}, FeatureTotal: 3, RowsWritten: 1, LeakChecked: true, PriceAdjustment: "forward", Status: marketsnapshot.StatusReady, AsOfNs: time.Date(2024, 1, 2, 15, 0, 0, 0, time.Local).UnixNano(), Values: map[string]map[string]float64{"000001": {"close": 10.5, "ma20": 10, "amount": 100000000}}}
	feature.ContentHash, _ = marketsnapshot.ComputeFeatureContentHash(feature)
	if err := snapshots.SaveFeatureSnapshot(feature); err != nil {
		t.Fatal(err)
	}
	pct, stop, take := .08, -.05, .1
	compiled, _, err := methods.Compile(&methods.Candidate{Name: "旧标签方法", Universe: "researched_stocks", Entry: map[string]any{"type": "compare", "left": map[string]any{"type": "indicator", "indicator": "close"}, "right": map[string]any{"type": "indicator", "indicator": "ma20"}, "op": "gt"}, HoldingMaxDays: 10, StopLossPct: &stop, TakeProfitPct: &take, PositionMode: "pct_equity", PositionPct: &pct})
	if err != nil {
		t.Fatal(err)
	}
	now := time.Now().UTC()
	method := &methodregistry.Method{ID: "method-legacy", FamilyID: "family-legacy", VariantID: "v1", Name: compiled.Name, Status: methodregistry.StatusVerified, Market: "A", Universe: "researched_stocks", HoldingMaxDays: 10, CurrentVersion: 1, Versions: []methodregistry.MethodVersion{{ID: "method-legacy-v1", Version: 1, MethodHash: compiled.ContentHash, Method: compiled, Evidence: &methodregistry.EvidenceSummary{ResultHash: "evidence-legacy", SnapshotID: "validation-legacy", Confidence: "strong", Passable: true, OOSTrades: 120, OOSWinRate: testWinRate(), OOSMaxDrawdown: -.1}, CreatedAt: now}}, CreatedAt: now, UpdatedAt: now}
	if err := methodsRepo.Save(ctx, method, methodregistry.AuditEvent{ID: "audit-legacy", MethodID: method.ID, From: methodregistry.StatusCandidate, To: methodregistry.StatusVerified, Action: "policy", Automatic: true, CreatedAt: now}); err != nil {
		t.Fatal(err)
	}
	engine, err := selection.NewEngine(snapshots, methodsRepo, runs)
	if err != nil {
		t.Fatal(err)
	}
	// 解析器不认识这个池：方法照旧可用，不因为一个看不懂的标签选不出票。
	engine.SetPools(fakePools{pools: map[string][]string{}})
	run, err := engine.Run(ctx, selection.Request{MarketSnapshotID: market.ID, FeatureSnapshotID: feature.ID})
	if err != nil {
		t.Fatal(err)
	}
	if len(run.Candidates) != 1 {
		t.Fatalf("a method with an unknown pool keeps scanning the snapshot, got %+v", run.Candidates)
	}
}
