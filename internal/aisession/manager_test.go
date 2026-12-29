package aisession_test

import (
	"context"
	"encoding/json"
	"strings"
	"testing"
	"time"

	"github.com/sjzsdu/tongstock/internal/aisession"
	"github.com/sjzsdu/tongstock/internal/llm"
)

// TestManagerKeepsTheConversationAndTitlesTheSession: a turn is written
// back, and the session takes its name from what the user said.
func TestManagerKeepsTheConversationAndTitlesTheSession(t *testing.T) {
	var calls []map[string]any
	catalog := fakeCatalog(t, aisession.PermWrite, &calls)
	provider := llm.NewFakeProvider("fake")
	provider.QueueComplete(toolCallResponse("add_watchlist", `{"code":"600519"}`), nil)
	provider.QueueComplete(llm.Response{Text: "已经加好了。"}, nil)

	store := aisession.NewMemoryStore()
	manager := aisession.NewManager(store, catalog, provider)
	ctx := context.Background()

	session, err := manager.Session(ctx, "")
	if err != nil {
		t.Fatalf("新建会话失败: %v", err)
	}
	if session.Title != "新会话" {
		t.Fatalf("新会话的标题应是「新会话」，实际 %q", session.Title)
	}

	result, err := manager.Turn(ctx, session, "把贵州茅台加入自选", nil)
	if err != nil {
		t.Fatalf("运行一轮失败: %v", err)
	}
	if !strings.Contains(result.Text, "已经加好了") {
		t.Fatalf("答复应是模型的答复，实际 %q", result.Text)
	}

	// The session is kept, and its title follows what the user said.
	stored, err := store.Load(ctx, session.ID)
	if err != nil {
		t.Fatalf("读取会话失败: %v", err)
	}
	if stored.Title != "把贵州茅台加入自选" {
		t.Fatalf("会话标题应是用户的第一句话，实际 %q", stored.Title)
	}
	if len(stored.Messages) < 3 {
		t.Fatalf("会话应记下用户的话、助手的话和工具结果，实际 %d 条", len(stored.Messages))
	}

	// The second turn continues the same conversation.
	provider.QueueComplete(llm.Response{Text: "它已经在自选里了。"}, nil)
	if _, err := manager.Turn(ctx, stored, "它在自选里了吗", nil); err != nil {
		t.Fatalf("运行第二轮失败: %v", err)
	}
	again, err := store.Load(ctx, session.ID)
	if err != nil {
		t.Fatalf("读取会话失败: %v", err)
	}
	if len(again.Messages) <= len(stored.Messages) {
		t.Fatal("第二轮之后会话应更长")
	}
}

// TestManagerRefusesAnEmptyMessage: an empty turn is refused before the
// model is asked.
func TestManagerRefusesAnEmptyMessage(t *testing.T) {
	var calls []map[string]any
	catalog := fakeCatalog(t, aisession.PermWrite, &calls)
	provider := llm.NewFakeProvider("fake")
	manager := aisession.NewManager(aisession.NewMemoryStore(), catalog, provider)
	if _, err := manager.Turn(context.Background(), aisession.Session{ID: "s1"}, "   ", nil); err == nil {
		t.Fatal("空内容应被拒绝")
	}
	if len(provider.Requests()) != 0 {
		t.Fatal("空内容不应惊动模型")
	}
}

// TestManagerSaysWhenTheModelIsMissing: a manager without a model says
// so instead of failing inside.
func TestManagerSaysWhenTheModelIsMissing(t *testing.T) {
	var calls []map[string]any
	catalog := fakeCatalog(t, aisession.PermWrite, &calls)
	manager := aisession.NewManager(aisession.NewMemoryStore(), catalog, nil)
	if _, err := manager.Turn(context.Background(), aisession.Session{ID: "s1"}, "你好", nil); err == nil {
		t.Fatal("没有模型时应报错")
	}
}

