package assistant

import (
	"context"
	"log/slog"
	"os/exec"
	"strings"
	"sync"
	"time"
	"unicode/utf8"
)

const ytmAliceBinPath = "/data/yam/bin/ytm-alice"

type pendingMorning struct {
	trackID string
	timer   *time.Timer
	done    bool
}

var (
	morningMu      sync.Mutex
	morningPending *pendingMorning
)

// ScheduleMorningMusic arms playback of trackID after TTS finishes (via native
// RequestStat finished_reported) or an adaptive speech-duration fallback.
func ScheduleMorningMusic(trackID, answerText string) {
	trackID = strings.TrimSpace(trackID)
	if trackID == "" {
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
	p := &pendingMorning{trackID: trackID}
	p.timer = time.AfterFunc(time.Duration(sec)*time.Second, func() {
		triggerMorningPlayback(p, "adaptive_fallback")
	})
	morningPending = p
	morningMu.Unlock()
	slog.Info("morning_music_scheduled", "track_id", trackID, "fallback_sec", sec)
}

// NotifyTTSFinished triggers any pending morning music as soon as the speaker
// reports OnSoundPlayerEndTime / OnPlayerEnd, or cancels on error/cancel.
func NotifyTTSFinished(requestTag string, finished bool, canceled bool) {
	morningMu.Lock()
	p := morningPending
	morningMu.Unlock()
	if p == nil {
		return
	}
	if canceled {
		CancelMorningMusic("tts_canceled")
		return
	}
	if finished {
		slog.Info("morning_tts_finished_signal", "request", requestTag)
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
	morningMu.Unlock()

	ctx, cancel := context.WithTimeout(context.Background(), 12*time.Second)
	defer cancel()
	out, err := exec.CommandContext(ctx, ytmAliceBinPath, "--json", "play", "https://music.youtube.com/watch?v="+tid).CombinedOutput()
	if err != nil {
		slog.Warn("morning_music_play_failed", "track_id", tid, "source", source, "error", err, "out", strings.TrimSpace(string(out)))
		return
	}
	slog.Info("morning_music_started", "track_id", tid, "source", source)
}
