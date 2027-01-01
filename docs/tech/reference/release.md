---
type: Process
title: Build and release
description: How a commit on main becomes a checksum-verified release that hive update can install.
tags: [ci, release, process]
generated: { by: omp/claude-sonnet-5-5, at: 2026-12-07T00:00:00Z }
status: stable
sources:
  - id: ci
    resource: ../../../.github/workflows/ci.yml
  - id: release
    resource: ../../../.github/workflows/release.yml
  - id: dist
    resource: ../../../scripts/dist.sh
  - id: check
    resource: ../../../scripts/check.sh
  - id: releasecmd
    resource: ../../../cmd/hive/release.go
---

# Flow

```mermaid
flowchart LR
  c[conventional commit on main] --> rp[release-please opens a release PR]
  rp --> ci[CI green on main]
  ci --> m[merge the PR]
  m --> tag[tag + GitHub release]
  tag --> a[assets job: scripts/dist.sh]
  a --> u[6 assets uploaded]
  u --> up[hive update / install.sh]
```

# Commit rules

Commit subjects are `<type>: <lowercase imperative>`. `feat` makes a minor bump and `fix` a patch bump while the version is below 1.0. `perf` and `refactor` appear in the changelog. `docs`, `test`, `build`, `ci` and `chore` are hidden and open no release PR. Pull request titles are checked against this pattern in CI.

# CI

`assign-issues.yml` assigns each new issue to `8bu` unless it already has an assignee.

`ci.yml` runs on pull requests and on pushes to main. It checks the PR title and that `vendor/` matches `go.mod`, then runs `scripts/check.sh`: gofmt, `go vet ./...`, `go test -race ./...` and shellcheck. Run the same script locally before a commit. `golangci-lint` (config in `.golangci.yml`) is not vendored and CI installs nothing over the network, so the script runs it only where it is already installed. The gates and the build run offline: `GOFLAGS=-mod=vendor GOPROXY=off GOTOOLCHAIN=local`.

The script runs `go test ./...` the way the runner sees the code, so a local pass means a CI pass: in a fresh one-commit copy of the files a commit would hold, with an empty `HOME`, no git config or identity (`GIT_CONFIG_NOSYSTEM=1`, `GIT_CONFIG_GLOBAL=/dev/null`), no `HERDR_*` or `HIVE_*` variables, `TZ=UTC`, and a `PATH` with only the Go toolchain, git and the system directories (no herdr, omp or agy). The test binary also drops the host's `HERDR_*` and hive variables and uses its own git config (identity, `init.defaultBranch=main`), so a test that needs a herdr workspace sets it itself. A test that sees a cell end blocked prints the cell's block note.

# Assets

`scripts/dist.sh VERSION` builds `CGO_ENABLED=0` binaries for darwin/arm64, darwin/amd64, linux/amd64 and linux/arm64 as `hive_<version>_<os>_<arch>.tar.gz`, plus `checksums.txt` and `install.sh`. That makes 6 assets. [`hive update`](../components/adopt-skill-update.md) verifies the checksum before it replaces the binary.

# Install

```sh
curl -fsSL https://raw.githubusercontent.com/71zone/herdr-hive/main/install.sh | sh
```

The installer and `hive update` follow `HEAD /71zone/herdr-hive/releases/latest` to `releases/tag/<tag>`. Neither uses the API, a token or `gh`. Set `HIVE_VERSION=v1.2.3` on the installer to skip this lookup. Use `--skill omp`, `--skill claude` or `--skill DIR` to install the skill too.

Both clients download the archive and `checksums.txt` from `<base>/<repo>/releases/download/<tag>/`. The base defaults to `https://github.com`. Set `HIVE_DOWNLOAD_BASE` only for a trusted mirror: it supplies both the binary and its checksum. The installer also accepts `HIVE_REPO` (default `71zone/herdr-hive`) and `HIVE_INSTALL_DIR` (default `~/.local/bin`).

# hive release

