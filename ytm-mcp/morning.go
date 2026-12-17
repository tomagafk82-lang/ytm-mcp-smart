package main

import (
	"context"
	"encoding/json"
	"encoding/xml"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"strings"
	"sync"
	"time"
)

const (
	morningConfigFile = "/data/opt/ytm-morning-config.json"
	morningSeenFile   = "/tmp/ytm-morning-seen.json"
	geoCacheFile      = "/tmp/ytm-morning-geo.json"
)

type MorningConfig struct {
	City         string   `json:"city"`
	Topics       []string `json:"topics"`
	RSSURLs      []string `json:"rss_urls,omitempty"`
	Duration     string   `json:"duration"`
	FamilyMode   bool     `json:"family_mode"`
	MusicQuery   string   `json:"music_query"`
	MusicEnabled bool     `json:"music_enabled"`
}

func defaultMorningConfig() MorningConfig {
	city := strings.TrimSpace(os.Getenv("YTM_MORNING_CITY"))
	if city == "" {
		city = "Москва"
	}
	mq := strings.TrimSpace(os.Getenv("YTM_MORNING_MUSIC"))
	if mq == "" {
		mq = "бодрая утренняя музыка"
	}
	return MorningConfig{
		City:         city,
		Topics:       []string{"news", "science", "tech", "history"},
		Duration:     "medium",
		FamilyMode:   true,
		MusicQuery:   mq,
		MusicEnabled: true,
	}
}

func loadMorningConfig() MorningConfig {
	cfg := defaultMorningConfig()
	raw, err := os.ReadFile(morningConfigFile)
	if err != nil {
		return cfg
	}
	_ = json.Unmarshal(raw, &cfg)
	if strings.TrimSpace(cfg.City) == "" {
		cfg.City = "Москва"
	}
	if len(cfg.Topics) == 0 {
		cfg.Topics = []string{"news", "science", "tech", "history"}
	}
	if cfg.Duration == "" {
		cfg.Duration = "medium"
	}
	if strings.TrimSpace(cfg.MusicQuery) == "" {
		cfg.MusicQuery = "бодрая утренняя музыка"
	}
	return cfg
}

func saveMorningConfig(cfg MorningConfig) error {
	b, err := json.MarshalIndent(cfg, "", "  ")
	if err != nil {
		return err
	}
	return os.WriteFile(morningConfigFile, b, 0o600)
}

var (
	seenMu sync.Mutex
	seenDB = map[string]int64{}
)

func loadMorningSeen() {
	seenMu.Lock()
	defer seenMu.Unlock()
	raw, err := os.ReadFile(morningSeenFile)
	if err != nil {
		return
	}
	_ = json.Unmarshal(raw, &seenDB)
}

func isSeenAndMark(key string) bool {
	seenMu.Lock()
	defer seenMu.Unlock()
	now := time.Now().Unix()
	if exp, ok := seenDB[key]; ok && exp > now {
		return true
	}
	seenDB[key] = now + 7*24*3600
	if len(seenDB) > 150 {
		for k, v := range seenDB {
			if v <= now {
				delete(seenDB, k)
			}
		}
	}
	if b, err := json.Marshal(seenDB); err == nil {
		_ = os.WriteFile(morningSeenFile, b, 0o600)
	}
	return false
}

var familyBlockedWords = []string{
	"убийств", "убил", "погиб", "смерт", "труп", "теракт", "взрыв", "стрельб",
	"изнасилован", "педофил", "наркот", "суицид", "самоубий", "ягодиц",
	"обнажен", "эротик", "порно", "секс", "интим", "расчлен", "пыток", "пытки",
	"арестован", "тюрьм", "катастроф", "крушени",
}

func isFamilySafe(text string) bool {
	low := strings.ToLower(strings.ReplaceAll(text, "ё", "е"))
	for _, bad := range familyBlockedWords {
		if strings.Contains(low, bad) {
			return false
		}
	}
	return true
}

type geoPoint struct {
	City string  `json:"city"`
	Lat  float64 `json:"lat"`
	Lon  float64 `json:"lon"`
}

