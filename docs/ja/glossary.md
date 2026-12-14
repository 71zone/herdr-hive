---
title: 用語集
description: hive で使う用語を調べるページです。
---

> このページは英語版をもとに AI が翻訳しました。英語版が原文です。

# 用語集

用語をアルファベット順にまとめています。[hive とは](what-is-hive.md)で全体の仕組みを説明します。

- **Bee**: queen から cell を受け取る作業エージェント。
- **Cell**: 一つの commit で完了する作業単位。
- **Comb**: bee 専用の git worktree とブランチ。
- **Digest**: keeper が複数の通知をまとめたメッセージ。
- **Dormant**: hive 起動時に開始せず、必要なときだけ動く bee。
- **Forage**: queen が取り消しやすい判断を自動で行い、記録する機能。
- **Harness**: セッションを動かすエージェントプログラム。`omp` または `agy`。
- **Harvest**: 不在中の出来事や完了した cell のまとめ。
- **Herdr**: エージェントを個別のタブで動かすターミナルアプリ。
- **Hive**: 一つのプロジェクトにおける queen、bee、cell と設定全体。
- **hive.yaml**: queen、bee、設定を記録するファイル。
- **Keeper**: cell を配り、commit を確認し、進捗を queen に知らせるバックグラウンドプロセス。
- **Queen**: あなたが話すエージェントセッション。作業を計画して bee に渡します。
- **Queen watch**: queen が長く作業すると keeper が知らせる仕組み。[説明](queen-watch.md)。
- **Reserve**: クォータ切れの bee の cell を引き継ぐ予備 bee。
- **Schedule**: keeper が時刻にメッセージを送る、または cell を追加する仕組み。
- **Swarm**: クォータ切れ時に cell を予備 bee へ移すこと。

[トップページ](index.md)へ戻る。
