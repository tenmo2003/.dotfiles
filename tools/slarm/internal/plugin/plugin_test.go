package plugin

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
	"time"
)

func reportsFrom(t *testing.T, agent, script string) []string {
	t.Helper()
	node, err := exec.LookPath("node")
	if err != nil {
		t.Skip("node is not installed")
	}
	dir := t.TempDir()
	source, ok := For(agent)
	if !ok {
		t.Fatalf("no plugin for %s", agent)
	}
	write := func(name, body string, mode os.FileMode) {
		if err := os.WriteFile(filepath.Join(dir, name), []byte(body), mode); err != nil {
			t.Fatal(err)
		}
	}
	write("plugin.mjs", source, 0o644)
	write("main.mjs", `import * as plugin from "./plugin.mjs";`+"\n"+script, 0o644)
	write("slarm", "#!/bin/sh\necho \"$*\" >> "+filepath.Join(dir, "calls")+"\n", 0o755)
	cmd := exec.Command(node, filepath.Join(dir, "main.mjs"))
	cmd.WaitDelay = 10 * time.Second
	cmd.Env = append(os.Environ(), "PATH="+dir+":"+os.Getenv("PATH"))
	if out, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("%v: %s", err, out)
	}
	calls, _ := os.ReadFile(filepath.Join(dir, "calls"))
	if n := strings.Count(string(calls), fmt.Sprintf("-pid %d ", cmd.Process.Pid)); n != strings.Count(string(calls), "\n") {
		t.Errorf("%d reports carry the agent's pid:\n%s", n, calls)
	}
	if agent == "opencode" && strings.Count(string(calls), "-cwd /p ")+strings.Count(string(calls), "-state ended") != strings.Count(string(calls), "\n") {
		t.Errorf("a report lacks the directory:\n%s", calls)
	}
	var got []string
	for _, m := range regexp.MustCompile(`-state (\w+) -session (\w*).* -title (.*) -prompt (.*)`).FindAllStringSubmatch(string(calls), -1) {
		got = append(got, strings.TrimSpace(strings.Join(m[1:], "|")))
	}
	return got
}

func expect(t *testing.T, got []string, want ...string) {
	t.Helper()
	if strings.Join(got, "\n") != strings.Join(want, "\n") {
		t.Errorf("reported\n%s\nwant\n%s", strings.Join(got, "\n"), strings.Join(want, "\n"))
	}
}

func TestOmpPlugin(t *testing.T) {
	expect(t, reportsFrom(t, "omp", `
const on = {};
plugin.default({ on: (name, handler) => { on[name] = handler; } });
let name = "";
const ctx = { hasUI: true, isIdle: () => true, sessionManager: { getSessionId: () => "s1", getSessionName: () => name } };
on.agent_start({}, { ...ctx, hasUI: false });
on.session_start({}, ctx);
on.before_agent_start({ prompt: "fix it" }, ctx);
on.agent_start({}, ctx);
on.tool_approval_requested({ approvalId: "a" }, ctx);
on.tool_approval_requested({ approvalId: "b" }, ctx);
on.tool_approval_resolved({ approvalId: "a" }, ctx);
on.tool_approval_resolved({ approvalId: "b" }, ctx);
on.tool_execution_start({ toolName: "ask", toolCallId: "q" }, ctx);
on.tool_execution_end({ toolName: "ask", toolCallId: "q" }, ctx);
name = "Login";
on.agent_end({ willContinue: true }, ctx);
on.agent_end({}, ctx);
`), "idle|s1||", "running|s1||fix it", "waiting|s1||", "running|s1||", "waiting|s1||", "running|s1||", "idle|s1|Login|")
}

const opencodeHost = `
import { mock } from "node:test";
mock.timers.enable({ apis: ["setInterval"] });
const host = { route: { type: "home" }, sessions: {}, running: new Set(), permissions: {}, forms: {}, messages: {} };
const root = (id) => host.sessions[id]?.parentID ? root(host.sessions[id].parentID) : id;
const memory = {};
const setup = () => plugin.default.setup({
	storage: { memory: (key, { initial }) => [memory[key] ??= { ...initial }, (mutation) => mutation(memory[key])] },
	ui: { router: { current: () => host.route } },
	data: { session: {
		get: (id) => host.sessions[id],
		root,
		family: (id) => Object.keys(host.sessions).filter((other) => root(other) === root(id)),
		status: (id) => host.running.has(id) ? "running" : "idle",
		permission: { list: (id) => host.permissions[id] },
		form: { list: (id, location) => host.forms[id === "global" ? id + (location?.directory ?? "") : id] },
		message: { list: (id) => host.messages[id] },
	} },
});
const stop = setup();
const poll = () => mock.timers.tick(500);
const add = (id, more) => { host.sessions[id] = { id, location: { directory: "/p" }, ...more }; };
const open = (sessionID) => { host.route = { type: "session", sessionID }; poll(); };
const say = (id, text) => { (host.messages[id] ??= []).push({ id: id + host.messages[id].length, type: "user", text }); };
`

