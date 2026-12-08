# Update Log

## 2026-12-08
* **Contract Guards**: Added `guards:` block to [hive.yaml](reference/hive-yaml.md) (`verify`, `verify_timeout_s`, `allow`, `deny`, `commit_format`, `max_file_mb`, `secrets`, `secret_allow`), `--verify`/`--allow`/`--deny` on `cell add` in [commands](reference/commands.md), and guard eval cases.
* **Stats & Telemetry**: Added `hive stats` and telemetry event types/fields (`duration_s`, `nudges`, `quota_hit`, `revive`, `gate_*`, `swarm` `from`/`to`) in [commands](reference/commands.md) and [files-on-disk](reference/files-on-disk.md).
* **Eval**: Added [eval reference](reference/eval.md) and `hive eval` command documentation.

## 2026-12-07
* **Initialization**: Wrote the bundle for hive v0.3.0 in the Open Knowledge Format v0.2.
