---
title: hive
description: Run a small team of coding agents from one chat.
layout: home
hero:
  name: hive
  text: Talk to one agent. A team does the work.
  tagline: You chat with a queen. She splits your goal into small cells and hands them to worker agents, each in its own copy of your project. Every cell comes back as one commit you can check.
  actions:
    - theme: brand
      text: Get started
      link: /get-started
    - theme: alt
      text: What is hive
      link: /what-is-hive
features:
  - title: One queen to talk to
    details: You give goals and answer questions in one chat, in your own words. The queen plans the cells, picks the bees and reports back. You never juggle five agent windows.
  - title: Every cell ends in exactly one commit
    details: A cell is done only when its bee leaves exactly one new commit and a clean tree. If the bee stops early or makes three commits, hive sends it back. You review small, whole changes.
  - title: Bees stay in their own lane
    details: Each coding bee works in its own comb, a git worktree on its own branch, so it never steps on another bee's files. git push is blocked in every bee's tab. Nothing reaches your remote until you decide.
  - title: The keeper keeps watch
    details: A background process nudges a bee that stalls, blocks a cell that goes nowhere, and moves work to a backup bee when a model runs out of quota. The queen gets a short note; she does not have to babysit.
---

## The idea in one minute

A coding agent does its best work on a small, clear job. Give it a vague goal and a whole repo, and it wanders. Give it ten jobs at once, and it forgets half of them.

Hive turns that into a habit. You talk to one agent session, the queen. She does not write code. She cuts your goal into cells, small pieces of work that each end in one commit, and hands them to bees, the worker agents that run in their own [Herdr](https://herdr.dev) tabs. A background process called the keeper starts each cell, checks the commit, and tells the queen how it went.

So your day looks like a chat:

> **You:** The invoice page shows dates as 12/14/26. Make it 2026-12-14 everywhere, and add a test.
>
> **Queen:** Two cells: #14 to `dev` (change the date format and add the test), #15 to `writer` (update the screenshots in the user guide, after #14). I'll tell you when both are in.

A few minutes later she tells you that both cells are done, with the two commits to look at.

## Where to read next

1. [What is hive](what-is-hive.md): how the queen, the bees and the keeper work together.
2. [Get started](get-started.md): what you need, and your first hour with a queen.
3. [Day to day](day-to-day.md): what a normal working day looks like.
4. [Cost and quota](cost-and-quota.md): how to spend less, by asking the queen.

When something looks odd, [Messages](messages.md) explains each note from hive, and [When things go wrong](when-things-go-wrong.md) lists the common fixes. The [glossary](glossary.md) is there when you forget a word.

The [technical reference](tech/index.md) explains how hive works inside. You only need it if you change or extend hive.
