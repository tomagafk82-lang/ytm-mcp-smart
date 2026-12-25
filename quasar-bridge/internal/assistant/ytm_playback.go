package assistant

import (
	"context"
	"encoding/json/v2"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net"
	"os"
	"strings"
	"time"
)

const defaultYTMSockPath = "/tmp/ytm-alice-run/control.sock"

// PlaybackFallback matches bridge.PlaybackController without creating an import cycle.
type PlaybackFallback interface {
	Active(context.Context) bool
	Control(context.Context, string) (string, error)
}

// YTMPlayback provides zero-LLM direct voice control for active ytm-alice playback
// while preserving AirPlay priority, Yandex timer/alarm routing when idle, and
// ytm-mcp's artist-first queue on "next".
type YTMPlayback struct {
	Fallback PlaybackFallback
	Tools    *Tools
	SockPath string
}

func NewYTMPlayback(fallback PlaybackFallback, tools *Tools) *YTMPlayback {
	sock := strings.TrimSpace(os.Getenv("QUASAR_YTM_SOCK"))
	if sock == "" {
		sock = defaultYTMSockPath
	}
	return &YTMPlayback{Fallback: fallback, Tools: tools, SockPath: sock}
}

type ytmSockState struct {
	State struct {
		Status string `json:"status"`
		Index  int    `json:"index"`
		Queue  []struct {
			ID      string `json:"id"`
			Title   string `json:"title"`
			Artists string `json:"artists"`
		} `json:"queue"`
	} `json:"state"`
	Error string `json:"error"`
}

func (y *YTMPlayback) callSocket(ctx context.Context, payload map[string]any, timeout time.Duration) (ytmSockState, error) {
	var out ytmSockState
	sock := y.SockPath
	if sock == "" {
		sock = defaultYTMSockPath
	}
	d := net.Dialer{Timeout: 250 * time.Millisecond}
	conn, err := d.DialContext(ctx, "unix", sock)
	if err != nil {
		return out, err
	}
	defer conn.Close()
	_ = conn.SetDeadline(time.Now().Add(timeout))
	rawReq, err := json.Marshal(payload)
	if err != nil {
		return out, err
	}
	if _, err := conn.Write(append(rawReq, '\n')); err != nil {
		return out, err
	}
	rawResp, err := io.ReadAll(io.LimitReader(conn, 1<<20))
	if err != nil {
		return out, err
	}
	if err := json.Unmarshal(rawResp, &out); err != nil {
		return out, err
	}
	if out.Error != "" {
		return out, errors.New(out.Error)
	}
	return out, nil
}

func (y *YTMPlayback) ytmActive(ctx context.Context) bool {
	if y == nil {
		return false
	}
	st, err := y.callSocket(ctx, map[string]any{"action": "status"}, 400*time.Millisecond)
	if err != nil {
		return false
	}
	switch st.State.Status {
	case "playing", "paused", "buffering":
		return true
	default:
		return false
	}
}

func (y *YTMPlayback) Active(ctx context.Context) bool {
	if y == nil {
		return false
	}
	if y.Fallback != nil && y.Fallback.Active(ctx) {
		return true
	}
	return y.ytmActive(ctx)
}

func (y *YTMPlayback) callMCPNext(ctx context.Context) (string, bool) {
	if y.Tools == nil {
		return "", false
	}
	reqTools, cleanup := y.Tools.ForRequest(ctx)
	defer cleanup()
	for _, def := range reqTools.Definitions() {
		name := def.Function.Name
		if strings.Contains(strings.ToLower(name), "control_playback") {
			res, err := reqTools.Call(ctx, name, `{"action":"next"}`)
			if err != nil {
				slog.Warn("direct_playback_mcp_next_failed", "error", err)
				return "", false
			}
			raw, _ := json.Marshal(res)
			payload := parseToolPayload(string(raw))
			if payload == nil {
				// MCP SDK returns map with content/text or direct JSON map.
				var wrap struct {
					Content []struct {
						Text string `json:"text"`
					} `json:"content"`
				}
				if json.Unmarshal(raw, &wrap) == nil && len(wrap.Content) > 0 {
					payload = parseToolPayload(wrap.Content[0].Text)
				}
			}
			if payload != nil {
				if st, _ := payload["status"].(string); strings.EqualFold(st, "playing") {
					title, _ := payload["title"].(string)
					if title != "" {
						return "Включаю " + title + ".", true
					}
					return "Следующий трек.", true
				}
			}
			return "", false
		}
	}
	return "", false
}

