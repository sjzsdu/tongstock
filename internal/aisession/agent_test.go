package aisession_test

import (
	"context"
	"encoding/json"
	"errors"
	"strings"
	"testing"

	"github.com/sjzsdu/tongstock/internal/aisession"
	"github.com/sjzsdu/tongstock/internal/llm"
)

// fakeCatalog builds a catalog with one tool that records what it was
// called with.
func fakeCatalog(t *testing.T, permission aisession.Permission, calls *[]map[string]any) *aisession.Catalog {
	t.Helper()
	catalog := aisession.NewCatalog()
	err := catalog.Register(aisession.Tool{
		Name:        "add_watchlist",
		Title:       "加入自选股",
		Description: "把一只股票加入自选股",
		Parameters:  json.RawMessage(`{"type":"object","properties":{"code":{"type":"string"}}}`),
		Permission:  permission,
		Handler: func(ctx aisession.Context, args map[string]any) (aisession.Result, error) {
			*calls = append(*calls, args)
			return aisession.Result{Summary: "已加入自选股"}, nil
		},
	})
	if err != nil {
		t.Fatalf("注册工具失败: %v", err)
	}
	return catalog
}

// toolCallResponse is one answer of the model that asks for a tool.
func toolCallResponse(name, args string) llm.Response {
	return llm.Response{
		FinishReason: llm.FinishReasonToolCalls,
		ToolCalls: []llm.ToolCall{{
			ID:        "call-1",
			Name:      name,
			Arguments: json.RawMessage(args),
		}},
	}
}

// TestAgentRunsTheToolTheModelAsksFor is the heart of the assistant: the
// model asks for a tool, the tool runs, and the model gets the result
// back before it answers.
func TestAgentRunsTheToolTheModelAsksFor(t *testing.T) {
	var calls []map[string]any
	catalog := fakeCatalog(t, aisession.PermWrite, &calls)
	provider := llm.NewFakeProvider("fake")
	provider.QueueComplete(toolCallResponse("add_watchlist", `{"code":"600519"}`), nil)
	provider.QueueComplete(llm.Response{Text: "已经把贵州茅台加入自选股了。"}, nil)

	agent := &aisession.Agent{
		Provider: provider,
		Catalog:  catalog,
		Session:  aisession.Session{ID: "s1"},
	}
	var events []aisession.Event
	result, err := agent.Run(context.Background(), "把贵州茅台加入自选", func(e aisession.Event) {
		events = append(events, e)
	})
	if err != nil {
		t.Fatalf("运行失败: %v", err)
	}
	if len(calls) != 1 {
		t.Fatalf("工具应被调用 1 次，实际 %d 次", len(calls))
	}
	if got := calls[0]["code"]; got != "600519" {
		t.Fatalf("工具收到的代码应是 600519，实际 %v", got)
	}
	if !strings.Contains(result.Text, "加入自选股") {
		t.Fatalf("最终答复应提到加入自选股，实际 %q", result.Text)
	}

	// The second request must carry the tool's result back to the model.
	requests := provider.Requests()
	if len(requests) != 2 {
		t.Fatalf("模型应被调用 2 次，实际 %d 次", len(requests))
	}
	second := requests[1]
	found := false
	for _, message := range second.Messages {
		if message.Role == llm.RoleTool && strings.Contains(message.Content, "已加入自选股") {
			found = true
		}
	}
	if !found {
		t.Fatalf("第二次请求应带上工具结果，实际消息 %d 条", len(second.Messages))
	}

	// The events must show the work: the call starts and ends.
	sawStart, sawDone := false, false
	for _, event := range events {
		switch event.Kind {
		case aisession.EventToolStart:
			sawStart = true
		case aisession.EventToolDone:
			sawDone = true
			if event.Call.Status != aisession.ToolStatusDone {
				t.Fatalf("工具状态应是 done，实际 %s", event.Call.Status)
			}
		}
	}
	if !sawStart || !sawDone {
		t.Fatalf("事件应包含工具开始与结束，start=%v done=%v", sawStart, sawDone)
	}
}

// TestAgentWaitsForTheUserBeforeADestructiveCall: a call that removes
// something runs only after the user says so.
func TestAgentWaitsForTheUserBeforeADestructiveCall(t *testing.T) {
	var calls []map[string]any
	catalog := fakeCatalog(t, aisession.PermDestructive, &calls)
	provider := llm.NewFakeProvider("fake")
	provider.QueueComplete(toolCallResponse("add_watchlist", `{"code":"600519"}`), nil)
	provider.QueueComplete(llm.Response{Text: "已按你的确认移除了。"}, nil)

	approved := false
	agent := &aisession.Agent{
		Provider: provider,
		Catalog:  catalog,
		Session:  aisession.Session{ID: "s1"},
		Approver: func(ctx context.Context, call aisession.ToolCall) (bool, error) {
			return approved, nil
		},
	}
	result, err := agent.Run(context.Background(), "把贵州茅台移出自选", nil)
	if err != nil {
		t.Fatalf("运行失败: %v", err)
	}
	if len(calls) != 0 {
		t.Fatalf("用户没有确认时工具不应运行，实际运行了 %d 次", len(calls))
	}
	if !strings.Contains(result.Text, "已按你的确认移除了") {
		t.Fatalf("最终答复应是模型的答复，实际 %q", result.Text)
	}

	// The tool's result must tell the model the call was skipped.
	requests := provider.Requests()
	skipped := false
	for _, message := range requests[1].Messages {
		if message.Role == llm.RoleTool && strings.Contains(message.Content, "没有确认") {
			skipped = true
		}
	}
	if !skipped {
		t.Fatal("模型应被告知这次调用被跳过")
	}
}

