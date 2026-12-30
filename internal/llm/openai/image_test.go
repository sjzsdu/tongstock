package openai

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/sjzsdu/tongstock/internal/llm"
)

// A picture the user gave goes with the words: the request carries it as
// a part of the message, so that the model reads the picture and the
// question together.
func TestCompleteSendsThePicturesWithTheWords(t *testing.T) {
	var body map[string]any
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_ = json.NewDecoder(r.Body).Decode(&body)
		serveJSON(w, 200, map[string]any{
			"id":    "chatcmpl-image",
			"model": "test-model",
			"choices": []any{map[string]any{
				"index":         0,
				"message":       map[string]any{"role": "assistant", "content": "贵州茅台"},
				"finish_reason": "stop",
			}},
		})
	}))
	defer srv.Close()

	p := newTestProvider(t, srv.URL, nil)
	req := helloRequest()
	req.Messages[0].Images = []llm.Image{{Mime: "image/png", Data: []byte{1, 2, 3}}}
	if _, err := p.Complete(context.Background(), req); err != nil {
		t.Fatalf("Complete() error: %v", err)
	}

	messages, _ := body["messages"].([]any)
	if len(messages) != 1 {
		t.Fatalf("messages = %v", body["messages"])
	}
	message, _ := messages[0].(map[string]any)
	parts, ok := message["content"].([]any)
	if !ok {
		t.Fatalf("content = %v, want the parts of a message with a picture", message["content"])
	}
	if len(parts) != 2 {
		t.Fatalf("parts = %v, want the words and the picture", parts)
	}
	text, _ := parts[0].(map[string]any)
	if text["type"] != "text" || text["text"] != helloRequest().Messages[0].Content {
		t.Errorf("first part = %v", text)
	}
	picture, _ := parts[1].(map[string]any)
	if picture["type"] != "image_url" {
		t.Fatalf("second part = %v", picture)
	}
	url, _ := picture["image_url"].(map[string]any)
	want := "data:image/png;base64," + base64.StdEncoding.EncodeToString([]byte{1, 2, 3})
	if url["url"] != want {
		t.Errorf("picture = %v, want %v", url["url"], want)
	}
}

// A message without a picture keeps its words as words: some gateways
// read a message of parts differently.
func TestCompleteKeepsTheWordsOfAPlainMessage(t *testing.T) {
	var body map[string]any
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_ = json.NewDecoder(r.Body).Decode(&body)
		serveJSON(w, 200, map[string]any{
			"id":    "chatcmpl-plain",
			"model": "test-model",
			"choices": []any{map[string]any{
				"index":         0,
				"message":       map[string]any{"role": "assistant", "content": "ok"},
				"finish_reason": "stop",
			}},
		})
	}))
	defer srv.Close()

	p := newTestProvider(t, srv.URL, nil)
	if _, err := p.Complete(context.Background(), helloRequest()); err != nil {
		t.Fatalf("Complete() error: %v", err)
	}
	messages, _ := body["messages"].([]any)
	message, _ := messages[0].(map[string]any)
	if _, ok := message["content"].(string); !ok {
		t.Fatalf("content = %v, want the words", message["content"])
	}
}
