package llm

import (
	"context"
	"encoding/json/v2"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"
	"time"
)

func TestCopilotAutoRouteCacheAndRetryOn401(t *testing.T) {
	var autoCalls atomic.Int32
	var respCalls atomic.Int32

	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("Authorization") != "Bearer gho_test" {
			http.Error(w, "bad auth", http.StatusUnauthorized)
			return
		}
		switch r.URL.Path {
		case "/auto":
			n := autoCalls.Add(1)
			tok := "sess-1"
			if n > 1 {
				tok = "sess-2"
			}
			_ = json.MarshalWrite(w, map[string]any{
				"selected_model": map[string]any{"id": "mai-code-2-flash"},
				"session_token":  tok,
				"expires_at":     time.Now().Add(24 * time.Hour).Unix(),
			})
		case "/responses":
			n := respCalls.Add(1)
			if n == 2 && r.Header.Get("Copilot-Session-Token") == "sess-1" {
				http.Error(w, "session expired", http.StatusUnauthorized)
				return
			}
			w.Header().Set("Content-Type", "text/event-stream")
			_, _ = w.Write([]byte("data: {\"type\":\"response.completed\",\"response\":{\"status\":\"completed\",\"output\":[{\"type\":\"function_call\",\"status\":\"completed\",\"call_id\":\"call_1\",\"name\":\"play_music\",\"arguments\":\"{\\\"query\\\":\\\"test\\\"}\"}]}}\n\n"))
		default:
			http.NotFound(w, r)
		}
	}))
	defer srv.Close()

	c := &Client{
		BaseURL:     srv.URL,
		Model:       "fast",
		API:         "copilot",
		AccessToken: func(context.Context) (string, error) { return "gho_test", nil },
		HTTP:        srv.Client(),
	}
	tools := []Tool{{Type: "function", Function: Function{Name: "play_music", Parameters: map[string]any{"type": "object"}}}}

	m1, err := c.Chat(context.Background(), []Message{{Role: "user", Content: "включи музыку"}}, tools)
	if err != nil || len(m1.ToolCalls) != 1 || m1.ToolCalls[0].Function.Name != "play_music" {
		t.Fatalf("call1 failed: err=%v msg=%+v", err, m1)
	}
	if autoCalls.Load() != 1 {
		t.Fatalf("expected 1 /auto call, got %d", autoCalls.Load())
	}

	m2, err := c.Chat(context.Background(), []Message{{Role: "user", Content: "включи другую"}}, tools)
	if err != nil || len(m2.ToolCalls) != 1 {
		t.Fatalf("call2 failed: err=%v msg=%+v", err, m2)
	}
	if autoCalls.Load() != 2 || respCalls.Load() != 3 {
		t.Fatalf("expected 2 autoCalls and 3 respCalls, got %d and %d", autoCalls.Load(), respCalls.Load())
	}
}

func TestCopilotFallbackOnErrorsAndOffline(t *testing.T) {
	fbSrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_ = json.MarshalWrite(w, map[string]any{
			"choices": []any{
				map[string]any{
					"finish_reason": "stop",
					"message":       map[string]any{"role": "assistant", "content": "Ответ резервной модели"},
				},
			},
		})
	}))
	defer fbSrv.Close()

	for _, code := range []int{http.StatusUnauthorized, http.StatusForbidden, http.StatusTooManyRequests, http.StatusBadGateway, http.StatusServiceUnavailable} {
		primarySrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			http.Error(w, "err", code)
		}))
		c := &Client{
			BaseURL:     primarySrv.URL,
			Model:       "gpt-4.1",
			API:         "copilot",
			AccessToken: func(context.Context) (string, error) { return "gho_secret_token_never_leak", nil },
			HTTP:        primarySrv.Client(),
			Fallback: &Client{
				BaseURL: fbSrv.URL,
				Model:   "gemini-3.5-flash-lite",
				APIKey:  "fb-key",
				API:     "chat_completions",
				HTTP:    fbSrv.Client(),
			},
		}
		m, err := c.Chat(context.Background(), []Message{{Role: "user", Content: "привет"}}, nil)
		primarySrv.Close()
		if err != nil || m.Content != "Ответ резервной модели" {
			t.Fatalf("code=%d: expected fallback reply, got err=%v content=%q", code, err, m.Content)
		}
		// Without fallback, ensure token is never leaked in error
		c.Fallback = nil
		_, err = c.Chat(context.Background(), []Message{{Role: "user", Content: "привет"}}, nil)
		if err == nil || strings.Contains(err.Error(), "gho_secret_token_never_leak") {
			t.Fatalf("code=%d: expected non-leaking error, got %v", code, err)
		}
	}

	// Transport / offline error -> fallback
	deadSrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {}))
	deadURL := deadSrv.URL
	deadSrv.Close()
	cOffline := &Client{
		BaseURL:     deadURL,
		Model:       "fast",
		API:         "copilot",
		AccessToken: func(context.Context) (string, error) { return "gho_test", nil },
		Fallback: &Client{
			BaseURL: fbSrv.URL,
			Model:   "gemini-3.5-flash-lite",
			APIKey:  "fb-key",
			API:     "chat_completions",
			HTTP:    fbSrv.Client(),
		},
	}
	m, err := cOffline.Chat(context.Background(), []Message{{Role: "user", Content: "привет"}}, nil)
	if err != nil || m.Content != "Ответ резервной модели" {
		t.Fatalf("offline: expected fallback reply, got err=%v content=%q", err, m.Content)
	}
}
