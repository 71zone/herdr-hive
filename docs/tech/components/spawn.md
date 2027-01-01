---
type: Component
title: cmd/hive/spawn.go
description: Starts bees in Herdr tabs, creates and removes combs, injects the push guard, trusts folders for agy.
tags: [core, git]
generated: { by: omp/claude-sonnet-5-5, at: 2026-12-07T00:00:00Z }
status: stable
resource: ../../../cmd/hive/spawn.go
sources:
  - id: spawn
    resource: ../../../cmd/hive/spawn.go
  - id: runmodel
    resource: ../../../cmd/hive/runmodel.go
---

# `SpawnFrom` steps

1. Look up the [bee](../concepts/bee.md) spec. If it is in state and its Herdr agent is alive, return it unchanged. An unnamed session in its recorded pane counts as alive and [gets the name back](../concepts/bee.md#start-and-stop).
2. Pick the Herdr workspace: `workspace:` in config, else `$HERDR_WORKSPACE_ID`, else an error.
3. Choose the working directory:
   - reuse the old [comb](../concepts/comb.md) when it still exists;
   - with no base ref, reuse the newest kept comb of this bee that no bee records (after `hive rm BEE`), when it is clean and has a worktree on the comb branch for every child and external repo with a commit (`reusableComb` in `cmd/hive/comb.go`); it prints which comb, or why a comb was passed over;
   - create a new one when `comb: true`, then run `combs.setup` once in each of its repo dirs (`runCombSetup`, [comb setup](../concepts/comb.md#setup)); a failing command removes the new comb and fails the spawn;
   - otherwise use `repo` and read the child and external repos with `WorkRepos`.
4. For `agy`, add the folder (and its realpath) to `trustedWorkspaces` in agy's settings. agy trusts exact folders only. The settings path is `$AGY_SETTINGS` or `~/.gemini/antigravity-cli/settings.json`.
5. Build the environment: [push guard](../concepts/push-guard.md) variables (`HIVE_PUSH_GUARD=1` for worker bees, plus `GIT_CONFIG_*` `core.hooksPath` unless a repo uses lefthook), `HIVE_ROLE=bee` and `HIVE_BEE_CONFIG` for worker bees ([bee command guard](../concepts/bee-commands.md)), `HIVE_BEE`, `HIVE_STATE_DIR`, `HIVE_CONFIG`, and a `PATH` that starts with the directory of the `hive` binary. For lefthook repos, `spawn` automatically installs `lefthook-local.yml` (excluded via `.git/info/exclude`) into every new comb (and child or external repo worktree) and checks/reinstalls it on reused combs before starting the tab; if installation fails, spawn fails closed and removes any newly created comb.
6. Create a tab (`<project>/<bee>`), then run `herdr agent start <project>-<bee> --kind <harness> --pane P -- <args>`. It retries up to 8 times at 500 ms, because the new shell may not show a prompt yet.
7. On failure it closes the tab and removes a comb it created. On success it records the bee in state.

# Other helpers

- `agentArgs`: harness flags from the bee spec ([bee](../concepts/bee.md)).
- `agyTrust`: atomic write of agy settings; unknown keys are kept, key order is not.
- `removeComb`: children first, then the main worktree.
- `modelDrift`: the model a bee runs against hive.yaml; `runningModel` (`cmd/hive/runmodel.go`) reads it from the omp session transcript, else the launch record is used ([running model](../concepts/bee.md#running-model)).
- `restartBee`: closes a bee's tab and starts its harness again with the hive.yaml args, keeping comb, branch and cells; `syncBee` (`cmd/hive/runmodel.go`) does it for an idle bee on another model (`hive reset`, `hive bee sync`, `hive doctor --fix`).
