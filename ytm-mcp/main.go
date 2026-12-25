package main

import (
	"bufio"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net"
	"os"
	"os/exec"
	"strconv"
	"strings"
	"sync"
	"time"
)

const (
	ytmAliceBin  = "/data/yam/bin/ytm-alice"
	ytmSockPath  = "/tmp/ytm-alice-run/control.sock"
	rejectedFile = "/tmp/ytm-mcp-rejected.json"
	queueFile    = "/tmp/ytm-mcp-queue.json"
	logFile      = "/tmp/ytm-mcp.log"
)

type rpcRequest struct {
	JSONRPC string          `json:"jsonrpc"`
	ID      any             `json:"id,omitempty"`
	Method  string          `json:"method"`
	Params  json.RawMessage `json:"params,omitempty"`
}

type rpcResponse struct {
	JSONRPC string `json:"jsonrpc"`
	ID      any    `json:"id"`
	Result  any    `json:"result,omitempty"`
	Error   any    `json:"error,omitempty"`
}

type rejectedEntry struct {
	ID        string `json:"id"`
	Title     string `json:"title"`
	ExpiresAt int64  `json:"expires_at"`
}

var (
	rejMu      sync.Mutex
	rejectedDB = map[string]rejectedEntry{}
)

func loadRejected() {
	rejMu.Lock()
	defer rejMu.Unlock()
	raw, err := os.ReadFile(rejectedFile)
	if err != nil {
		return
	}
	var list []rejectedEntry
	if json.Unmarshal(raw, &list) != nil {
		return
	}
	now := time.Now().Unix()
	for _, e := range list {
		if e.ID != "" && e.ExpiresAt > now {
			rejectedDB[e.ID] = e
		}
	}
}

func addRejected(id, title string) {
	if id == "" {
		return
	}
	rejMu.Lock()
	defer rejMu.Unlock()
	now := time.Now().Unix()
	rejectedDB[id] = rejectedEntry{ID: id, Title: title, ExpiresAt: now + 1800}
	var list []rejectedEntry
	for k, v := range rejectedDB {
		if v.ExpiresAt > now {
			list = append(list, v)
		} else {
			delete(rejectedDB, k)
		}
	}
	if b, err := json.Marshal(list); err == nil {
		_ = os.WriteFile(rejectedFile, b, 0o600)
	}
}

func getExcludedSet(extra []string) map[string]bool {
	rejMu.Lock()
	defer rejMu.Unlock()
	out := make(map[string]bool, len(rejectedDB)+len(extra))
	now := time.Now().Unix()
	for id, v := range rejectedDB {
		if v.ExpiresAt > now {
			out[id] = true
		}
	}
	for _, id := range extra {
		if strings.TrimSpace(id) != "" {
			out[strings.TrimSpace(id)] = true
		}
	}
	return out
}

func logLine(msg string) {
	if info, err := os.Stat(logFile); err == nil && info.Size() > 256*1024 {
		_ = os.Rename(logFile, logFile+".1")
	}
	f, err := os.OpenFile(logFile, os.O_CREATE|os.O_WRONLY|os.O_APPEND, 0o600)
	if err != nil {
		return
	}
	defer f.Close()
	_, _ = fmt.Fprintf(f, "%s %s\n", time.Now().Format("15:04:05"), msg)
}

var ytmMu sync.Mutex

func callYTMSocketReq(req map[string]any) ([]byte, bool, error) {
	conn, err := net.DialTimeout("unix", ytmSockPath, 1*time.Second)
	if err != nil {
		return nil, false, err
	}
	defer conn.Close()
	_ = conn.SetDeadline(time.Now().Add(15 * time.Second))
	if err := json.NewEncoder(conn).Encode(req); err != nil {
		return nil, true, err
	}
	out, err := io.ReadAll(io.LimitReader(conn, 2<<20))
	if err != nil {
		return nil, true, err
	}
	var chk struct {
		Error string `json:"error"`
	}
	if json.Unmarshal(out, &chk) == nil && chk.Error != "" {
		return out, true, fmt.Errorf("%s", chk.Error)
	}
	return out, true, nil
}

