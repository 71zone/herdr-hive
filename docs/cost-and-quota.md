---
title: Cost and quota
description: How to spend less agent quota, by asking the queen.
---

# Cost and quota

Every bee is a full agent session, and every session draws on your provider's quota: the amount of model use your plan allows. A hive of four busy bees can burn through a day's quota by lunch if nothing holds it back.

You do not need to edit any file to control that. Ask the queen. She changes the settings for you, checks them, and tells you what changed. Below are the requests that make the biggest difference, with what she does for each. The commands are collected at the end, for people who like to edit by hand.

## "Queen, move the bees to a cheaper model."

Most cells are small and well described, and a cheaper model handles them fine. Keep the strong model for the queen, because she plans the work and writes the cells.

> **You:** Queen, move `dev` and `writer` to a cheaper model. Keep the reviewer as it is.
>
> **Queen:** Done. `dev` and `writer` now use the cheaper model in `hive.yaml`. `writer` was idle, so I restarted it on the new model. `dev` is busy with #41; it switches as soon as that cell is done.

A bee that is in the middle of a cell keeps its current model until it is idle. Hive does not interrupt work to switch.

## "Queen, send all doc cells to `writer`."

When one kind of work always goes to the same bee, the queen can set a route. From then on she only says "this is a docs cell" and hive picks the bee. Put the easy kinds of work on the bee with the cheapest model.

> **You:** Queen, docs cells always go to `writer`, and research goes to `scout`.
>
> **Queen:** Added two routes: docs to `writer`, research to `scout`.

## "Queen, cap `dev` at 20 cells a day."

A budget limits how much a bee does per day, by number of cells, by minutes of work, or both. At 80% of the budget the queen gets one note. At 100%, new cells for that bee wait until midnight (your local time).

> **You:** Queen, cap `dev` at 20 cells or 4 hours a day.
>
> **Queen:** Set. I'll tell you when `dev` reaches 80%.

When something cannot wait, tell her to start a held cell anyway, or to give it to another bee. Note that hive counts cells and the time between a cell's start and end. It cannot see the tokens a bee uses, so a budget is a rough brake, not a bill.

## "Queen, tell me when CI is done. Don't keep checking."

Agents love to poll: check, wait, check again. Each check costs quota. Ask the queen to schedule the check instead. The keeper then runs a small shell command on a timer and wakes the queen only when the result changes. A check that finds nothing costs no tokens at all.

> **You:** Queen, let me know when the CI run on main finishes.
>
> **Queen:** Scheduled: every 10 minutes the keeper checks the latest CI result and tells me only when it changes. I'll pass it on.

The same works for a reminder at a fixed time ("remind me at 4 pm to check the release PR") or a weekly report.

## "Queen, let hive decide what each bee remembers."

After each cell, a bee still holds the whole conversation of that cell. A long context makes every later step of that bee slower and more expensive. Normally the queen decides for each finished cell: keep the context, compact it into a summary, or reset the bee to a fresh session (it keeps its comb).

> **You:** Queen, stop deciding that by hand. Let hive choose after each cell.
>
> **Queen:** Done. Hive now compacts when a bee's next cell builds on the last one, and resets it when the next cell is about something else.

## "Queen, give `dev` a backup on another provider."

When a bee's provider reports that the quota is used up, the keeper moves that bee's open cells to its reserve, a backup bee. Make the backup dormant, so it costs nothing until it is needed, and put it on another harness or provider, so the same quota stop does not hit both.

> **You:** Queen, give `dev` a dormant backup on agy.
>
> **Queen:** Added `dev-backup` (agy, own comb, dormant) as the reserve of `dev`.

The backup starts from the last commit of the bee it replaces. Work that bee had not committed yet is lost, so the cell runs again from that commit. When your main quota is back, ask the queen to revive `dev`.

Hive spots a used-up quota by the text the agent prints. The patterns for `agy` come from a real quota screen; the patterns for `omp` have not been checked against a real one yet. If a bee hits its limit and nothing moves, tell the queen. She can add the text your provider shows.

## "Queen, how did the bees do this week?"

> **You:** Queen, how did the bees do this week?
>
> **Queen:** `dev`: 34 cells done, 2 blocked, a typical cell took 9 minutes. `writer`: 12 done. `scout`: 5 done, 4 blocked. Most of its blocks were timeouts on long searches. I suggest a longer timeout for research cells or a narrower spec.

The weekly report shows cells done, blocked and cancelled per bee, how long a typical cell took, and the commits. A bee that blocks often wastes quota on work that does not land. That is usually the first thing to fix.

## Other ways to save

- **Fewer bees at once.** More bees means more cells running side by side, and more quota spent per hour. For a slower, cheaper pace, ask the queen to make a bee you rarely need dormant: it then stays off until she starts it for a cell, or until it steps in as a reserve.
- **Smaller cells.** A small, precise cell finishes quickly and rarely needs a second try. The queen splits work this way by default. If she writes long cells, ask her to cut them up.
- **Let the queen delegate.** Work the queen does herself fills her context, which is the most expensive one. The [queen watch](queen-watch.md) reminds her to hand it to a bee.

## Edit by hand

Every request above maps to one or two commands. The queen runs the same ones. `BEE`, `MODEL` and `ID` are placeholders.

| Request | Command |
|---|---|
| Cheaper model | `hive bee set BEE model=MODEL`, then `hive bee sync` to restart idle bees on it |
| Route a kind of cell | `hive config set routes.docs writer` (cells added with `--kind docs` go to `writer`) |
| Daily budget | `hive bee set BEE budget.cells_per_day=20` and `hive bee set BEE budget.minutes_per_day=240` |
| Start a held cell now | `hive cell resume ID` |
| Schedule a check | `hive every 10m --when 'gh run list --limit 1 --json conclusion -q .[0].conclusion' --tell queen "CI result changed"` |
| List or remove schedules | `hive schedule list`, `hive schedule rm ID` |
| Let hive manage context | `hive config set guards.context_default auto` |
| Add a dormant backup | `hive bee add dev-backup --harness agy --comb --dormant`, then `hive bee set dev reserve=dev-backup` |
| Bring a bee back after its quota resets | `hive revive BEE` |
| Weekly numbers | `hive report` (or `hive report --since 14d`) |

Each `hive bee set` and `hive config set` checks the change against the schema, prints the diff, and leaves `hive.yaml` untouched when the change is invalid. Add `--dry-run` to see the diff first.

Next: [Glossary](glossary.md).
