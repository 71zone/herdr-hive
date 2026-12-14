---
title: hive
description: hive の使い方と技術資料。
layout: home
hero:
  name: hive
  text: 一人のエージェントと話し、チームで進める。
  tagline: queen（調整役のエージェント）と話します。queen は目標を cell（作業単位）に分け、各 bee（作業エージェント）に別々の comb（作業領域）で担当させます。各 cell は一つの commit で完了します。
  actions:
    - theme: brand
      text: 始める
      link: /ja/get-started
    - theme: alt
      text: hive とは
      link: /ja/what-is-hive
features:
  - title: 話す相手は一人
    details: 自分の言葉で目標を伝え、質問に答えます。queen が作業を計画して bee を選び、進み具合を知らせます。
  - title: cell ごとに一つの commit
    details: bee が一つの commit を作り、作業ツリーをきれいにしたら cell は完了です。queen が確認し、受け入れた作業を統合します。
  - title: bee は別々に作業
    details: 各 bee は専用の comb で作業します。別々の git worktree とブランチを使うため、互いのファイルに影響しません。
  - title: keeper が見守る
    details: keeper（バックグラウンドの監視役）は、止まった bee に声をかけ、進まない cell を止め、クォータ切れ時は予備の bee に作業を移します。
---

> このページは英語版をもとに AI が翻訳しました。英語版が原文です。

## hive の考え方

一つの queen セッションに話しかけます。queen は依頼を cell に分け、bee に割り当てます。各 bee は別々の comb で作業します。

keeper は進捗を確認し、完了した cell ごとに一つの commit があることを確かめます。queen は作業を確認して統合します。

## 次に読むページ

1. [hive とは](what-is-hive.md): queen、bee、keeper の連携。
2. [始める](get-started.md): 準備と最初の queen。
3. [日々の使い方](day-to-day.md): 普段の進め方。
4. [費用とクォータ](cost-and-quota.md): queen に相談して使用量を抑える方法。

[メッセージ](messages.md)と[問題の解決](when-things-go-wrong.md)も確認できます。[用語集](glossary.md)は言葉を調べるページです。

[技術資料](../tech/index.md)は英語のみです。