func callYTMSocket(args []string) ([]byte, bool, error) {
	if len(args) == 0 {
		return nil, false, fmt.Errorf("empty args")
	}
	req := map[string]any{"action": args[0]}
	switch args[0] {
	case "search", "play":
		if len(args) >= 2 {
			req["query"] = strings.Join(args[1:], " ")
		}
	case "seek":
		if len(args) >= 2 {
			sec, err := strconv.ParseInt(args[1], 10, 64)
			if err != nil {
				return nil, false, err
			}
			req["position_ms"] = sec * 1000
		}
	case "status", "queue", "pause", "resume", "stop", "next", "previous", "toggle",
		"like", "dislike", "repeat", "repeat-on", "repeat-off", "shuffle-on", "shuffle-off":
	default:
		return nil, false, nil
	}
	return callYTMSocketReq(req)
}

func runYTM(args ...string) ([]byte, error) {
	ytmMu.Lock()
	defer ytmMu.Unlock()
	for attempt := 0; attempt < 2; attempt++ {
		if out, handled, err := callYTMSocket(args); handled {
			return out, err
		}
		ctx, cancel := context.WithTimeout(context.Background(), 12*time.Second)
		cmd := exec.CommandContext(ctx, ytmAliceBin, append([]string{"--json"}, args...)...)
		out, err := cmd.CombinedOutput()
		cancel()
		if err != nil && attempt == 0 && strings.Contains(string(out), "не запущен") {
			time.Sleep(1500 * time.Millisecond)
			continue
		}
		return out, err
	}
	return nil, fmt.Errorf("ytm-alice failed")
}

type statusResp struct {
	State struct {
		Status        string  `json:"status"`
		PlayerStarted bool    `json:"player_started"`
		Queue         []Track `json:"queue"`
		Index         int     `json:"index"`
		PositionMS    int64   `json:"position_ms"`
		Error         string  `json:"error"`
	} `json:"state"`
	Error string `json:"error"`
}

func currentState() (Track, string, int64, bool, string) {
	out, err := runYTM("status")
	if err != nil {
		return Track{}, "", 0, false, ""
	}
	var st statusResp
	if json.Unmarshal(out, &st) != nil {
		return Track{}, "", 0, false, ""
	}
	if st.State.Index >= 0 && st.State.Index < len(st.State.Queue) {
		return st.State.Queue[st.State.Index], st.State.Status, st.State.PositionMS, st.State.PlayerStarted, st.State.Error
	}
	return Track{}, st.State.Status, st.State.PositionMS, st.State.PlayerStarted, st.State.Error
}

func currentTrack() (Track, string, int64) {
	tr, st, pos, _, _ := currentState()
	return tr, st, pos
}

func waitForPlaying(expectedID string, maxWait time.Duration) (Track, string, int64, bool, bool) {
	deadline := time.Now().Add(maxWait)
	for time.Now().Before(deadline) {
		tr, st, pos, started, errMsg := currentState()
		if st == "error" && (expectedID == "" || tr.ID == expectedID || tr.ID == "") {
			if errMsg != "" {
				logLine(fmt.Sprintf("wait_err id=%s err=%q", expectedID, errMsg))
			}
			return tr, st, pos, false, false
		}
		// Return as soon as ytm-alice confirms resolve+probe succeeded and GStreamer
		// process started, so Alice speaks immediately while GStreamer fills its buffer.
		// Falls back transparently to st=="playing" with stock ytm-alice builds.
		if st == "playing" && (expectedID == "" || tr.ID == expectedID) {
			return tr, st, pos, true, false
		}
		if st == "buffering" && started && (expectedID == "" || tr.ID == expectedID) {
			return tr, st, pos, true, true
		}
		time.Sleep(80 * time.Millisecond)
	}
	tr, st, pos, started, _ := currentState()
	if st == "playing" {
		return tr, st, pos, true, false
	}
	if st == "buffering" && started && (expectedID == "" || tr.ID == expectedID) {
		return tr, st, pos, true, true
	}
	return tr, st, pos, false, false
}

