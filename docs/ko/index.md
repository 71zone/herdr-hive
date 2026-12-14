---
title: hive
description: hive 사용자 안내와 기술 문서입니다.
layout: home
hero:
  name: hive
  text: 에이전트 하나와 대화하고, 팀이 함께 일합니다.
  tagline: queen(작업 조율 에이전트)과 대화합니다. queen은 목표를 cell(작업 단위)로 나누고, 각 bee(작업 에이전트)에게 별도의 comb(작업 공간)를 줍니다. 각 cell은 정확히 하나의 commit으로 끝납니다.
  actions:
    - theme: brand
      text: 시작하기
      link: /ko/get-started
    - theme: alt
      text: hive란?
      link: /ko/what-is-hive
features:
  - title: queen 한 명과 대화
    details: 원하는 일을 말하고 질문에 답하면 됩니다. queen이 cell을 계획하고 bee를 선택해 진행 상황을 알려 줍니다.
  - title: cell마다 commit 하나
    details: bee가 commit 하나를 남기고 작업 트리를 깨끗하게 해야 cell이 완료됩니다. queen이 검토한 뒤 승인한 작업을 통합합니다.
  - title: bee는 각자 작업
    details: 각 bee는 전용 comb에서 일합니다. 별도의 git worktree와 브랜치를 쓰므로 서로의 파일을 건드리지 않습니다.
  - title: keeper가 지켜봅니다
    details: keeper(백그라운드 감시 프로세스)는 멈춘 bee를 독려하고, 진척 없는 cell을 막고, 할당량이 끝나면 예비 bee에게 일을 넘깁니다.
---

> 이 페이지는 영어 원문을 AI가 번역했습니다. 영어가 원본입니다.

## hive의 개념

하나의 queen 세션과 대화합니다. queen은 요청을 cell로 나누고 bee들에게 맡깁니다. 각 bee는 서로 다른 comb에서 작업합니다.

keeper는 진행 상황을 확인하고 완료된 각 cell에 commit이 하나만 있는지 검사합니다. queen이 작업을 검토하고 통합합니다.

## 이어서 읽기

1. [hive란?](what-is-hive.md): queen, bee, keeper가 협력하는 방식입니다.
2. [시작하기](get-started.md): 준비물과 첫 queen을 안내합니다.
3. [일상 작업](day-to-day.md): 평소 작업 흐름을 설명합니다.
4. [비용과 할당량](cost-and-quota.md): queen과 함께 사용량을 줄이는 방법입니다.

[메시지](messages.md)와 [문제 해결](when-things-go-wrong.md)도 읽어 보세요. [용어집](glossary.md)에서 용어를 찾을 수 있습니다.

[기술 문서](../tech/index.md)는 영어로 제공됩니다.
