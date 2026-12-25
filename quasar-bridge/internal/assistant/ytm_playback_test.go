package assistant

import (
	"context"
	"testing"
)

type fakePlaybackFallback struct {
	active bool
	action string
	reply  string
}

func (f *fakePlaybackFallback) Active(context.Context) bool { return f.active }
func (f *fakePlaybackFallback) Control(_ context.Context, action string) (string, error) {
	f.action = action
	return f.reply, nil
}

func TestYTMPlaybackInactiveWhenNoSocketAndNoFallback(t *testing.T) {
	y := &YTMPlayback{SockPath: "/nonexistent/ytm-test.sock"}
	if y.Active(context.Background()) {
		t.Fatal("expected inactive when neither fallback nor socket is active")
	}
}

func TestYTMPlaybackDelegatesToActiveFallback(t *testing.T) {
	fb := &fakePlaybackFallback{active: true, reply: "Пауза (fallback)."}
	y := &YTMPlayback{Fallback: fb, SockPath: "/nonexistent/ytm-test.sock"}
	if !y.Active(context.Background()) {
		t.Fatal("expected active when fallback is active")
	}
	got, err := y.Control(context.Background(), "pause")
	if err != nil || got != "Пауза (fallback)." || fb.action != "pause" {
		t.Fatalf("unexpected fallback result: got=%q action=%q err=%v", got, fb.action, err)
	}
}

func TestLooksLikeMusicIntent(t *testing.T) {
	cases := []struct {
		text string
		want bool
	}{
		{"Включи Арию", true},
		{"Поставь сказку про белого бычка", true},
		{"Включи Буланова ясный мой свет", true},
		{"Включи System of a Down", true},
		{"Включи свет на кухне", false},
		{"Включи чайник", false},
		{"Поставь таймер на 5 минут", false},
		{"Поставь будильник на 7 утра", false},
		{"Который час", false},
		{"Расскажи про космос", false},
		{"", false},
	}
	for _, tc := range cases {
		if got := LooksLikeMusicIntent(tc.text); got != tc.want {
			t.Errorf("LooksLikeMusicIntent(%q) = %v, want %v", tc.text, got, tc.want)
		}
	}
}

func TestExtractSpeculativeMusicQuery(t *testing.T) {
	cases := []struct {
		in   string
		want string
	}{
		{"Включи Арию", "Арию"},
		{"Алиса, пожалуйста включи песню Найк Борзов Маленькая лошадка", "Найк Борзов Маленькая лошадка"},
		{"Поставь группу Кино Кукушка", "Кино Кукушка"},
		{"Включи", ""},
	}
	for _, tc := range cases {
		if got := ExtractSpeculativeMusicQuery(tc.in); got != tc.want {
			t.Errorf("ExtractSpeculativeMusicQuery(%q) = %q, want %q", tc.in, got, tc.want)
		}
	}
}
