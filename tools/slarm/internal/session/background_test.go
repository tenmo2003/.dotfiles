package session

import "testing"

func TestPlaceBackground(t *testing.T) {
	pane := func(title string) Pane { return Pane{ID: "%1", Session: "home", Title: title} }
	background := Session{ID: "bg", Name: "Fix login", Title: "Login is broken", Cwd: "/p", Background: true}
	viewer := Session{ID: "viewer", Name: "p-fc", Cwd: "/p", Pane: pane("Fix login")}
	with := func(s Session, change func(*Session)) Session { change(&s); return s }

	tests := []struct {
		name   string
		in     []Session
		placed bool
	}{
		{"viewer and session match", []Session{viewer, background}, true},
		{"order does not matter", []Session{background, viewer}, true},
		{"title with a status symbol", []Session{with(viewer, func(s *Session) { s.Pane = pane("✳ Fix login") }), background}, true},
		{"conversation moved to the background", []Session{with(viewer, func(s *Session) { s.Title, s.LastPrompt, s.MovedOn = "Old", "hi", true }), background}, true},
		{"moved on but running again", []Session{with(viewer, func(s *Session) { s.MovedOn, s.State = true, Running }), background}, false},
		{"other title", []Session{with(viewer, func(s *Session) { s.Pane = pane("Fix logout") }), background}, false},
		{"other folder", []Session{with(viewer, func(s *Session) { s.Cwd = "/q" }), background}, false},
		{"viewer has its own conversation", []Session{with(viewer, func(s *Session) { s.LastPrompt = "hi" }), background}, false},
		{"viewer is running", []Session{with(viewer, func(s *Session) { s.State = Running }), background}, false},
		{"not a background session", []Session{viewer, with(background, func(s *Session) { s.Background = false })}, false},
		{"two sessions fit", []Session{viewer, background, with(background, func(s *Session) { s.ID = "bg2" })}, false},
		{"no title", []Session{with(viewer, func(s *Session) { s.Pane = pane("") }), with(background, func(s *Session) { s.Name = "" })}, false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, viewers := PlaceBackground(tt.in)
			if !tt.placed {
				if len(got) != len(tt.in) {
					t.Fatalf("%d sessions left of %d", len(got), len(tt.in))
				}
				for i := range got {
					if got[i] != tt.in[i] {
						t.Errorf("session changed: %+v", got[i])
					}
				}
				return
			}
			if len(viewers) != 1 || viewers[0].ID != "viewer" {
				t.Errorf("viewers = %+v", viewers)
			}
			if len(got) != 1 || got[0].ID != "bg" || got[0].Pane.ID != "%1" || !got[0].Pickable() {
				t.Errorf("got %+v, want only the background session, in the viewer's pane", got)
			}
		})
	}
}

func TestTwoViewersOfOneSessionListItOnce(t *testing.T) {
	bg := Session{ID: "bg", Name: "x", Title: "x", Background: true}
	in := []Session{{ID: "v1", Pane: Pane{ID: "%1", Title: "x"}}, bg, {ID: "v2", Pane: Pane{ID: "%2", Title: "x"}}}
	got, _ := PlaceBackground(in)
	if len(got) != 2 || got[0].ID != "bg" || got[0].Pane.ID != "%1" || got[1].ID != "v2" {
		t.Errorf("got %+v, want bg in %%1 and the second viewer unchanged", got)
	}
}

func TestAVisibleViewerWins(t *testing.T) {
	in := []Session{
		{ID: "hidden", Pane: Pane{ID: "%1", Title: "x"}},
		{ID: "visible", Pane: Pane{ID: "%2", Title: "x", Visible: true}},
		{ID: "bg", Name: "x", Background: true},
	}
	got, viewers := PlaceBackground(in)
	if len(got) != 2 || got[1].Pane.ID != "%2" || len(viewers) != 1 || viewers[0].ID != "visible" {
		t.Errorf("listed %+v, viewers %+v, want bg in the visible pane", got, viewers)
	}
}

func TestNamesThatStartLikeAStatusSymbol(t *testing.T) {
	for _, name := range []string{"- fix", "日 fix", "٣ fix", "—a fix", "🚀 Deploy"} {
		for _, title := range []string{name, "✳ " + name} {
			got, _ := PlaceBackground([]Session{{ID: "v", Pane: Pane{ID: "%1", Title: title}}, {ID: "bg", Name: name, Background: true}})
			if len(got) != 1 {
				t.Errorf("session %q is not placed in the pane titled %q", name, title)
			}
		}
	}
	for title, want := range map[string]string{"✳ fix": "fix", "- fix": "- fix", "日 fix": "日 fix", "٣ fix": "٣ fix", "—a fix": "—a fix"} {
		if got := withoutStatusSymbol(title); got != want {
			t.Errorf("withoutStatusSymbol(%q) = %q, want %q", title, got, want)
		}
	}
}

func TestPlaceBackgroundLeavesOtherAgentsAlone(t *testing.T) {
	all := []Session{
		{PID: 1, Agent: "codex", Cwd: "/p", Pane: Pane{ID: "%1", Title: "Fix login"}},
		{PID: 2, Name: "Fix login", Cwd: "/p", Background: true},
	}
	listed, viewers := PlaceBackground(all)
	if len(listed) != 2 || len(viewers) != 0 || listed[1].Pane.InTmux() {
		t.Errorf("listed %+v, viewers %+v", listed, viewers)
	}
}
