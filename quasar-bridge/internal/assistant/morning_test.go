package assistant

import (
	"context"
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