// TestMemoryStoreListsTheNewestSessionFirst: the list of sessions reads
// as a list of conversations.
func TestMemoryStoreListsTheNewestSessionFirst(t *testing.T) {
	store := aisession.NewMemoryStore()
	ctx := context.Background()
	first := aisession.Session{ID: "a", Title: "第一句", UpdatedAt: timeBase(1)}
	second := aisession.Session{ID: "b", Title: "第二句", UpdatedAt: timeBase(2)}
	if err := store.Save(ctx, first); err != nil {
		t.Fatalf("保存失败: %v", err)
	}
	if err := store.Save(ctx, second); err != nil {
		t.Fatalf("保存失败: %v", err)
	}
	list, err := store.List(ctx)
	if err != nil {
		t.Fatalf("列出会话失败: %v", err)
	}
	if len(list) != 2 {
		t.Fatalf("应有 2 个会话，实际 %d 个", len(list))
	}
	if list[0].ID != "b" {
		t.Fatalf("最新的会话应在前面，实际 %s", list[0].ID)
	}
	if err := store.Delete(ctx, "b"); err != nil {
		t.Fatalf("删除失败: %v", err)
	}
	if _, err := store.Load(ctx, "b"); err == nil {
		t.Fatal("删除后的会话不应读得到")
	}
}

// TestCatalogRefusesABrokenTool: the catalog only holds tools that can
// run.
func TestCatalogRefusesABrokenTool(t *testing.T) {
	catalog := aisession.NewCatalog()
	if err := catalog.Register(aisession.Tool{Name: "", Permission: aisession.PermRead}); err == nil {
		t.Fatal("没有名字的工具应被拒绝")
	}
	if err := catalog.Register(aisession.Tool{Name: "x", Permission: aisession.PermRead}); err == nil {
		t.Fatal("没有处理器的工具应被拒绝")
	}
	if err := catalog.Register(aisession.Tool{
		Name:       "x",
		Permission: "unknown",
		Handler:    func(aisession.Context, map[string]any) (aisession.Result, error) { return aisession.Result{}, nil },
	}); err == nil {
		t.Fatal("未知权限的工具应被拒绝")
	}
}

// TestToolDetailDescribesTheCall: the card in the conversation names
// what the call is about.
func TestToolDetailDescribesTheCall(t *testing.T) {
	var calls []map[string]any
	catalog := fakeCatalog(t, aisession.PermWrite, &calls)
	provider := llm.NewFakeProvider("fake")
	provider.QueueComplete(toolCallResponse("add_watchlist", `{"code":"600519"}`), nil)
	provider.QueueComplete(llm.Response{Text: "好了。"}, nil)

	agent := &aisession.Agent{Provider: provider, Catalog: catalog, Session: aisession.Session{ID: "s1"}}
	result, err := agent.Run(context.Background(), "加入自选", nil)
	if err != nil {
		t.Fatalf("运行失败: %v", err)
	}
	if result.Calls[0].Detail == "" {
		t.Fatal("工具调用应带一句描述")
	}
	if result.Calls[0].Title != "加入自选股" {
		t.Fatalf("工具调用应带上工具的名字，实际 %q", result.Calls[0].Title)
	}
}

// TestSessionEncodeDecodeKeepsTheConversation: what a store keeps comes
// back whole.
func TestSessionEncodeDecodeKeepsTheConversation(t *testing.T) {
	session := aisession.Session{
		ID:    "s1",
		Title: "一次会话",
		Messages: []aisession.Message{
			{ID: "m1", Role: aisession.RoleUser, Content: "加入自选"},
			{
				ID: "m2", Role: aisession.RoleAssistant, Content: "好的",
				ToolCalls: []aisession.ToolCall{{
					ID: "c1", Name: "add_watchlist", Status: aisession.ToolStatusDone,
					Result: "已加入", Title: "加入自选股",
				}},
			},
		},
	}
	raw, err := aisession.EncodeSession(session)
	if err != nil {
		t.Fatalf("编码失败: %v", err)
	}
	back, err := aisession.DecodeSession(raw)
	if err != nil {
		t.Fatalf("解码失败: %v", err)
	}
	if back.ID != session.ID || back.Title != session.Title {
		t.Fatalf("会话的字段应保留：%+v", back)
	}
	if len(back.Messages) != 2 {
		t.Fatalf("应有 2 条消息，实际 %d 条", len(back.Messages))
	}
	if len(back.Messages[1].ToolCalls) != 1 || back.Messages[1].ToolCalls[0].Result != "已加入" {
		t.Fatalf("工具调用应保留：%+v", back.Messages[1].ToolCalls)
	}
}

// timeBase is a fixed moment, so that the order of the sessions does not
// depend on the clock.
func timeBase(seconds int) time.Time {
	return time.Unix(int64(seconds), 0).UTC()
}

// jsonOf is the JSON of a value, for the tests that build arguments.
func jsonOf(value any) string {
	raw, err := json.Marshal(value)
	if err != nil {
		return "{}"
	}
	return string(raw)
}