`hive release` runs the whole flow from the queen's checkout (`repo`, or `--repo DIR` relative to it) in eight steps. It prints `[N/8] step` and the outcome of each, stops at the first failure, and prints `next: hive release ... --from N` to resume there.

1. **sync main**: the checkout must be on `main` with no uncommitted changes to tracked files; `git fetch origin main` and `git merge --ff-only origin/main`.
2. **pick commits**: `git cherry-pick` each `--pick SHA` (values follow the flag until the next flag, or comma-separated) and the commits of each `--cell ID`, oldest first. A cell of a [meta-workspace](../concepts/meta-workspace.md) records `REPO:SHA` for a child repo: `--repo REPO --cell ID` takes those, and commits the released repo does not have are left out and named (a cell with none of its commits there fails). Every subject must match `guards.commit_format` before the first pick; `--subject SHA="type: text"` (or `--subject "type: text"` with one pick) rewrites one with `git commit --amend`. A failed pick runs `git cherry-pick --abort`. A commit whose patch is already on `main` (`git cherry`) is skipped, so a resumed run does not pick it twice. It then lists the commits ahead of `origin/main`.
3. **check**: `release.check` via `/bin/sh -c`, else `/bin/sh scripts/check.sh` when the repo has it; then `hive eval` when `release.eval: true`.
4. **push**: `git push origin main`.
5. **wait for CI**: every push workflow run of the pushed `HEAD` (`gh run list --commit`) must end `success`, `skipped` or `neutral`; a red run fails at once with its URL. A finished set must read the same twice in a row, so a workflow that starts late is not missed.
6. **merge release PR**: wait for the open PR on a `release-please--` branch (or use `--pr N`), read its version from the title, `gh pr merge N --squash`, wait until it is merged, wait for the push runs of its merge commit, then for `gh release view vX` to list assets. A PR that is already merged is not merged again.
7. **update hive**: only when `origin` is `71zone/herdr-hive`: `hive update`, restart the keeper (SIGTERM, then start it with the new binary), and `hive skill install` for each of omp and claude that has the skill installed (omp when none has).
8. **close issues**: for each `--close N` still open, `gh issue comment N --body "Released in hive vX"` (another repo: its name instead of `hive`) and `gh issue close N`. The tag comes from step 6, else `--pr N`, else the latest release.

Resuming does not skip a guard. Steps 3 and 4 need the checkout on `main` with no uncommitted changes to tracked files, so the tree that is checked is the one that is pushed; step 3 also fails when its check or `hive eval` changes a tracked file. Step 3 records the `HEAD` it passed in `refs/hive/release-checked`; step 4 checks any other `HEAD` first (after `--from 4`, a pull or a new commit). `--cell` takes `done` cells only: to ship a commit of another cell, name it with `--pick SHA`. A `--subject` amend that fails (a hook) undoes its pick, so the resume redoes both; a picked commit that is on `main` without its `--subject` stops step 2.

Steps 4 to 8 change the remote: they need `--yes` unless `release.auto: true`. Without it, the run stops before step 4 and prints the command with `--yes --from 4`. It never force-pushes, never passes `--no-verify` or `--admin`, and never touches `hive.yaml`. Each wait in steps 5 and 6 ends after `release.timeout_min` (default 30 minutes). `--dry-run` reads the picks and subjects and prints the plan; it fetches, picks, pushes and calls `gh` for nothing.

```sh
hive release --cell 41 42 --close 17 --dry-run   # the plan
hive release --cell 41 42 --close 17 --yes       # the release
```

# Caveats

The repository must allow the release workflow to create pull requests. In GitHub, enable **Settings > Actions > General > Allow GitHub Actions to create and approve pull requests**.

The release PR uses the default `GITHUB_TOKEN`, so its pull request does not trigger CI. Wait for CI on `main` before merging. If CI must run on the release PR, use a personal access token in the `release-please` step instead.

The release assets can take a few minutes to upload after the release is created. During that window, the installer and `hive update` may report that the build is missing. Retry after the upload completes.
