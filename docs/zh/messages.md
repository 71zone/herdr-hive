---
title: 消息说明
description: hive 消息的含义以及如何处理。
---

> 本页由 AI 根据英文页面翻译。英文版为原文。

# 消息说明

keeper 会在 queen 的标签页中发送以 `[hive]` 开头的消息。通常由 queen 处理。桌面通知以 `hive:` 开头。

`#N` 表示 cell 编号，`BEE` 表示 bee 名称。

- **`[hive] cell #N done (BEE): ...`**：cell 已完成，keeper 已检查 commit。queen 会审查并整合。
- **`[hive] cell #N blocked (BEE): ...`**：cell 已停止，消息会说明原因。
- **`[hive] cell #N comb_behind (BEE): ...`**：comb 无法更新到 main。向 queen 询问原因。
- **`[hive] digest: N notices (...)`**：多条提醒合并在一起。请逐行阅读。
- **`[hive] cell #N (BEE) has run ...`**：cell 比平时耗时更久。向 queen 询问进度。
- **`[hive] bee BEE stalled on cell #N ...`**：bee 的屏幕已十分钟没有变化。
- **`[hive] queen watch (warm): ...`**：queen 连续工作太久，提醒她把 cell 交给 bee。
- **`[hive] queen watch (burnt): ...`**：keeper 中断 queen，并要求她委派剩余工作。参见[Queen 监控](queen-watch.md)。
- **`[hive] schedule #N: ...`**：某个计划任务发出了消息。
- **`[hive] bee BEE asks (cell #N): ...`**：bee 正在等待答复。请向 queen 确认。
- **`[hive] bee BEE used 80% of its daily budget ...`**：bee 接近每日限额。
- **`[hive] cell #N (BEE) held: ...`**：cell 因每日限额而等待。
- **`[hive] swarm: ...`**：配额耗尽，cell 已转交备用 bee。
- **`[hive] signal: ...`**：bee 或 queen 发来一条消息。

## 桌面通知

- `hive: cell #N blocked`：cell 已停止。
- `hive: bee BEE is waiting for an answer`：bee 正在等待答复。
- `hive: decision waiting`：queen 正在等待你的决定。

继续阅读：[故障处理](when-things-go-wrong.md)。
