---
title: 术语表
description: 查询 hive 使用的术语。
---

> 本页由 AI 根据英文页面翻译。英文版为原文。

# 术语表

以下术语按字母顺序排列。[认识 hive](what-is-hive.md)介绍它们如何协作。

- **Bee**：从 queen 接收 cell 的工作代理。
- **Cell**：恰好以一个 commit 完成的工作单元。
- **Comb**：bee 独立使用的 git worktree 和分支。
- **Digest**：keeper 将多条提醒合并后的消息。
- **Dormant**：只有需要时才启动的 bee。
- **Forage**：queen 自动做出容易撤销的决定，并记录这些决定。
- **Harness**：代理会话运行的程序：`omp` 或 `agy`。
- **Harvest**：汇总你离开期间发生的事情和完成的 cell。
- **Herdr**：在独立标签页中运行各代理的终端应用。
- **Hive**：一个项目的 queen、bee、cell 和配置组成的整体。
- **hive.yaml**：记录 queen、bee 和 hive 设置的文件。
- **Keeper**：分派 cell、检查 commit 并向 queen 汇报的后台进程。
- **Queen**：你交谈的代理会话。她计划工作并分配给 bee。
- **Queen 监控**：keeper 检查 queen 是否长时间亲自工作。[详情](queen-watch.md)。
- **Reserve**：当 bee 配额用完时接手 cell 的备用 bee。
- **Schedule**：keeper 定时发送消息或添加 cell 的计划。
- **Swarm**：配额耗尽时将 cell 转给备用 bee。

返回[首页](index.md)。
