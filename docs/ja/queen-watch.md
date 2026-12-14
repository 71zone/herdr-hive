---
title: queen の監視
description: queen が自分で作業しすぎたときに keeper が知らせる仕組みです。
---

> このページは英語版をもとに AI が翻訳しました。英語版が原文です。

# queen の監視

queen は計画して bee に仕事を渡します。keeper は queen が作業を抱え込まないよう見守ります。

## 仕組み

keeper は cell を作らずに queen が続けたツール呼び出しを数えます。

- **Warm**: 6 回続くと、bee に仕事を渡すよう一度知らせます。
- **Burnt**: 21 回続くと、keeper が Escape キーで queen を中断し、残りを委任するよう伝えます。

同じ連続作業では各通知は一度だけで、通知間隔は最低 5 分です。

## なぜ必要か

queen 自身の作業は queen のコンテキストとクォータを使います。コンテキストが埋まると、返答が遅く不正確になります。bee は自分の comb で作業し、keeper が commit を確認します。

## 設定を調整する

`hive.yaml` の `guards.queen_watch` を変更します。

```yaml
guards:
  queen_watch:
    warm_after: 10
    burnt_after: 40
    burnt_action: notify
```

`mode: log` はイベントだけを記録し、`mode: off` は監視を停止します。変更後に queen が `hive config check` を実行します。

## よくある質問

- 中断で作業は消えますか？ いいえ。セッション、ファイル、cell は残ります。
- bee も監視しますか？ いいえ。queen だけです。
- すべての harness で動きますか？ いいえ。`omp` の queen だけです。
- keeper は queen の文章を送りますか？ いいえ。回数と bee 名だけです。
