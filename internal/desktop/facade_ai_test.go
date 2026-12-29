package desktop

import (
	"context"
	"encoding/json"
	"path/filepath"
	"strings"
	"testing"

	"github.com/sjzsdu/tongstock/internal/aisession"
	"github.com/sjzsdu/tongstock/pkg/stockpool"
	"github.com/sjzsdu/tongstock/pkg/storage"
	"github.com/sjzsdu/tongstock/pkg/watchlist"
)

// aiTestFacade makes a facade with the stores the assistant's tools
// write to, over a database of its own.
func aiTestFacade(t *testing.T) *Facade {
	t.Helper()
	db, err := storage.New(storage.Config{Driver: "sqlite3", DSN: filepath.Join(t.TempDir(), "ai.db")})
	if err != nil {
		t.Fatal(err)
	}
	if err := db.Migrate(); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = db.Close() })

	wl, err := watchlist.New(db)
	if err != nil {
		t.Fatal(err)
	}
	pools, err := stockpool.New(db)
	if err != nil {
		t.Fatal(err)
	}
	return &Facade{
		watchlist: wl,
		pools:     pools,
	}
}

// callTool runs one tool of the catalog and says what came of it.
func callTool(t *testing.T, facade *Facade, name string, args map[string]any) (aisession.Result, error) {
	t.Helper()
	catalog := facade.aiToolCatalog()
	tool, ok := catalog.Get(name)
	if !ok {
		t.Fatalf("没有名为 %s 的工具", name)
	}
	return tool.Handler(aisession.Context{Ctx: context.Background(), Args: args}, args)
}

// TestTheAssistantAddsAStockToTheWatchlist: the tool the model calls for
// lands the stock in the user's own watchlist.
func TestTheAssistantAddsAStockToTheWatchlist(t *testing.T) {
	facade := aiTestFacade(t)
	result, err := callTool(t, facade, "add_watchlist", map[string]any{
		"code":  "600519",
		"group": "核心池",
		"note":  "金叉突破",
	})
	if err != nil {
		t.Fatalf("加入自选失败: %v", err)
	}
	if !strings.Contains(result.Summary, "600519") {
		t.Fatalf("结果应说明加入了哪只股票，实际 %q", result.Summary)
	}

	stocks, err := facade.watchlist.GetAll()
	if err != nil {
		t.Fatalf("读取自选股失败: %v", err)
	}
	if len(stocks) != 1 {
		t.Fatalf("自选股应有 1 只，实际 %d 只", len(stocks))
	}
	if stocks[0].Code != "600519" {
		t.Fatalf("自选股里的代码应是 600519，实际 %s", stocks[0].Code)
	}
	if stocks[0].Group != "核心池" {
		t.Fatalf("自选股里的分组应是 核心池，实际 %s", stocks[0].Group)
	}
	if stocks[0].Note != "金叉突破" {
		t.Fatalf("自选股里的备注应是 金叉突破，实际 %s", stocks[0].Note)
	}
}

// TestTheAssistantCreatesAStockPool: the pool the model asks for is kept
// with its conditions.
func TestTheAssistantCreatesAStockPool(t *testing.T) {
	facade := aiTestFacade(t)
	filters := []any{
		map[string]any{"field": "marketCap", "operator": "gt", "value": []any{50.0}},
		map[string]any{"field": "excludeST", "operator": "eq", "value": true},
	}
	result, err := callTool(t, facade, "create_pool", map[string]any{
		"name":        "大盘蓝筹",
		"description": "市值大于 50 亿且排除 ST",
		"filters":     filters,
	})
	if err != nil {
		t.Fatalf("创建股票池失败: %v", err)
	}
	if !strings.Contains(result.Summary, "大盘蓝筹") {
		t.Fatalf("结果应说明池子的名字，实际 %q", result.Summary)
	}

	pools, err := facade.poolList()
	if err != nil {
		t.Fatalf("读取股票池失败: %v", err)
	}
	if len(pools) != 1 {
		t.Fatalf("应有 1 个股票池，实际 %d 个", len(pools))
	}
	if pools[0].Name != "大盘蓝筹" {
		t.Fatalf("池子的名字应是 大盘蓝筹，实际 %s", pools[0].Name)
	}
	if len(pools[0].Filters) != 2 {
		t.Fatalf("池子应有 2 个条件，实际 %d 个", len(pools[0].Filters))
	}
	if pools[0].Filters[0].Field != "marketCap" {
		t.Fatalf("第一个条件应是 marketCap，实际 %s", pools[0].Filters[0].Field)
	}
}

