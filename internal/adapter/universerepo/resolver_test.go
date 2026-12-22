package universerepo_test

import (
	"context"
	"encoding/json"
	"path/filepath"
	"strings"
	"testing"

	"github.com/sjzsdu/tongstock/internal/adapter/universerepo"
	"github.com/sjzsdu/tongstock/pkg/stockpool"
	"github.com/sjzsdu/tongstock/pkg/storage"
)

// testDate 是这批测试数据的交易日。
const testDate = "2024-06-14"

// testStock 描述一条测试股票：除了普通行情，还带上决定「能不能进池」的
// 上市日、退市日、ST 标记。
type testStock struct {
	code      string
	name      string
	exchange  string
	marketCap float64
	ipoDate   string
	delist    string
	stFlag    int
}

// testStocks 覆盖所有会影响池成员的口径：
// 主板、创业板（300/301）、科创板、停牌、上市不满 60 天、已退市、ST、
// 以及一只大市值股票（用来验证市值类条件）。
var testStocks = []testStock{
	{code: "600000", name: "浦发银行", exchange: "sh", marketCap: 1000, ipoDate: "2010-01-01"},
	{code: "000001", name: "平安银行", exchange: "sz", marketCap: 200, ipoDate: "2010-01-01"},
	{code: "300001", name: "特锐德", exchange: "sz", marketCap: 300, ipoDate: "2010-01-01"},
	{code: "301001", name: "创业慧康", exchange: "sz", marketCap: 300, ipoDate: "2010-01-01"},
	{code: "688001", name: "华兴源创", exchange: "sh", marketCap: 300, ipoDate: "2010-01-01"},
	{code: "600002", name: "停牌股", exchange: "sh", marketCap: 1000, ipoDate: "2010-01-01"},
	{code: "600003", name: "次新股", exchange: "sh", marketCap: 1000, ipoDate: "2024-05-01"},
	{code: "600004", name: "退市股", exchange: "sh", marketCap: 1000, ipoDate: "2010-01-01", delist: "2024-01-01"},
	{code: "600005", name: "ST股", exchange: "sh", marketCap: 1000, ipoDate: "2010-01-01", stFlag: 1},
	{code: "600006", name: "大盘股", exchange: "sh", marketCap: 5000, ipoDate: "2010-01-01"},
}

// resolverTestDB 建一个真实 sqlite 临时库：迁移出 stockinfo 与
// security_status_history，再写入测试股票与停牌状态。
func resolverTestDB(t *testing.T) *storage.Storage {
	t.Helper()
	store, err := storage.New(storage.Config{Driver: "sqlite3", DSN: filepath.Join(t.TempDir(), "universe.db")})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { store.Close() })
	if err := store.Migrate(); err != nil {
		t.Fatal(err)
	}
	for _, s := range testStocks {
		if _, err := store.DB().Exec(`INSERT INTO stockinfo
			(code, name, exchange, price, market_cap, total_market_cap, turnover_rate,
			 liu_tong_gu_ben, zong_gu_ben, ipo_date_txt, delist_date, st_flag, updated_at)
			VALUES (?, ?, ?, 0, ?, ?, 0, 0, 0, ?, ?, ?, 0)`,
			s.code, s.name, s.exchange, s.marketCap, s.marketCap, s.ipoDate, s.delist, s.stFlag); err != nil {
			t.Fatal(err)
		}
	}
	// 停牌用状态历史表达：它才是时点安全的口径（当天有效才算停牌）。
	if _, err := store.DB().Exec(`INSERT INTO security_status_history
		(code, effective_from, effective_to, status, reason, source, created_at)
		VALUES ('600002', '2024-01-01', '', 'suspended', '临时停牌', 'manual', 0)`); err != nil {
		t.Fatal(err)
	}
	return store
}

// newResolver 建解析器并注册一个用户自建池。
func newResolver(t *testing.T, store *storage.Storage, poolID, name string, filters []stockpool.StockPoolFilter) *universerepo.Resolver {
	t.Helper()
	if poolID != "" {
		pools, err := stockpool.New(store)
		if err != nil {
			t.Fatal(err)
		}
		if err := pools.Upsert(stockpool.StockPool{ID: poolID, Name: name, Filters: filters}); err != nil {
			t.Fatal(err)
		}
	}
	r, err := universerepo.New(store)
	if err != nil {
		t.Fatal(err)
	}
	return r
}

// TestBuiltinUsablePoolKeepsOnlyTradableStocks 锁死默认池的口径：只留可交易
// 股票——ST、停牌、已退市、上市不满 60 天的都不在池里。
func TestBuiltinUsablePoolKeepsOnlyTradableStocks(t *testing.T) {
	store := resolverTestDB(t)
	r := newResolver(t, store, "", "", nil)

	codes, err := r.Resolve(context.Background(), "universe_usable", testDate, false)
	if err != nil {
		t.Fatalf("Resolve: %v", err)
	}
	assertCodes(t, codes, []string{"000001", "300001", "301001", "600000", "600006", "688001"})

	// 被排除的四只股票各自因为不同原因不在池里，逐个确认排除理由没串。
	for _, code := range []string{"600002", "600003", "600004", "600005"} {
		if containsCode(codes, code) {
			t.Errorf("%s 不该在可交易池里", code)
		}
	}
}

