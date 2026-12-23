// Reports the session's state to slarm. Written by: slarm plugin opencode > ~/.config/opencode/plugins/slarm.js
import { execFile } from "node:child_process";

const COMMANDS_WITHOUT_OWN_PANE = ["serve", "web", "acp", "run", "attach"];
const OPTIONS_WITH_VALUE = ["--log-level", "--port", "--hostname", "--mdns-domain", "--cors", "-m", "--model",
	"-s", "--session", "--prompt", "--agent"];

export const SlarmPlugin = async ({ directory, client }) => {
	const command = process.argv.slice(2).find((arg, i, all) => !arg.startsWith("-") && !OPTIONS_WITH_VALUE.includes(all[i - 1]));
	if (COMMANDS_WITHOUT_OWN_PANE.includes(command)) return {};

	let queue = Promise.resolve();
	let current = "";
	let last;
	const sessions = new Map();
	const busy = new Set();
	const questions = new Map();

	function forgetQuestions(id) {
		for (const [key, owner] of questions) if (owner === id) questions.delete(key);
	}
	function root(id) {
		const seen = new Set();
		while (sessions.get(id)?.parentID && !seen.has(id)) {
			seen.add(id);
			id = sessions.get(id).parentID;
		}
		return id;
	}
	function report(prompt = "") {
		if (!current) return;
		const mine = (id) => root(id) === current;
		const state = [...questions.values()].some(mine) ? "waiting" : [...busy].some(mine) ? "running" : "idle";
		const title = sessions.get(current)?.title ?? "";
		const named = title.startsWith("New session - ") ? "" : title;
		const now = [state, current, named].join("\n");
		if (now === last && !prompt) return;
		last = now;
		const args = ["report", "-agent", "opencode", "-pid", String(process.pid), "-state", state,
			"-session", current, "-cwd", directory, "-title", named, "-prompt", prompt.replaceAll("\0", "").slice(0, 500)];
		queue = queue.then(() => new Promise((done) => execFile("slarm", args, { timeout: 3000 }, () => done()))).catch(() => {});
	}

	return {
		"chat.message": async ({ sessionID }, { parts }) => {
			if (!sessions.has(sessionID)) {
				const found = await client?.session.get({ path: { id: sessionID } }).catch(() => undefined);
				if (found?.data) sessions.set(sessionID, found.data);
			}
			if (sessions.get(sessionID)?.parentID) return;
			current = sessionID;
			busy.add(sessionID);
			report(parts.filter((p) => p.type === "text" && !p.synthetic).map((p) => p.text).join("\n"));
		},
		event: async ({ event: { type, properties: data = {} } }) => {
			const id = data.sessionID ?? data.info?.id;
			switch (type) {
				case "session.created":
				case "session.updated":
					if (data.info) sessions.set(data.info.id, data.info);
					break;
				case "session.deleted":
					busy.delete(id);
					sessions.delete(id);
					forgetQuestions(id);
					break;
				case "session.status":
					if (data.status?.type === "idle") busy.delete(id);
					else busy.add(id);
					break;
				case "session.idle":
					busy.delete(id);
					forgetQuestions(id);
					break;
				case "permission.asked":
				case "question.asked":
					questions.set(data.id, id);
					break;
				case "permission.replied":
				case "question.replied":
				case "question.rejected":
					questions.delete(data.requestID);
					break;
				default:
					return;
			}
			report();
		},
	};
};
