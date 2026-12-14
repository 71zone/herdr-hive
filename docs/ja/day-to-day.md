---
title: 日々の使い方
description: queen と過ごす普段の一日。
---

> このページは英語版をもとに AI が翻訳しました。英語版が原文です。

# 日々の使い方

毎日、queen に自分の言葉で話します。queen が依頼を cell に分けて bee に渡します。queen が主な窓口なので、あなたは作るものを考えることに集中できます。

## 作業を頼む

> **あなた:** リリース前に、登録フォームの空欄名を拒否し、先週の修正を変更履歴に追加して、新しい決済コードを確認して。
>
> **queen:** 三つの cell にします。`dev` はフォームを修正し、`writer` は変更履歴を更新し、`reviewer` は報告書を書きます。

bee はあなたと queen の会話を見ません。queen は cell に必要な情報を記します。不明点があれば先に確認します。

## bee が質問するとき

bee が質問で止まると、keeper が queen に知らせます。queen が答えられれば返答し、判断が必要なら選択肢と推奨をあなたに示します。

bee から queen に直接メモが届く場合もあります。たとえば、テストが変更前から失敗していたと伝えます。

## 進捗を見る

Herdr の bee タブを開けば、ファイルの確認やテスト、commit を見られます。queen に状況を尋ねることもできます。必要なら bee のタブで直接話しかけたり、queen に bee との相談を頼んだりできます。

## 作業が戻ったら

keeper は完了した cell に commit が一つだけあり、未コミット変更がなく、push されていないことを確認します。queen が完了を報告し、commit を確認して受け入れた変更を main に統合します。あなたは結果を確認し、次に作るものを決めます。

cell が止まると、keeper は bee に二度通知してから cell をブロックします。queen が理由と次の案を伝えます。

## また始める

Herdr とコンピューターが動いている間、queen、bee、keeper は動作します。再起動後はプロジェクトで `omp` セッションを開き、「このセッションを queen にして」と伝えてください。

## Edit by hand

queen が通常実行するコマンドです。

| コマンド | 意味 |
|---|---|
| `hive status` | bee と最近の cell を表示します。 |
| `hive read BEE --plain` | bee の最近の会話を表示します。 |
| `hive tell BEE "TEXT"` | bee にメッセージを送ります。 |
| `hive answer ID CHOICE` | 待機中の判断に答えます。 |
| `hive forage on` / `off` | 自動判断を切り替えます。 |
| `hive harvest` | 不在中の出来事をまとめます。 |
| `hive doctor` | 問題と修正方法を表示します。 |

[メッセージ](messages.md)と[問題の解決](when-things-go-wrong.md)へ。