func (y *YTMPlayback) Control(ctx context.Context, action string) (string, error) {
	if y.Fallback != nil && y.Fallback.Active(ctx) {
		return y.Fallback.Control(ctx, action)
	}
	CancelMorningMusic("playback_command")
	t0 := time.Now()
	switch action {
	case "pause":
		if _, err := y.callSocket(ctx, map[string]any{"action": "pause"}, 2*time.Second); err != nil {
			return "", err
		}
		slog.Info("direct_playback_control", "action", "pause", "ms", time.Since(t0).Milliseconds())
		return "Пауза.", nil
	case "stop":
		if _, err := y.callSocket(ctx, map[string]any{"action": "stop"}, 2*time.Second); err != nil {
			return "", err
		}
		slog.Info("direct_playback_control", "action", "stop", "ms", time.Since(t0).Milliseconds())
		return "Остановила.", nil
	case "resume":
		if _, err := y.callSocket(ctx, map[string]any{"action": "resume"}, 3*time.Second); err != nil {
			return "", err
		}
		slog.Info("direct_playback_control", "action", "resume", "ms", time.Since(t0).Milliseconds())
		return "Продолжаю.", nil
	case "restart":
		if _, err := y.callSocket(ctx, map[string]any{"action": "seek", "position_ms": 0}, 4*time.Second); err != nil {
			return "", err
		}
		slog.Info("direct_playback_control", "action", "restart", "ms", time.Since(t0).Milliseconds())
		return "Включаю сначала.", nil
	case "previous":
		st, err := y.callSocket(ctx, map[string]any{"action": "previous"}, 8*time.Second)
		if err != nil {
			return "", err
		}
		slog.Info("direct_playback_control", "action", "previous", "ms", time.Since(t0).Milliseconds())
		if st.State.Index >= 0 && st.State.Index < len(st.State.Queue) && st.State.Queue[st.State.Index].Title != "" {
			return "Включаю " + st.State.Queue[st.State.Index].Title + ".", nil
		}
		return "Предыдущий трек.", nil
	case "next":
		// Prefer ytm-mcp so artist-matched ranked queue plays before YouTube radio.
		if reply, ok := y.callMCPNext(ctx); ok {
			slog.Info("direct_playback_control", "action", "next", "source", "mcp", "ms", time.Since(t0).Milliseconds())
			return reply, nil
		}
		st, err := y.callSocket(ctx, map[string]any{"action": "next"}, 8*time.Second)
		if err != nil {
			return "", err
		}
		slog.Info("direct_playback_control", "action", "next", "source", "socket", "ms", time.Since(t0).Milliseconds())
		if st.State.Index >= 0 && st.State.Index < len(st.State.Queue) && st.State.Queue[st.State.Index].Title != "" {
			return "Включаю " + st.State.Queue[st.State.Index].Title + ".", nil
		}
		return "Следующий трек.", nil
	case "what":
		st, err := y.callSocket(ctx, map[string]any{"action": "status"}, 1*time.Second)
		if err != nil {
			return "", err
		}
		slog.Info("direct_playback_control", "action", "what", "ms", time.Since(t0).Milliseconds())
		if st.State.Index >= 0 && st.State.Index < len(st.State.Queue) {
			tr := st.State.Queue[st.State.Index]
			if tr.Title != "" && tr.Artists != "" {
				return fmt.Sprintf("Сейчас играет %s, %s.", tr.Title, tr.Artists), nil
			}
			if tr.Title != "" {
				return fmt.Sprintf("Сейчас играет %s.", tr.Title), nil
			}
		}
		return "Сейчас ничего не играет.", nil
	default:
		return "", fmt.Errorf("unsupported direct playback action: %s", action)
	}
}