func watchEarlyPlayback(expectedID string, fallbackQueue []Track) {
	if expectedID == "" {
		return
	}
	go func() {
		deadline := time.Now().Add(6 * time.Second)
		for time.Now().Before(deadline) {
			time.Sleep(400 * time.Millisecond)
			tr, st, _, _, errMsg := currentState()
			if tr.ID != "" && tr.ID != expectedID {
				return
			}
			switch st {
			case "playing":
				return
			case "paused", "stopped", "":
				return
			case "error":
				logLine(fmt.Sprintf("early_watchdog_err id=%s err=%q", expectedID, errMsg))
				goto recoverTrack
			}
		}
		{
			tr, st, _, _, _ := currentState()
			if st == "playing" || st == "paused" || st == "stopped" || (tr.ID != "" && tr.ID != expectedID) {
				return
			}
			logLine(fmt.Sprintf("early_watchdog_timeout id=%s st=%s", expectedID, st))
		}
	recoverTrack:
		addRejected(expectedID, "")
		if len(fallbackQueue) == 0 {
			return
		}
		cand := fallbackQueue[0]
		rest := fallbackQueue[1:]
		tr, _, ok, _, _, perr := playAndVerify(cand)
		if perr == nil && ok {
			saveQueue(tr.ID, rest)
			logLine(fmt.Sprintf("early_watchdog_recovered old=%s new=%s title=%q", expectedID, tr.ID, tr.Title))
		}
	}()
}

type savedQueue struct {
	AnchorID string  `json:"anchor_id"`
	Tracks   []Track `json:"tracks"`
}

func saveQueue(anchorID string, tracks []Track) {
	if len(tracks) > 10 {
		tracks = tracks[:10]
	}
	sq := savedQueue{AnchorID: anchorID, Tracks: tracks}
	if b, err := json.Marshal(sq); err == nil {
		_ = os.WriteFile(queueFile, b, 0o600)
	}
}

func loadQueue() savedQueue {
	raw, err := os.ReadFile(queueFile)
	if err != nil {
		return savedQueue{}
	}
	var sq savedQueue
	if json.Unmarshal(raw, &sq) == nil && (sq.AnchorID != "" || len(sq.Tracks) > 0) {
		return sq
	}
	var legacy []Track
	if json.Unmarshal(raw, &legacy) == nil && len(legacy) > 0 {
		return savedQueue{Tracks: legacy}
	}
	return savedQueue{}
}

func prewarmNextTrack(id string) {
	if strings.TrimSpace(id) == "" {
		return
	}
	go func() {
		ytmMu.Lock()
		_, _, _ = callYTMSocketReq(map[string]any{
			"action": "prewarm_track",
			"query":  id,
		})
		ytmMu.Unlock()
	}()
}

func playAndVerify(tr Track) (Track, int64, bool, bool, int64, error) {
	tPlay := time.Now()
	url := "https://music.youtube.com/watch?v=" + tr.ID
	ytmMu.Lock()
	sockOut, handled, sockErr := callYTMSocketReq(map[string]any{
		"action": "play",
		"query":  url,
		"title":  tr.Title,
		"artist": tr.Artists,
	})
	ytmMu.Unlock()
	var out []byte
	var err error
	if handled {
		out, err = sockOut, sockErr
	} else {
		out, err = runYTM("play", url)
	}
	if err != nil {
		return tr, 0, false, false, time.Since(tPlay).Milliseconds(), fmt.Errorf("%s", strings.TrimSpace(string(out)))
	}
	cur, _, pos, ok, early := waitForPlaying(tr.ID, 8*time.Second)
	playMS := time.Since(tPlay).Milliseconds()
	if cur.ID != "" && cur.Title != "" {
		tr = cur
	}
	return tr, pos, ok, early, playMS, nil
}

