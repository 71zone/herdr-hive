# hive

Run a team of coding agents from one chat: you talk to a queen, and she delegates cells to bees.

[Documentation site](https://71zone.github.io/herdr-hive/)

[English](https://71zone.github.io/herdr-hive/) · [Tiếng Việt](https://71zone.github.io/herdr-hive/vi/) · [Español](https://71zone.github.io/herdr-hive/es/) · [Français](https://71zone.github.io/herdr-hive/fr/) · [日本語](https://71zone.github.io/herdr-hive/ja/) · [Deutsch](https://71zone.github.io/herdr-hive/de/) · [한국어](https://71zone.github.io/herdr-hive/ko/) · [简体中文](https://71zone.github.io/herdr-hive/zh/) · [Português](https://71zone.github.io/herdr-hive/pt-br/)

## What is hive

You chat with the **queen**. She plans and delegates; she does not write code.

**Bees** do the work in small pieces called **cells**. A coding bee gets its own **comb**, a git worktree on its own branch.

The **keeper** starts cells, checks their results and tells the queen when work is stuck or done.

Each finished cell must leave exactly one commit. [Read the story](docs/what-is-hive.md).

## What you need

macOS or Linux, [Herdr](https://herdr.dev), git, and an agent harness (hive works best with `omp`; `agy` has fewer features). [Details](docs/get-started.md#what-you-need).

## Quick start

1. Install hive without a GitHub token or `gh`: `curl -fsSL https://raw.githubusercontent.com/71zone/herdr-hive/main/install.sh | sh` ([details](docs/get-started.md#install-hive)).
2. Install the hive skill: `hive skill install --to omp` ([details](docs/get-started.md#install-hive)).
3. In an agent session in Herdr, say **make this session the queen**. Then give the queen your first goal. ([Get started](docs/get-started.md#promote-a-session-to-queen)).

The queen runs the CLI; you chat with her.

To cancel a running cell, use `hive cell cancel ID`. It sends Escape to the working bee. Use `hive stop BEE` to interrupt without cancelling.

## Documentation

- [Guides for hive owners](https://71zone.github.io/herdr-hive/): [What is hive](docs/what-is-hive.md), [Get started](docs/get-started.md), [Day to day](docs/day-to-day.md), [Cost and quota](docs/cost-and-quota.md), [Queen watch](docs/queen-watch.md), [Glossary](docs/glossary.md).
- [Technical reference](docs/tech/): commands, configuration, files, environment, eval and release details (English only).

## Development

Build with `go build -o hive ./cmd/hive`; run `scripts/check.sh` for offline checks. See the [release flow](docs/tech/reference/release.md).

Contributions are welcome. Please open an issue or pull request.

## License

GPL-3.0-or-later. See [LICENSE](./LICENSE). Anyone can use, change and share hive; changed versions that are distributed must stay open under the same license.
