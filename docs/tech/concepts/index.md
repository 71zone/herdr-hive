# Concepts

* [Queen](queen.md) - The one agent the human chats with.
* [Bee](bee.md) - A worker agent in its own Herdr tab.
* [Comb](comb.md) - A bee's private git worktree.
* [Cell](cell.md) - One unit of work that ends in one commit.
* [Reserve and swarm](swarm.md) - What happens when a bee runs out of quota.
* [Keeper](keeper.md) - The background loop that drives cells.
* [Forage and decisions](forage.md) - Autopilot for choices.
* [Harvest](harvest.md) - The summary for a human who was away.
* [Report](report.md) - A markdown summary of a window of hive work, also as a scheduled job.
* [Push guard](push-guard.md) - How bees are kept from pushing.
* [Bee command guard](bee-commands.md) - Which hive commands a bee may run, and how the others are refused.
* [Meta-workspace](meta-workspace.md) - A parent directory with child git repos.
* [Hive dir](hive-dir.md) - The shared .hive/ directory for the log, specs, reports and signals, and the migration from .orca/.
* [Schedule](schedule.md) - Messages and cells the keeper sends on a timer (`hive every`, `hive at`), with a check command, idle hold and a rate cap.