func wmoConditionRU(code int) string {
	switch {
	case code == 0:
		return "ясно"
	case code == 1 || code == 2:
		return "переменная облачность"
	case code == 3:
		return "пасмурно"
	case code == 45 || code == 48:
		return "туман"
	case code >= 51 && code <= 67:
		return "дождь"
	case code >= 71 && code <= 77:
		return "снег"
	case code >= 80 && code <= 82:
		return "ливень"
	case code >= 85 && code <= 86:
		return "снегопад"
	case code >= 95:
		return "гроза"
	default:
		return "облачно"
	}
}

func resolveCityCoords(ctx context.Context, hc *http.Client, city string) (geoPoint, error) {
	if raw, err := os.ReadFile(geoCacheFile); err == nil {
		var cached geoPoint
		if json.Unmarshal(raw, &cached) == nil && strings.EqualFold(cached.City, city) && cached.Lat != 0 {
			return cached, nil
		}
	}
	u := "https://geocoding-api.open-meteo.com/v1/search?count=1&language=ru&name=" + url.QueryEscape(city)
	req, _ := http.NewRequestWithContext(ctx, http.MethodGet, u, nil)
	resp, err := hc.Do(req)
	if err != nil {
		return geoPoint{}, err
	}
	defer resp.Body.Close()
	var res struct {
		Results []struct {
			Name      string  `json:"name"`
			Latitude  float64 `json:"latitude"`
			Longitude float64 `json:"longitude"`
		} `json:"results"`
	}
	if body, _ := io.ReadAll(io.LimitReader(resp.Body, 64<<10)); json.Unmarshal(body, &res) == nil && len(res.Results) > 0 {
		pt := geoPoint{City: city, Lat: res.Results[0].Latitude, Lon: res.Results[0].Longitude}
		if b, err := json.Marshal(pt); err == nil {
			_ = os.WriteFile(geoCacheFile, b, 0o600)
		}
		return pt, nil
	}
	return geoPoint{}, fmt.Errorf("city not found: %s", city)
}

func fetchWeather(ctx context.Context, hc *http.Client, city string) (map[string]any, error) {
	pt, err := resolveCityCoords(ctx, hc, city)
	if err != nil {
		return nil, err
	}
	u := fmt.Sprintf("https://api.open-meteo.com/v1/forecast?latitude=%.4f&longitude=%.4f&current=temperature_2m,weather_code,wind_speed_10m&hourly=temperature_2m,precipitation_probability,weather_code&daily=temperature_2m_max,temperature_2m_min&timezone=auto&forecast_days=1", pt.Lat, pt.Lon)
	req, _ := http.NewRequestWithContext(ctx, http.MethodGet, u, nil)
	resp, err := hc.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	var res struct {
		Current struct {
			Temp float64 `json:"temperature_2m"`
			Code int     `json:"weather_code"`
			Wind float64 `json:"wind_speed_10m"`
		} `json:"current"`
		Hourly struct {
			Temp []float64 `json:"temperature_2m"`
			Prob []int     `json:"precipitation_probability"`
			Code []int     `json:"weather_code"`
		} `json:"hourly"`
		Daily struct {
			Max []float64 `json:"temperature_2m_max"`
			Min []float64 `json:"temperature_2m_min"`
		} `json:"daily"`
	}
	body, _ := io.ReadAll(io.LimitReader(resp.Body, 128<<10))
	if json.Unmarshal(body, &res) != nil {
		return nil, fmt.Errorf("weather parse error")
	}
	slot := func(idx int) map[string]any {
		if idx < 0 || idx >= len(res.Hourly.Temp) {
			return nil
		}
		m := map[string]any{"temp_c": int(res.Hourly.Temp[idx] + 0.5)}
		if idx < len(res.Hourly.Code) {
			m["condition"] = wmoConditionRU(res.Hourly.Code[idx])
		}
		if idx < len(res.Hourly.Prob) {
			m["precip_pct"] = res.Hourly.Prob[idx]
		}
		return m
	}
	out := map[string]any{
		"city":      city,
		"now_c":     int(res.Current.Temp + 0.5),
		"condition": wmoConditionRU(res.Current.Code),
		"wind_kmh":  int(res.Current.Wind + 0.5),
		"morning":   slot(9),
		"afternoon": slot(15),
		"evening":   slot(21),
		"night":     slot(23),
	}
	if len(res.Daily.Min) > 0 {
		out["min_c"] = int(res.Daily.Min[0] + 0.5)
	}
	if len(res.Daily.Max) > 0 {
		out["max_c"] = int(res.Daily.Max[0] + 0.5)
	}
	return out, nil
}

