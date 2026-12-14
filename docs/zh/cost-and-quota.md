---
title: 费用与配额
description: 通过和 queen 沟通来减少代理用量。
---

> 本页由 AI 根据英文页面翻译。英文版为原文。

# 费用与配额

每只 bee 都是独立的代理会话，会消耗模型提供方的配额。你可以请 queen 调整设置。

## 使用更便宜的模型

> “queen，请把 `dev` 和 `writer` 换成更便宜的模型，reviewer 保持不变。”

工作中的 bee 会在 cell 完成后才切换模型。queen 会用新模型重启空闲的 bee。

## 路由工作

> “queen，请把 docs cell 分给 `writer`，research cell 分给 `scout`。”

queen 会按 cell 类型设置路由。

## 设置每日上限

> “queen，请限制 `dev` 每天最多做 20 个 cell 或工作 4 小时。”

达到预算的 80% 时会提醒。达到 100% 后，新 cell 会等到当地午夜。这个上限只是估算，不是 token 账单。

## 预约检查

> “queen，CI 完成后告诉我，不要反复检查。”

keeper 会定时检查，只有结果变化时才通知 queen。你也可以安排提醒或周报。

## 管理 bee 的上下文

> “queen，请在每个 cell 完成后自动管理 bee 的上下文。”

如果下一项工作相关，queen 会整理对话；如果工作不同，则开启新会话。

## 设置备用 bee

> “queen，请为 `dev` 添加一个使用其他提供方的休眠备用 bee。”

配额用完时，keeper 会把未完成的 cell 转给备用 bee。尚未提交的改动会丢失，工作会从上次 commit 重新开始。

## 请求周报

> “queen，请告诉我本周 bee 的工作情况。”

周报列出完成、阻止和取消的 cell 数量、常见耗时和 commits。

## Edit by hand

queen 使用以下命令调整设置。

| 设置 | 命令 |
|---|---|
| 模型 | `hive bee set BEE model=MODEL` |
| 路由 | `hive config set routes.docs writer` |
| 每日上限 | `hive bee set BEE budget.cells_per_day=20` |
| 定时检查 | `hive every 10m --when 'COMMAND' --tell queen "TEXT"` |
| 自动管理上下文 | `hive config set guards.context_default auto` |
| 添加备用 bee | `hive bee add NAME --harness agy --comb --dormant` |
| 周报 | `hive report --since 7d` |

继续阅读：[术语表](glossary.md)。
