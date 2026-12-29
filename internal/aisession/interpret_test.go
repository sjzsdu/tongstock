package aisession_test

import (
	"context"
	"strings"
	"testing"

	"github.com/sjzsdu/tongstock/internal/aisession"
	"github.com/sjzsdu/tongstock/internal/llm"
)

// TestKeepReadingKeepsTheDataAndTheAnswer: a reading is kept as a
// conversation that holds the data that was read and the answer, so that
// the reader can go on asking about the same data.
func TestKeepReadingKeepsTheDataAndTheAnswer(t *testing.T) {
	provider := llm.NewFakeProvider("fake")
	provider.QueueComplete(llm.Response{Text: "这次竞价买盘明显更主动。"}, nil)

	store := aisession.NewMemoryStore()
	manager := aisession.NewManager(store, nil, provider)
	ctx := context.Background()

	reading, err := manager.Interpret(ctx, "股票昨收价：1435.000", "这次集合竞价说明什么？")
	if err != nil {
		t.Fatalf("解读失败: %v", err)
	}
	if !strings.Contains(reading.Text, "买盘明显更主动") {
		t.Fatalf("解读应是模型的答复，实际 %q", reading.Text)
	}

	sessionID, err := manager.KeepReading(ctx, "解读 · 600519 集合竞价", "股票昨收价：1435.000", "这次集合竞价说明什么？", reading)
	if err != nil {
		t.Fatalf("保存解读会话失败: %v", err)
	}
	if sessionID == "" {
		t.Fatal("解读应落成一个会话")
	}

	session, err := manager.Load(ctx, sessionID)
	if err != nil {
		t.Fatalf("读取会话失败: %v", err)
	}
	if session.Title != "解读 · 600519 集合竞价" {
		t.Fatalf("会话名应是解读的名字，实际 %q", session.Title)
	}
	if len(session.Messages) != 2 {
		t.Fatalf("会话应有 2 条消息，实际 %d 条", len(session.Messages))
	}
	if !strings.Contains(session.Messages[0].Content, "1435.000") {
		t.Fatalf("用户那条消息应带着数据，实际 %q", session.Messages[0].Content)
	}
	if !strings.Contains(session.Messages[0].Content, "这次集合竞价说明什么？") {
		t.Fatalf("用户那条消息应带着问题，实际 %q", session.Messages[0].Content)
	}
	if session.Messages[1].Content != reading.Text {
		t.Fatalf("助手那条消息应是解读本身，实际 %q", session.Messages[1].Content)
	}
}

// TestKeepReadingWithoutAStoreSaysSo: there is nowhere to keep the
// conversation, and the caller is told.
func TestKeepReadingWithoutAStoreSaysSo(t *testing.T) {
	manager := aisession.NewManager(nil, nil, nil)
	if _, err := manager.KeepReading(context.Background(), "解读", "数据", "问题", aisession.Interpretation{}); err == nil {
		t.Fatal("没有存储时应说明不能保存")
	}
}
