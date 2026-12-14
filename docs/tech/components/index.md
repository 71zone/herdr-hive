# Components

All code is one Go package (`main`) in the repo root. Dependencies: `gopkg.in/yaml.v3`, vendored. Tests replace `Host` with a fake.

* [main](main.md) - Command dispatch and the keeper loop.
* [engine](engine.md) - The tick: dispatch, verify, nudge, block. `cmd/hive/schedule.go` fires and delivers the `hive every` / `hive at` jobs in the same tick ([schedule](../concepts/schedule.md)).
* [spawn](spawn.md) - Starting bees, combs, push guard, agy trust. `cmd/hive/comb.go` finds kept combs for reuse and runs `hive comb list|gc|sync` ([comb](../concepts/comb.md)).
* [decide](decide.md) - Decisions, forage and harvest.
* [state](state.md) - The JSON state file and its lock.
* [config](config.md) - Loading and validating hive.yaml, quota patterns.
* [host](host.md) - The Host interface: Herdr, git, daemon, notices.
* [adopt, skill, update](adopt-skill-update.md) - Setup helpers and self-update.
