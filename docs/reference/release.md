---
type: Process
title: Build and release
description: How a commit on main becomes a checksum-verified release that hive update can install.
tags: [ci, release, process]
generated: { by: omp/claude-sonnet-5-5, at: 2026-12-07T00:00:00Z }
status: stable
sources:
  - id: ci
    resource: ../../.github/workflows/ci.yml
  - id: release
    resource: ../../.github/workflows/release.yml
  - id: dist
    resource: ../../scripts/dist.sh
  - id: check
    resource: ../../scripts/check.sh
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

`ci.yml` runs on pull requests and on pushes to main. It checks the PR title and that `vendor/` matches `go.mod`, then runs `scripts/check.sh`: gofmt, `go vet`, `go test -race` and shellcheck. Run the same script locally before a commit. `golangci-lint` (config in `.golangci.yml`) is not vendored and CI installs nothing over the network, so the script runs it only where it is already installed. The gates and the build run offline: `GOFLAGS=-mod=vendor GOPROXY=off GOTOOLCHAIN=local`.

# Assets

`scripts/dist.sh VERSION` builds `CGO_ENABLED=0` binaries for darwin/arm64, darwin/amd64, linux/amd64 and linux/arm64 as `hive_<version>_<os>_<arch>.tar.gz`, plus `checksums.txt` and `install.sh`. That makes 6 assets. [`hive update`](/components/adopt-skill-update.md) verifies the checksum before it replaces the binary.

# Install

```sh
curl -fsSL https://raw.githubusercontent.com/71zone/herdr-hive/main/install.sh | sh
```

# Caveat

The release PR is opened with the default `GITHUB_TOKEN`, so CI does not run on it. Wait for CI on `main`, then merge it.
