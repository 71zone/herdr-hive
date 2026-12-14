---
title: Queen 监控
description: keeper 如何提醒 queen 不要长期亲自处理工作。
---

> 本页由 AI 根据英文页面翻译。英文版为原文。

# Queen 监控

queen 应该规划工作并交给 bee。keeper 会检查 queen 是否遵守这一原则。

## 工作方式

keeper 会统计 queen 连续调用工具但没有创建 cell 的次数。

- **Warm**：连续 6 次后，提醒 queen 把工作交给 bee。
- **Burnt**：连续 21 次后，keeper 按 Escape 中断 queen，并要求她委派剩余工作。

每次连续调用中，每个级别只提醒一次。两次提醒至少间隔 5 分钟。

## 为什么需要监控

queen 亲自工作会消耗自己的上下文和配额。上下文越满，回复越慢、越不准确。bee 在独立 comb 中工作，keeper 会检查 commit。

## 调整设置

修改 `hive.yaml` 中的 `guards.queen_watch`：

```yaml
guards:
  queen_watch:
    warm_after: 10
    burnt_after: 40
    burnt_action: notify
```

`mode: log` 只记录事件。`mode: off` 会关闭监控。修改后让 queen 运行 `hive config check`。

## 常见问题

- 中断会丢失工作吗？不会。会话、文件和 cell 都会保留。
- 会监控 bee 吗？不会，只监控 queen。
- 所有 harness 都支持吗？不支持，只适用于 `omp` queen。
- keeper 会发送 queen 写的内容吗？不会，只发送计数和 bee 名称。
