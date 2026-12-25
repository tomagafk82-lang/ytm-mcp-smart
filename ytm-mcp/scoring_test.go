package main

import "testing"

func TestRankCandidatesFairyTaleAndExclusion(t *testing.T) {
	tracks := []Track{
		{ID: "bad1", Title: "По щучьему велению", Artists: "Русские народные сказки", DurationMS: 1031000},
		{ID: "bad2", Title: "БЕЛЫЙ БЫЧОК - #Kingdom Come: Deliverance 2 | часть 18", Artists: "HaroNaola", DurationMS: 4107000},
		{ID: "bad3", Title: "Белый бычок", Artists: "<<РОМА🫶LIFE>>", DurationMS: 16000},
		{ID: "good1", Title: "Бычок Смоляной Бочок", Artists: "Сказочный Сон", DurationMS: 442000},
		{ID: "good2", Title: "Русская народная сказка - Бычок - черный бочок, белые копытца", Artists: "Детская аудиокнига", DurationMS: 634000},
	}

	ranked := rankCandidates(tracks, "сказка про белого бычка", "fairy_tale", map[string]bool{})
	if len(ranked) < 2 {
		t.Fatalf("expected >=2 ranked tracks, got %d", len(ranked))
	}
	if ranked[0].Track.ID != "good1" && ranked[0].Track.ID != "good2" {
		t.Fatalf("expected fairy tale track first, got %+v", ranked[0])
	}

	// Exclude good1 -> must pick good2, not bad1/bad2/bad3
	ranked2 := rankCandidates(tracks, "сказка про белого бычка", "fairy_tale", map[string]bool{"good1": true})
	if ranked2[0].Track.ID != "good2" {
		t.Fatalf("expected good2 after excluding good1, got %+v", ranked2[0])
	}
}

func TestRankCandidatesMusic(t *testing.T) {
	tracks := []Track{
		{ID: "kar", Title: "Numb (Karaoke)", Artists: "Karaoke Band", DurationMS: 190000},
		{ID: "orig", Title: "Numb", Artists: "Linkin Park", DurationMS: 187000},
	}
	ranked := rankCandidates(tracks, "Linkin Park Numb", "music", map[string]bool{})
	if ranked[0].Track.ID != "orig" {
		t.Fatalf("expected Linkin Park Numb first, got %+v", ranked[0])
	}
}

func TestRankCandidatesLyricTitleInQuery(t *testing.T) {
	tracks := []Track{
		{ID: "gubin", Title: "Зима-холода", Artists: "Андрей Губин", DurationMS: 235000},
		{ID: "other", Title: "Одинокие дома", Artists: "Unknown", DurationMS: 200000},
	}
	ranked := rankCandidates(tracks, "зима холода одинокие дома", "music", map[string]bool{})
	if len(ranked) == 0 || ranked[0].Track.ID != "gubin" {
		t.Fatalf("expected gubin first, got %+v", ranked)
	}
	if conf := confidenceLevel(ranked[0].Score); conf != "high" {
		t.Fatalf("expected high confidence for lyric query containing exact title, got score=%d conf=%s", ranked[0].Score, conf)
	}
}