func searchTracks(query string) ([]Track, error) {
	out, err := runYTM("search", query)
	if err != nil && len(out) == 0 {
		return nil, err
	}
	var parsed struct {
		Tracks []Track `json:"tracks"`
		Error  string  `json:"error"`
	}
	if uerr := json.Unmarshal(out, &parsed); uerr != nil {
		return nil, fmt.Errorf("ytm search parse error: %s", strings.TrimSpace(string(out)))
	}
	if parsed.Error != "" {
		return nil, fmt.Errorf("%s", parsed.Error)
	}
	return parsed.Tracks, nil
}

func handlePlayMusic(rawArgs json.RawMessage) any {
	var args struct {
		Query          string   `json:"query"`
		TrackID        string   `json:"track_id"`
		ContentType    string   `json:"content_type"`
		ExcludeCurrent bool     `json:"exclude_current"`
		ExcludeIDs     []string `json:"exclude_ids"`
	}
	tStart := time.Now()
	_ = json.Unmarshal(rawArgs, &args)
	if tid := strings.TrimSpace(args.TrackID); tid != "" {
		tr, pos, ok, early, playMS, err := playAndVerify(Track{ID: tid})
		if err != nil || !ok {
			addRejected(tid, tr.Title)
			msg := "failed to start playback"
			if err != nil {
				msg = err.Error()
			}
			return map[string]any{"status": "error", "error": msg, "confidence": "low"}
		}
		if early {
			watchEarlyPlayback(tid, nil)
		}
		logLine(fmt.Sprintf("play_id id=%s title=%q pos=%d early=%v play_ms=%d", tid, tr.Title, pos, early, playMS))
		return map[string]any{"status": "playing", "id": tid, "title": tr.Title, "artists": tr.Artists, "duration": formatDuration(tr.DurationMS), "position_ms": pos, "confidence": "high", "play_ms": playMS}
	}
	if strings.TrimSpace(args.Query) == "" {
		return map[string]any{"status": "error", "error": "query or track_id is required", "confidence": "low"}
	}
	q := strings.TrimSpace(args.Query)
	if strings.HasPrefix(q, "http://") || strings.HasPrefix(q, "https://") {
		tPlay := time.Now()
		out, err := runYTM("play", q)
		playMS := time.Since(tPlay).Milliseconds()
		if err != nil {
			return map[string]any{"status": "error", "error": string(out), "confidence": "low"}
		}
		tr, _, _ := currentTrack()
		return map[string]any{"status": "playing", "id": tr.ID, "title": tr.Title, "artists": tr.Artists, "duration": formatDuration(tr.DurationMS), "confidence": "high", "play_ms": playMS}
	}

	if args.ExcludeCurrent {
		cur, _, _ := currentTrack()
		if cur.ID != "" {
			addRejected(cur.ID, cur.Title)
		}
	}
	for _, id := range args.ExcludeIDs {
		addRejected(id, "")
	}
	excluded := getExcludedSet(args.ExcludeIDs)
	ctype := detectContentType(q, args.ContentType)

	tSearch := time.Now()
	tracks, err := searchTracks(q)
	if err != nil {
		logLine(fmt.Sprintf("search err q=%q: %v", q, err))
		if strings.Contains(err.Error(), "не запущен") {
			return map[string]any{"status": "error", "error": err.Error(), "confidence": "low"}
		}
	}
	searchMS := time.Since(tSearch).Milliseconds()

	tRank := time.Now()
	ranked := rankCandidates(tracks, q, ctype, excluded)

	// If the top match is the EXACT track already playing right now, the user is repeating/correcting
	// a bad match — exclude it automatically instead of restarting the same wrong track!
	if len(ranked) > 0 {
		if cur, st, _ := currentTrack(); st == "playing" && cur.ID != "" && ranked[0].Track.ID == cur.ID {
			addRejected(cur.ID, cur.Title)
			excluded[cur.ID] = true
			ranked = rankCandidates(tracks, q, ctype, excluded)
		}
	}

	// Fallback to YouTube Music Videos tab ("видео <query>") when official Songs tab
	// has no high-confidence match (common for classic Russian albums like "Сектор Газа — Кащей Бессмертный",
	// fairy tales, audiobooks, live versions, and viral tracks).
	if len(ranked) == 0 || confidenceLevel(ranked[0].Score) != "high" {
		tVid := time.Now()
		if vtracks, verr := searchTracks("видео " + q); verr == nil && len(vtracks) > 0 {
			searchMS += time.Since(tVid).Milliseconds()
			tracks = append(tracks, vtracks...)
			ranked = rankCandidates(tracks, q, ctype, excluded)
		}
	}

	// Fallback broader search if still weak or zero results
	if len(ranked) == 0 || ranked[0].Score < 20 {
		tokens := coreTokens(q)
		if len(tokens) > 0 {
			fallbackQ := strings.Join(tokens, " ")
			if fallbackQ != normalizeText(q) {
				t2 := time.Now()
				if more, merr := searchTracks(fallbackQ); merr == nil {
					searchMS += time.Since(t2).Milliseconds()
					tracks = append(tracks, more...)
					ranked = rankCandidates(tracks, q, ctype, excluded)
				}
			}
		}
	}
	rankMS := time.Since(tRank).Milliseconds()

	if len(ranked) == 0 || ranked[0].Score < 10 {
		logLine(fmt.Sprintf("not_found q=%q ctype=%s candidates=%d search_ms=%d rank_ms=%d", q, ctype, len(ranked), searchMS, rankMS))
		return map[string]any{
			"status":     "not_found",
			"confidence": "low",
			"reason":     "suitable track not found after filtering",
			"search_ms":  searchMS,
			"rank_ms":    rankMS,
		}
	}

	best := ranked[0]
	conf := confidenceLevel(best.Score)

	// CRITICAL: Do NOT start playback on medium/low confidence before LLM evaluation!
	if conf != "high" {
		cands := make([]map[string]any, 0, 5)
		for i := 0; i < len(ranked) && i < 5; i++ {
			c := ranked[i].Track
			cands = append(cands, map[string]any{
				"id":       c.ID,
				"title":    c.Title,
				"artists":  c.Artists,
				"duration": formatDuration(c.DurationMS),
				"score":    ranked[i].Score,
			})
		}
		logLine(fmt.Sprintf("needs_confirm q=%q ctype=%s top=%q score=%d conf=%s search_ms=%d rank_ms=%d",
			q, ctype, best.Track.Title, best.Score, conf, searchMS, rankMS))
		return map[string]any{
			"status":     "needs_confirmation",
			"confidence": conf,
			"candidates": cands,
			"search_ms":  searchMS,
			"rank_ms":    rankMS,
		}
	}

	var played Track
	var posMS int64
	var playMS int64
	var started bool
	var earlyStart bool
	var lastErr error
	chosenIdx := 0
	for i := 0; i < len(ranked) && i < 3; i++ {
		cand := ranked[i].Track
		tr, pos, ok, early, pms, perr := playAndVerify(cand)
		playMS += pms
		if perr != nil || !ok {
			lastErr = perr
			addRejected(cand.ID, cand.Title)
			logLine(fmt.Sprintf("play_retry id=%s title=%q ok=%v pos=%d err=%v", cand.ID, cand.Title, ok, pos, perr))
			continue
		}
		played = tr
		posMS = pos
		started = true
		earlyStart = early
		chosenIdx = i
		break
	}
	if !started {
		msg := "failed to start playback (stalled in buffering or CDN 403)"
		if lastErr != nil {
			msg = lastErr.Error()
		}
		return map[string]any{"status": "error", "error": msg, "confidence": "low"}
	}

	var queueRest []Track
	alts := make([]string, 0, 3)
	for i := chosenIdx + 1; i < len(ranked); i++ {
		c := ranked[i].Track
		queueRest = append(queueRest, c)
		if len(alts) < 3 {
			alts = append(alts, fmt.Sprintf("%s — %s (%s) [id:%s]", c.Title, c.Artists, formatDuration(c.DurationMS), c.ID))
		}
	}
	saveQueue(played.ID, queueRest)
	if earlyStart {
		watchEarlyPlayback(played.ID, queueRest)
	}
	if len(queueRest) > 0 {
		prewarmNextTrack(queueRest[0].ID)
	}
	logLine(fmt.Sprintf("play q=%q ctype=%s id=%s title=%q artist=%q dur=%s pos=%dms early=%v score=%d conf=%s search_ms=%d rank_ms=%d play_ms=%d total_ms=%d",
		q, ctype, played.ID, played.Title, played.Artists, formatDuration(played.DurationMS), posMS, earlyStart, best.Score, conf, searchMS, rankMS, playMS, time.Since(tStart).Milliseconds()))

	return map[string]any{
		"status":       "playing",
		"id":           played.ID,
		"title":        played.Title,
		"artists":      played.Artists,
		"duration":     formatDuration(played.DurationMS),
		"position_ms":  posMS,
		"score":        best.Score,
		"confidence":   conf,
		"alternatives": alts,
		"search_ms":    searchMS,
		"rank_ms":      rankMS,
		"play_ms":      playMS,
	}
}

