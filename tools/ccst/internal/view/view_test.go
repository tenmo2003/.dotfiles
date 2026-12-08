package view

import (
	"testing"
	"time"
)

func TestAge(t *testing.T) {
	now := time.Date(2026, 1, 2, 0, 0, 0, 0, time.UTC)
	for d, want := range map[time.Duration]string{
		30 * time.Second: "30s",
		5 * time.Minute:  "5m",
		3 * time.Hour:    "3h",
		50 * time.Hour:   "2d",
	} {
		if got := Age(now.Add(-d), now); got != want {
			t.Errorf("Age(%v) = %q, want %q", d, got, want)
		}
	}
	if got := Age(time.Time{}, now); got != "" {
		t.Errorf("Age(zero) = %q, want empty", got)
	}
}

func TestTruncateKeepsTail(t *testing.T) {
	if got := truncate("/a/very/long/path", 8); got != "…ng/path" {
		t.Errorf("truncate() = %q", got)
	}
	if got := truncate("short", 8); got != "short" {
		t.Errorf("truncate() = %q", got)
	}
}
