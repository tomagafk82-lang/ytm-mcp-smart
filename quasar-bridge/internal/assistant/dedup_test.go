package assistant

import (
	"testing"

	"github.com/skrashevich/quasar-bridge/internal/llm"
)

func TestPlaybackDeduplicationAndConfidenceGating(t *testing.T) {
	key := playbackDedupKey("mcp__ytm__play_music_e1515c02", `{"query":"гимн"}`)
	msg := llm.Message{Role: "tool", Content: `{"content":["{\"status\":\"playing\",\"title\":\"Гимн России\",\"confidence\":\"high\"}"]}`}
	storeRecentPlayback(key, msg)

	got, ok := lookupRecentPlayback(key)
	if !ok || got.Content != msg.Content {
		t.Fatalf("expected cached playback entry, got ok=%v msg=%+v", ok, got)
	}
	if reply, ok := fastPlaybackToolReply("mcp__ytm__play_music_e1515c02", msg.Content); !ok || reply != "Включаю Гимн России" {
		t.Fatalf("unexpected fastPlaybackToolReply for high confidence: ok=%v reply=%q", ok, reply)
	}

	// Medium/low confidence or not_found must NOT skip 2nd LLM round
	lowMsg := `{"content":["{\"status\":\"playing\",\"title\":\"Что-то похожее\",\"confidence\":\"low\"}"]}`
	if _, ok := fastPlaybackToolReply("mcp__ytm__play_music_e1515c02", lowMsg); ok {
		t.Fatalf("expected low confidence to NOT skip 2nd LLM round")
	}
	notFoundMsg := `{"content":["{\"status\":\"not_found\",\"confidence\":\"low\"}"]}`
	if _, ok := fastPlaybackToolReply("mcp__ytm__play_music_e1515c02", notFoundMsg); ok {
		t.Fatalf("expected not_found to NOT skip 2nd LLM round")
	}
}