// TestTheAssistantRefusesAPoolConditionItDoesNotKnow: a condition that
// means nothing is refused, so the pool never means something else.
func TestTheAssistantRefusesAPoolConditionItDoesNotKnow(t *testing.T) {
	facade := aiTestFacade(t)
	_, err := callTool(t, facade, "create_pool", map[string]any{
		"name":    "奇怪的池子",
		"filters": []any{map[string]any{"field": "moonPhase", "operator": "eq", "value": "满月"}},
	})
	if err == nil {
		t.Fatal("不支持的字段应被拒绝")
	}
	if !strings.Contains(err.Error(), "moonPhase") {
		t.Fatalf("拒绝的原因应说出字段名，实际 %q", err.Error())
	}
}

// TestTheAssistantRefusesAPoolWithoutAName: a pool needs a name.
func TestTheAssistantRefusesAPoolWithoutAName(t *testing.T) {
	facade := aiTestFacade(t)
	if _, err := callTool(t, facade, "create_pool", map[string]any{"name": "  "}); err == nil {
		t.Fatal("没有名字的池子应被拒绝")
	}
}

// TestTheAssistantRefusesAnUnknownStock: a code that names no stock is
// refused with a word the model can act on.
func TestTheAssistantRefusesAnUnknownStock(t *testing.T) {
	facade := aiTestFacade(t)
	_, err := callTool(t, facade, "add_watchlist", map[string]any{"code": ""})
	if err == nil {
		t.Fatal("空的代码应被拒绝")
	}
}

// TestTheAssistantNeedsConfirmationToRemove: the tool that removes is
// marked as destructive, so the caller asks the user before it runs.
func TestTheAssistantNeedsConfirmationToRemove(t *testing.T) {
	facade := aiTestFacade(t)
	catalog := facade.aiToolCatalog()
	for _, name := range []string{"remove_watchlist", "remove_review_stock", "delete_pool"} {
		tool, ok := catalog.Get(name)
		if !ok {
			t.Fatalf("没有名为 %s 的工具", name)
		}
		if tool.Permission != aisession.PermDestructive {
			t.Fatalf("%s 的权限应是 destructive，实际 %s", name, tool.Permission)
		}
	}
	// The tools that only add are not destructive.
	for _, name := range []string{"add_watchlist", "add_review_stock", "create_pool"} {
		tool, ok := catalog.Get(name)
		if !ok {
			t.Fatalf("没有名为 %s 的工具", name)
		}
		if tool.Permission != aisession.PermWrite {
			t.Fatalf("%s 的权限应是 write，实际 %s", name, tool.Permission)
		}
	}
}

// TestEveryToolOfTheAssistantTellsTheModelWhatItDoes: a tool without a
// description would leave the model guessing.
func TestEveryToolOfTheAssistantTellsTheModelWhatItDoes(t *testing.T) {
	facade := aiTestFacade(t)
	tools := facade.aiToolCatalog().List()
	if len(tools) < 8 {
		t.Fatalf("助手应有不少于 8 个工具，实际 %d 个", len(tools))
	}
	for _, tool := range tools {
		if strings.TrimSpace(tool.Description) == "" {
			t.Fatalf("工具 %s 没有说明", tool.Name)
		}
		if strings.TrimSpace(tool.Title) == "" {
			t.Fatalf("工具 %s 没有标题", tool.Name)
		}
		if len(tool.Parameters) == 0 {
			t.Fatalf("工具 %s 没有参数定义", tool.Name)
		}
		if !json.Valid(tool.Parameters) {
			t.Fatalf("工具 %s 的参数定义不是合法的 JSON", tool.Name)
		}
	}
}

// TestTheAssistantFindsAPoolByItsName: the user writes the name, the
// tool finds the pool.
func TestTheAssistantFindsAPoolByItsName(t *testing.T) {
	facade := aiTestFacade(t)
	if _, err := callTool(t, facade, "create_pool", map[string]any{"name": "核心池"}); err != nil {
		t.Fatalf("创建股票池失败: %v", err)
	}
	pool, err := facade.findPoolByNameOrID("核心池")
	if err != nil {
		t.Fatalf("按名字找股票池失败: %v", err)
	}
	if pool.Name != "核心池" {
		t.Fatalf("找到的池子应是 核心池，实际 %s", pool.Name)
	}
	if _, err := facade.findPoolByNameOrID("不存在的池子"); err == nil {
		t.Fatal("找不到的池子应报错")
	}
}
