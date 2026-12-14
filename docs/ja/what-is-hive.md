---
title: hive とは
description: queen、bee、comb、keeper の連携を説明します。
---

> このページは英語版をもとに AI が翻訳しました。英語版が原文です。

# hive とは

hive は、複数のコーディングエージェントを動かしながら、一人のエージェントとだけ話す仕組みです。`hive` は [Herdr](https://herdr.dev) の中でエージェントを動かします。

## 仕組み

プロジェクトで通常のエージェントセッションを始め、それを **queen（調整役）** にします。queen は計画、委任、報告を行い、自分ではコードを書きません。

あなたが依頼する作業は **cell（作業単位）** になります。作業をするエージェントが **bee（作業エージェント）** です。queen が各 cell を bee に割り当てます。

各 bee は専用の **comb（作業領域）**、つまり独立したブランチの git worktree で作業します。未完成の変更が別の bee に見えることはありません。

**keeper（監視役）** はバックグラウンドで動き、cell を割り当て、結果を確認し、完了や停止を queen に知らせます。止まった bee や、作業を始めてしまった queen にも注意を促します。

完了した cell は **必ず一つの commit** にまとめます。keeper が数を確認し、変更を個別に読み、テストし、戻せるようにします。

```mermaid
flowchart TD
  you([あなた]) -->|自分の言葉で話す| queen[queen]
  keeper[keeper] -.->|通知と報告| queen
  queen -->|cell| beeA[comb A の bee]
  queen -->|cell| beeB[comb B の bee]
  keeper -.->|監視| beeA
  keeper -.->|監視| beeB
  beeA -->|一つの commit| integration([queen が main に統合])
  beeB -->|一つの commit| integration
```

## 最初から完了まで

例として、コード担当の `dev` とドキュメント担当の `writer` がいるとします。

> **あなた:** 請求書一覧に CSV ダウンロードを追加して、使い方も説明して。
>
> **queen:** 三つの cell に分けます。まず `dev` が CSV 出力を追加し、次にダウンロードボタンを作ります。最後に `writer` がガイドを書きます。

queen は内部で `hive cell add` を使い、keeper が依存関係に従って cell を配ります。完了時に keeper が一つの commit を確認し、queen に知らせます。

bee が質問すると、keeper が queen に伝えます。queen が判断できない場合は、あなたに尋ねます。

queen は完成した commit を確認し、受け入れた変更を main に統合します。何を作るか決め、結果を確認するのはあなたです。hive は bee の代わりに push しません。

## hive が強制するルール

- 通常の cell は、作業ツリーがきれいで新しい commit が一つあるときだけ完了します。
- bee のタブでは `git push` がブロックされます。
- bee が停止すると二度通知し、その後 cell をブロックします。

comb のない bee はあなたの作業ツリーを使います。コードを書く bee には comb を用意してください。

## 次に読む

- [始める](get-started.md)
- [日々の使い方](day-to-day.md)
- [用語集](glossary.md)