func handleControlPlayback(rawArgs json.RawMessage) any {
	var args struct {
		Action  string `json:"action"`
		Seconds int    `json:"seconds"`
	}
	if err := json.Unmarshal(rawArgs, &args); err != nil || strings.TrimSpace(args.Action) == "" {
		return map[string]any{"status": "error", "error": "action is required", "confidence": "low"}
	}
	act := strings.ToLower(strings.TrimSpace(args.Action))
	switch act {
	case "next":
		cur, st, _ := currentTrack()
		if cur.ID != "" {
			addRejected(cur.ID, cur.Title)
		}
		if st == "" || st == "stopped" {
			return map[string]any{"status": "inactive", "error": "no active ytm playback", "confidence": "low"}
		}
		// Prefer our anchored artist/search queue when still playing from it,
		// so "next" after "включи Арию" or "System of a Down" stays on that artist!
		sq := loadQueue()
		if len(sq.Tracks) > 0 && (sq.AnchorID == "" || sq.AnchorID == cur.ID) {
			remaining := sq.Tracks
			for len(remaining) > 0 {
				cand := remaining[0]
				remaining = remaining[1:]
				tr, pos, ok, early, _, perr := playAndVerify(cand)
				if perr == nil && ok {
					saveQueue(tr.ID, remaining)
					if early {
						watchEarlyPlayback(tr.ID, remaining)
					}
					if len(remaining) > 0 {
						prewarmNextTrack(remaining[0].ID)
					}
					logLine(fmt.Sprintf("control action=next artist_queue id=%s title=%q artist=%q pos=%d early=%v", tr.ID, tr.Title, tr.Artists, pos, early))
					return map[string]any{"status": "playing", "action": "next", "id": tr.ID, "title": tr.Title, "artists": tr.Artists, "position_ms": pos, "confidence": "high"}
				}
				addRejected(cand.ID, cand.Title)
			}
			saveQueue("", nil)
		}
		// Fallback to ytm-alice's YouTube radio queue when our queue is exhausted or unrelated.
		out, err := runYTM("next")
		if err == nil {
			tr, _, pos, ok, early := waitForPlaying("", 8*time.Second)
			if ok && tr.ID != cur.ID {
				if early {
					watchEarlyPlayback(tr.ID, nil)
				}
				logLine(fmt.Sprintf("control action=next radio ok title=%q pos=%d early=%v", tr.Title, pos, early))
				return map[string]any{"status": "playing", "action": "next", "id": tr.ID, "title": tr.Title, "artists": tr.Artists, "position_ms": pos, "confidence": "high"}
			}
		}
		return map[string]any{"status": "error", "error": strings.TrimSpace(string(out)), "confidence": "low"}
	case "pause", "resume", "stop", "previous", "toggle", "like", "dislike", "repeat", "repeat-off", "shuffle-on", "shuffle-off":
		_, st, _ := currentTrack()
		if st == "" || st == "stopped" {
			return map[string]any{"status": "inactive", "error": "no active ytm playback", "confidence": "low"}
		}
		if act == "dislike" {
			cur, _, _ := currentTrack()
			if cur.ID != "" {
				addRejected(cur.ID, cur.Title)
			}
		}
		out, err := runYTM(act)
		if err != nil {
			return map[string]any{"status": "error", "error": strings.TrimSpace(string(out)), "confidence": "low"}
		}
		logLine(fmt.Sprintf("control action=%s ok", act))
		return map[string]any{"status": "ok", "action": act, "confidence": "high"}
	case "seek":
		out, err := runYTM("seek", fmt.Sprintf("%d", args.Seconds))
		if err != nil {
			return map[string]any{"status": "error", "error": strings.TrimSpace(string(out)), "confidence": "low"}
		}
		logLine(fmt.Sprintf("control action=seek seconds=%d ok", args.Seconds))
		return map[string]any{"status": "ok", "action": "seek", "seconds": args.Seconds, "confidence": "high"}
	default:
		return map[string]any{"status": "error", "error": "unsupported action: " + act, "confidence": "low"}
	}
}