func fetchRSS(ctx context.Context, hc *http.Client, feedURL, label string, family bool, limit int) ([]string, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, feedURL, nil)
	if err != nil {
		return nil, err
	}
	req.Header.Set("User-Agent", "ytm-mcp-smart/1.0")
	resp, err := hc.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("HTTP %d", resp.StatusCode)
	}
	body, _ := io.ReadAll(io.LimitReader(resp.Body, 256<<10))
	var rss struct {
		Channel struct {
			Items []struct {
				Title string `xml:"title"`
			} `xml:"item"`
		} `xml:"channel"`
	}
	if xml.Unmarshal(body, &rss) != nil {
		return nil, fmt.Errorf("rss parse error")
	}
	out := make([]string, 0, limit)
	for _, it := range rss.Channel.Items {
		t := strings.TrimSpace(it.Title)
		if t == "" || (family && !isFamilySafe(t)) {
			continue
		}
		if isSeenAndMark("rss:" + t) {
			continue
		}
		if label != "" {
			out = append(out, fmt.Sprintf("[%s] %s", label, t))
		} else {
			out = append(out, t)
		}
		if len(out) >= limit {
			break
		}
	}
	return out, nil
}

func fetchHistoryEvents(ctx context.Context, hc *http.Client, family bool, limit int) ([]string, error) {
	now := time.Now()
	u := fmt.Sprintf("https://ru.wikipedia.org/api/rest_v1/feed/onthisday/events/%02d/%02d", int(now.Month()), now.Day())
	req, _ := http.NewRequestWithContext(ctx, http.MethodGet, u, nil)
	req.Header.Set("User-Agent", "ytm-mcp-smart/1.0")
	resp, err := hc.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("HTTP %d", resp.StatusCode)
	}
	var res struct {
		Events []struct {
			Year int    `json:"year"`
			Text string `json:"text"`
		} `json:"events"`
	}
	body, _ := io.ReadAll(io.LimitReader(resp.Body, 256<<10))
	if json.Unmarshal(body, &res) != nil {
		return nil, fmt.Errorf("history parse error")
	}
	out := make([]string, 0, limit)
	for _, ev := range res.Events {
		if ev.Year <= 0 || strings.TrimSpace(ev.Text) == "" {
			continue
		}
		if family && !isFamilySafe(ev.Text) {
			continue
		}
		line := fmt.Sprintf("%d год: %s", ev.Year, strings.TrimSpace(ev.Text))
		if isSeenAndMark("hist:" + line) {
			continue
		}
		out = append(out, line)
		if len(out) >= limit {
			break
		}
	}
	return out, nil
}

var verifiedFacts = []string{
	"На Венере сутки длятся дольше года: один оборот вокруг оси занимает 243 земных дня, а вокруг Солнца — 225 дней.",
	"Осьминоги имеют три сердца и голубую кровь на основе меди вместо железа.",
	"Звук в воде распространяется примерно в четыре раза быстрее, чем в воздухе.",
	"Бамбук может вырастать до 90 сантиметров за одни сутки.",
	"Луна каждый год удаляется от Земли примерно на 3,8 сантиметра.",
	"Пчёлы умеют считать до четырёх и распознавать человеческие лица.",
	"Эйфелева башня летом в жару становится выше примерно на 15 сантиметров из-за теплового расширения металла.",
	"Самая глубокая точка Мирового океана — Бездна Челленджера в Марианской впадине, почти 11 километров.",
}

