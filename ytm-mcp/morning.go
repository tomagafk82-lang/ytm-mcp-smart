package main

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"encoding/xml"
	"fmt"
	"html"
	"io"
	"math"
	"net"
	"net/http"
	"net/url"
	"os"
	"regexp"
	"strings"
	"sync"
	"time"
)

const (
	morningConfigFile = "/data/opt/ytm-morning-config.json"
	morningSeenFile   = "/data/opt/ytm-morning-seen.json"
	geoCacheFile      = "/tmp/ytm-morning-geo.json"
	maxCustomRSS      = 5
)

type MorningConfig struct {
	City         string   `json:"city"`
	Lat          float64  `json:"lat,omitempty"`
	Lon          float64  `json:"lon,omitempty"`
	Timezone     string   `json:"timezone,omitempty"`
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
		Timezone:     "Europe/Moscow",
		Topics:       []string{"news", "tech", "history"},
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
		cfg.Topics = []string{"news", "tech", "history"}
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

func seenHash(key string) string {
	sum := sha256.Sum256([]byte(key))
	return hex.EncodeToString(sum[:8])
}

func loadMorningSeen() {
	seenMu.Lock()
	defer seenMu.Unlock()
	raw, err := os.ReadFile(morningSeenFile)
	if err != nil {
		return
	}
	_ = json.Unmarshal(raw, &seenDB)
}

func isSeen(key string) bool {
	h := seenHash(key)
	seenMu.Lock()
	defer seenMu.Unlock()
	exp, ok := seenDB[h]
	return ok && exp > time.Now().Unix()
}

func markSeenBatch(keys []string) {
	if len(keys) == 0 {
		return
	}
	seenMu.Lock()
	defer seenMu.Unlock()
	now := time.Now().Unix()
	for _, k := range keys {
		seenDB[seenHash(k)] = now + 30*24*3600
	}
	if len(seenDB) > 200 {
		for k, v := range seenDB {
			if v <= now {
				delete(seenDB, k)
			}
		}
	}
	if b, err := json.Marshal(seenDB); err == nil {
		_ = os.WriteFile(morningSeenFile, b, 0o600)
	}
}

var familyBlockedWords = []string{
	"убийств", "убил", "погиб", "смерт", "труп", "теракт", "взрыв", "стрельб",
	"изнасилован", "педофил", "наркот", "суицид", "самоубий", "ягодиц",
	"обнажен", "эротик", "порно", "секс", "интим", "расчлен", "пыток", "пытки",
	"арестован", "тюрьм", "катастроф", "крушени", "испражнен", "экскрем", "фекал",
	"скандал", "жертв", "ранен", "войн", "ракет", "обстрел", "дрон", "бпла",
	"истязан", "избиен", "избил", "приговор", "уголовн", "осужден", "судим", "пытк",
	"взорвал", "вторжен", "диверси", "спецоперац", "фронт", "секуал", "пошл",
	// Military briefings, strikes, air-defense reports, crime & tabloid filler
	"вс рф", "всу", "пво", "перемир", "ударил", "удар по", "ударов по", "поражени",
	"атаковал", "атак ", "ликвидирован", "беспилотник", "военн", "минобороны",
	"генштаб", " сво ", "снаряд", "бомб", "боевик", "армии", "армию", "боеприпас",
	"подрыв", "поджог", "задержан", "следком", "прокуратур", "суд арест", "дтп",
	"пожар", "сгорел", "утонул", "отравлен", "ботулизм", "заражен", "сухогруз",
	"высокоскоростн", "цахал", "хамас", "хезболл", "пентагон", "обмен плен",
	"дни рождения", "диетолог назвал", "гороскоп", "приметы на", "похудеть к",
	"землетрясен", "цунами", "наводнен",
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

func validateRSSURL(raw string) error {
	u, err := url.Parse(strings.TrimSpace(raw))
	if err != nil || (u.Scheme != "http" && u.Scheme != "https") || u.Hostname() == "" {
		return fmt.Errorf("invalid RSS URL")
	}
	host := strings.ToLower(u.Hostname())
	if host == "localhost" || strings.HasSuffix(host, ".local") || strings.HasSuffix(host, ".internal") {
		return fmt.Errorf("local RSS host not allowed")
	}
	if ip := net.ParseIP(host); ip != nil {
		if ip.IsLoopback() || ip.IsPrivate() || ip.IsLinkLocalUnicast() || ip.IsMulticast() || ip.IsUnspecified() {
			return fmt.Errorf("private RSS IP not allowed")
		}
	}
	return nil
}

var htmlTagRe = regexp.MustCompile(`<[^>]*>`)

func cleanHTMLSummary(raw string, maxRunes int) string {
	s := htmlTagRe.ReplaceAllString(raw, " ")
	s = html.UnescapeString(s)
	s = strings.Join(strings.Fields(s), " ")
	rs := []rune(s)
	if len(rs) > maxRunes {
		return string(rs[:maxRunes]) + "…"
	}
	return s
}

func parsePubDate(raw string) (time.Time, bool) {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return time.Time{}, false
	}
	layouts := []string{time.RFC1123Z, time.RFC1123, time.RFC822Z, time.RFC822, time.RFC3339}
	for _, l := range layouts {
		if t, err := time.Parse(l, raw); err == nil {
			return t, true
		}
	}
	return time.Time{}, false
}

type geoPoint struct {
	City string  `json:"city"`
	Lat  float64 `json:"lat"`
	Lon  float64 `json:"lon"`
	TZ   string  `json:"tz"`
}

func roundTemp(v float64) int {
	return int(math.Round(v))
}

func wmoConditionRU(code int) string {
	switch code {
	case 0:
		return "ясно"
	case 1, 2:
		return "переменная облачность"
	case 3:
		return "пасмурно"
	case 45, 48:
		return "туман"
	case 51, 53, 55:
		return "морось"
	case 56, 57, 66, 67:
		return "ледяной дождь"
	case 61, 63, 65:
		return "дождь"
	case 71, 73, 75:
		return "снег"
	case 77:
		return "снежная крупа"
	case 80, 81, 82:
		return "ливень"
	case 85, 86:
		return "снегопад"
	case 95, 96, 99:
		return "гроза"
	default:
		return "облачно"
	}
}

func resolveCoords(ctx context.Context, hc *http.Client, cfg MorningConfig) (geoPoint, error) {
	if cfg.Lat != 0 || cfg.Lon != 0 {
		tz := cfg.Timezone
		if tz == "" {
			tz = "auto"
		}
		return geoPoint{City: cfg.City, Lat: cfg.Lat, Lon: cfg.Lon, TZ: tz}, nil
	}
	if raw, err := os.ReadFile(geoCacheFile); err == nil {
		var cached geoPoint
		if json.Unmarshal(raw, &cached) == nil && strings.EqualFold(cached.City, cfg.City) && (cached.Lat != 0 || cached.Lon != 0) {
			return cached, nil
		}
	}
	u := "https://geocoding-api.open-meteo.com/v1/search?count=1&language=ru&name=" + url.QueryEscape(cfg.City)
	req, _ := http.NewRequestWithContext(ctx, http.MethodGet, u, nil)
	resp, err := hc.Do(req)
	if err != nil {
		return geoPoint{}, err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return geoPoint{}, fmt.Errorf("geocoding HTTP %d", resp.StatusCode)
	}
	var res struct {
		Results []struct {
			Name      string  `json:"name"`
			Latitude  float64 `json:"latitude"`
			Longitude float64 `json:"longitude"`
			Timezone  string  `json:"timezone"`
		} `json:"results"`
	}
	if body, _ := io.ReadAll(io.LimitReader(resp.Body, 64<<10)); json.Unmarshal(body, &res) == nil && len(res.Results) > 0 {
		pt := geoPoint{City: cfg.City, Lat: res.Results[0].Latitude, Lon: res.Results[0].Longitude, TZ: res.Results[0].Timezone}
		if b, err := json.Marshal(pt); err == nil {
			_ = os.WriteFile(geoCacheFile, b, 0o600)
		}
		return pt, nil
	}
	return geoPoint{}, fmt.Errorf("city not found: %s", cfg.City)
}

func windDirRU(deg float64) string {
	dirs := []string{"северный", "северо-восточный", "восточный", "юго-восточный", "южный", "юго-западный", "западный", "северо-западный"}
	idx := int(math.Round(deg/45.0)) % 8
	if idx < 0 {
		idx += 8
	}
	return dirs[idx]
}

func hpaToMmHg(hpa float64) int {
	return int(math.Round(hpa * 0.750062))
}

func extractClockHHMM(iso string) string {
	if idx := strings.IndexByte(iso, 'T'); idx >= 0 && len(iso) >= idx+6 {
		return iso[idx+1 : idx+6]
	}
	return iso
}

func fetchWeather(ctx context.Context, hc *http.Client, cfg MorningConfig) (map[string]any, error) {
	pt, err := resolveCoords(ctx, hc, cfg)
	if err != nil {
		return nil, err
	}
	tz := pt.TZ
	if tz == "" {
		tz = "auto"
	}
	u := fmt.Sprintf(
		"https://api.open-meteo.com/v1/forecast?latitude=%.4f&longitude=%.4f&wind_speed_unit=ms"+
			"&current=temperature_2m,apparent_temperature,relative_humidity_2m,surface_pressure,weather_code,wind_speed_10m,wind_gusts_10m,wind_direction_10m"+
			"&hourly=temperature_2m,apparent_temperature,precipitation_probability,precipitation,weather_code,wind_speed_10m"+
			"&daily=temperature_2m_max,temperature_2m_min,apparent_temperature_max,apparent_temperature_min,precipitation_sum,precipitation_probability_max,wind_speed_10m_max,sunrise,sunset"+
			"&timezone=%s&forecast_days=1",
		pt.Lat, pt.Lon, url.QueryEscape(tz))
	req, _ := http.NewRequestWithContext(ctx, http.MethodGet, u, nil)
	resp, err := hc.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("weather HTTP %d", resp.StatusCode)
	}
	var res struct {
		Current struct {
			Temp      float64 `json:"temperature_2m"`
			FeelsLike float64 `json:"apparent_temperature"`
			Humidity  int     `json:"relative_humidity_2m"`
			Pressure  float64 `json:"surface_pressure"`
			Code      int     `json:"weather_code"`
			Wind      float64 `json:"wind_speed_10m"`
			Gusts     float64 `json:"wind_gusts_10m"`
			WindDir   float64 `json:"wind_direction_10m"`
		} `json:"current"`
		Hourly struct {
			Temp      []float64 `json:"temperature_2m"`
			FeelsLike []float64 `json:"apparent_temperature"`
			Prob      []int     `json:"precipitation_probability"`
			Precip    []float64 `json:"precipitation"`
			Code      []int     `json:"weather_code"`
			Wind      []float64 `json:"wind_speed_10m"`
		} `json:"hourly"`
		Daily struct {
			Max          []float64 `json:"temperature_2m_max"`
			Min          []float64 `json:"temperature_2m_min"`
			FeelsMax     []float64 `json:"apparent_temperature_max"`
			FeelsMin     []float64 `json:"apparent_temperature_min"`
			PrecipSum    []float64 `json:"precipitation_sum"`
			PrecipMaxPct []int     `json:"precipitation_probability_max"`
			WindMax      []float64 `json:"wind_speed_10m_max"`
			Sunrise      []string  `json:"sunrise"`
			Sunset       []string  `json:"sunset"`
		} `json:"daily"`
	}
	body, _ := io.ReadAll(io.LimitReader(resp.Body, 192<<10))
	if json.Unmarshal(body, &res) != nil {
		return nil, fmt.Errorf("weather parse error")
	}
	maxPrecip := 0
	for _, p := range res.Hourly.Prob {
		if p > maxPrecip {
			maxPrecip = p
		}
	}
	if len(res.Daily.PrecipMaxPct) > 0 && res.Daily.PrecipMaxPct[0] > maxPrecip {
		maxPrecip = res.Daily.PrecipMaxPct[0]
	}
	slot := func(idx int) map[string]any {
		if idx < 0 || idx >= len(res.Hourly.Temp) {
			return nil
		}
		m := map[string]any{"temp_c": roundTemp(res.Hourly.Temp[idx])}
		if idx < len(res.Hourly.FeelsLike) {
			m["feels_like_c"] = roundTemp(res.Hourly.FeelsLike[idx])
		}
		if idx < len(res.Hourly.Code) {
			m["condition"] = wmoConditionRU(res.Hourly.Code[idx])
		}
		if idx < len(res.Hourly.Prob) {
			m["precip_pct"] = res.Hourly.Prob[idx]
		}
		if idx < len(res.Hourly.Wind) {
			m["wind_ms"] = roundTemp(res.Hourly.Wind[idx])
		}
		return m
	}

	var tips []string
	nowT := roundTemp(res.Current.Temp)
	if len(res.Daily.Min) > 0 && len(res.Daily.Max) > 0 && res.Daily.Min[0] <= 1 && res.Daily.Max[0] >= -2 {
		tips = append(tips, "возможна гололедица")
	}
	if maxPrecip >= 50 {
		if nowT <= 0 {
			tips = append(tips, "ожидается снег, одевайтесь теплее")
		} else {
			tips = append(tips, "стоит взять зонт")
		}
	}
	if res.Current.Gusts >= 10 || (len(res.Daily.WindMax) > 0 && res.Daily.WindMax[0] >= 10) {
		tips = append(tips, "порывистый ветер")
	}
	if nowT <= -10 {
		tips = append(tips, "морозно, пригодятся тёплые шапка и перчатки")
	}
	mmhg := hpaToMmHg(res.Current.Pressure)
	if mmhg > 0 && mmhg < 738 {
		tips = append(tips, "пониженное атмосферное давление")
	} else if mmhg > 762 {
		tips = append(tips, "повышенное атмосферное давление")
	}

	out := map[string]any{
		"city":           cfg.City,
		"now_c":          nowT,
		"feels_like_c":   roundTemp(res.Current.FeelsLike),
		"condition":      wmoConditionRU(res.Current.Code),
		"humidity_pct":   res.Current.Humidity,
		"pressure_mmhg":  mmhg,
		"wind_ms":        roundTemp(res.Current.Wind),
		"wind_gusts_ms":  roundTemp(res.Current.Gusts),
		"wind_dir":       windDirRU(res.Current.WindDir),
		"precip_max_pct": maxPrecip,
		"morning":        slot(9),
		"afternoon":      slot(15),
		"evening":        slot(21),
		"night":          slot(23),
	}
	if len(res.Daily.Min) > 0 {
		out["min_c"] = roundTemp(res.Daily.Min[0])
	}
	if len(res.Daily.Max) > 0 {
		out["max_c"] = roundTemp(res.Daily.Max[0])
	}
	if len(res.Daily.PrecipSum) > 0 {
		out["precip_sum_mm"] = math.Round(res.Daily.PrecipSum[0]*10) / 10
	}
	if len(res.Daily.Sunrise) > 0 {
		out["sunrise"] = extractClockHHMM(res.Daily.Sunrise[0])
	}
	if len(res.Daily.Sunset) > 0 {
		out["sunset"] = extractClockHHMM(res.Daily.Sunset[0])
	}
	if len(tips) > 0 {
		out["advice"] = strings.Join(tips, "; ")
	}
	return out, nil
}

