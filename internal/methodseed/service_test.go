package methodseed

import (
	"context"
	"errors"
	"path/filepath"
	"testing"
	"time"

	"github.com/sjzsdu/tongstock/internal/adapter/methodregistryrepo"
	"github.com/sjzsdu/tongstock/internal/adapter/validationrepo"
	"github.com/sjzsdu/tongstock/internal/backtest"
	"github.com/sjzsdu/tongstock/internal/methodregistry"
	"github.com/sjzsdu/tongstock/internal/methods"
	"github.com/sjzsdu/tongstock/internal/paradigm"
	"github.com/sjzsdu/tongstock/internal/validation"
	"github.com/sjzsdu/tongstock/pkg/storage"
)

// ---------------------------------------------------------------------------
// fakes
// ---------------------------------------------------------------------------

type fakeBars struct{}

func (fakeBars) LoadBars(_ context.Context, _, code, start, end string) ([]validation.BacktestBar, error) {
	all := syntheticBars(code)
	out := make([]validation.BacktestBar, 0, len(all))
	for _, b := range all {
		if (start == "" || b.Date >= start) && (end == "" || b.Date <= end) {
			out = append(out, b)
		}
	}
	if len(out) == 0 {
		return nil, errors.New("no bars in range")
	}
	return out, nil
}

func syntheticBars(code string) []validation.BacktestBar {
	board := backtest.BoardForCode(code)
	bars := make([]validation.BacktestBar, 0, 260)
	date := time.Date(2023, 1, 2, 0, 0, 0, 0, time.UTC)
	var prevClose float64
	for i := 0; i < 260; i++ {
		for date.Weekday() == time.Saturday || date.Weekday() == time.Sunday {
			date = date.AddDate(0, 0, 1)
		}
		close := 10 + 0.02*float64(i) + 0.4*sine(float64(i)*0.35)
		bars = append(bars, validation.BacktestBar{
			Code: code, Date: date.Format("2006-01-02"),
			Open: close - 0.02, High: close + 0.05, Low: close - 0.05, Close: close,
			Volume: 1_000_000, Amount: 10_000_000, Board: board, PreClose: prevClose,
		})
		prevClose = close
		date = date.AddDate(0, 0, 1)
	}
	return bars
}

// sine 是确定性的周期近似，避免浮点平台差异影响测试结论。
func sine(x float64) float64 {
	x = x - float64(int(x/(6.283185307)))*6.283185307
	term, sum := x, x
	for n := 3; n < 15; n += 2 {
		term *= -x * x / float64(n*(n-1))
		sum += term
	}
	return sum
}

type fakeBenchmark struct{}

func (fakeBenchmark) LoadDailyReturns(_ context.Context, _, code, start, end string) (map[string]float64, error) {
	bars := syntheticBars(code)
	out := map[string]float64{}
	for i := 1; i < len(bars); i++ {
		if (start == "" || bars[i].Date >= start) && (end == "" || bars[i].Date <= end) && bars[i-1].Close > 0 {
			out[bars[i].Date] = (bars[i].Close - bars[i-1].Close) / bars[i-1].Close
		}
	}
	if len(out) == 0 {
		return nil, errors.New("no benchmark returns")
	}
	return out, nil
}

type fakeSnapshots struct{}

func (fakeSnapshots) CreateKlineSnapshot(*paradigm.DatasetSnapshot, uint8) error { return nil }
func (fakeSnapshots) VerifyContent(string) error                                 { return nil }
func (fakeSnapshots) GetByID(id string) (*paradigm.DatasetSnapshot, error) {
	if id != validationrepo.LiveSnapshotID {
		return nil, errors.New("not found")
	}
	return liveSnapshot(), nil
}

func liveSnapshot() *paradigm.DatasetSnapshot {
	return &paradigm.DatasetSnapshot{
		ID:        validationrepo.LiveSnapshotID,
		DateRange: paradigm.DateRange{Start: "2023-01-01", End: "2023-12-31"},
		Universe:  []string{"600000", "600001", "600002", "600003", "600004", "600005"},
	}
}

type fakeUniverse struct{ codes []string }

func (f fakeUniverse) ResolveUniverse(context.Context, string, int, int) ([]string, int, error) {
	return f.codes, 0, nil
}

type fakeEvidenceSink struct{ saved int }

func (f *fakeEvidenceSink) Save(context.Context, *validation.EvidenceBundle) error {
	f.saved++
	return nil
}

// staticEvidence 让测试直接构造一份已知状态的证据。
type staticEvidence struct{ input methodregistry.EvidenceInput }

func (s staticEvidence) RegistryEvidence() methodregistry.EvidenceInput { return s.input }

// ---------------------------------------------------------------------------
// harness
// ---------------------------------------------------------------------------

type seedHarness struct {
	registry *methodregistry.Registry
	service  *Service
	evidence *fakeEvidenceSink
}