var wisdomQuotes = []string{
	"Маленькие шаги каждый день приводят к большим переменам.",
	"Лучшее время начать что-то хорошее — прямо сейчас.",
	"Любопытство — главный двигатель открытий в любом возрасте.",
	"Терпение и доброе слово открывают больше дверей, чем спешка.",
	"Хорошее настроение утром задаёт тон всему дню.",
	"Учиться новому никогда не поздно и всегда интересно.",
	"Порядок в делах начинается с ясной первой цели на день.",
	"Улыбка — самый короткий путь к хорошему разговору.",
}

func pickFreshFromBank(prefix string, bank []string) string {
	for _, item := range bank {
		if !isSeenAndMark(prefix + ":" + item) {
			return item
		}
	}
	return bank[int(time.Now().Unix())%len(bank)]
}

func handleMorningConfig(rawArgs json.RawMessage) any {
	var args struct {
		City         *string  `json:"city"`
		Topics       []string `json:"topics"`
		RSSURLs      []string `json:"rss_urls"`
		AddRSSURL    *string  `json:"add_rss_url"`
		Duration     *string  `json:"duration"`
		FamilyMode   *bool    `json:"family_mode"`
		MusicQuery   *string  `json:"music_query"`
		MusicEnabled *bool    `json:"music_enabled"`
	}
	_ = json.Unmarshal(rawArgs, &args)
	cfg := loadMorningConfig()
	if args.City != nil && strings.TrimSpace(*args.City) != "" {
		cfg.City = strings.TrimSpace(*args.City)
		_ = os.Remove(geoCacheFile)
	}
	if len(args.Topics) > 0 {
		cfg.Topics = args.Topics
	}
	if args.RSSURLs != nil {
		cfg.RSSURLs = args.RSSURLs
	}
	if args.AddRSSURL != nil && strings.TrimSpace(*args.AddRSSURL) != "" {
		cfg.RSSURLs = append(cfg.RSSURLs, strings.TrimSpace(*args.AddRSSURL))
	}
	if args.Duration != nil && (*args.Duration == "short" || *args.Duration == "medium" || *args.Duration == "long") {
		cfg.Duration = *args.Duration
	}
	if args.FamilyMode != nil {
		cfg.FamilyMode = *args.FamilyMode
	}
	if args.MusicQuery != nil && strings.TrimSpace(*args.MusicQuery) != "" {
		cfg.MusicQuery = strings.TrimSpace(*args.MusicQuery)
	}
	if args.MusicEnabled != nil {
		cfg.MusicEnabled = *args.MusicEnabled
	}
	if err := saveMorningConfig(cfg); err != nil {
		return map[string]any{"status": "error", "error": err.Error()}
	}
	return map[string]any{"status": "ok", "config": cfg}
}