type newsItem struct {
	Source  string `json:"source"`
	Title   string `json:"title"`
	Summary string `json:"summary,omitempty"`
	seenKey string
}

func fetchRSS(ctx context.Context, hc *http.Client, feedURL, label string, family bool, limit int) ([]newsItem, error) {
	if err := validateRSSURL(feedURL); err != nil {
		return nil, err
	}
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
	body, _ := io.ReadAll(io.LimitReader(resp.Body, 1<<20))
	var rss struct {
		Channel struct {
			Items []struct {
				Title       string `xml:"title"`
				Description string `xml:"description"`
				PubDate     string `xml:"pubDate"`
			} `xml:"item"`
		} `xml:"channel"`
	}
	if xml.Unmarshal(body, &rss) != nil {
		return nil, fmt.Errorf("rss parse error")
	}
	cutoff := time.Now().Add(-48 * time.Hour)
	out := make([]newsItem, 0, limit)
	for _, it := range rss.Channel.Items {
		t := strings.TrimSpace(it.Title)
		if t == "" {
			continue
		}
		if pd, ok := parsePubDate(it.PubDate); ok && pd.Before(cutoff) {
			continue
		}
		sum := cleanHTMLSummary(it.Description, 75)
		if family && (!isFamilySafe(t) || !isFamilySafe(sum)) {
			continue
		}
		// Omit redundant summary if it just repeats the title prefix (saves MCP payload budget)
		if strings.HasPrefix(strings.ToLower(sum), strings.ToLower(t[:min(len(t), 24)])) {
			sum = ""
		}
		sk := "rss:" + t
		if isSeen(sk) {
			continue
		}
		out = append(out, newsItem{Source: label, Title: t, Summary: sum, seenKey: sk})
		if len(out) >= limit {
			break
		}
	}
	return out, nil
}

