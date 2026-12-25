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