func handleNowPlaying() any {
	tr, st, pos := currentTrack()
	if tr.ID == "" {
		return map[string]any{"status": st, "title": "", "confidence": "high"}
	}
	return map[string]any{
		"status":   st,
		"id":       tr.ID,
		"title":    tr.Title,
		"artists":  tr.Artists,
		"duration": formatDuration(tr.DurationMS),
		"position": formatDuration(pos),
	}
}

func toolDefinitions() []map[string]any {
	return []map[string]any{
		{
			"name":        "play_music",
			"description": "Search YouTube Music candidates, rank by title/artist/duration/content_type, exclude rejected tracks. Plays immediately on high confidence; returns candidates for evaluation on medium/low confidence (use track_id to play chosen candidate).",
			"inputSchema": map[string]any{
				"type": "object",
				"properties": map[string]any{
					"query":           map[string]any{"type": "string", "description": "Short search query (track, artist, or fairy tale title)"},
					"track_id":        map[string]any{"type": "string", "description": "Specific YouTube track ID to play after evaluating candidates"},
					"content_type":    map[string]any{"type": "string", "enum": []string{"auto", "music", "fairy_tale", "audiobook"}, "description": "Expected content type for candidate ranking"},
					"exclude_current": map[string]any{"type": "boolean", "description": "Set true when user says wrong track/music is playing and wants a different version"},
					"exclude_ids":     map[string]any{"type": "array", "items": map[string]any{"type": "string"}, "description": "Optional track IDs to exclude"},
				},
			},
		},
		{
			"name":        "control_playback",
			"description": "Control playback: pause, resume, stop, next, previous, like, dislike, repeat, repeat-off, shuffle-on, shuffle-off, seek",
			"inputSchema": map[string]any{
				"type": "object",
				"properties": map[string]any{
					"action":  map[string]any{"type": "string", "enum": []string{"pause", "resume", "stop", "next", "previous", "like", "dislike", "repeat", "repeat-off", "shuffle-on", "shuffle-off", "seek"}},
					"seconds": map[string]any{"type": "integer", "description": "Target position in seconds when action is seek"},
				},
				"required": []string{"action"},
			},
		},
		{
			"name":        "now_playing",
			"description": "Get currently playing track id, title, artists, duration and playback status",
			"inputSchema": map[string]any{
				"type":       "object",
				"properties": map[string]any{},
			},
		},
		{
			"name":        "morning_briefing",
			"description": "Get full-day weather for configured city, multi-source news (news/science/tech/sport), historical events, verifiable fact, wisdom, and pick morning music (played automatically after TTS finishes).",
			"inputSchema": map[string]any{
				"type": "object",
				"properties": map[string]any{
					"music_query": map[string]any{"type": "string", "description": "Optional morning music query override"},
					"play_music":  map[string]any{"type": "boolean", "description": "Play morning music after briefing"},
				},
			},
		},
		{
			"name":        "morning_config",
			"description": "Configure Morning Show preferences by voice: city, topics (news, science, tech, sport, history), rss_urls/add_rss_url, duration (short/medium/long), family_mode, music_query, music_enabled.",
			"inputSchema": map[string]any{
				"type": "object",
				"properties": map[string]any{
					"city":          map[string]any{"type": "string"},
					"topics":        map[string]any{"type": "array", "items": map[string]any{"type": "string"}},
					"rss_urls":      map[string]any{"type": "array", "items": map[string]any{"type": "string"}},
					"add_rss_url":   map[string]any{"type": "string"},
					"duration":      map[string]any{"type": "string", "enum": []string{"short", "medium", "long"}},
					"family_mode":   map[string]any{"type": "boolean", "description": "Only set when user explicitly asks to enable or disable family mode"},
					"music_query":   map[string]any{"type": "string"},
					"music_enabled": map[string]any{"type": "boolean"},
				},
			},
		},
		{
			"name":        "get_weather",
			"description": "Get current weather and full-day forecast for the configured location (or a specified city). Use when user asks about weather, temperature, rain, snow, or forecast.",
			"inputSchema": map[string]any{
				"type": "object",
				"properties": map[string]any{
					"city": map[string]any{"type": "string", "description": "Optional city name; omit to use saved speaker location"},
				},
			},
		},
	}
}

