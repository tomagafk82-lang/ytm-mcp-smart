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
