---
title: 故障处理
description: 常见问题及处理方法。
---

> 本页由 AI 根据英文页面翻译。英文版为原文。

# 故障处理

先请 queen 检查问题。她可以运行 `hive doctor` 并应用安全修复。

## bee 长时间没有进展

如果 `hive status` 显示 bee 空闲，但 cell 仍在运行，请让 queen 检查 bee。keeper 会提醒两次，然后阻止 cell。运行超过 30 分钟时会立即阻止。

## cell 被阻止

请 queen 说明原因。解决问题后，让她恢复 cell。

## comb 落后于 main

main 有新 commit，但 comb 中还有未整合的改动。请 queen 检查这些改动并同步 comb。

## queen 被中断

queen 连续调用工具 21 次而没有创建 cell 时，keeper 会中断她。工作不会丢失。请 queen 把剩余工作交给 bee。

## bee 使用了错误的模型

请 queen 对比 `hive.yaml` 的模型设置和实际运行模型。工作中的 bee 不会被中断；空闲 bee 可以重启。

## 更新 hive

让 queen 执行更新步骤。等待 cell 完成，再重启 keeper 和 bee，并运行 `hive doctor` 检查。

## keeper 没有运行

keeper 没有运行时，`hive status`、`hive cell add` 和 `hive cell list` 会发出警告。如果 cell 一直是 `todo` 且没有消息，请 queen 运行 `hive doctor --fix` 或 `hive up --keeper-only`。两者都只启动 keeper；`hive up` 还会启动所有非 dormant 的 bee。

## 电脑运行缓慢

多个 bee 同时构建和测试会增加负载。请 queen 只运行受影响代码的测试，并让暂时不用的 bee 休息。

继续阅读：[消息说明](messages.md)。
