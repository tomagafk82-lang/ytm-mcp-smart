package main

import (
	"fmt"
	"sort"
	"strings"
	"unicode"
)

type Track struct {
	ID         string `json:"id"`
	Title      string `json:"title"`
	Artists    string `json:"artists"`
	DurationMS int64  `json:"duration_ms"`
}

type ScoredTrack struct {
	Track  Track
	Score  int
	Reason string
}

var stopWords = map[string]bool{
	"включи": true, "поставь": true, "включить": true, "поставить": true,
	"пожалуйста": true, "алиса": true, "песня": true, "песню": true,
	"трек": true, "музыка": true, "музыку": true, "сказка": true,
	"сказку": true, "сказки": true, "аудиосказка": true, "аудиосказку": true,
	"аудиокнига": true, "аудиокнигу": true, "про": true, "для": true,
	"слушать": true, "онлайн": true, "другую": true, "другой": true,
}

func normalizeText(s string) string {
	s = strings.ToLower(strings.ReplaceAll(strings.ReplaceAll(s, "ё", "е"), "Ё", "е"))
	var b strings.Builder
	b.Grow(len(s))
	lastSpace := false
	for _, r := range s {
		if unicode.IsLetter(r) || unicode.IsDigit(r) {
			b.WriteRune(r)
			lastSpace = false
		} else if !lastSpace {
			b.WriteByte(' ')
			lastSpace = true
		}
	}
	return strings.TrimSpace(b.String())
}

func coreTokens(query string) []string {
	norm := normalizeText(query)
	parts := strings.Fields(norm)
	out := make([]string, 0, len(parts))
	for _, p := range parts {
		if len([]rune(p)) <= 1 || stopWords[p] {
			continue
		}
		out = append(out, p)
	}
	return out
}

func editDistance(a, b []rune) int {
	la, lb := len(a), len(b)
	if la == 0 {
		return lb
	}
	if lb == 0 {
		return la
	}
	prev := make([]int, lb+1)
	curr := make([]int, lb+1)
	for j := 0; j <= lb; j++ {
		prev[j] = j
	}
	for i := 1; i <= la; i++ {
		curr[0] = i
		for j := 1; j <= lb; j++ {
			cost := 1
			if a[i-1] == b[j-1] {
				cost = 0
			}
			m := prev[j] + 1
			if curr[j-1]+1 < m {
				m = curr[j-1] + 1
			}
			if prev[j-1]+cost < m {
				m = prev[j-1] + cost
			}
			curr[j] = m
		}
		prev, curr = curr, prev
	}
	return prev[lb]
}

func isCyrillicToken(s string) bool {
	for _, r := range s {
		if r >= 0x0400 && r <= 0x04FF {
			return true
		}
	}
	return false
}

func hasWordPrefix(haystack, prefix string) bool {
	for _, w := range strings.Fields(haystack) {
		if strings.HasPrefix(w, prefix) {
			return true
		}
	}
	return false
}

func tokenMatches(haystack string, tok string) bool {
	if strings.Contains(haystack, tok) {
		return true
	}
	rt := []rune(tok)
	if len(rt) >= 5 {
		stem := string(rt[:len(rt)-2])
		if hasWordPrefix(haystack, stem) {
			return true
		}
	} else if len(rt) == 4 && isCyrillicToken(tok) {
		// Cyrillic 4-letter declensions (e.g. "арию" -> "ари" matching "ария"),
		// never Latin 4-letter acronyms (e.g. "soad" must not match "soap").
		stem := string(rt[:len(rt)-1])
		if hasWordPrefix(haystack, stem) {
			return true
		}
	}
	if len(rt) >= 5 {
		maxDist := 1
		if len(rt) >= 7 {
			maxDist = 2
		}
		for _, w := range strings.Fields(haystack) {
			rw := []rune(w)
			if len(rw) >= 4 && editDistance(rt, rw) <= maxDist {
				return true
			}
		}
	}
	return false
}

func detectContentType(query, hint string) string {
	h := strings.ToLower(strings.TrimSpace(hint))
	if h == "fairy_tale" || h == "audiobook" || h == "music" {
		return h
	}
	q := normalizeText(query)
	for _, kw := range []string{"сказк", "аудиосказ", "аудиокниг", "рассказ", "басн", "былин"} {
		if strings.Contains(q, kw) {
			return "fairy_tale"
		}
	}
	return "music"
}

func formatDuration(ms int64) string {
	if ms <= 0 {
		return "0:00"
	}
	sec := ms / 1000
	return fmt.Sprintf("%d:%02d", sec/60, sec%60)
}