func TestRankCandidatesArtistOnlyAndBandName(t *testing.T) {
	// Artist-only query ("ария") must immediately reach high confidence
	aria := []Track{
		{ID: "a1", Title: "Осколок Льда", Artists: "Ария", DurationMS: 326000},
		{ID: "a2", Title: "Штиль", Artists: "Ария", DurationMS: 335000},
	}
	rAria := rankCandidates(aria, "ария", "music", map[string]bool{})
	if len(rAria) == 0 || confidenceLevel(rAria[0].Score) != "high" {
		t.Fatalf("expected high confidence for artist-only query, got %+v", rAria)
	}

	// Band name ("System of a Down") must beat unrelated single-word title "System"
	soad := []Track{
		{ID: "wrong", Title: "System", Artists: "Teejay, Medz Boss", DurationMS: 187000},
		{ID: "right", Title: "Chop Suey!", Artists: "System Of A Down", DurationMS: 210000},
		{ID: "right2", Title: "Toxicity", Artists: "System Of A Down", DurationMS: 219000},
	}
	rSoad := rankCandidates(soad, "System of a Down", "music", map[string]bool{})
	if len(rSoad) == 0 || rSoad[0].Track.ID != "right" || confidenceLevel(rSoad[0].Score) != "high" {
		t.Fatalf("expected System Of A Down track first with high confidence, got %+v", rSoad)
	}

	// 4-letter Latin acronym ("soad") must NOT false-match "Soap"
	soap := []Track{
		{ID: "soap", Title: "Soap", Artists: "Melanie Martinez", DurationMS: 209000},
	}
	rSoap := rankCandidates(soap, "soad", "music", map[string]bool{})
	if len(rSoap) > 0 && confidenceLevel(rSoap[0].Score) == "high" {
		t.Fatalf("expected soad NOT to match Soap with high confidence, got %+v", rSoap[0])
	}
}

func TestRankCandidatesMissingKeywordAndVideosFallback(t *testing.T) {
	// Songs-only wrong match missing key word ("кощея") must NOT get high confidence
	songsOnly := []Track{
		{ID: "wrong", Title: "Ария царевны", Artists: "Сектор газовой атаки", DurationMS: 201000},
		{ID: "wrong2", Title: "Казачья", Artists: "Сектор Газа", DurationMS: 168000},
	}
	r1 := rankCandidates(songsOnly, "ария кощея сектор газа", "music", map[string]bool{})
	if len(r1) > 0 && confidenceLevel(r1[0].Score) == "high" {
		t.Fatalf("expected missing keyword track NOT to hit high confidence, got %+v", r1[0])
	}

	// Once Videos tab track is merged in, exact match must win with high confidence
	withVideo := append(songsOnly, Track{
		ID: "right", Title: "Сектор газа - ария Кощея бессмертного (Альбом:Кощей бессмертный(1994))", Artists: "Сектор Газа", DurationMS: 129000,
	})
	r2 := rankCandidates(withVideo, "ария кощея сектор газа", "music", map[string]bool{})
	if len(r2) == 0 || r2[0].Track.ID != "right" || confidenceLevel(r2[0].Score) != "high" {
		t.Fatalf("expected Sector Gaza Kashchey video track to win with high confidence, got %+v", r2)
	}
}

func TestRankCandidatesOfficialArtistBeatsFanUpload(t *testing.T) {
	songs := []Track{
		{ID: "TC7PBhupVMI", Title: "Лошадка (d.v.)", Artists: "Найк Борзов", DurationMS: 309000},
		{ID: "rT95lxVbESU", Title: "Лошадка", Artists: "Найк Борзов", DurationMS: 346000},
		{ID: "xgukWlYYGz0", Title: "Лошадка (Studio Unplugged Version)", Artists: "Найк Борзов", DurationMS: 346000},
		{ID: "Y3uL66BnKQg", Title: "Найк Борзов - Маленькая лошадка", Artists: "returbia", DurationMS: 269000},
		{ID: "f5tJ7GeIXoA", Title: "Найк Борзов - Лошадка (LIVE @ Авторадио)", Artists: "Авторадио", DurationMS: 297000},
	}
	ranked := rankCandidates(songs, "Найк Борзов Маленькая лошадка", "music", map[string]bool{})
	if len(ranked) == 0 || ranked[0].Track.ID != "rT95lxVbESU" {
		t.Fatalf("expected official studio 'Лошадка' by Найк Борзов to beat fan upload returbia, got %+v", ranked)
	}
	if confidenceLevel(ranked[0].Score) != "high" {
		t.Fatalf("expected high confidence on official Songs match (avoids slow Videos fallback), got %s (score=%d reason=%s)",
			confidenceLevel(ranked[0].Score), ranked[0].Score, ranked[0].Reason)
	}
}
