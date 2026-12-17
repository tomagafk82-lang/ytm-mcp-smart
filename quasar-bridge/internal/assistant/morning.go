package assistant

import (
	"context"
	"log/slog"
	"strings"
	"sync"
	"time"
	"unicode/utf8"
)

// MorningRequestTag extracts the native request tag from context when wired by main.
var MorningRequestTag func(context.Context) string

type pendingMorning struct {
	requestTag string
	trackID    string
	playFn     func(context.Context, string) error
	timer      *time.Timer
	done       bool
}

var (
	morningMu      sync.Mutex
	morningPending *pendingMorning
)

// ScheduleMorningMusic arms playback of trackID after TTS finishes for requestTag
// (via native RequestStat finished_reported) or an adaptive speech-duration fallback.
func ScheduleMorningMusic(reqTag, trackID, answerText string, playFn func(context.Context, string) error) {
	trackID = strings.TrimSpace(trackID)
	if trackID == "" || playFn == nil {
		return
	}
	CancelMorningMusic("replaced")

	// Adaptive fallback based on Russian TTS speed (~13 chars/sec), clamped to [4s, 45s].
	chars := utf8.RuneCountInString(answerText)
	sec := chars / 13
	if sec < 4 {
		sec = 4
	} else if sec > 45 {
		sec = 45
	}

	morningMu.Lock()
	p := &pendingMorning{
		requestTag: reqTag,
		trackID:    trackID,
		playFn:     playFn,
	}
	p.timer = time.AfterFunc(time.Duration(sec)*time.Second, func() {
		triggerMorningPlayback(p, "adaptive_fallback")
	})
	morningPending = p
	morningMu.Unlock()
	slog.Info("morning_music_scheduled", "request", reqTag, "track_id", trackID, "fallback_sec", sec)
}

// NotifyTTSFinished triggers pending morning music only when requestTag matches
// the armed request (preventing late or unrelated RequestStat events from misfiring).
func NotifyTTSFinished(reqTag string, finished bool, canceled bool) {
	morningMu.Lock()
	p := morningPending
	morningMu.Unlock()
	if p == nil {
		return
	}
	if p.requestTag != "" && reqTag != p.requestTag {
		return
	}
	if canceled {
		CancelMorningMusic("tts_canceled")
		return
	}
	if finished {
		slog.Info("morning_tts_finished_signal", "request", reqTag)
		triggerMorningPlayback(p, "native_request_stat")
	}
}

// CancelMorningMusic aborts any pending morning music (e.g. on "Стоп" or user interruption).
func CancelMorningMusic(reason string) {
	morningMu.Lock()
	p := morningPending
	if p != nil && !p.done {
		p.done = true
		if p.timer != nil {
			p.timer.Stop()
		}
		morningPending = nil
		morningMu.Unlock()
		slog.Info("morning_music_canceled", "reason", reason)
		return
	}
	morningMu.Unlock()
}

func triggerMorningPlayback(target *pendingMorning, source string) {
	morningMu.Lock()
	if morningPending != target || target.done {
		morningMu.Unlock()
		return
	}
	target.done = true
	if target.timer != nil {
		target.timer.Stop()
	}
	morningPending = nil
	tid := target.trackID
	fn := target.playFn
	morningMu.Unlock()

	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	defer cancel()
	if err := fn(ctx, tid); err != nil {
		slog.Warn("morning_music_play_failed", "track_id", tid, "source", source, "error", err)
		return
	}
	slog.Info("morning_music_started", "track_id", tid, "source", source)
}
