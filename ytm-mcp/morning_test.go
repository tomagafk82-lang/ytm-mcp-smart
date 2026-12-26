package main

import (
	"testing"
)

func TestFamilySafeFilter(t *testing.T) {
	if !isFamilySafe("Учёные открыли новую экзопланету") {
		t.Fatalf("expected safe science headline to pass")
	}
	for _, bad := range []string{
		"В моде снова купальники с вырезами на ягодицах",
		"Произошёл крупный взрыв на складе",
		"Ящерицы регулируют процесс испражнения на солнце",
		"ВС РФ до перемирия ударили по четырем сухогрузам в порту Черноморска",
		"ПВО за ночь сбила 87 украинских беспилотников",
		"Дни рождения",
		"Диетолог назвала самые полезные продукты",
	} {
		if isFamilySafe(bad) {
			t.Fatalf("expected unsafe headline to be blocked in family mode: %q", bad)
		}
	}
}

func TestWeatherUnitsAndDirection(t *testing.T) {
	if got := hpaToMmHg(1013.25); got != 760 {
		t.Fatalf("hpaToMmHg(1013.25) = %d, want 760", got)
	}
	if got := windDirRU(0); got != "северный" {
		t.Fatalf("windDirRU(0) = %q, want северный", got)
	}
	if got := windDirRU(225); got != "юго-западный" {
		t.Fatalf("windDirRU(225) = %q, want юго-западный", got)
	}
	if got := extractClockHHMM("2026-12-26T08:58"); got != "08:58" {
		t.Fatalf("extractClockHHMM = %q, want 08:58", got)
	}
}

func TestTemperatureRoundingAndFreezingRain(t *testing.T) {
	if got := roundTemp(-2.6); got != -3 {
		t.Fatalf("roundTemp(-2.6) = %d, want -3", got)
	}
	if got := roundTemp(-0.6); got != -1 {
		t.Fatalf("roundTemp(-0.6) = %d, want -1", got)
	}
	if got := roundTemp(0.4); got != 0 {
		t.Fatalf("roundTemp(0.4) = %d, want 0", got)
	}
	if got := wmoConditionRU(66); got != "ледяной дождь" {
		t.Fatalf("wmoConditionRU(66) = %q, want ледяной дождь", got)
	}
}

func TestValidateRSSURLSecurity(t *testing.T) {
	if err := validateRSSURL("https://lenta.ru/rss/news"); err != nil {
		t.Fatalf("expected valid https RSS to pass: %v", err)
	}
	for _, bad := range []string{
		"file:///etc/passwd",
		"http://127.0.0.1:8080/feed.xml",
		"http://192.168.1.1/rss",
		"http://localhost/rss",
	} {
		if err := validateRSSURL(bad); err == nil {
			t.Fatalf("expected SSRF URL %q to be rejected", bad)
		}
	}
}

func TestPickFreshFromBankAntiRepeat(t *testing.T) {
	a, ak := pickFreshFromBank("testfact2", verifiedFacts)
	markSeenBatch([]string{ak})
	b, _ := pickFreshFromBank("testfact2", verifiedFacts)
	if a == "" || b == "" || a == b {
		t.Fatalf("expected distinct fresh facts, got %q and %q", a, b)
	}
}
