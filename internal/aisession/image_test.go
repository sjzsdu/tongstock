package aisession_test

import (
	"context"
	"os"
	"testing"

	"github.com/sjzsdu/tongstock/internal/aisession"
	"github.com/sjzsdu/tongstock/internal/llm"
)

// The picture the user gave is shown to the model with the words: the
// model is the one that has to read the stock out of it.
func TestTheModelIsShownThePictureTheUserGave(t *testing.T) {
	var calls []map[string]any
	catalog := fakeCatalog(t, aisession.PermRead, &calls)
	provider := llm.NewFakeProvider("fake")
	provider.QueueComplete(llm.Response{Text: "图里是贵州茅台。"}, nil)

	agent := &aisession.Agent{
		Provider: provider,
		Catalog:  catalog,
		Session:  aisession.Session{ID: "s1"},
		ImageLoader: func(path string) (llm.Image, error) {
			return llm.Image{Mime: "image/png", Data: []byte{7, 7, 7}}, nil
		},
	}
	result, err := agent.Run(context.Background(), "这图里是哪只股票？", func(aisession.Event) {}, "/tmp/shot.png")
	if err != nil {
		t.Fatalf("运行失败: %v", err)
	}
	if len(result.Messages) == 0 {
		t.Fatal("这一轮没有留下消息")
	}
	user := result.Messages[0]
	if len(user.Images) != 1 || user.Images[0] != "/tmp/shot.png" {
		t.Fatalf("消息里的图片 = %v", user.Images)
	}

	request, ok := provider.LastRequest()
	if !ok {
		t.Fatal("模型没有收到请求")
	}
	var withImage bool
	for _, message := range request.Messages {
		if message.Role == llm.RoleUser && len(message.Images) == 1 {
			withImage = true
			if len(message.Images[0].Data) != 3 {
				t.Fatalf("模型收到的图片 = %v", message.Images[0])
			}
		}
	}
	if !withImage {
		t.Fatalf("模型没有看到图片；请求 %+v", request.Messages)
	}
}

// A picture that cannot be read does not stop the turn: the words are
// still worth reading.
func TestAPictureThatCannotBeReadDoesNotStopTheTurn(t *testing.T) {
	var calls []map[string]any
	catalog := fakeCatalog(t, aisession.PermRead, &calls)
	provider := llm.NewFakeProvider("fake")
	provider.QueueComplete(llm.Response{Text: "我先看看。"}, nil)

	agent := &aisession.Agent{
		Provider: provider,
		Catalog:  catalog,
		Session:  aisession.Session{ID: "s1"},
		ImageLoader: func(path string) (llm.Image, error) {
			return llm.Image{}, os.ErrNotExist
		},
	}
	result, err := agent.Run(context.Background(), "这图里是哪只股票？", func(aisession.Event) {}, "/tmp/gone.png")
	if err != nil {
		t.Fatalf("运行失败: %v", err)
	}
	if result.Text == "" {
		t.Fatal("这一轮没有回答")
	}
	request, _ := provider.LastRequest()
	for _, message := range request.Messages {
		if message.Role == llm.RoleUser && len(message.Images) != 0 {
			t.Fatalf("读不出来的图片不该发给模型；请求 %+v", request.Messages)
		}
	}
}

// The manager keeps the pictures of a turn in the conversation, so that a
// conversation opened again still has them.
func TestTheManagerKeepsThePicturesOfATurn(t *testing.T) {
	var calls []map[string]any
	catalog := fakeCatalog(t, aisession.PermRead, &calls)
	provider := llm.NewFakeProvider("fake")
	provider.QueueComplete(llm.Response{Text: "图里是贵州茅台。"}, nil)

	manager := aisession.NewManager(aisession.NewMemoryStore(), catalog, provider)
	session, err := manager.Session(context.Background(), "")
	if err != nil {
		t.Fatalf("建会话失败: %v", err)
	}
	result, err := manager.Turn(context.Background(), session, "这图里是哪只股票？", func(aisession.Event) {}, "/tmp/shot.png")
	if err != nil {
		t.Fatalf("这一轮失败: %v", err)
	}
	if len(result.Messages) == 0 || len(result.Messages[0].Images) != 1 {
		t.Fatalf("这一轮的消息 = %+v", result.Messages)
	}
	saved, err := manager.Load(context.Background(), session.ID)
	if err != nil {
		t.Fatalf("读会话失败: %v", err)
	}
	if len(saved.Messages) == 0 {
		t.Fatal("会话里没有消息")
	}
	if len(saved.Messages[0].Images) != 1 {
		t.Fatalf("会话里的图片 = %v", saved.Messages[0].Images)
	}
}
