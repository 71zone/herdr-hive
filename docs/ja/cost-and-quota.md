---
title: 費用とクォータ
description: queen に相談して利用量を抑える方法。
---

> このページは英語版をもとに AI が翻訳しました。英語版が原文です。

# 費用とクォータ

各 bee は独立したエージェントセッションで、プロバイダーのクォータを使います。queen に設定変更を頼めます。

## 安いモデルを使う

> 「queen、`dev` と `writer` を安いモデルにして。reviewer はそのままにして。」

作業中の bee は cell が終わるまでモデルを変えません。queen は idle の bee を再起動します。

## 作業を振り分ける

> 「queen、docs の cell は `writer` に、research は `scout` に割り当てて。」

queen は種類別の route を設定します。

## bee の一日分の上限を決める

> 「queen、`dev` は一日20 cell、または4時間までにして。」

上限の80%で通知し、100%で新しい cell を翌日の午前0時（ローカル時刻）まで保留します。これはトークン請求額ではなく概算の制限です。

## 確認を予約する

> 「queen、CI が終わったら知らせて。何度も確認しないで。」

keeper はタイマーで確認し、結果が変わったときだけ queen に伝えます。固定時刻のリマインダーや週次報告も頼めます。

## bee の会話を整理する

> 「queen、各 cell の後に bee のコンテキストを自動で整理して。」

queen は次の cell が関連する場合は会話を要約し、別の仕事なら新しいセッションにします。

## 予備の bee を用意する

> 「queen、`dev` に別プロバイダーの休止中の予備を用意して。」

メインの bee がクォータ切れになると keeper が未完了の cell を予備に渡します。commit 前の変更は失われ、cell は最後の commit から再開します。

## 週次報告を頼む

> 「queen、今週の bee の結果を教えて。」

報告には完了、停止、キャンセル数、所要時間、commit が含まれます。

## Edit by hand

queen が使う設定コマンドです。

| 設定 | コマンド |
|---|---|
| モデル | `hive bee set BEE model=MODEL` |
| route | `hive config set routes.docs writer` |
| 日次上限 | `hive bee set BEE budget.cells_per_day=20` |
| 定期確認 | `hive every 10m --when 'COMMAND' --tell queen "TEXT"` |
| コンテキスト自動管理 | `hive config set guards.context_default auto` |
| 予備 bee | `hive bee add NAME --harness agy --comb --dormant` |
| 週次報告 | `hive report --since 7d` |

[用語集](glossary.md)へ。