// TestAgentRunsADestructiveCallAfterApproval: the user's word lets the
// call run.
func TestAgentRunsADestructiveCallAfterApproval(t *testing.T) {
	var calls []map[string]any
	catalog := fakeCatalog(t, aisession.PermDestructive, &calls)
	provider := llm.NewFakeProvider("fake")
	provider.QueueComplete(toolCallResponse("add_watchlist", `{"code":"600519"}`), nil)
	provider.QueueComplete(llm.Response{Text: "已经移除了。"}, nil)

	agent := &aisession.Agent{
		Provider: provider,
		Catalog:  catalog,
		Session:  aisession.Session{ID: "s1"},
		Approver: func(ctx context.Context, call aisession.ToolCall) (bool, error) {
			return true, nil
		},
	}
	if _, err := agent.Run(context.Background(), "把贵州茅台移出自选", nil); err != nil {
		t.Fatalf("运行失败: %v", err)
	}
	if len(calls) != 1 {
		t.Fatalf("用户确认后工具应运行 1 次，实际 %d 次", len(calls))
	}
}

// TestAgentRefusesADestructiveCallWithoutAnApprover: with nobody to ask,
// the assistant removes nothing.
func TestAgentRefusesADestructiveCallWithoutAnApprover(t *testing.T) {
	var calls []map[string]any
	catalog := fakeCatalog(t, aisession.PermDestructive, &calls)
	provider := llm.NewFakeProvider("fake")
	provider.QueueComplete(toolCallResponse("add_watchlist", `{"code":"600519"}`), nil)
	provider.QueueComplete(llm.Response{Text: "好的。"}, nil)

	agent := &aisession.Agent{Provider: provider, Catalog: catalog, Session: aisession.Session{ID: "s1"}}
	if _, err := agent.Run(context.Background(), "移出自选", nil); err != nil {
		t.Fatalf("运行失败: %v", err)
	}
	if len(calls) != 0 {
		t.Fatalf("没有审批人时工具不应运行，实际运行了 %d 次", len(calls))
	}
}

// TestAgentReportsAnUnknownTool: a call the catalog does not hold fails
// with a word the model can act on.
func TestAgentReportsAnUnknownTool(t *testing.T) {
	var calls []map[string]any
	catalog := fakeCatalog(t, aisession.PermWrite, &calls)
	provider := llm.NewFakeProvider("fake")
	provider.QueueComplete(toolCallResponse("sell_everything", `{}`), nil)
	provider.QueueComplete(llm.Response{Text: "这个功能我没有。"}, nil)

	agent := &aisession.Agent{Provider: provider, Catalog: catalog, Session: aisession.Session{ID: "s1"}}
	result, err := agent.Run(context.Background(), "把股票都卖了", nil)
	if err != nil {
		t.Fatalf("运行失败: %v", err)
	}
	if len(result.Calls) != 1 {
		t.Fatalf("应记录 1 次调用，实际 %d 次", len(result.Calls))
	}
	if result.Calls[0].Status != aisession.ToolStatusFailed {
		t.Fatalf("未知工具的状态应是 failed，实际 %s", result.Calls[0].Status)
	}
	if !strings.Contains(result.Calls[0].Error, "sell_everything") {
		t.Fatalf("失败原因应说出工具名，实际 %q", result.Calls[0].Error)
	}
}

// TestAgentReportsAFailingTool: the model is told what went wrong.
func TestAgentReportsAFailingTool(t *testing.T) {
	catalog := aisession.NewCatalog()
	err := catalog.Register(aisession.Tool{
		Name:       "add_watchlist",
		Title:      "加入自选股",
		Permission: aisession.PermWrite,
		Handler: func(ctx aisession.Context, args map[string]any) (aisession.Result, error) {
			return aisession.Result{}, errors.New("代码无效")
		},
	})
	if err != nil {
		t.Fatalf("注册工具失败: %v", err)
	}
	provider := llm.NewFakeProvider("fake")
	provider.QueueComplete(toolCallResponse("add_watchlist", `{"code":"x"}`), nil)
	provider.QueueComplete(llm.Response{Text: "这个代码找不到。"}, nil)

	agent := &aisession.Agent{Provider: provider, Catalog: catalog, Session: aisession.Session{ID: "s1"}}
	result, err := agent.Run(context.Background(), "加入自选", nil)
	if err != nil {
		t.Fatalf("运行失败: %v", err)
	}
	if result.Calls[0].Status != aisession.ToolStatusFailed {
		t.Fatalf("失败工具的状态应是 failed，实际 %s", result.Calls[0].Status)
	}
	if !strings.Contains(result.Calls[0].Error, "代码无效") {
		t.Fatalf("失败原因应保留工具的话，实际 %q", result.Calls[0].Error)
	}
}

// TestAgentStopsAfterTooManyToolRounds: a model that keeps calling tools
// is stopped, and the user is told.
func TestAgentStopsAfterTooManyToolRounds(t *testing.T) {
	var calls []map[string]any
	catalog := fakeCatalog(t, aisession.PermWrite, &calls)
	provider := llm.NewFakeProvider("fake")
	for i := 0; i < 10; i++ {
		provider.QueueComplete(toolCallResponse("add_watchlist", `{"code":"600519"}`), nil)
	}
	agent := &aisession.Agent{
		Provider:  provider,
		Catalog:   catalog,
		Session:   aisession.Session{ID: "s1"},
		MaxRounds: 3,
	}
	result, err := agent.Run(context.Background(), "一直加", nil)
	if err != nil {
		t.Fatalf("运行失败: %v", err)
	}
	if len(calls) != 3 {
		t.Fatalf("工具应被调用 3 次（上限），实际 %d 次", len(calls))
	}
	if !strings.Contains(result.Text, "先停") {
		t.Fatalf("最终答复应说明这一轮停下了，实际 %q", result.Text)
	}
}