func scoreCandidate(tr Track, query, contentType string) ScoredTrack {
	titleNorm := normalizeText(tr.Title)
	artistNorm := normalizeText(tr.Artists)
	combined := titleNorm + " " + artistNorm
	tokens := coreTokens(query)
	score := 0
	var reasons []string

	// 1. Core token coverage in title & artist
	titleHits := 0
	artistHits := 0
	anyHits := 0
	for _, tok := range tokens {
		inTitle := tokenMatches(titleNorm, tok)
		inArtist := tokenMatches(artistNorm, tok)
		if inTitle {
			titleHits++
		}
		if inArtist {
			artistHits++
		}
		if inTitle || inArtist {
			anyHits++
		}
	}
	if len(tokens) > 0 {
		titleRatio := (titleHits * 40) / len(tokens)
		anyRatio := (anyHits * 25) / len(tokens)
		score += titleRatio + anyRatio
		corePhrase := strings.Join(tokens, " ")
		titleInQuery := len(strings.Fields(titleNorm)) >= 2 && len([]rune(titleNorm)) >= 6 && strings.Contains(corePhrase, titleNorm)

		// Detect official YouTube Music catalog release where Artist field and Title field
		// cleanly split the user's query (e.g. query "Найк Борзов Маленькая лошадка" ->
		// Title "Лошадка", Artists "Найк Борзов"). Without this, fan uploads that cram
		// "Artist - Title" into Title under a random uploader channel outscore studio tracks.
		artistFieldTokens := coreTokens(tr.Artists)
		titleFieldTokens := coreTokens(tr.Title)
		artistFieldAllInQuery := len(artistFieldTokens) > 0
		for _, at := range artistFieldTokens {
			if !tokenMatches(corePhrase, at) {
				artistFieldAllInQuery = false
				break
			}
		}
		titleFieldAllInQuery := len(titleFieldTokens) > 0
		for _, tt := range titleFieldTokens {
			if !tokenMatches(corePhrase, tt) {
				titleFieldAllInQuery = false
				break
			}
		}
		officialCatalogMatch := artistFieldAllInQuery && titleFieldAllInQuery && artistHits > 0 && titleHits > 0
		if officialCatalogMatch {
			score += 45
			reasons = append(reasons, "official_catalog_match")
			if !strings.Contains(tr.Title, "(") && !strings.Contains(tr.Title, "[") {
				score += 6
				reasons = append(reasons, "clean_title")
			}
		}

		if anyHits == 0 {
			score -= 35
			reasons = append(reasons, "no_query_match")
		} else {
			if titleHits == len(tokens) {
				score += 15
				reasons = append(reasons, "full_title_match")
			}
			// Penalize missing query keywords on multi-word queries (e.g. "ария кощея сектор газа"
			// must not give high confidence to "Ария царевны — Сектор газовой атаки" where "кощея" is missing),
			// unless the entire multi-word track title is explicitly contained in a lyric query
			// or an official artist+title catalog release differs by only 1 extra descriptive word
			// (e.g. "Найк Борзов Маленькая лошадка" -> official "Лошадка" by "Найк Борзов").
			missing := len(tokens) - anyHits
			if len(tokens) >= 3 && missing > 0 && !titleInQuery && !(officialCatalogMatch && missing == 1) {
				pen := missing * 15
				if pen > 30 {
					pen = 30
				}
				score -= pen
				reasons = append(reasons, fmt.Sprintf("missing_%d", missing))
			}
		}
		// Demote unofficial third-party fan/bootleg uploads ("Artist - Title" uploaded by an unrelated channel)
		// so official catalog releases win, while still allowing Videos fallback when no official track exists.
		if contentType == "music" && artistHits == 0 && artistNorm != "" && (strings.Contains(tr.Title, " - ") || strings.Contains(tr.Title, " — ")) {
			score -= 15
			reasons = append(reasons, "unofficial_upload")
		}
		// Artist-only or full-artist match (e.g. "Ария", "System of a Down", "Кино"):
		// play a top hit by the requested artist immediately instead of asking which song
		// or preferring unrelated tracks whose title matches one word of the band name.
		if artistHits == len(tokens) && artistNorm != "" {
			score += 35
			reasons = append(reasons, "full_artist_match")
		}
		if titleHits > 0 && artistHits > 0 {
			score += 15
			reasons = append(reasons, "artist_and_title")
		}
		if artistNorm != "" && len(corePhrase) >= 3 && (artistNorm == corePhrase || strings.Contains(artistNorm, corePhrase)) {
			score += 10
			reasons = append(reasons, "exact_artist")
		}
		if len(corePhrase) >= 4 && strings.Contains(titleNorm, corePhrase) {
			score += 20
			reasons = append(reasons, "exact_phrase")
		} else if titleInQuery {
			// User sang a lyric line or added extra descriptive words containing a multi-word song title
			// (e.g. "зима холода одинокие дома" -> "зима холода"), without letting a single generic word
			// like "System" hijack a band query like "System of a Down".
			score += 20
			reasons = append(reasons, "title_in_query")
		}
		// Gentle penalty for extra unrelated words in title (prefers exact titles over parodies/spin-offs)
		titleWords := strings.Fields(titleNorm)
		extra := len(titleWords) - len(tokens)
		if extra > 2 {
			pen := (extra - 2) * 3
			if pen > 15 {
				pen = 15
			}
			score -= pen
		}
	}

	// Universal penalty for derived/cover/parody/tribute/instrumental versions unless requested
	for _, derived := range []string{"tribute", "instrumental", "karaoke", "караоке", "минус", "cover", "кавер", "пародия", "parody", "en español", "nightcore", "8d audio", "reverb", "slowed", "remix", "из сказки", "реакция"} {
		if strings.Contains(combined, derived) && !strings.Contains(normalizeText(query), derived) {
			score -= 35
			reasons = append(reasons, "derived:"+derived)
			break
		}
	}

	// Soft preference for studio originals over unrequested live/concert/club/acoustic recordings
	if contentType == "music" {
		qNormSoft := normalizeText(query)
		for _, altVer := range []string{"live", "квартирник", "нашествие", "под гитару", "unplugged", "на флейте", "акустик", "фестивал", "клубн", "club mix", "punk rock", "нейрокавер"} {
			if strings.Contains(combined, altVer) && !strings.Contains(qNormSoft, altVer) {
				score -= 18
				reasons = append(reasons, "alt_ver:"+altVer)
				break
			}
		}
	}

	// 2. Content-type & gentle duration tie-breaking (never kill strong matches)
	sec := tr.DurationMS / 1000
	qNorm := normalizeText(query)
	if contentType == "fairy_tale" || contentType == "audiobook" {
		for _, good := range []string{"сказк", "аудио", "детск", "народн", "читает", "сказочн"} {
			if strings.Contains(combined, good) {
				score += 12
				reasons = append(reasons, "story_signal")
				break
			}
		}
		if sec >= 60 && sec <= 5400 {
			score += 12
		} else if sec > 0 && sec < 20 {
			score -= 15
			reasons = append(reasons, "very_short")
		} else if sec > 7200 {
			score -= 12
			reasons = append(reasons, "very_long")
		}
		for _, bad := range []string{"kingdom", "deliverance", "gameplay", "крючком", "мк", "рецепт", "прикол", "slap house", "phonk", "remix", "slowed", "bass boosted", "караоке", "минус"} {
			if strings.Contains(combined, bad) && !strings.Contains(qNorm, bad) {
				score -= 40
				reasons = append(reasons, "noise:"+bad)
				break
			}
		}
	} else {
		if sec >= 40 && sec <= 900 {
			score += 12
		} else if sec > 0 && sec < 15 {
			score -= 15
			reasons = append(reasons, "very_short")
		} else if sec > 3600 {
			score -= 10
			reasons = append(reasons, "very_long")
		}
		for _, bad := range []string{"караоке", "karaoke", "минус", "nightcore", "8d audio", "reverb", "slowed", "реакция"} {
			if strings.Contains(combined, bad) && !strings.Contains(qNorm, bad) {
				score -= 25
				reasons = append(reasons, "noise:"+bad)
				break
			}
		}
	}

	return ScoredTrack{
		Track:  tr,
		Score:  score,
		Reason: strings.Join(reasons, ","),
	}
}

func rankCandidates(tracks []Track, query, contentType string, excluded map[string]bool) []ScoredTrack {
	seen := make(map[string]bool, len(tracks))
	var out []ScoredTrack
	for _, tr := range tracks {
		if tr.ID == "" || excluded[tr.ID] || seen[tr.ID] {
			continue
		}
		seen[tr.ID] = true
		out = append(out, scoreCandidate(tr, query, contentType))
	}
	sort.SliceStable(out, func(i, j int) bool {
		return out[i].Score > out[j].Score
	})
	return out
}

func confidenceLevel(score int) string {
	if score >= 50 {
		return "high"
	}
	if score >= 25 {
		return "medium"
	}
	return "low"
}
