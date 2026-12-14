---
title: メッセージ
description: hive から届くメッセージの意味と対応。
---

> このページは英語版をもとに AI が翻訳しました。英語版が原文です。

# メッセージ

keeper は queen のタブに `[hive]` で始まるメッセージを送ります。通常は queen が対応します。デスクトップ通知は `hive:` で始まります。

`#N` は cell 番号、`BEE` は bee の名前です。

- **`[hive] cell #N done (BEE): ...`**: cell が完了し、keeper が commit を確認しました。queen がレビューして main に統合します。
- **`[hive] cell #N blocked (BEE): ...`**: cell が停止しました。末尾に理由があります。
- **`[hive] cell #N comb_behind (BEE): ...`**: comb を main に進められませんでした。queen に状況を尋ねてください。
- **`[hive] digest: N notices (...)`**: 複数の通知をまとめました。各行を確認します。
- **`[hive] cell #N (BEE) has run ...`**: cell が通常より遅れています。queen に状況を尋ねてください。
- **`[hive] bee BEE stalled on cell #N ...`**: bee の画面が 10 分変わっていません。
- **`[hive] queen watch (warm): ...`**: queen が続けて作業しすぎています。cell を bee に渡すよう知らせています。
- **`[hive] queen watch (burnt): ...`**: keeper が queen を中断し、作業を bee に渡すよう伝えました。[Queen watch](queen-watch.md)を参照してください。
- **`[hive] schedule #N: ...`**: スケジュールの通知です。
- **`[hive] bee BEE asks (cell #N): ...`**: bee が回答を待っています。queen に知らせてください。
- **`[hive] bee BEE used 80% of its daily budget ...`**: bee が一日の上限に近づいています。
- **`[hive] cell #N (BEE) held: ...`**: 一日の上限で cell が保留されています。
- **`[hive] swarm: ...`**: クォータ切れで予備の bee に cell が移りました。
- **`[hive] signal: ...`**: bee または queen からのメモです。

## デスクトップ通知

- `hive: cell #N blocked`: cell が停止しました。
- `hive: bee BEE is waiting for an answer`: bee が回答を待っています。
- `hive: decision waiting`: queen があなたの判断を待っています。

[問題の解決](when-things-go-wrong.md)へ。
