package claude

import (
	"os"
	"path/filepath"
	"testing"
)

func TestLoadLive(t *testing.T) {
	dir := t.TempDir()
	write := func(name, body string) {
		if err := os.WriteFile(filepath.Join(dir, name), []byte(body), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	write("10.json", `{"pid":10,"procStart":"100","tmux":"s:@1.%5","status":"busy","name":"live"}`)
	write("11.json", `{"pid":11,"procStart":"100","status":"idle"}`)
	write("12.json", `{"pid":12,"procStart":"999","status":"idle"}`)
	write("13.json", `not json`)
	write("14.json", `{"pid":14,"status":"idle"}`)
	write("10.abc.key", `{"peerToken":"x"}`)

	running := map[int]string{10: "100", 12: "100", 14: "7"}
	got, err := LoadLive(dir, func(pid int) string { return running[pid] })
	if err != nil {
		t.Fatal(err)
	}
	if len(got) != 2 || got[0].PID != 10 || got[1].PID != 14 {
		t.Fatalf("LoadLive() = %+v, want pids 10 and 14 (11 is dead, 12 is a reused pid, 14 has no procStart)", got)
	}
	if got[0].PaneID() != "%5" {
		t.Errorf("PaneID() = %q, want %%5", got[0].PaneID())
	}
}

func TestLoadLiveKeepsWaitingStatus(t *testing.T) {
	dir := t.TempDir()
	body := `{"pid":20,"procStart":"100","tmux":"s:@1.%7","status":"waiting","statusUpdatedAt":1797564518253,"waitingFor":"input needed"}`
	if err := os.WriteFile(filepath.Join(dir, "20.json"), []byte(body), 0o644); err != nil {
		t.Fatal(err)
	}
	got, err := LoadLive(dir, func(int) string { return "100" })
	if err != nil {
		t.Fatal(err)
	}
	if len(got) != 1 || got[0].Status != "waiting" {
		t.Fatalf("LoadLive() = %+v, want one record with status waiting", got)
	}
}

func TestLoadLiveSkipsHeadlessSessions(t *testing.T) {
	dir := t.TempDir()
	for name, body := range map[string]string{
		"30.json": `{"pid":30,"procStart":"100","entrypoint":"cli"}`,
		"31.json": `{"pid":31,"procStart":"100","entrypoint":"sdk-cli","tmux":"s:@1.%9"}`,
		"32.json": `{"pid":32,"procStart":"100","entrypoint":"sdk-ts"}`,
		"33.json": `{"pid":33,"procStart":"100","entrypoint":"claude-vscode"}`,
		"34.json": `{"pid":34,"procStart":"100"}`,
	} {
		if err := os.WriteFile(filepath.Join(dir, name), []byte(body), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	got, err := LoadLive(dir, func(int) string { return "100" })
	if err != nil {
		t.Fatal(err)
	}
	if len(got) != 3 || got[0].PID != 30 || got[1].PID != 33 || got[2].PID != 34 {
		t.Fatalf("LoadLive() = %+v, want pids 30, 33 and 34 (31 and 32 are sdk sessions)", got)
	}
}

func TestPaneID(t *testing.T) {
	for in, want := range map[string]string{
		"goods-sort-server:@212.%278": "%278",
		"a.b:@1.%2":                   "%2",
		"":                            "",
	} {
		if got := (Record{Tmux: in}).PaneID(); got != want {
			t.Errorf("PaneID(%q) = %q, want %q", in, got, want)
		}
	}
}

func TestUntouchedSinceOpened(t *testing.T) {
	const started, moment, hour = 1_700_000_000_000, 100, 3_600_000
	for name, tt := range map[string]struct {
		r    Record
		want bool
	}{
		"just opened":             {Record{Status: "idle", StartedAt: started, StatusUpdatedAt: started + moment}, true},
		"used since":              {Record{Status: "idle", StartedAt: started, StatusUpdatedAt: started + hour}, false},
		"used right away":         {Record{Status: "idle", StartedAt: started, StatusUpdatedAt: started + 30_000}, false},
		"running":                 {Record{Status: "busy", StartedAt: started, StatusUpdatedAt: started + moment}, false},
		"waiting":                 {Record{Status: "waiting", StartedAt: started, StatusUpdatedAt: started + moment}, false},
		"switched to":             {Record{Status: "idle", StartedAt: started, SessionSince: started + hour, StatusUpdatedAt: started + hour + moment}, true},
		"switched to, then used":  {Record{Status: "idle", StartedAt: started, SessionSince: started + hour, StatusUpdatedAt: started + 2*hour}, false},
		"start time not recorded": {Record{Status: "idle", StatusUpdatedAt: started}, false},
	} {
		if got := tt.r.UntouchedSinceOpened(); got != tt.want {
			t.Errorf("%s: UntouchedSinceOpened = %v, want %v", name, got, tt.want)
		}
	}
}
