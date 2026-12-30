// Drives hive-notices.ts with a fake omp. Run by TestNoticeExtensionDeliversOnce.
import assert from "node:assert/strict";
import { existsSync, writeFileSync } from "node:fs";
import { join } from "node:path";

const [ext, dir] = process.argv.slice(2);
const load = (await import(ext)).default;

type Handler = (event: unknown, ctx?: unknown) => { message?: { details: { ids: string[] } } } | undefined;
type Sent = { message: { content: string; details: { ids: string[] } }; options: { deliverAs: string; triggerTurn: boolean } };

function session(history: unknown[] = []) {
	const handlers: Record<string, Handler> = {};
	const sent: Sent[] = [];
	// queue stands for omp's follow-up queue: what waits there while a run is busy.
	const s = { idle: true, queue: [] as Sent["message"][], poll: () => {}, typed: (_: string) => {} };
	const ctx = {
		mode: "tui",
		agent: { kind: "main" },
		isIdle: () => s.idle,
		hasPendingMessages: () => s.queue.length > 0,
		sessionManager: { getBranch: () => history },
		ui: { onTerminalInput: (fn: (data: string) => void) => (s.typed = fn) },
		setInterval: (fn: () => void) => (s.poll = fn),
	};
	load({
		on: (name: string, fn: Handler) => (handlers[name] = fn),
		sendMessage: (message: Sent["message"], options: Sent["options"]) => {
			sent.push({ message, options });
			if (!s.idle) s.queue.push(message);
		},
	});
	const emit = (name: string, event: unknown = {}) => handlers[name]?.(event, ctx);
	emit("session_start");
	const delivered = (ids: string[]) => emit("message_start", { message: { role: "custom", customType: "hive-notice", details: { ids } } });
	const answered = (stopReason = "stop") => emit("message_end", { message: { role: "assistant", stopReason } });
	return { s, sent, emit, delivered, answered };
}

const put = (id: string, level: string) => writeFileSync(join(dir, `${id}.json`), JSON.stringify({ id, level, text: `text ${id}` }));
const there = (id: string) => existsSync(join(dir, `${id}.json`));
let clock = 1_000_000;
Date.now = () => clock;

const a = session();
put("1", "routine");
a.s.poll();
assert.equal(a.sent.length, 0, "routine starts no turn");
put("2", "action");
a.s.poll();
assert.equal(a.sent.length, 0, "action waits for a quiet human");
clock += 59_000;
a.s.typed("x");
clock += 59_000;
a.s.poll();
assert.equal(a.sent.length, 0, "a keypress restarts the quiet time");
clock += 1_000;
a.s.idle = false;
a.s.poll();
assert.equal(a.sent.length, 0, "action waits for an idle queen");
a.s.idle = true;
a.s.poll();
a.s.poll();
assert.equal(a.sent.length, 1, "one merged turn");
assert.deepEqual(a.sent[0].message.details.ids, ["1", "2"]);
assert.deepEqual(a.sent[0].options, { deliverAs: "followUp", triggerTurn: true });
assert.equal(a.emit("before_agent_start"), undefined, "what was sent is not added again");

// An aborted turn answers nothing: the files stay, and /new delivers them again.
a.delivered(["1", "2"]);
a.answered("aborted");
assert.ok(there("1") && there("2"));
a.emit("session_switch");
assert.deepEqual(a.emit("before_agent_start")?.message?.details.ids, ["1", "2"], "a new session gets them");

// A reload of a session that already holds them adds nothing; the answer removes them.
const b = session([{ type: "custom_message", customType: "hive-notice", details: { ids: ["1", "2"] } }]);
assert.equal(b.emit("before_agent_start"), undefined, "not twice in one conversation");
b.answered();
assert.ok(!there("1") && !there("2"));

b.s.idle = false;
put("3", "urgent");
b.s.typed("x");
b.s.poll();
assert.equal(b.sent.length, 1, "urgent queues behind the run at once");
b.delivered(["3"]);
b.answered("toolUse");
assert.ok(!there("3"));
assert.ok(existsSync(join(dir, "consumer")), "heartbeat");

// An abort that keeps omp's queue keeps the id: the message still arrives.
put("4", "urgent");
b.s.poll();
b.emit("agent_end");
b.s.poll();
assert.equal(b.sent.length, 2, "not sent again while it waits in omp's queue");
// Escape clears the queue, so message_start never fires: the notice goes out again.
b.s.queue.length = 0;
b.emit("agent_end");
b.s.idle = true;
b.s.poll();
assert.deepEqual(b.sent[2]?.message.details.ids, ["4"], "a dropped follow-up is sent again");