func handleMorningBriefing(rawArgs json.RawMessage) any {
	loadMorningSeen()
	var args struct {
		City       string `json:"city"`
		MusicQuery string `json:"music_query"`
		PlayMusic  *bool  `json:"play_music"`
	}
	_ = json.Unmarshal(rawArgs, &args)
	cfg := loadMorningConfig()
	if strings.TrimSpace(args.City) != "" {
		cfg.City = strings.TrimSpace(args.City)
	}
	if strings.TrimSpace(args.MusicQuery) != "" {
		cfg.MusicQuery = strings.TrimSpace(args.MusicQuery)
	}
	shouldPlay := cfg.MusicEnabled
	if args.PlayMusic != nil {
		shouldPlay = *args.PlayMusic
	}

	perFeedLimit := 2
	histLimit := 1
	if cfg.Duration == "short" {
		perFeedLimit = 1
		histLimit = 0
	} else if cfg.Duration == "long" {
		perFeedLimit = 3
		histLimit = 2
	}

	ctx, cancel := context.WithTimeout(context.Background(), 4500*time.Millisecond)
	defer cancel()
	hc := &http.Client{Timeout: 3500 * time.Millisecond}

	var mu sync.Mutex
	var weather map[string]any
	var news []string
	var history []string
	var failed []string
	var musicTrack Track
	var wg sync.WaitGroup

	// 1. Weather (by explicit city, full day)
	wg.Add(1)
	go func() {
		defer wg.Done()
		w, err := fetchWeather(ctx, hc, cfg.City)
		mu.Lock()
		defer mu.Unlock()
		if err != nil {
			failed = append(failed, "weather:"+err.Error())
		} else {
			weather = w
		}
	}()

	// 2. Topics / RSS feeds in parallel
	topicFeedMap := map[string]struct{ url, label string }{
		"news":    {"https://lenta.ru/rss/news", "Новости"},
		"tech":    {"https://habr.com/ru/rss/news/", "Технологии"},
		"science": {"https://nplus1.ru/rss", "Наука"},
		"sport":   {"https://lenta.ru/rss/news/sport", "Спорт"},
	}
	wantHistory := false
	for _, tp := range cfg.Topics {
		tlow := strings.ToLower(strings.TrimSpace(tp))
		if tlow == "history" {
			wantHistory = true
			continue
		}
		if f, ok := topicFeedMap[tlow]; ok {
			wg.Add(1)
			go func(u, lbl string) {
				defer wg.Done()
				items, err := fetchRSS(ctx, hc, u, lbl, cfg.FamilyMode, perFeedLimit)
				mu.Lock()
				defer mu.Unlock()
				if err != nil {
					failed = append(failed, lbl)
				} else {
					news = append(news, items...)
				}
			}(f.url, f.label)
		}
	}
	for _, cu := range cfg.RSSURLs {
		wg.Add(1)
		go func(u string) {
			defer wg.Done()
			items, err := fetchRSS(ctx, hc, u, "RSS", cfg.FamilyMode, perFeedLimit)
			mu.Lock()
			defer mu.Unlock()
			if err != nil {
				failed = append(failed, u)
			} else {
				news = append(news, items...)
			}
		}(cu)
	}

	// 3. Wikipedia OnThisDay history
	if wantHistory && histLimit > 0 {
		wg.Add(1)
		go func() {
			defer wg.Done()
			evs, err := fetchHistoryEvents(ctx, hc, cfg.FamilyMode, histLimit)
			mu.Lock()
			defer mu.Unlock()
			if err != nil {
				failed = append(failed, "history")
			} else {
				history = evs
			}
		}()
	}

	// 4. Morning music candidate (NO fixed sleep; quasar-bridge triggers after TTS!)
	if shouldPlay {
		wg.Add(1)
		go func() {
			defer wg.Done()
			if tracks, err := searchTracks(cfg.MusicQuery); err == nil && len(tracks) > 0 {
				ranked := rankCandidates(tracks, cfg.MusicQuery, "music", getExcludedSet(nil))
				for _, r := range ranked {
					if !isSeenAndMark("music:" + r.Track.ID) {
						musicTrack = r.Track
						break
					}
				}
				if musicTrack.ID == "" && len(ranked) > 0 {
					musicTrack = ranked[0].Track
				}
			}
		}()
	}

	wg.Wait()
	fact := pickFreshFromBank("fact", verifiedFacts)
	wisdom := pickFreshFromBank("wisdom", wisdomQuotes)
	logLine(fmt.Sprintf("morning_briefing city=%q dur=%s news=%d hist=%d failed=%v music=%s",
		cfg.City, cfg.Duration, len(news), len(history), failed, musicTrack.ID))

	return map[string]any{
		"status":           "ok",
		"duration_mode":    cfg.Duration,
		"family_mode":      cfg.FamilyMode,
		"weather":          weather,
		"news":             news,
		"history":          history,
		"fact":             fact,
		"wisdom":           wisdom,
		"pending_music_id": musicTrack.ID,
		"music_title":      musicTrack.Title,
		"music_artists":    musicTrack.Artists,
		"sources_failed":   failed,
	}
}
