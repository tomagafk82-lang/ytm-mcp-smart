package assistant

import (
	"context"
	"encoding/json/v2"
	"log/slog"
	"os"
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

	// Conservative fallback so native RequestStat (finished_reported=true) wins
	// reliably and music never talks over the final seconds of a long briefing.
	chars := utf8.RuneCountInString(answerText)
	sec := chars/9 + 12
	if sec < 15 {
		sec = 15
	} else if sec > 110 {
		sec = 110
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
	prewarmMorningTrackAsync(trackID)
	slog.Info("morning_music_scheduled", "request", reqTag, "track_id", trackID, "fallback_sec", sec)
}

// prewarmMorningTrackAsync resolves and caches the morning track stream while
// Alice is speaking the briefing, so playback begins within ~0.4s of speech end.
func prewarmMorningTrackAsync(trackID string) {
	if strings.TrimSpace(trackID) == "" {
		return
	}
	sock := strings.TrimSpace(os.Getenv("QUASAR_YTM_SOCK"))
	if sock == "" {
		sock = defaultYTMSockPath
	}
	go func() {
		ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
		defer cancel()
		y := &YTMPlayback{SockPath: sock}
		_, _ = y.callSocket(ctx, map[string]any{"action": "prewarm_track", "query": trackID}, 1500*time.Millisecond)
	}()
}

// stripMorningPendingMusic extracts pending_music_id from a morning_briefing tool
// payload and removes it from the JSON passed back to the LLM so the model does
// not call play_music prematurely before speaking the morning briefing.
func stripMorningPendingMusic(raw string) (string, string) {
	payload := parseToolPayload(raw)
	if payload == nil {
		return raw, ""
	}
	tid, _ := payload["pending_music_id"].(string)
	tid = strings.TrimSpace(tid)
	if tid == "" {
		return raw, ""
	}
	// Never overwrite a truncated wrapper with a minimal parsed stub that lacks weather/news!
	if _, hasFull := payload["status"]; !hasFull {
		return raw, tid
	}
	delete(payload, "pending_music_id")
	payload["music_auto_scheduled"] = true
	payload["music_instruction"] = "НЕ вызывай play_music! Утренняя музыка уже запланирована системой и включится автоматически сразу после того, как ты закончишь говорить сводку."
	cleaned, err := json.Marshal(payload)
	if err != nil {
		return raw, tid
	}
	return string(cleaned), tid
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
