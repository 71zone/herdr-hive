---
title: hive
description: hive 使用指南与技术文档。
layout: home
hero:
  name: hive
  text: 和一个代理对话，让团队完成工作。
  tagline: 你和 queen（协调代理）对话。她把目标拆成 cell（工作单元），再交给各自使用独立 comb（工作区）的 bee（工作代理）。每个 cell 最终只对应一个 commit。
  actions:
    - theme: brand
      text: 开始使用
      link: /zh/get-started
    - theme: alt
      text: 认识 hive
      link: /zh/what-is-hive
features:
  - title: 只需和一位 queen 对话
    details: 用自己的话说明目标并回答问题。queen 负责规划 cell、挑选 bee 并汇报进度。
  - title: 每个 cell 只有一个 commit
    details: bee 提交一个 commit 且工作树干净后，cell 才算完成。queen 会审查并整合获准的工作。
  - title: bee 各自独立工作
    details: 每个 bee 都在自己的 comb 中工作，也就是独立分支上的 git worktree，因此不会互相改动文件。
  - title: keeper 负责看护
    details: keeper（后台监控进程）会提醒停滞的 bee，阻止没有进展的 cell，并在配额耗尽时把工作交给备用 bee。
---

> 本页由 AI 根据英文页面翻译。英文版为原文。

## hive 的想法

你只需和一个 queen 会话交流。queen 把目标拆成 cell，再交给 bee。每个 bee 都在独立的 comb 中工作。

keeper 会跟踪进度，并确认每个已完成的 cell 恰好产生一个 commit。queen 审查并整合这些工作。

## 接下来阅读

1. [认识 hive](what-is-hive.md)：了解 queen、bee 和 keeper 如何协作。
2. [开始使用](get-started.md)：准备事项和第一次使用 queen。
3. [日常工作](day-to-day.md)：了解日常工作流程。
4. [费用与配额](cost-and-quota.md)：通过和 queen 沟通来减少用量。

遇到问题时，请看[消息说明](messages.md)和[故障处理](when-things-go-wrong.md)。需要查词时，请看[术语表](glossary.md)。

[技术文档](../tech/index.md)仅提供英文版。