// newSeedHarness 造一个种子服务的测试替身。传入 pools 时，服务会按方法
// 声明的股票池解析成分股。
func newSeedHarness(t *testing.T, pools ...PoolResolver) *seedHarness {
	t.Helper()
	store, err := storage.New(storage.Config{Driver: "sqlite3", DSN: filepath.Join(t.TempDir(), "registry.db")})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = store.Close() })
	if err := store.Migrate(); err != nil {
		t.Fatal(err)
	}
	repo, err := methodregistryrepo.New(store)
	if err != nil {
		t.Fatal(err)
	}
	registry, err := methodregistry.New(repo)
	if err != nil {
		t.Fatal(err)
	}
	evidence := &fakeEvidenceSink{}
	deps := Deps{
		Registry:  registry,
		Snapshots: fakeSnapshots{},
		Bars:      fakeBars{},
		Benchmark: fakeBenchmark{},
		Evidence:  evidence,
		Universe:  fakeUniverse{codes: []string{"600000", "600001", "600002", "600003", "600004", "600005"}},
	}
	if len(pools) > 0 {
		deps.Pools = pools[0]
	}
	svc, err := NewService(deps)
	if err != nil {
		t.Fatal(err)
	}
	return &seedHarness{registry: registry, service: svc, evidence: evidence}
}

func breakoutCandidate() *methods.Candidate {
	pct := 0.1
	return &methods.Candidate{
		Name: "收盘站上20日均线", Universe: "universe_usable",
		Entry: map[string]any{"type": "compare",
			"left":  map[string]any{"type": "indicator", "indicator": "close"},
			"right": map[string]any{"type": "indicator", "indicator": "ma20"},
			"op":    "gt"},
		HoldingMaxDays: 5, PositionMode: "pct_equity", PositionPct: &pct,
	}
}

func compileBreakout(t *testing.T) *methods.CompiledMethod {
	t.Helper()
	compiled, diags, err := methods.Compile(breakoutCandidate())
	if err != nil {
		t.Fatal(err)
	}
	if !compiled.IsExecutable() {
		t.Fatalf("compiled method not executable: %v", diags)
	}
	return compiled
}

// registerSeed 先把一个方法登记进方法库，模拟「历史版本已存在」的状态。
func registerSeed(t *testing.T, h *seedHarness, compiled *methods.CompiledMethod, passable bool) *methodregistry.Method {
	t.Helper()
	in := methodregistry.EvidenceInput{
		ResultHash: "rh-" + compiled.ContentHash, ComputedHash: "rh-" + compiled.ContentHash,
		SnapshotID: validationrepo.LiveSnapshotID, JobHash: "job-1",
		MethodHash: compiled.ContentHash, Confidence: "rejected", Passable: false, HasHardBlocker: true,
	}
	if passable {
		in.Confidence = "moderate"
		in.Passable = true
		in.HasHardBlocker = false
	}
	m, err := h.registry.Register(context.Background(), methodregistry.Registration{
		FamilyID:  "seed-revalidate",
		VariantID: compiled.ContentHash,
		Name:      "历史登记",
		Market:    "A",
		Method:    compiled,
		Evidence:  staticEvidence{input: in},
	})
	if err != nil {
		t.Fatal(err)
	}
	return m
}

// ---------------------------------------------------------------------------
// tests
// ---------------------------------------------------------------------------

// 旧证据不可用（被拒/证据不足/无证据）时，同 family+hash 的方法必须重新走
// 验证与注册路径：否则一次误杀会把它永久挡在方法库门外。
func TestLoadOneRevalidatesMethodWithUnusableEvidence(t *testing.T) {
	h := newSeedHarness(t)
	compiled := compileBreakout(t)
	existing := registerSeed(t, h, compiled, false)

	seed := methods.SeedCandidate{Key: "revalidate", Rationale: "重跑验证", Candidate: breakoutCandidate()}
	out := h.service.loadOne(context.Background(), seed, liveSnapshot(), liveSnapshot().Universe, Options{})
	if out.Status == "skipped_registered" {
		t.Fatalf("unusable evidence must not block re-validation, got %+v", out)
	}
	if out.MethodID != existing.ID {
		t.Fatalf("re-validation must land on the same method, got %+v", out)
	}
	if h.evidence.saved != 1 {
		t.Fatalf("re-validation must run the validation factory, evidence saved=%d", h.evidence.saved)
	}
	after, err := h.registry.Get(context.Background(), existing.ID)
	if err != nil {
		t.Fatal(err)
	}
	if after.CurrentVersion <= existing.CurrentVersion {
		t.Fatalf("re-validation must append a new version: before=%d after=%d", existing.CurrentVersion, after.CurrentVersion)
	}
}

// 旧证据仍 passable 时保持幂等跳过，避免重复验证浪费预算、堆叠重复版本。
func TestLoadOneSkipsMethodWithPassableEvidence(t *testing.T) {
	h := newSeedHarness(t)
	compiled := compileBreakout(t)
	existing := registerSeed(t, h, compiled, true)

	seed := methods.SeedCandidate{Key: "revalidate", Rationale: "重复载入", Candidate: breakoutCandidate()}
	out := h.service.loadOne(context.Background(), seed, liveSnapshot(), liveSnapshot().Universe, Options{})
	if out.Status != "skipped_registered" {
		t.Fatalf("passable evidence must keep the idempotent skip, got %+v", out)
	}
	if out.MethodID != existing.ID {
		t.Fatalf("skip must report the existing method id, got %+v", out)
	}
	if h.evidence.saved != 0 {
		t.Fatalf("skip must not run the validation factory, evidence saved=%d", h.evidence.saved)
	}
	after, err := h.registry.Get(context.Background(), existing.ID)
	if err != nil {
		t.Fatal(err)
	}
	if after.CurrentVersion != existing.CurrentVersion {
		t.Fatalf("skip must not append a version: before=%d after=%d", existing.CurrentVersion, after.CurrentVersion)
	}
}
