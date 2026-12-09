package urlmetadata

import (
	"testing"
	"time"
)

func TestSlowestPhase(t *testing.T) {
	tests := []struct {
		t    NetworkTiming
		want string
	}{
		{NetworkTiming{}, ""},
		{NetworkTiming{DNS: 5, TTFB: 3}, "dns"},
		{NetworkTiming{Redirect: 400, TTFB: 300}, "redirect"},
		{NetworkTiming{Connect: 1, TLS: 2, Download: 9}, "download"},
	}
	for _, tc := range tests {
		if got := slowestPhase(tc.t); got != tc.want {
			t.Errorf("slowestPhase(%+v) = %q, want %q", tc.t, got, tc.want)
		}
	}
}

func TestMs(t *testing.T) {
	now := time.Now()
	if ms(time.Time{}, now) != 0 || ms(now, time.Time{}) != 0 || ms(now, now.Add(-time.Second)) != 0 {
		t.Error("zero/negative should be 0")
	}
	if got := ms(now, now.Add(1234567*time.Microsecond)); got != 1234.6 {
		t.Errorf("ms = %v", got)
	}
}