func TestOpencodePlugin(t *testing.T) {
	expect(t, reportsFrom(t, "opencode", opencodeHost+`
poll();
add("s1");
say("s1", "fix it");
host.running.add("s1");
open("s1");
poll();
host.permissions.s1 = [{ id: "p" }];
poll();
host.permissions.s1 = [];
poll();
host.messages.s1.push({ id: "a", type: "assistant" });
host.sessions.s1.title = "Login";
poll();
host.forms.s1 = [{ id: "f" }];
poll();
host.forms.s1 = [];
host.running.clear();
poll();
say("s1", "a\0b" + "x".repeat(600));
poll();
stop();
host.running.add("s1");
poll();
`), "running|s1||fix it", "waiting|s1||", "running|s1||", "running|s1|Login|", "waiting|s1|Login|", "idle|s1|Login|",
		"idle|s1|Login|ab"+strings.Repeat("x", 498))
}

func TestOpencodeCountsSubagentsAsTheirSession(t *testing.T) {
	expect(t, reportsFrom(t, "opencode", opencodeHost+`
add("s1", { title: "Login" });
add("kid", { parentID: "s1", title: "helper" });
add("other");
open("s1");
host.running.add("kid").add("other");
poll();
host.permissions.kid = [{ id: "p" }];
host.permissions.other = [{ id: "q" }];
poll();
open("kid");
host.permissions.kid = [];
poll();
host.running.delete("kid");
poll();
`), "idle|s1|Login|", "running|s1|Login|", "waiting|s1|Login|", "running|s1|Login|", "idle|s1|Login|")
}

func TestOpencodeFollowsTheShownSession(t *testing.T) {
	expect(t, reportsFrom(t, "opencode", opencodeHost+`
add("s1");
add("s2");
say("s1", "one");
say("s2", "two");
open("s1");
open("loading");
open("s2");
host.route = { type: "home" };
poll();
host.running.add("s2");
poll();
open("s1");
`), "idle|s1||one", "idle|s2||two", "running|s2||", "idle|s1||one")
}

func TestOpencodeDropsADeletedSession(t *testing.T) {
	expect(t, reportsFrom(t, "opencode", opencodeHost+`
add("s1");
open("s1");
delete host.sessions.s1;
host.route = { type: "home" };
poll();
poll();
`), "idle|s1||", "ended|s1||")
}

func TestOmpPluginFollowsABranch(t *testing.T) {
	expect(t, reportsFrom(t, "omp", `
const on = {};
plugin.default({ on: (name, handler) => { on[name] = handler; } });
let id = "s1";
const ctx = { hasUI: true, isIdle: () => true, sessionManager: { getSessionId: () => id } };
on.before_agent_start({ prompt: "a\0b" }, ctx);
on.agent_end({ willContinue: true }, ctx);
id = "s2";
on.session_branch({}, ctx);
`), "running|s1||ab", "idle|s2||")
}

func TestOmpPluginStartsOverInAnotherSession(t *testing.T) {
	expect(t, reportsFrom(t, "omp", `
const on = {};
plugin.default({ on: (name, handler) => { on[name] = handler; } });
let id = "s1", idle = true;
const ctx = { hasUI: true, isIdle: () => idle, sessionManager: { getSessionId: () => id } };
on.agent_start({}, ctx);
on.tool_execution_start({ toolName: "bash", toolCallId: "b" }, ctx);
on.tool_approval_requested({ approvalId: "a" }, ctx);
on.tool_execution_end({ toolName: "bash", toolCallId: "b" }, ctx);
id = "s2";
on.session_switch({}, ctx);
idle = false;
on.session_switch({}, ctx);
on.tool_approval_requested({ approvalId: "c" }, ctx);
on.agent_end({}, ctx);
`), "running|s1||", "waiting|s1||", "idle|s2||", "running|s2||", "waiting|s2||", "idle|s2||")
}

