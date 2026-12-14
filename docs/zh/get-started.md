---
title: 开始使用
description: 准备事项、hive 安装和第一个 queen 会话。
---

> 本页由 AI 根据英文页面翻译。英文版为原文。

# 开始使用

## 需要准备什么

- arm64 或 amd64 的 macOS 或 Linux。
- [Herdr](https://herdr.dev)，用于运行代理的终端应用。hive 需要用它启动并控制代理。
- `git`，以及至少有一个 commit 的 git 项目。
- 代理 harness。hive 最适合搭配 `omp`。也支持 `agy`，但功能较少。
- 模型提供方的配额。每只 bee 都会使用独立的代理会话。

## 安装 hive

按照 README 中的安装方法操作。安装程序可以安装 hive，并为 `omp` 安装技能。

## 将会话设为 queen

在 Herdr 中打开项目并启动代理会话，然后对它说：

> “让这个会话成为 queen。”

技能会运行 `hive adopt` 并设置项目。告诉 queen 你的第一个目标，再通过和 queen 对话了解进度。

> **你：** 请把账单日期改成 2026-12-14 格式，并添加测试。
>
> **queen：** 我会把一个 cell 交给 `dev`。完成后告诉你。

你可以查看 bee 的工作，但不必一直盯着。queen 会审查完成的工作并整合到 main。你决定要做什么，也可以检查结果。

## Edit by hand

通常由 queen 管理配置。下面是最小的 `hive.yaml` 示例：

```yaml
project: sample
bees:
  dev:
    harness: omp
    comb: true
```

继续阅读：[日常工作](day-to-day.md)。
