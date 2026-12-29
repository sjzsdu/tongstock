package desktop

import (
	"context"
	"encoding/json"
	"path/filepath"
	"strings"
	"testing"

	"github.com/sjzsdu/tongstock/internal/aisession"
	"github.com/sjzsdu/tongstock/internal/llm"
	"github.com/sjzsdu/tongstock/pkg/stockpool"
	"github.com/sjzsdu/tongstock/pkg/storage"
	"github.com/sjzsdu/tongstock/pkg/watchlist"
)

// TestTheAssistantTurnReallyWritesTheUsersData is the end-to-end check:
// the model asks for the tool, the tool runs against the app's own
// stores, and what the user would see afterwards is really there.
func TestTheAssistantTurnReallyWritesTheUsersData(t *testing.T) {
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
	facade := &Facade{watchlist: wl, pools: pools}

	provider := llm.NewFakeProvider("fake")
	// The model asks for the watchlist, then adds a stock to it.
	provider.QueueComplete(llm.Response{
		ToolCalls: []llm.ToolCall{{
			ID:        "c1",
			Name:      "add_watchlist",
			Arguments: json.RawMessage(`{"code":"600519","group":"核心池"}`),
		}},
	}, nil)
	provider.QueueComplete(llm.Response{Text: "已把贵州茅台加入自选股。"}, nil)

	manager := aisession.NewManager(aisession.NewMemoryStore(), facade.aiToolCatalog(), provider)
	session, err := manager.Session(context.Background(), "")
	if err != nil {
		t.Fatalf("新建会话失败: %v", err)
	}
	result, err := manager.Turn(context.Background(), session, "把贵州茅台加入自选股", nil)
	if err != nil {
		t.Fatalf("运行一轮失败: %v", err)
	}
	if !strings.Contains(result.Text, "已把贵州茅台加入自选股") {
		t.Fatalf("答复应是模型的答复，实际 %q", result.Text)
	}

	// The data the user would see is really there.
	stocks, err := wl.GetAll()
	if err != nil {
		t.Fatalf("读取自选股失败: %v", err)
	}
	if len(stocks) != 1 {
		t.Fatalf("自选股应有 1 只，实际 %d 只", len(stocks))
	}
	if stocks[0].Code != "600519" || stocks[0].Group != "核心池" {
		t.Fatalf("自选股的内容不对: %+v", stocks[0])
	}

	// And the conversation remembers what was done.
	if len(result.Calls) != 1 {
		t.Fatalf("应记录 1 次工具调用，实际 %d 次", len(result.Calls))
	}
	if result.Calls[0].Status != aisession.ToolStatusDone {
		t.Fatalf("工具调用应是 done，实际 %s", result.Calls[0].Status)
	}
	if !strings.Contains(result.Calls[0].Result, "600519") {
		t.Fatalf("工具结果应说明加了哪只股票，实际 %q", result.Calls[0].Result)
	}
}