func fetchHistoryAndFact(ctx context.Context, hc *http.Client, family bool, histLimit int) (events []string, wikiFact string, seenKeys []string, err error) {
	now := time.Now()
	u := fmt.Sprintf("https://ru.wikipedia.org/api/rest_v1/feed/onthisday/events/%02d/%02d", int(now.Month()), now.Day())
	req, _ := http.NewRequestWithContext(ctx, http.MethodGet, u, nil)
	req.Header.Set("User-Agent", "ytm-mcp-smart/1.0")
	resp, derr := hc.Do(req)
	if derr != nil {
		return nil, "", nil, derr
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return nil, "", nil, fmt.Errorf("HTTP %d", resp.StatusCode)
	}
	var res struct {
		Events []struct {
			Year int    `json:"year"`
			Text string `json:"text"`
		} `json:"events"`
	}
	body, _ := io.ReadAll(io.LimitReader(resp.Body, 1<<20))
	if json.Unmarshal(body, &res) != nil {
		return nil, "", nil, fmt.Errorf("history parse error")
	}
	for _, ev := range res.Events {
		if ev.Year <= 0 || strings.TrimSpace(ev.Text) == "" {
			continue
		}
		if family && !isFamilySafe(ev.Text) {
			continue
		}
		line := fmt.Sprintf("%d год: %s", ev.Year, strings.TrimSpace(ev.Text))
		sk := "hist:" + line
		if isSeen(sk) {
			continue
		}
		events = append(events, line)
		seenKeys = append(seenKeys, sk)
		if len(events) >= histLimit {
			break
		}
	}

	// Also try Wikipedia featured "Знаете ли вы?" for a fresh verifiable fact
	fu := fmt.Sprintf("https://ru.wikipedia.org/api/rest_v1/feed/featured/%04d/%02d/%02d", now.Year(), int(now.Month()), now.Day())
	freq, _ := http.NewRequestWithContext(ctx, http.MethodGet, fu, nil)
	freq.Header.Set("User-Agent", "ytm-mcp-smart/1.0")
	if fresp, ferr := hc.Do(freq); ferr == nil {
		defer fresp.Body.Close()
		if fresp.StatusCode == http.StatusOK {
			var feat struct {
				DYK []struct {
					Text string `json:"text"`
				} `json:"dyk"`
			}
			fb, _ := io.ReadAll(io.LimitReader(fresp.Body, 1<<20))
			if json.Unmarshal(fb, &feat) == nil {
				for _, d := range feat.DYK {
					txt := cleanHTMLSummary(d.Text, 180)
					if txt == "" || (family && !isFamilySafe(txt)) {
						continue
					}
					sk := "fact:" + txt
					if !isSeen(sk) {
						wikiFact = txt
						seenKeys = append(seenKeys, sk)
						break
					}
				}
			}
		}
	}
	return events, wikiFact, seenKeys, nil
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
	"У жирафа столько же шейных позвонков, сколько и у человека — семь, только каждый намного длиннее.",
	"Колибри — единственная птица, способная уверенно летать задом наперёд.",
	"Мёд практически не портится: археологи находили съедобный мёд в древнеегипетских гробницах.",
	"Молния нагревает воздух вокруг себя примерно до 30 000 градусов — в пять раз горячее поверхности Солнца.",
	"Улитка может спать до трёх лет, если вокруг слишком сухо или холодно.",
	"Свет от Солнца до Земли доходит примерно за 8 минут и 20 секунд.",
	"Белые медведи на самом деле имеют чёрную кожу, а их шерсть полая и прозрачная.",
	"Самая большая пустыня на Земле — Антарктида, потому что пустыней называют любую область с крайне малым количеством осадков.",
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
	"Кто не боится задавать вопросы, тот быстрее находит ответы.",
	"Забота о близких делает любой день по-настоящему удачным.",
	"Настоящая сила — в спокойствии и доброжелательности.",
	"Каждый новый день приносит шанс узнать что-то удивительное.",
	"Даже самая длинная дорога начинается с первого шага.",
	"Умение слушать ценится не меньше умения говорить.",
	"Благодарность за простые вещи делает жизнь богаче.",
	"Доброе дело, сделанное с утра, заряжает энергией на весь день.",
}

