package assistant

import (
	"context"
	"strings"
	"sync/atomic"
	"testing"
)

func TestMorningMusicRequestTagCorrelationAndCancel(t *testing.T) {
	var played atomic.Int32
	ScheduleMorningMusic("req11111", "trackABC", "Доброе утро! Погода отличная.", func(context.Context, string) error {
		played.Add(1)
		return nil
	})

	// Mismatched requestTag must be ignored
	NotifyTTSFinished("other999", true, false)
	if played.Load() != 0 {
		t.Fatalf("expected mismatched requestTag to be ignored")
	}

	// Matching requestTag triggers playback once
	NotifyTTSFinished("req11111", true, false)
	if played.Load() != 1 {
		t.Fatalf("expected matching requestTag to trigger playback once, got %d", played.Load())
	}

	// Arm again and cancel via CancelMorningMusic
	ScheduleMorningMusic("req22222", "trackXYZ", "Доброе утро!", func(context.Context, string) error {
		played.Add(1)
		return nil
	})
	CancelMorningMusic("stop_command")
	NotifyTTSFinished("req22222", true, false)
	if played.Load() != 1 {
		t.Fatalf("expected canceled morning music not to play")
	}
}

func TestStripMorningPendingMusicHidesTrackIDFromLLM(t *testing.T) {
	raw := `{"status":"ok","pending_music_id":"hCJi7f7YxPU","music_title":"Morning Jazz"}`
	cleaned, tid := stripMorningPendingMusic(raw)
	if tid != "hCJi7f7YxPU" {
		t.Fatalf("expected track ID hCJi7f7YxPU, got %q", tid)
	}
	if strings.Contains(cleaned, "hCJi7f7YxPU") || strings.Contains(cleaned, "pending_music_id") {
		t.Fatalf("expected pending_music_id to be stripped before LLM sees it, got %s", cleaned)
	}
	if !strings.Contains(cleaned, "music_auto_scheduled") {
		t.Fatalf("expected music_auto_scheduled hint in cleaned payload, got %s", cleaned)
	}

	// Truncated wrapper must keep original text instead of collapsing into an empty stub.
	trunc := `{"truncated":true,"text":"{\"weather\":{\"now_c\":-4},\"pending_music_id\":\"abc12345678\""}`
	cleanedTrunc, tid2 := stripMorningPendingMusic(trunc)
	if tid2 != "abc12345678" || cleanedTrunc != trunc {
		t.Fatalf("expected truncated wrapper preserved with tid=abc12345678, got tid=%q cleaned=%s", tid2, cleanedTrunc)
	}
}