var ytmMusicTriggers = []string{
	"включ", "постав", "сыгра", "музык", "песн", "трек",
	"сказк", "аудиокниг", "альбом", "плейлист", "послуш",
	"слуша", "спой", "радио", "исполнит", "групп", "хит",
}

var ytmNonMusicDevices = []string{
	"ламп", "люстр", "розетк", "чайник", "пылесос", "телевизор",
	"кондиционер", "обогревател", "увлажнител", "штор", "таймер",
	"будильник", "напоминан", "подсветк", "ночник", "вытяжк", "вентилятор",
}

// LooksLikeMusicIntent detects requests that are likely to invoke play_music,
// so ytm-alice can warm up its QuickJS resolver and TV OAuth token in parallel
// with LLM inference without changing routing decisions or keeping RAM warm at idle.
func LooksLikeMusicIntent(text string) bool {
	s := strings.ToLower(strings.TrimSpace(text))
	if s == "" {
		return false
	}
	for _, dev := range ytmNonMusicDevices {
		if strings.Contains(s, dev) {
			return false
		}
	}
	// Exclude smart-home light commands ("включи свет на кухне"), but keep song
	// titles like "ясный мой свет" or "белый свет".
	if strings.Contains(s, "свет") && !strings.Contains(s, "мой свет") && !strings.Contains(s, "белый свет") && !strings.Contains(s, "на свете") && !strings.Contains(s, "песн") && !strings.Contains(s, "музык") {
		return false
	}
	for _, kw := range ytmMusicTriggers {
		if strings.Contains(s, kw) {
			return true
		}
	}
	return false
}

// ExtractSpeculativeMusicQuery strips leading Russian playback command verbs
// so ytm-alice can warm its search cache in parallel with LLM inference.
// This never bypasses the LLM: if the LLM picks a different query or tool,
// the cached lookup is simply unused.
func ExtractSpeculativeMusicQuery(text string) string {
	s := strings.TrimSpace(text)
	if s == "" {
		return ""
	}
	words := strings.Fields(s)
	lead := map[string]bool{
		"алиса": true, "пожалуйста": true, "включи": true, "включить": true,
		"поставь": true, "поставить": true, "сыграй": true, "спой": true,
		"песню": true, "песня": true, "трек": true, "музыку": true,
		"музыка": true, "группу": true, "группа": true, "исполнителя": true,
		"мне": true, "нам": true, "послушать": true,
	}
	i := 0
	for i < len(words) {
		clean := strings.ToLower(strings.Trim(words[i], ".,!?;:\"'«»-—"))
		if lead[clean] {
			i++
			continue
		}
		break
	}
	if i >= len(words) {
		return ""
	}
	out := strings.Trim(strings.Join(words[i:], " "), ".,!?;:")
	if len([]rune(out)) < 2 || len([]rune(out)) > 80 {
		return ""
	}
	return out
}

// PrewarmYTMAsync fires a non-blocking prewarm_resolver (+ speculative search cache)
// hint to ytm-alice's control socket when a voice request looks like music playback.
func PrewarmYTMAsync(text string) {
	if !LooksLikeMusicIntent(text) {
		return
	}
	sock := strings.TrimSpace(os.Getenv("QUASAR_YTM_SOCK"))
	if sock == "" {
		sock = defaultYTMSockPath
	}
	specQuery := ExtractSpeculativeMusicQuery(text)
	go func() {
		ctx, cancel := context.WithTimeout(context.Background(), 300*time.Millisecond)
		defer cancel()
		y := &YTMPlayback{SockPath: sock}
		req := map[string]any{"action": "prewarm_resolver"}
		if specQuery != "" {
			req["query"] = specQuery
		}
		_, _ = y.callSocket(ctx, req, 250*time.Millisecond)
	}()
}