func pickFreshFromBank(prefix string, bank []string) (string, string) {
	for _, item := range bank {
		sk := prefix + ":" + item
		if !isSeen(sk) {
			return item, sk
		}
	}
	item := bank[int(time.Now().Unix())%len(bank)]
	return item, prefix + ":" + item
}

func handleMorningConfig(rawArgs json.RawMessage) any {
	var args struct {
		City         *string  `json:"city"`
		Lat          *float64 `json:"lat"`
		Lon          *float64 `json:"lon"`
		Timezone     *string  `json:"timezone"`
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
		if args.Lat == nil && args.Lon == nil {
			cfg.Lat, cfg.Lon = 0, 0
		}
		_ = os.Remove(geoCacheFile)
	}
	if args.Lat != nil {
		cfg.Lat = *args.Lat
	}
	if args.Lon != nil {
		cfg.Lon = *args.Lon
	}
	if args.Timezone != nil && strings.TrimSpace(*args.Timezone) != "" {
		cfg.Timezone = strings.TrimSpace(*args.Timezone)
	}
	if len(args.Topics) > 0 {
		cfg.Topics = args.Topics
	}
	if args.RSSURLs != nil {
		valid := make([]string, 0, maxCustomRSS)
		for _, u := range args.RSSURLs {
			if validateRSSURL(u) == nil && len(valid) < maxCustomRSS {
				valid = append(valid, strings.TrimSpace(u))
			}
		}
		cfg.RSSURLs = valid
	}
	if args.AddRSSURL != nil && strings.TrimSpace(*args.AddRSSURL) != "" {
		u := strings.TrimSpace(*args.AddRSSURL)
		if err := validateRSSURL(u); err != nil {
			return map[string]any{"status": "error", "error": err.Error()}
		}
		if len(cfg.RSSURLs) >= maxCustomRSS {
			return map[string]any{"status": "error", "error": "max 5 custom RSS URLs allowed"}
		}
		cfg.RSSURLs = append(cfg.RSSURLs, u)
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
		cfg.Lat, cfg.Lon = 0, 0
	}
	if strings.TrimSpace(args.MusicQuery) != "" {
		cfg.MusicQuery = strings.TrimSpace(args.MusicQuery)
	}
	shouldPlay := cfg.MusicEnabled
	if args.PlayMusic != nil {
		shouldPlay = *args.PlayMusic
	}

	perFeedLimit := 4
	histLimit := 1
	if cfg.Duration == "short" {
		perFeedLimit = 3
		histLimit = 0
	} else if cfg.Duration == "long" {
		perFeedLimit = 5
		histLimit = 2
	}

	ctx, cancel := context.WithTimeout(context.Background(), 4200*time.Millisecond)
	defer cancel()
	hc := &http.Client{Timeout: 3500 * time.Millisecond}

	var mu sync.Mutex
	var weather map[string]any
	var news []newsItem
	var history []string
	var wikiFact string
	var toMark []string
	var failed []string
	var musicTrack Track
	var wg sync.WaitGroup

	// 1. Weather (by explicit coords or city, full day + wind/pressure/humidity/sunrise)
	wg.Add(1)
	go func() {
		defer wg.Done()
		w, err := fetchWeather(ctx, hc, cfg)
		mu.Lock()
		defer mu.Unlock()
		if err != nil {
			failed = append(failed, "weather:"+err.Error())
		} else {
			weather = w
		}
	}()

	// 2. High-signal Russian top-news, tech, science & sport RSS feeds in parallel
	type feedSpec struct{ url, label string }
	topicFeeds := map[string][]feedSpec{
		"news": {
			{"https://lenta.ru/rss/top7", "Lenta Топ дня"},
			{"https://www.vedomosti.ru/rss/news", "Ведомости"},
		},
		"tech": {
			{"https://3dnews.ru/news/rss/", "3DNews"},
			{"https://www.ixbt.com/export/news.rss", "iXBT"},
		},
		"science": {
			{"https://nplus1.ru/rss", "N+1 Наука"},
		},
		"sport": {
			{"https://lenta.ru/rss/news/sport", "Спорт"},
		},
	}
	wantHistory := false
	seenFeedURL := map[string]bool{}
	for _, tp := range cfg.Topics {
		tlow := strings.ToLower(strings.TrimSpace(tp))
		if tlow == "history" {
			wantHistory = true
			continue
		}
		if feeds, ok := topicFeeds[tlow]; ok {
			for _, f := range feeds {
				if seenFeedURL[f.url] {
					continue
				}
				seenFeedURL[f.url] = true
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
	}
	for i, cu := range cfg.RSSURLs {
		if i >= maxCustomRSS {
			break
		}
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

	// 3. Wikipedia OnThisDay history + Featured DYK fact
	if wantHistory || histLimit >= 0 {
		wg.Add(1)
		go func() {
			defer wg.Done()
			evs, wfact, keys, err := fetchHistoryAndFact(ctx, hc, cfg.FamilyMode, max(1, histLimit))
			mu.Lock()
			defer mu.Unlock()
			if err != nil {
				logLine("morning_history_err err=" + err.Error())
				failed = append(failed, "history")
			} else {
				if histLimit > 0 {
					history = evs
				}
				wikiFact = wfact
				toMark = append(toMark, keys...)
			}
		}()
	}

	// 4. Morning music candidate (launched via ytm-mcp after TTS!)
	if shouldPlay {
		wg.Add(1)
		go func() {
			defer wg.Done()
			if tracks, err := searchTracks(cfg.MusicQuery); err == nil && len(tracks) > 0 {
				ranked := rankCandidates(tracks, cfg.MusicQuery, "music", getExcludedSet(nil))
				for _, r := range ranked {
					if cfg.FamilyMode && !isFamilySafe(r.Track.Title+" "+r.Track.Artists) {
						continue
					}
					if !isSeen("music:" + r.Track.ID) {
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

	// Deduplicate & build a diverse pool of up to 8 fresh high-signal news candidates
	// across sources (fits comfortably within quasar-bridge's 4000-rune MCP payload cap).
	news = selectDiverseNewsPool(news, 8)
	// Mark only top 4 as seen so remaining fresh stories stay available later today.
	for i, n := range news {
		if i >= 4 {
			break
		}
		toMark = append(toMark, n.seenKey)
	}
	fact := wikiFact
	if fact == "" {
		f, fkey := pickFreshFromBank("fact", verifiedFacts)
		fact = f
		toMark = append(toMark, fkey)
	}
	wisdom, wkey := pickFreshFromBank("wisdom", wisdomQuotes)
	toMark = append(toMark, wkey)
	if musicTrack.ID != "" {
		toMark = append(toMark, "music:"+musicTrack.ID)
	}

	status := "ok"
	if weather == nil && len(news) == 0 && len(history) == 0 {
		status = "error"
	} else if len(failed) > 0 {
		status = "partial"
	}
	if status != "error" {
		markSeenBatch(toMark)
	}

	logLine(fmt.Sprintf("morning_briefing status=%s city=%q dur=%s news=%d hist=%d failed=%v music=%s",
		status, cfg.City, cfg.Duration, len(news), len(history), failed, musicTrack.ID))

	return map[string]any{
		"status":           status,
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

func selectDiverseNewsPool(items []newsItem, limit int) []newsItem {
	if len(items) == 0 {
		return items
	}
	bySource := map[string][]newsItem{}
	var order []string
	seenNorm := map[string]bool{}
	for _, it := range items {
		norm := normalizeText(it.Title)
		if norm == "" || seenNorm[norm] {
			continue
		}
		seenNorm[norm] = true
		if _, ok := bySource[it.Source]; !ok {
			order = append(order, it.Source)
		}
		bySource[it.Source] = append(bySource[it.Source], it)
	}
	out := make([]newsItem, 0, min(limit, len(seenNorm)))
	for round := 0; len(out) < limit; round++ {
		added := false
		for _, src := range order {
			list := bySource[src]
			if round < len(list) {
				out = append(out, list[round])
				added = true
				if len(out) >= limit {
					break
				}
			}
		}
		if !added {
			break
		}
	}
	return out
}

func handleGetWeather(raw json.RawMessage) map[string]any {
	var args map[string]any
	_ = json.Unmarshal(raw, &args)
	cfg := loadMorningConfig()
	if c, ok := args["city"].(string); ok && strings.TrimSpace(c) != "" {
		cfg.City = strings.TrimSpace(c)
		cfg.Lat = 0
		cfg.Lon = 0
	}
	ctx, cancel := context.WithTimeout(context.Background(), 4500*time.Millisecond)
	defer cancel()
	hc := &http.Client{Timeout: 4000 * time.Millisecond}
	w, err := fetchWeather(ctx, hc, cfg)
	if err != nil {
		logLine("get_weather err=" + err.Error())
		return map[string]any{"status": "error", "error": err.Error()}
	}
	logLine(fmt.Sprintf("get_weather ok city=%v now=%v", w["city"], w["now_c"]))
	return map[string]any{"status": "ok", "weather": w}
}
