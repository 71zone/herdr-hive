---
type: Concept
title: Push guard
description: A pre-push hook, injected through git environment config, that makes git push fail in every bee tab.
tags: [safety, git]
generated: { by: omp/claude-sonnet-5-5, at: 2026-12-07T00:00:00Z }
status: stable
sources:
  - id: spawn
    resource: ../../spawn.go
---

# How it works

hive writes `<state root>/hooks/pre-push`, a script that prints "hive: git push is blocked for agents" and exits 1. It starts each bee tab with three environment variables: `GIT_CONFIG_COUNT=1`, `GIT_CONFIG_KEY_0=core.hooksPath` and `GIT_CONFIG_VALUE_0=<hooks dir>`. No repo config is changed. [^spawn]

# Limit

It stops accidents, not intent. An agent can unset the variables on purpose. The queen briefing also says "Never git push".

[^spawn]: pushGuardEnv