func main() {
	loadRejected()
	scanner := bufio.NewScanner(os.Stdin)
	scanner.Buffer(make([]byte, 64*1024), 2*1024*1024)
	enc := json.NewEncoder(os.Stdout)

	for scanner.Scan() {
		line := strings.TrimSpace(scanner.Text())
		if line == "" {
			continue
		}
		var req rpcRequest
		if err := json.Unmarshal([]byte(line), &req); err != nil {
			continue
		}
		if req.ID == nil {
			// notification (e.g. notifications/initialized)
			continue
		}
		switch req.Method {
		case "initialize":
			_ = enc.Encode(rpcResponse{
				JSONRPC: "2.0",
				ID:      req.ID,
				Result: map[string]any{
					"protocolVersion": "2024-11-05",
					"capabilities":    map[string]any{"tools": map[string]any{}},
					"serverInfo":      map[string]any{"name": "ytm-mcp-smart", "version": "2.0.0"},
				},
			})
		case "tools/list":
			_ = enc.Encode(rpcResponse{
				JSONRPC: "2.0",
				ID:      req.ID,
				Result:  map[string]any{"tools": toolDefinitions()},
			})
		case "tools/call":
			var call struct {
				Name      string          `json:"name"`
				Arguments json.RawMessage `json:"arguments"`
			}
			_ = json.Unmarshal(req.Params, &call)
			var payload any
			switch call.Name {
			case "play_music":
				payload = handlePlayMusic(call.Arguments)
			case "control_playback":
				payload = handleControlPlayback(call.Arguments)
			case "now_playing":
				payload = handleNowPlaying()
			case "morning_briefing":
				payload = handleMorningBriefing(call.Arguments)
			case "morning_config":
				payload = handleMorningConfig(call.Arguments)
			case "get_weather":
				payload = handleGetWeather(call.Arguments)
			default:
				payload = map[string]any{"status": "error", "error": "unknown tool: " + call.Name}
			}
			b, _ := json.Marshal(payload)
			_ = enc.Encode(rpcResponse{
				JSONRPC: "2.0",
				ID:      req.ID,
				Result: map[string]any{
					"content": []map[string]any{{"type": "text", "text": string(b)}},
				},
			})
		default:
			_ = enc.Encode(rpcResponse{
				JSONRPC: "2.0",
				ID:      req.ID,
				Error:   map[string]any{"code": -32601, "message": "method not found"},
			})
		}
	}
}
