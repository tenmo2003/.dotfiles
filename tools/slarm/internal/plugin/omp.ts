// Reports the session's state to slarm. Written by: slarm plugin omp > ~/.omp/agent/extensions/slarm.ts
import { execFile } from "node:child_process";

export default function (pi) {
	// NOTE: omp marks the shells it starts, so an omp run inside one is not the pane's session.
	if (process.env.OMPCODE === "1") return;

	let queue = Promise.resolve();
	let running = false;
	let last;
	const questions = new Set();

	function report(ctx, prompt) {
		if (ctx?.hasUI !== true) return;
		const state = questions.size > 0 ? "waiting" : running ? "running" : "idle";
		const session = ctx.sessionManager?.getSessionId?.() ?? "";
		const title = ctx.sessionManager?.getSessionName?.() ?? "";
		const now = [state, session, title].join("\n");
		if (now === last && !prompt) return;
		last = now;
		const args = ["report", "-agent", "omp", "-pid", String(process.pid), "-state", state,
			"-session", session, "-title", title, "-prompt", (prompt ?? "").replaceAll("\0", "").slice(0, 500)];
		queue = queue.then(() => new Promise((done) => execFile("slarm", args, { timeout: 3000 }, () => done()))).catch(() => {});
	}
	function ask(id, ctx) {
		questions.add(id);
		report(ctx);
	}
	function answered(id, ctx) {
		if (questions.delete(id)) report(ctx);
	}
	function reset(ctx) {
		questions.clear();
		running = ctx?.isIdle?.() === false;
		report(ctx);
	}

	pi.on("session_start", (_event, ctx) => reset(ctx));
	pi.on("session_switch", (_event, ctx) => reset(ctx));
	pi.on("session_branch", (_event, ctx) => reset(ctx));
	pi.on("before_agent_start", (event, ctx) => {
		running = true;
		report(ctx, event?.prompt);
	});
	pi.on("agent_start", (_event, ctx) => {
		running = true;
		report(ctx);
	});
	pi.on("agent_end", (event, ctx) => {
		if (event?.willContinue === true) return;
		running = false;
		questions.clear();
		report(ctx);
	});
	pi.on("tool_approval_requested", (event, ctx) => ask(event.approvalId, ctx));
	pi.on("tool_approval_resolved", (event, ctx) => answered(event.approvalId, ctx));
	pi.on("tool_execution_start", (event, ctx) => {
		if (event?.toolName === "ask") ask(event.toolCallId, ctx);
	});
	pi.on("tool_execution_end", (event, ctx) => answered(event?.toolCallId, ctx));
}
