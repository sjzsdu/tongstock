package desktop

import (
	"context"
	"strings"
	"testing"

	"github.com/sjzsdu/tongstock/internal/aisession"
	"github.com/sjzsdu/tongstock/internal/llm"
	"github.com/sjzsdu/tongstock/pkg/config"
)

// interpretTestFacade makes a facade that has a model to ask and a place
// to keep the conversations.
func interpretTestFacade(t *testing.T) *Facade {
	t.Helper()
	facade := aiTestFacade(t)
	cfg := &config.Config{}
	cfg.Agent.Enabled = true
	cfg.Agent.Model = "fake-model"
	facade.cfg = cfg
	facade.aiSessionOverride = aisession.NewMemoryStore()
	provider := llm.NewFakeProvider("fake")
	facade.llmProvider = provider
	return facade
}

// TestAReadingOpensAConversation: the reading the reader sees on the
// page is kept as a conversation, so that the reader can go on asking
// about the same data.
func TestAReadingOpensAConversation(t *testing.T) {
	facade := interpretTestFacade(t)
	provider := facade.llmProvider.(*llm.FakeProvider)
	provider.QueueComplete(llm.Response{Text: "这次竞价买盘明显更主动。"}, nil)

	out, err := facade.AIInterpret(context.Background(), "解读 · 600519 集合竞价",
		"股票昨收价：1435.000", "这次集合竞价说明什么？")
	if err != nil {
		t.Fatalf("解读失败: %v", err)
	}
	if !strings.Contains(out.Text, "买盘明显更主动") {
		t.Fatalf("解读应是模型的答复，实际 %q", out.Text)
	}
	if out.SessionID == "" {
		t.Fatal("解读应落成一个会话")
	}

	// The conversation holds the data that was read, so that a follow-up
	// question has it in front of the model.
	sessions, err := facade.AISessions(context.Background())
	if err != nil {
		t.Fatalf("读取会话列表失败: %v", err)
	}
	if len(sessions) != 1 {
		t.Fatalf("应有 1 个会话，实际 %d 个", len(sessions))
	}
	session := sessions[0]
	if session.Title != "解读 · 600519 集合竞价" {
		t.Fatalf("会话名应是解读的名字，实际 %q", session.Title)
	}
	if len(session.Messages) != 2 {
		t.Fatalf("会话应有 2 条消息，实际 %d 条", len(session.Messages))
	}
	if !strings.Contains(session.Messages[0].Content, "1435.000") {
		t.Fatalf("用户那条消息应带着数据，实际 %q", session.Messages[0].Content)
	}
	if session.Messages[1].Content != out.Text {
		t.Fatalf("助手那条消息应是解读本身，实际 %q", session.Messages[1].Content)
	}
}

// TestAReadingWithoutAModelSaysSo: there is no model to ask, and the
// page is told why instead of waiting.
func TestAReadingWithoutAModelSaysSo(t *testing.T) {
	facade := aiTestFacade(t)
	if _, err := facade.AIInterpret(context.Background(), "解读", "数据", "问题"); err == nil {
		t.Fatal("没有模型时应说明原因")
	}
}
