---
title: Messages
description: What each message from hive means, and what to do.
---

# Messages

The keeper sends its messages to the queen. Each message starts with `[hive]`.

With an `omp` queen, the messages do not show as text that you typed. They wait in a queue, and the queen gets them in a box named `hive-notice`. Text that you did not send stays in your input line.

- A message that needs no action (a finished cell that another cell waits for, a warning) waits for the next turn.
- A message that needs action (a finished cell to review, a signal) starts a turn after you are quiet for 60 seconds. Change the time with `hive config set guards.notice_quiet_s SECONDS`.
- An urgent message (a bee question, a blocked cell, a bee out of quota) starts a turn at once, or waits for the end of the current one.

`hive inbox` shows the messages that wait. To install this, run `hive skill install --to omp`, then start the queen session again. To turn it off, run `hive config set guards.notices prompt`. If the queen does not read the queue, hive types the messages into the chat, as it does for other queens. Usually the queen acts on them. You read them to see what happens. Some messages also show as a desktop notice that starts with `hive:`.

In the list below, `#N` is a cell number and `BEE` is a bee name.

- **`[hive] cell #N done (BEE): ...`**: the bee finished the cell, and the keeper accepted its commit. Read the commit and merge it when you agree.
- **`[hive] cell #N blocked (BEE): ...`**: the cell stopped, and the text tells why. Fix the cause, then run `hive cell resume N`.
- **`[hive] cell #N comb_behind (BEE): ...`**: the bee's comb does not have the newest commits of main, and hive cannot move it. Merge or drop the bee's old work, then run `hive comb sync BEE`.
- **`[hive] digest: N notices (...)`**: the keeper put some messages together in one message. Read each line as its own message.
- **`[hive] cell #N (BEE) has run ...`**: the cell is slow. It runs 3 times longer than the usual cells of this bee. Look at the bee with `hive read BEE --plain`.
- **`[hive] bee BEE stalled on cell #N ...`**: the screen of the bee did not change for 10 min. Look at the bee, then send it a message with `hive tell`.
- **`[hive] queen watch (warm): ...`**: the queen made 6 tool calls in a row without a cell. She must give the work to a bee.
- **`[hive] queen watch (burnt): ...`**: the queen made 21 tool calls in a row without a cell. The keeper interrupts her (not while a command of hers runs), and she must give the rest of the work to a bee. See [Queen watch](queen-watch.md).
- **`[hive] schedule #N: ...`**: a schedule that you or the queen made sends its message. Do what the message says.
- **`[hive] bee BEE asks (cell #N): ...`**: the bee waits for an answer. Answer with `hive answer BEE "TEXT"`.
- **`[hive] bee BEE used 80% of its daily budget ...`**: the bee is near its limit for today. No action is necessary.
- **`[hive] cell #N (BEE) held: ...`**: the bee used its full daily budget, so the cell waits until midnight. Run `hive cell resume N` to start it now.
- **`[hive] bee BEE finished cell #N. Decide before its next cell: ...`**: the keeper asks what to do with the bee's context. Run `hive keep`, `hive compact` or `hive reset` for the bee.
- **`[hive] swarm: ...`**: a bee ran out of quota, and its cells go to its reserve bee. No action is necessary.
- **`[hive] signal: ...`**: a bee or the queen sent a note with `hive signal send`. Read the note.

## Desktop notices

- `hive: cell #N blocked`: the same as the blocked message.
- `hive: bee BEE is waiting for an answer`: a bee question has no answer yet.
- `hive: decision waiting`: the queen asks you to decide. Answer with `hive answer ID CHOICE`.

Next: [When things go wrong](when-things-go-wrong.md).
