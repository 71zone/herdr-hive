---
title: 认识 hive
description: 了解 queen、bee、comb 和 keeper 如何协作。
---

> 本页由 AI 根据英文页面翻译。英文版为原文。

# 认识 hive

hive 可以让多个编码代理共同处理一个项目，而你只需和其中一个代理交流。`hive` 会在 [Herdr](https://herdr.dev) 中控制代理。

## 工作方式

先在项目中启动普通代理会话，再将它提升为 **queen（协调代理）**。queen 负责规划、分配和汇报，不亲自编写代码。

你交代的一项工作会成为一个 **cell（工作单元）**。执行工作的代理称为 **bee（工作代理）**。queen 为每个 cell 指定一只 bee。

每只 bee 都在自己的 **comb（工作区）** 中工作。comb 是独立分支上的 git worktree，因此 bee 看不到其他 bee 尚未完成的改动。

**keeper（后台监控进程）** 会分派 cell、检查结果，并在工作完成或卡住时通知 queen。它也会提醒停滞的 bee，避免 queen 亲自接手工作。

每个完成的 cell 必须恰好产生 **一个 commit**。keeper 会检查数量。这样每项改动都能单独审查、测试或撤销。

```mermaid
flowchart TD
  you([你]) -->|用自己的语言交流| queen[queen]
  keeper[keeper] -.->|提醒和报告| queen
  queen -->|cell| beeA[comb A 中的 bee]
  queen -->|cell| beeB[comb B 中的 bee]
  keeper -.->|监控| beeA
  keeper -.->|监控| beeB
  beeA -->|一个 commit| integration([queen 整合到 main])
  beeB -->|一个 commit| integration
```

## 从目标到交付

假设有两只 bee：`dev` 编写代码，`writer` 编写文档。

> **你：** 请在账单列表中添加 CSV 下载，并写明使用方法。
>
> **queen：** 我会拆成三个 cell：`dev` 先添加 CSV 功能，再添加下载按钮。最后由 `writer` 更新指南。

queen 会在后台使用 `hive cell add` 创建 cell。keeper 会按依赖顺序启动工作，检查 bee 完成时是否只有一个 commit，并通知 queen。

bee 遇到问题时，keeper 会告知 queen。queen 可以自行回答，也可以向你询问。

queen 会审查完成的 commit，并将获准的工作整合到 main。你决定要做什么，也可以检查结果。hive 不会替 bee 推送代码。

## hive 强制执行的规则

- 普通 cell 只有在产生一个新 commit 且工作树干净时才算完成。
- bee 的终端会阻止 `git push`。
- bee 停滞时，keeper 会提醒两次，然后阻止该 cell。

没有 comb 的 bee 会在你的实际工作区中操作。请为每只编写代码的 bee 配置 comb。

## 接下来阅读

- [开始使用](get-started.md)
- [日常工作](day-to-day.md)
- [术语表](glossary.md)
