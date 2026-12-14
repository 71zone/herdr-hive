---
title: 日常工作
description: 和 queen 一起工作的普通一天。
---

> 本页由 AI 根据英文页面翻译。英文版为原文。

# 日常工作

每天，你只需用自己的语言和 queen 对话。queen 把 cell 交给 bee。你决定要做什么，queen 负责协调。

## 分配工作

> **你：** 发布前，请拒绝注册表单中的空姓名，补上上周的更新，并检查新的支付代码。
>
> **queen：** 我会拆成三个 cell：`dev` 修复表单，`writer` 更新变更记录，`reviewer` 编写审查报告。

bee 看不到你和 queen 的对话。queen 会把必要信息写入 cell 说明。有不清楚的地方，她会先问你。

## bee 需要帮助时

bee 遇到问题而停下时，keeper 会通知 queen。queen 可以回答，也可以列出选项和建议，让你决定。

bee 也能主动给 queen 发消息，例如说明测试在修改前就已失败。

## 查看进度

你可以切换到 Herdr 中 bee 的标签页查看工作，也可以直接问 queen。需要时，你还能在 bee 的标签页中和它交流，或请 queen 与 bee 一起讨论。

## 工作完成后

keeper 会检查是否恰好有一个 commit、工作树是否干净，以及 bee 是否没有推送代码。queen 审查完成的 commit，并将获准的工作整合到 main。你可以检查结果并决定下一个目标。

cell 卡住时，keeper 会提醒 bee 两次，然后阻止该 cell。queen 会说明原因并提出处理方案。

## 暂停后继续

重启后，在项目中打开 `omp` 会话并说：“让这个会话成为 queen。”她会接管现有配置。

## Edit by hand

这些命令通常由 queen 执行。

| 命令 | 含义 |
|---|---|
| `hive status` | 显示 bee 和近期 cell。 |
| `hive read BEE --plain` | 显示某只 bee 的近期对话。 |
| `hive tell BEE "TEXT"` | 向 bee 发送消息。 |
| `hive answer ID CHOICE` | 回答等待中的决定。 |
| `hive forage on` / `off` | 开启或关闭自动决策。 |
| `hive harvest` | 总结你离开期间发生的事情。 |
| `hive doctor` | 列出问题和修复方法。 |

继续阅读：[消息说明](messages.md)和[故障处理](when-things-go-wrong.md)。
