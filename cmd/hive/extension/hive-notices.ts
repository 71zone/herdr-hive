// installed by hive (`hive skill install --to omp`); installing again overwrites this file.
//
// Delivers the hive keeper's notices to the queen session without typing into
// the composer. It does something only in the omp session whose Herdr pane a
// hive names as its queen. Turn it off with `hive config set guards.notices prompt`.
import type { ExtensionAPI, ExtensionContext } from "@oh-my-pi/pi-coding-agent";
import { readdirSync, readFileSync, renameSync, unlinkSync, writeFileSync } from "node:fs";
import { homedir } from "node:os";
import { join } from "node:path";

const POLL_MS = 2000;
const TYPE = "hive-notice";

type Notice = { id: string; level: "routine" | "action" | "urgent"; text: string };

function stateRoot(): string {
	if (process.env.HIVE_STATE_DIR) return process.env.HIVE_STATE_DIR;
	if (process.env.XDG_STATE_HOME) return join(process.env.XDG_STATE_HOME, "hive");
	return join(homedir(), ".local", "state", "hive");
}

function readJSON(path: string): unknown {
	try {
		return JSON.parse(readFileSync(path, "utf8"));
	} catch {
		return undefined;
	}
}

function isNotice(v: unknown): v is Notice {
	return !!v && typeof v === "object" && "id" in v && typeof v.id === "string" && "level" in v && "text" in v && typeof v.text === "string";
}

/** The notice ids of a message or session entry this extension made. */
function noticeIds(details: unknown): string[] {
	if (!details || typeof details !== "object" || !("ids" in details) || !Array.isArray(details.ids)) return [];
	return details.ids.filter(id => typeof id === "string");
}

function list(dir: string): string[] {
	try {
		return readdirSync(dir);
	} catch {
		return [];
	}
}

/** The notices directory of the hive whose queen runs in pane. */
function queenQueue(pane: string): { dir: string; quietMs: number } | undefined {
	const root = stateRoot();
	for (const project of list(root)) {
		const dir = join(root, project, "notices");
		const marker = readJSON(join(dir, "queen"));
		if (!marker || typeof marker !== "object" || !("pane" in marker) || marker.pane !== pane) continue;
		const quiet = "quiet_s" in marker && typeof marker.quiet_s === "number" ? marker.quiet_s : 0;
		return { dir, quietMs: quiet * 1000 };
	}
	return undefined;
}

function content(notices: Notice[]): string {
	return `[hive] ${notices.length} notice(s) from the hive queue, not typed by the human:\n${notices.map(n => n.text).join("\n")}`;
}

export default function hiveNotices(pi: ExtensionAPI) {
	const pane = process.env.HERDR_PANE_ID;
	// A nested omp (OMPCODE) inherits the queen's pane but is not the queen.
	if (!pane || process.env.OMPCODE === "1") return;

	let ctx: ExtensionContext | undefined;
	let lastHuman = Date.now();
	// Notices handed to omp and not yet in the context, and notices in the
	// context that the model has not answered yet. A file is removed only then,
	// so /new, a reload or an abort before the answer delivers it again.
	const queued = new Set<string>();
	const inContext = new Set<string>();

	function pending(dir: string): Notice[] {
		const out: Notice[] = [];
		for (const name of list(dir).sort()) {
			if (!name.endsWith(".json")) continue;
			const n = readJSON(join(dir, name));
			if (isNotice(n) && !queued.has(n.id) && !inContext.has(n.id)) out.push(n);
		}
		return out;
	}

	function message(notices: Notice[]) {
		for (const n of notices) queued.add(n.id);
		return { customType: TYPE, content: content(notices), display: true, attribution: "agent" as const, details: { ids: notices.map(n => n.id) } };
	}

	function poll() {
		const q = queenQueue(pane!);
		if (!q || !ctx) return;
		const tmp = join(q.dir, ".consumer.tmp");
		writeFileSync(tmp, JSON.stringify({ pane, at: Date.now() }));
		renameSync(tmp, join(q.dir, "consumer"));
		const notices = pending(q.dir);
		const urgent = notices.some(n => n.level === "urgent");
		const action = notices.some(n => n.level === "action") && ctx.isIdle() && Date.now() - lastHuman >= q.quietMs;
		// followUp waits behind a running turn; idle, triggerTurn starts one.
		if (urgent || action) pi.sendMessage(message(notices), { deliverAs: "followUp", triggerTurn: true });
	}

	/** Starts over for the conversation now shown: what its history holds is in context. */
	function attach(c: ExtensionContext) {
		ctx = c;
		lastHuman = Date.now();
		queued.clear();
		inContext.clear();
		for (const e of c.sessionManager.getBranch()) {
			if (e.type === "custom_message" && e.customType === TYPE) for (const id of noticeIds(e.details)) inContext.add(id);
		}
		c.ui.onTerminalInput(data => {
			if (data !== "\x1b[I" && data !== "\x1b[O") lastHuman = Date.now(); // not a focus report
			return undefined;
		});
	}

	let started = false;
	pi.on("session_start", (_e, c) => {
		if ((c.agent && c.agent.kind !== "main") || c.mode !== "tui") return;
		attach(c);
		if (started) return;
		started = true;
		c.setInterval(poll, POLL_MS);
	});
	const reattach = (_e: unknown, c: ExtensionContext) => {
		if (started) attach(c);
	};
	pi.on("session_switch", reattach);
	pi.on("session_branch", reattach);
	pi.on("session_tree", reattach);
	pi.on("input", e => {
		if (e.source !== "extension") lastHuman = Date.now();
	});
	pi.on("agent_end", (_e, c) => {
		lastHuman = Date.now(); // the human reads the answer
		// Escape and hive stop clear omp's queue: a follow-up waiting there never
		// reaches message_start. With nothing left pending it is gone, so the next
		// poll or turn sends it again. An abort that keeps the queue keeps the id.
		if (!c.hasPendingMessages()) queued.clear();
	});
	// The next turn, whoever starts it, takes everything that waits.
	pi.on("before_agent_start", () => {
		if (!started) return;
		const q = queenQueue(pane!);
		const notices = q ? pending(q.dir) : [];
		if (notices.length) return { message: message(notices) };
	});
	pi.on("message_start", ({ message: m }) => {
		if (m.role !== "custom" || m.customType !== TYPE) return;
		for (const id of noticeIds(m.details)) {
			queued.delete(id);
			inContext.add(id);
		}
	});
	pi.on("message_end", ({ message: m }) => {
		if (!started || m.role !== "assistant" || m.stopReason === "aborted" || m.stopReason === "error" || !inContext.size) return;
		const q = queenQueue(pane!);
		if (!q) return;
		for (const id of inContext) {
			try {
				unlinkSync(join(q.dir, `${id}.json`));
			} catch {
				// already removed
			}
		}
		inContext.clear();
	});
}
