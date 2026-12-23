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
	if agent == "opencode" && strings.Count(string(calls), "-cwd /p ") != strings.Count(string(calls), "\n") {
		t.Errorf("a report lacks the directory:\n%s", calls)
	}
	var got []string
	for _, m := range regexp.MustCompile(`-state (\w+) -session (\w+).* -title (.*) -prompt (.*)`).FindAllStringSubmatch(string(calls), -1) {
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

func TestOpencodePlugin(t *testing.T) {
	expect(t, reportsFrom(t, "opencode", `
const hooks = await plugin.SlarmPlugin({ directory: "/p" });
const event = (type, properties) => hooks.event({ event: { type, properties } });
await event("session.idle", { sessionID: "old" });
await event("session.created", { info: { id: "s1", title: "New session - today" } });
await event("session.created", { info: { id: "kid", parentID: "s1", title: "helper" } });
await hooks["chat.message"]({ sessionID: "s1" }, { parts: [{ type: "text", text: "fix it" }, { type: "text", text: "hidden", synthetic: true }] });
await hooks["chat.message"]({ sessionID: "kid" }, { parts: [{ type: "text", text: "help" }] });
await event("permission.asked", { id: "p", sessionID: "kid" });
await event("permission.replied", { requestID: "p", sessionID: "kid" });
await event("session.updated", { info: { id: "s1", title: "Login" } });
await event("question.asked", { id: "q", sessionID: "s1" });
await event("session.status", { sessionID: "s1", status: { type: "idle" } });
await event("session.idle", { sessionID: "s1" });
await event("session.status", { sessionID: "other", status: { type: "busy" } });
`), "running|s1||fix it", "waiting|s1||", "running|s1||", "running|s1|Login|", "waiting|s1|Login|", "idle|s1|Login|")
}

func TestOpencodeWithoutItsOwnPaneDoesNotReport(t *testing.T) {
	for _, args := range []string{`"serve"`, `"web"`, `"acp"`, `"run", "hi"`, `"attach", "url"`,
		`"--print-logs", "--log-level", "DEBUG", "serve"`, `"-m", "x/y", "run"`} {
		expect(t, reportsFrom(t, "opencode", `
process.argv.push(`+args+`);
const hooks = await plugin.SlarmPlugin({ directory: "/p" });
if (hooks.event) throw new Error("reports although it has no pane");
`))
	}
}

func TestOpencodeReportsFromAFolderNamedLikeACommand(t *testing.T) {
	expect(t, reportsFrom(t, "opencode", `
process.argv.push("projects", "web");
const hooks = await plugin.SlarmPlugin({ directory: "/p" });
await hooks["chat.message"]({ sessionID: "s1" }, { parts: [{ type: "text", text: "hi" }] });
`), "running|s1||hi")
}

func TestOpencodeAsksAboutASessionItDoesNotKnow(t *testing.T) {
	expect(t, reportsFrom(t, "opencode", `
const known = { old: { id: "old", title: "Login" }, kid: { id: "kid", parentID: "old", title: "helper" } };
const client = { session: { get: async ({ path }) => { if (!known[path.id]) throw new Error("no"); return { data: known[path.id] }; } } };
const hooks = await plugin.SlarmPlugin({ directory: "/p", client });
const say = (sessionID, text) => hooks["chat.message"]({ sessionID }, { parts: [{ type: "text", text }] });
await say("old", "a\0b");
await say("kid", "help");
await say("lost", "hi");
`), "running|old|Login|ab", "running|lost||hi")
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

func TestOpencodeForgetsWhatADeletedSessionWasDoing(t *testing.T) {
	expect(t, reportsFrom(t, "opencode", `
const hooks = await plugin.SlarmPlugin({ directory: "/p" });
const event = (type, properties) => hooks.event({ event: { type, properties } });
await hooks["chat.message"]({ sessionID: "s1" }, { parts: [{ type: "text", text: "x".repeat(600) }] });
await event("question.asked", { id: "q", sessionID: "s1" });
await event("question.asked", { id: "r", sessionID: "other" });
await event("session.idle", { sessionID: "other" });
await event("question.replied", { requestID: "q", sessionID: "s1" });
await event("question.asked", { id: "q2", sessionID: "s1" });
await event("session.deleted", { info: { id: "s1" } });
await event("session.status", { sessionID: "s1", status: { type: "busy" } });
`), "running|s1||"+strings.Repeat("x", 500), "waiting|s1||", "running|s1||", "waiting|s1||", "idle|s1||", "running|s1||")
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
