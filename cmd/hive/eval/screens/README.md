# Screen Fixtures

Recorded and labeled terminal screen fixtures for quota and nudge detector tests (`cmd/hive/eval/cases/` and `go test ./...`).

## Fixtures

| File | Harness | State | Source | Status |
|---|---|---|---|---|
| `agy/ask.txt` | `agy` | `ask` | Captured from `filmmaker` via `herdr agent read --source visible` | verified |
| `agy/idle.txt` | `agy` | `idle` | Captured from `filmmaker` via `hive read filmmaker -n 40` | verified |
| `agy/quota.txt` | `agy` | `quota` | Labeled hand-written sample from `cmd/hive/config.go` / `cmd/hive/quota_test.go` (copied from a real `agy` quota screen) | verified |
| `agy/quota_menu.txt` | `agy` | `quota` | The 15 lines the keeper read from a real `agy` bee with the "Quota limit reached" choice dialog open | verified |
| `agy/working_bgtask.txt` | `agy` | `working_bgtask` | Copied from a real `agy` screen with a running background command and sanitized | verified |
| `omp/ask.txt` | `omp` | `ask` | Captured from `implementer` via `hive eval --capture implementer --state ask` | verified |
| `omp/idle.txt` | `omp` | `idle` | Captured from `implementer` via `hive read implementer -n 40` | verified |
| `omp/quota.txt` | `omp` | `quota` | Synthetic sample matching `defaultQuota["omp"]` | `[unverified: no real omp quota screen captured]` |

## Capturing new fixtures

Use `hive eval --capture BEE` (for example, when a bee hits a real quota limit):

```sh
hive eval --capture dev --state quota
```

This reads the last 40 non-blank lines of `BEE`'s pane, sanitizes home paths (`/Users/...` and `/home/...` -> `/home/user`) and email addresses (`<email>`), and writes `cmd/hive/eval/screens/<harness>/<state>.txt`. It refuses to run on the queen's own pane.
