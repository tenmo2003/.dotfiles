package view

import (
	"strings"
	"testing"
	"time"

	"slarm/internal/session"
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

func TestTopicLine(t *testing.T) {
	st := Style{}
	tests := []struct {
		title, prompt, want string
	}{
		{"", "", ""},
		{"Fix login", "", "Fix login"},
		{"", "run the\n  tests", "› run the tests"},
		{"Fix login", "and logout too", "Fix login  › and logout too"},
		{"", "see \x1b[31mred\x1b[0m output", "› see [31mred[0m output"},
	}
	for _, tt := range tests {
		got := TopicLine(session.Session{Title: tt.title, LastPrompt: tt.prompt}, st)
		if got != tt.want {
			t.Errorf("TopicLine(%q, %q) = %q, want %q", tt.title, tt.prompt, got, tt.want)
		}
	}
	long := TopicLine(session.Session{Title: "t", LastPrompt: strings.Repeat("x", 500)}, st)
	if n := len([]rune(long)); n > topicWidth {
		t.Errorf("TopicLine is %d runes, want at most %d", n, topicWidth)
	}
}

func TestFrameOverwritesInPlace(t *testing.T) {
	got := Frame([]string{"a", "bb"}, 10)
	want := "\x1b[?2026h\x1b[H" + "\x1b[2Ka\r\n\x1b[2Kbb" + "\r\n\x1b[J" + "\x1b[?2026l"
	if got != want {
		t.Errorf("Frame() = %q, want %q", got, want)
	}
	if strings.Contains(got, "\x1b[2J") {
		t.Error("Frame() clears the whole screen, which flickers")
	}
}

func TestFrameClearsBelowWhenHeightIsUnknown(t *testing.T) {
	if got := Frame([]string{"a"}, 0); !strings.Contains(got, clearBelow) {
		t.Errorf("Frame(height 0) = %q: rows left from a longer frame stay on screen", got)
	}
}

func TestFrameFillingTheScreenDoesNotScroll(t *testing.T) {
	got := Frame([]string{"a", "b"}, 2)
	if strings.HasSuffix(strings.TrimSuffix(got, syncEnd), "\r\n") || strings.Count(got, "\r\n") != 1 {
		t.Errorf("Frame() = %q: a newline after the bottom row scrolls the screen", got)
	}
}
