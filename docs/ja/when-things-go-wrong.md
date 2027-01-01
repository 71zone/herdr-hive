---
title: 問題が起きたとき
description: よくある問題と確認方法。
---

> このページは英語版をもとに AI が翻訳しました。英語版が原文です。

# 問題が起きたとき

まず queen に「問題を確認して」と伝えてください。queen は `hive doctor` を実行し、安全な修正を確認します。

## bee が長く止まっている

`hive status` で bee が idle なのに cell が実行中なら、queen に bee の状態を確認してもらいます。keeper は二度通知した後 cell をブロックします。30 分を超える cell はすぐに止まります。

## cell がブロックされた

queen に通知の理由を確認してもらい、原因を直してから再開を頼みます。

## comb が遅れている

main に新しい commit があり、comb に未統合の変更がある状態です。queen に変更を整理してもらってください。

## queen が中断された

queen が cell を割り当てずにツールを21回使うと keeper が中断します。作業は失われません。queen に bee へ委任するよう伝えてください。

## bee が別のモデルを使う

`hive.yaml` の設定と実際のモデルが違う場合、queen に確認してもらいます。作業中の bee は中断せず、idle の bee は再起動できます。

## hive を更新する

queen に更新手順を依頼してください。cell が終わるまで待ち、keeper と bee を再起動してから `hive doctor` で確認します。

## keeper が動いていない

keeper が動いていないと、`hive status`、`hive cell add`、`hive cell list` が警告します。cell が `todo` のままで通知がない場合、keeper が止まっている可能性があります。queen に `hive doctor --fix` または `hive up --keeper-only` を実行してもらいます。どちらも keeper だけを起動します。`hive up` は dormant でない bee もすべて起動します。

## コンピューターが遅い

bee のビルドやテストが同時に走ると負荷が上がります。queen に対象コードのテストだけ実行するよう頼み、使わない bee を休ませてもらいます。

[メッセージ](messages.md)へ。