func TestOmpInsideAnotherOmpDoesNotReport(t *testing.T) {
	t.Setenv("OMPCODE", "1")
	expect(t, reportsFrom(t, "omp", `
plugin.default({ on: () => { throw new Error("listens"); } });
`))
}

func TestOpencodeCarriesOnAfterAPluginReload(t *testing.T) {
	expect(t, reportsFrom(t, "opencode", opencodeHost+`
add("s1");
say("s1", "go");
host.running.add("s1");
open("s1");
host.route = { type: "home" };
stop();
setup();
poll();
host.running.clear();
poll();
`), "running|s1||go", "idle|s1||")
}

func TestOpencodeWaitsForAQuestionOfNoSession(t *testing.T) {
	expect(t, reportsFrom(t, "opencode", opencodeHost+`
add("s1");
host.forms["global/elsewhere"] = [{ id: "f" }];
open("s1");
host.forms["global/p"] = [{ id: "g" }];
poll();
`), "idle|s1||", "waiting|s1||")
}

func TestOpencodeCleansTitles(t *testing.T) {
	expect(t, reportsFrom(t, "opencode", opencodeHost+`
add("s1", { title: "New session - 2026-12-28T00:00:00.000Z" });
open("s1");
host.sessions.s1.title = "a\0b";
poll();
`), "idle|s1||", "idle|s1|ab|")
}

func TestOpencodeKeepsReportingBehindAPluginPage(t *testing.T) {
	expect(t, reportsFrom(t, "opencode", opencodeHost+`
add("s1");
open("s1");
host.route = { type: "plugin", id: "stats", name: "usage" };
host.running.add("s1");
poll();
`), "idle|s1||", "running|s1||")
}

func TestOpencodeReportsASwitchBetweenSessionsThatLookAlike(t *testing.T) {
	expect(t, reportsFrom(t, "opencode", opencodeHost+`
add("s1");
add("s2");
say("s1", "one");
open("s1");
poll();
open("s2");
open("s1");
`), "idle|s1||one", "idle|s2||", "idle|s1||one")
}

func TestOpencodeReportsAPromptSentTwiceButNotTheAnswer(t *testing.T) {
	expect(t, reportsFrom(t, "opencode", opencodeHost+`
add("s1");
say("s1", "go on");
open("s1");
host.messages.s1.push({ id: "a", type: "assistant", text: "done" });
poll();
say("s1", "go on");
poll();
`), "idle|s1||go on", "idle|s1||go on")
}

func TestOpencodeReportsAMovedSession(t *testing.T) {
	expect(t, reportsFrom(t, "opencode", opencodeHost+`
add("s1");
open("s1");
host.sessions.s1.location = { directory: "/p moved" };
poll();
`), "idle|s1||", "idle|s1||")
}

const opencodeSlowSlarm = `
import { writeFileSync } from "node:fs";
import { fileURLToPath } from "node:url";
const slowSlarm = (delay) => writeFileSync(new URL("slarm", import.meta.url),
	'#!/bin/sh\ncase "$*" in *"-state idle"*) ' + delay + ';; esac\necho "$*" >> ' + fileURLToPath(new URL("calls", import.meta.url)) + "\n");
`

func TestOpencodeReportsArriveInOrder(t *testing.T) {
	expect(t, reportsFrom(t, "opencode", opencodeHost+opencodeSlowSlarm+`
slowSlarm("sleep 0.3");
add("s1");
open("s1");
host.running.add("s1");
poll();
`), "idle|s1||", "running|s1||")
}

func TestOpencodeGivesUpOnAReportThatHangs(t *testing.T) {
	t.Parallel()
	expect(t, reportsFrom(t, "opencode", opencodeHost+opencodeSlowSlarm+`
slowSlarm("exec sleep 20");
setTimeout(() => { console.error("still waiting"); process.exit(1); }, 8000).unref();
add("s1");
open("s1");
host.running.add("s1");
poll();
`), "running|s1||")
}

func TestOpencodeSurvivesAReportThatCannotBeSent(t *testing.T) {
	expect(t, reportsFrom(t, "opencode", opencodeHost+`
const tooLongToPass = "x".repeat(200000);
add("s1", { title: tooLongToPass });
open("s1");
host.sessions.s1.title = "Login";
poll();
`), "idle|s1|Login|")
}