// TestBuiltinBoardPoolsFollowCodePrefix 锁死板块池的口径：板块由代码前缀决定，
// 主板池不该混进创业板与科创板。
func TestBuiltinBoardPoolsFollowCodePrefix(t *testing.T) {
	store := resolverTestDB(t)
	r := newResolver(t, store, "", "", nil)

	gem, err := r.Resolve(context.Background(), "universe_gem", testDate, false)
	if err != nil {
		t.Fatalf("Resolve gem: %v", err)
	}
	assertCodes(t, gem, []string{"300001", "301001"})

	main, err := r.Resolve(context.Background(), "universe_main", testDate, false)
	if err != nil {
		t.Fatalf("Resolve main: %v", err)
	}
	assertCodes(t, main, []string{"000001", "600000", "600006"})
	for _, code := range main {
		if strings.HasPrefix(code, "300") || strings.HasPrefix(code, "301") || strings.HasPrefix(code, "688") {
			t.Errorf("主板池混进了非主板代码 %s", code)
		}
	}

	star, err := r.Resolve(context.Background(), "universe_star", testDate, false)
	if err != nil {
		t.Fatalf("Resolve star: %v", err)
	}
	assertCodes(t, star, []string{"688001"})
}

// TestCustomPoolSkipsTodayValuedFiltersInBacktest 是这个包最关键的一条：
// 市值类条件只有当天的值，历史回测里必须跳过，否则就是未来函数；
// 当天选股则照常生效。
func TestCustomPoolSkipsTodayValuedFiltersInBacktest(t *testing.T) {
	store := resolverTestDB(t)
	r := newResolver(t, store, "cap1000", "大市值池", []stockpool.StockPoolFilter{
		{Field: "marketCap", Operator: "gt", Value: json.RawMessage("1000")},
	})

	// 历史回测：市值条件被跳过，于是池里留下所有能交易且满足时点安全条件的股票。
	// 注意 600005（ST 股）仍在池里：自建池要不要排除 ST 只由 excludeST 条件决定，
	// 解析器不额外排除——这与内置池（默认池总是排除 ST）口径不同。
	backtest, err := r.Resolve(context.Background(), "pool:cap1000", testDate, true)
	if err != nil {
		t.Fatalf("Resolve 回测: %v", err)
	}
	assertCodes(t, backtest, []string{"000001", "300001", "301001", "600000", "600005", "600006", "688001"})

	// 当天选股：市值条件生效，只剩 600006（市值 5000 > 1000）。
	today, err := r.Resolve(context.Background(), "pool:cap1000", testDate, false)
	if err != nil {
		t.Fatalf("Resolve 当天: %v", err)
	}
	assertCodes(t, today, []string{"600006"})
}

// TestCustomPoolKeepsPointInTimeSafeFiltersInBacktest 反过来确认：时点安全的
// 条件（交易所）在回测里照常生效，不会被一起跳过。
func TestCustomPoolKeepsPointInTimeSafeFiltersInBacktest(t *testing.T) {
	store := resolverTestDB(t)
	r := newResolver(t, store, "shex", "沪市池", []stockpool.StockPoolFilter{
		{Field: "exchange", Operator: "eq", Value: json.RawMessage(`"sh"`)},
	})

	want := []string{"600000", "600005", "600006", "688001"}
	backtest, err := r.Resolve(context.Background(), "pool:shex", testDate, true)
	if err != nil {
		t.Fatalf("Resolve 回测: %v", err)
	}
	assertCodes(t, backtest, want)

	today, err := r.Resolve(context.Background(), "pool:shex", testDate, false)
	if err != nil {
		t.Fatalf("Resolve 当天: %v", err)
	}
	assertCodes(t, today, want)
}

// TestCustomPoolSTExclusionIsDecidedByUserCondition 锁死 ST 口径：解析器不替
// 用户额外排除 ST，是否排除只由池里的 excludeST 条件决定。
func TestCustomPoolSTExclusionIsDecidedByUserCondition(t *testing.T) {
	store := resolverTestDB(t)
	r := newResolver(t, store, "nost", "排除ST池", []stockpool.StockPoolFilter{
		{Field: "excludeST", Operator: "eq", Value: json.RawMessage("true")},
	})

	codes, err := r.Resolve(context.Background(), "pool:nost", testDate, false)
	if err != nil {
		t.Fatalf("Resolve: %v", err)
	}
	assertCodes(t, codes, []string{"000001", "300001", "301001", "600000", "600006", "688001"})
	if containsCode(codes, "600005") {
		t.Error("池里有 excludeST 条件，ST 股不该留在池里")
	}
}

// TestResolveUnknownPoolReturnsError 锁死未知池的行为：返回错误，让调用方
// 按「不限制」处理，而不是拿到一个空池假装市场里没有股票。
func TestResolveUnknownPoolReturnsError(t *testing.T) {
	store := resolverTestDB(t)
	r := newResolver(t, store, "", "", nil)

	if _, err := r.Resolve(context.Background(), "no_such_pool", testDate, false); err == nil {
		t.Fatal("未知池 ID 应返回错误")
	} else if !strings.Contains(err.Error(), "未知股票池 no_such_pool") {
		t.Fatalf("错误消息 = %v, 期望包含「未知股票池 no_such_pool」", err)
	}

	// 目录里有「pool:xxx」这个形式，但库里没有这条记录：同样是错误。
	if _, err := r.Resolve(context.Background(), "pool:missing", testDate, false); err == nil {
		t.Fatal("不存在的自建池应返回错误")
	} else if !strings.Contains(err.Error(), "未找到股票池 missing") {
		t.Fatalf("错误消息 = %v, 期望包含「未找到股票池 missing」", err)
	}
}

func assertCodes(t *testing.T, got, want []string) {
	t.Helper()
	if strings.Join(got, ",") != strings.Join(want, ",") {
		t.Fatalf("成分股 = %v, 期望 %v", got, want)
	}
}

func containsCode(codes []string, code string) bool {
	for _, c := range codes {
		if c == code {
			return true
		}
	}
	return false
}
