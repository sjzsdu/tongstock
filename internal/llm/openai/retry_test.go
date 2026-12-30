package openai

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"sync/atomic"
	"testing"

	"github.com/sjzsdu/tongstock/internal/llm"
)

// The gateway gives a request to one of several upstream channels, and one
// of them may refuse this account for a reason that has nothing to do with
// the request. Another attempt usually finds a channel that works, so the
// reader gets his reading instead of an error about a subscription he
// never had.
func TestCompleteTriesAnotherChannelWhenOneRefuses(t *testing.T) {
	var calls int32
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if atomic.AddInt32(&calls, 1) == 1 {
			w.Header().Set("Content-Type", "application/json")
			w.WriteHeader(http.StatusBadRequest)
			_, _ = w.Write([]byte(`{"error":{"message":"Your account does not have a valid AgentPlan subscription"}}`))
			return
		}
		serveJSON(w, 200, map[string]any{
			"id":    "chatcmpl-retry",
			"model": "test-model",
			"choices": []any{map[string]any{
				"index":         0,
				"message":       map[string]any{"role": "assistant", "content": "好了"},
				"finish_reason": "stop",
			}},
		})
	}))
	defer srv.Close()

	p := newTestProvider(t, srv.URL, nil)
	got, err := p.Complete(context.Background(), helloRequest())
	if err != nil {
		t.Fatalf("Complete() error: %v", err)
	}
	if got.Text != "好了" {
		t.Fatalf("text = %q", got.Text)
	}
	if n := atomic.LoadInt32(&calls); n != 2 {
		t.Fatalf("requests = %d, want 2", n)
	}
}

// A key that is wrong stays wrong: another attempt says the same, so the
// failure is reported at once.
func TestCompleteDoesNotTryAgainWhenTheKeyIsWrong(t *testing.T) {
	var calls int32
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		atomic.AddInt32(&calls, 1)
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusUnauthorized)
		_, _ = w.Write([]byte(`{"error":{"message":"invalid api key"}}`))
	}))
	defer srv.Close()

	p := newTestProvider(t, srv.URL, nil)
	_, err := p.Complete(context.Background(), helloRequest())
	if err == nil {
		t.Fatal("expected an error")
	}
	if !errors.Is(err, llm.ErrAuth) {
		t.Fatalf("errors.Is(err, llm.ErrAuth) = false; err = %v", err)
	}
	if n := atomic.LoadInt32(&calls); n != 1 {
		t.Fatalf("requests = %d, want 1", n)
	}
}

// The stream path shares the same attempt logic: a channel that refuses
// the account is another channel's turn.
func TestStreamTriesAnotherChannelWhenOneRefuses(t *testing.T) {
	var calls int32
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if atomic.AddInt32(&calls, 1) == 1 {
			w.Header().Set("Content-Type", "application/json")
			w.WriteHeader(http.StatusBadRequest)
			_, _ = w.Write([]byte(`{"error":{"message":"Your account does not have a valid AgentPlan subscription"}}`))
			return
		}
		w.Header().Set("Content-Type", "text/event-stream")
		_, _ = w.Write([]byte("data: {\"id\":\"1\",\"choices\":[{\"index\":0,\"delta\":{\"content\":\"好\"}}]}\n\ndata: [DONE]\n\n"))
	}))
	defer srv.Close()

	p := newTestProvider(t, srv.URL, nil)
	stream, err := p.Stream(context.Background(), helloRequest())
	if err != nil {
		t.Fatalf("Stream() error: %v", err)
	}
	defer stream.Close()
	if n := atomic.LoadInt32(&calls); n != 2 {
		t.Fatalf("requests = %d, want 2", n)
	}
}
