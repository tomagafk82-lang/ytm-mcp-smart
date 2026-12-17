package assistant

import (
	"testing"
)

func TestMorningMusicScheduleAndCancel(t *testing.T) {
	ScheduleMorningMusic("test123", "Доброе утро! Погода отличная.")
	morningMu.Lock()
	if morningPending == nil || morningPending.trackID != "test123" {
		morningMu.Unlock()
		t.Fatalf("expected morningPending to be armed")
	}
	morningMu.Unlock()

	CancelMorningMusic("test_stop")
	morningMu.Lock()
	if morningPending != nil {
		morningMu.Unlock()
		t.Fatalf("expected morningPending to be cleared after CancelMorningMusic")
	}
	morningMu.Unlock()
}
