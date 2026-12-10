package session

import (
	"strings"
	"testing"
	"time"
)

const promptBox = `● Done, all tests pass.
───────────────────────────────
❯ 
───────────────────────────────
  ⏵⏵ auto mode on (shift+tab to cycle)`

const permissionDialog = `● Bash(rm -r build)
───────────────────────────────
 Bash command

   rm -r build

 Do you want to proceed?
 ❯ 1. Yes
   2. No, and tell Claude what to do differently (esc)`

const questionDialog = `☐ Form

What form should it take?

❯ 1. CLI
  2. Popup

Enter to select · ↑/↓ to navigate · Esc to cancel`

func TestClassify(t *testing.T) {
	tests := []struct {
		name     string
		reported string
		screen   string
		want     State
	}{
		{"busy with prompt box", "busy", promptBox, Running},
		{"idle with prompt box", "idle", promptBox, Idle},
		{"permission dialog while busy", "busy", permissionDialog, Waiting},
		{"question dialog while idle", "idle", questionDialog, Waiting},
		{"no screen falls back to reported busy", "busy", "", Running},
		{"no screen falls back to reported idle", "idle", "", Idle},
		{"unknown status is idle", "", "", Idle},
		{"transcript quoting a marker above the prompt box", "idle",
			"● Do you want to proceed? I can also add tests.\n" + promptBox, Idle},
		{"multi-line typed prompt", "idle",
			"Do you want to\n───\n❯ first line\n  second line\n───", Idle},
		{"long typed prompt quoting a marker", "idle",
			"───\n❯ Do you want to\n" + strings.Repeat("more text\n", 30) + "───", Idle},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := Classify(tt.reported, tt.screen); got != tt.want {
				t.Errorf("Classify() = %v, want %v", got, tt.want)
			}
		})
	}
}

func TestGroupByTmux(t *testing.T) {
	in := []Session{
		{PID: 1, Name: "out"},
		{PID: 2, Pane: Pane{ID: "%2", Session: "zeta", WindowIdx: 1, PaneIdx: 1}},
		{PID: 3, Pane: Pane{ID: "%3", Session: "alpha", WindowIdx: 2, PaneIdx: 1}},
		{PID: 4, Pane: Pane{ID: "%4", Session: "alpha", WindowIdx: 1, PaneIdx: 2}},
		{PID: 5, Pane: Pane{ID: "%5", Session: "alpha", WindowIdx: 1, PaneIdx: 1}},
	}
	got := GroupByTmux(in)

	wantNames := []string{"alpha", "zeta", outsideTmux}
	if len(got) != len(wantNames) {
		t.Fatalf("got %d groups, want %d", len(got), len(wantNames))
	}
	for i, n := range wantNames {
		if got[i].Name != n {
			t.Errorf("group %d = %q, want %q", i, got[i].Name, n)
		}
	}
	var pids []int
	for _, s := range got[0].Sessions {
		pids = append(pids, s.PID)
	}
	if want := []int{5, 4, 3}; !equal(pids, want) {
		t.Errorf("alpha order = %v, want %v", pids, want)
	}
}

func TestCount(t *testing.T) {
	c := Count([]Session{{State: Running}, {State: Waiting}, {State: Running}})
	if c[Running] != 2 || c[Waiting] != 1 || c[Idle] != 0 {
		t.Errorf("Count() = %v", c)
	}
}

func equal(a, b []int) bool {
	if len(a) != len(b) {
		return false
	}
	for i := range a {
		if a[i] != b[i] {
			return false
		}
	}
	return true
}

func TestSortByRecentNewestFirstUnknownLast(t *testing.T) {
	base := time.Now()
	ss := []Session{
		{PID: 1, Since: base.Add(-time.Hour)},
		{PID: 2},
		{PID: 3, Since: base},
		{PID: 4, Since: base.Add(-time.Minute)},
	}
	SortByRecent(ss)
	var got []int
	for _, s := range ss {
		got = append(got, s.PID)
	}
	want := []int{3, 4, 1, 2}
	for i := range want {
		if got[i] != want[i] {
			t.Fatalf("order = %v, want %v", got, want)
		}
	}
}

func TestIsUnread(t *testing.T) {
	t0 := time.Date(2026, 1, 1, 12, 0, 0, 0, time.UTC)
	cases := []struct {
		name  string
		state State
		since time.Time
		seen  time.Time
		want  bool
	}{
		{"finished after last look", Idle, t0, t0.Add(-time.Minute), true},
		{"looked after it finished", Idle, t0, t0.Add(time.Minute), false},
		{"never looked", Idle, t0, time.Time{}, true},
		{"still running", Running, t0, time.Time{}, false},
		{"waiting on a dialog", Waiting, t0, time.Time{}, false},
		{"no status time", Idle, time.Time{}, time.Time{}, false},
	}
	for _, c := range cases {
		if got := IsUnread(c.state, c.since, c.seen); got != c.want {
			t.Errorf("%s: got %v, want %v", c.name, got, c.want)
		}
	}
}

func TestUnreadFirstKeepsOrderWithinGroups(t *testing.T) {
	ss := []Session{{Name: "a"}, {Name: "b", Unread: true}, {Name: "c"}, {Name: "d", Unread: true}}
	UnreadFirst(ss)
	var got string
	for _, s := range ss {
		got += s.Name
	}
	if got != "bdac" {
		t.Errorf("got %s, want bdac", got)
	}
}
