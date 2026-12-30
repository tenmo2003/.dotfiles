package session

import (
	"testing"
	"time"
)

func TestClassify(t *testing.T) {
	tests := []struct {
		reported string
		want     State
	}{
		{"busy", Running},
		{"idle", Idle},
		{"waiting", Waiting},
		{"", Idle},
		{"something new", Idle},
	}
	for _, tt := range tests {
		t.Run(tt.reported, func(t *testing.T) {
			if got := Classify(tt.reported); got != tt.want {
				t.Errorf("Classify(%q) = %v, want %v", tt.reported, got, tt.want)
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

func TestByAttention(t *testing.T) {
	at := func(minutes int) time.Time { return time.Unix(int64(minutes)*60, 0) }
	in := Pane{ID: "%1", Session: "a"}
	all := []Session{
		{PID: 2, Pane: in, Since: at(9)},
		{PID: 3, Pane: in, Since: at(1), State: Running},
		{PID: 4, Pane: in, Since: at(2), Unread: true},
		{PID: 5, Pane: in, Since: at(3), Unread: true},
	}
	var got []int
	for _, s := range ByAttention(all) {
		got = append(got, s.PID)
	}
	if want := []int{5, 4, 3, 2}; !equal(got, want) {
		t.Errorf("ByAttention order = %v, want %v", got, want)
	}
}

func TestMostPressingFirstKeepsOrderWithinGroups(t *testing.T) {
	ss := []Session{
		{Name: "a"}, {Name: "b", State: Running}, {Name: "c", State: Waiting}, {Name: "d", Unread: true},
		{Name: "e"}, {Name: "f", State: Running}, {Name: "g", State: Waiting}, {Name: "h", Unread: true},
	}
	MostPressingFirst(ss)
	var got string
	for _, s := range ss {
		got += s.Name
	}
	if got != "dhcgbfae" {
		t.Errorf("got %s, want done, waiting, running, idle: dhcgbfae", got)
	}
}

func TestPickable(t *testing.T) {
	in := Pane{ID: "%1"}
	for _, tt := range []struct {
		name string
		s    Session
		want bool
	}{
		{"titled", Session{Pane: in, Title: "x"}, true},
		{"prompted", Session{Pane: in, LastPrompt: "x"}, true},
		{"blank but running", Session{Pane: in, State: Running}, true},
		{"blank and idle", Session{Pane: in, Name: "x"}, false},
		{"outside tmux", Session{Title: "x", State: Running}, false},
	} {
		if got := tt.s.Pickable(); got != tt.want {
			t.Errorf("%s: Pickable = %v, want %v", tt.name, got, tt.want)
		}
	}
}

func TestByAttentionBreaksTiesByPlace(t *testing.T) {
	since := time.Unix(60, 0)
	all := []Session{
		{PID: 3, Pane: Pane{ID: "%3", Session: "b"}, Since: since},
		{PID: 2, Pane: Pane{ID: "%2", Session: "a", WindowIdx: 2}, Since: since},
		{PID: 1, Pane: Pane{ID: "%1", Session: "a", WindowIdx: 1}, Since: since},
	}
	var got []int
	for _, s := range ByAttention(all) {
		got = append(got, s.PID)
	}
	if want := []int{1, 2, 3}; !equal(got, want) {
		t.Errorf("order = %v, want %v", got, want)
	}
}

func TestMatchesEveryWordAnywhere(t *testing.T) {
	s := Session{Title: "Fix Login", LastPrompt: "add tests", Cwd: "/work/shop", Pane: Pane{Session: "api"}}
	for query, want := range map[string]bool{"": true, "login": true, "API fix": true, "shop tests": true, "login missing": false, "loginadd": false} {
		if got := s.Matches(query); got != want {
			t.Errorf("Matches(%q) = %v, want %v", query, got, want)
		}
	}
}
