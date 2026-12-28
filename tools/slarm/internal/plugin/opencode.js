// Reports the session's state to slarm. Needs its own folder: mkdir -p ~/.config/opencode/plugins/slarm
// Written by: slarm plugin opencode > ~/.config/opencode/plugins/slarm/tui.js
import { execFile } from "node:child_process";

const POLL_MS = 500;

// NOTE: this has to be a terminal plugin (tui.js in its own folder). OpenCode runs the others in
// a background server shared by all its windows, where a session cannot be tied to a pane.
export default {
	id: "slarm",
	setup({ data, storage, ui }) {
		let queue = Promise.resolve();
		// NOTE: OpenCode sets the plugin up again whenever a plugin changes; what was already
		// reported has to outlive that, or an idle session would look like it finished again.
		const [reported, update] = storage.memory("reported", { initial: { session: "", state: "", prompt: "" } });
		const remember = (next) => update((draft) => { Object.assign(draft, next); });
		const clean = (text) => text.replaceAll("\0", "");

		function report(session, state, { cwd = "", title = "", prompt = "" } = {}) {
			const args = ["report", "-agent", "opencode", "-pid", String(process.pid), "-state", state,
				"-session", session, "-cwd", cwd, "-title", clean(title), "-prompt", clean(prompt).slice(0, 500)];
			queue = queue.then(() => new Promise((done) => execFile("slarm", args, { timeout: 3000 }, () => done()))).catch(() => {});
		}
		function stateOf(id, location) {
			const family = [id, ...data.session.family(id)];
			const asks = (member) => data.session.permission.list(member)?.length || data.session.form.list(member)?.length;
			// NOTE: OpenCode files questions that belong to no session under "global" and blocks every prompt in the folder.
			if (family.some(asks) || data.session.form.list("global", location)?.length) return "waiting";
			return family.some((member) => data.session.status(member) === "running") ? "running" : "idle";
		}
		function poll() {
			const route = ui.router.current();
			const shown = route.type === "session" ? data.session.root(route.sessionID) : reported.session;
			const session = shown && data.session.get(shown);
			if (!session) {
				if (shown && shown === reported.session) {
					report(shown, "ended");
					remember({ session: "", state: "", prompt: "" });
				}
				return;
			}
			const before = shown === reported.session ? { ...reported } : { state: "", prompt: "" };
			const state = stateOf(shown, session.location);
			const cwd = session.location.directory;
			const title = session.title?.startsWith("New session - ") ? "" : session.title ?? "";
			const prompt = data.session.message.list(shown)?.findLast((message) => message.type === "user");
			const isNewPrompt = prompt && prompt.id !== before.prompt;
			const now = [state, cwd, title].join("\n");
			if (now === before.state && !isNewPrompt) return;
			remember({ session: shown, state: now, prompt: prompt?.id ?? before.prompt });
			report(shown, state, { cwd, title, prompt: isNewPrompt ? prompt.text : "" });
		}

		const timer = setInterval(poll, POLL_MS);
		return () => clearInterval(timer);
	},
};
