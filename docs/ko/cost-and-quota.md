---
title: 비용과 할당량
description: queen에게 요청해 에이전트 사용량을 줄이는 방법입니다.
---

> 이 페이지는 영어 원문을 AI가 번역했습니다. 영어가 원본입니다.

# 비용과 할당량

각 bee는 별도 에이전트 세션이며 제공자의 할당량을 씁니다. queen에게 설정을 바꿔 달라고 요청하세요.

## 저렴한 모델 사용

> “queen, `dev`와 `writer`를 저렴한 모델로 바꿔 줘. reviewer는 그대로 둬.”

작업 중인 bee는 cell이 끝날 때까지 현재 모델을 유지합니다. queen은 idle bee를 새 모델로 다시 시작합니다.

## 작업 라우팅

> “queen, docs cell은 `writer`로, research cell은 `scout`으로 보내 줘.”

queen이 cell 종류별 경로를 설정합니다.

## 일일 한도 설정

> “queen, `dev`를 하루 20 cell 또는 4시간으로 제한해 줘.”

80%에서 알림을 보내고, 100%에 도달하면 새 cell은 현지 자정까지 대기합니다. 토큰 청구액이 아닌 대략적인 제한입니다.

## 확인 예약

> “queen, CI가 끝나면 알려 줘. 계속 확인하지 마.”

keeper는 일정에 따라 확인하고 결과가 바뀔 때만 queen을 깨웁니다. 정해진 시간 알림이나 주간 보고도 요청할 수 있습니다.

## bee 컨텍스트 관리

> “queen, 각 cell 뒤에 bee의 컨텍스트를 자동으로 관리해 줘.”

다음 일이 이어지면 대화를 요약하고, 다른 일이면 새 세션을 시작합니다.

## 예비 bee 준비

> “queen, `dev`에 다른 제공자의 예비 bee를 휴면 상태로 추가해 줘.”

할당량이 끝나면 keeper가 열린 cell을 예비 bee로 넘깁니다. commit 전 변경은 사라지고 마지막 commit부터 다시 진행합니다.

## 주간 보고 요청

> “queen, 이번 주 bee들이 어떻게 일했는지 알려 줘.”

보고서는 완료, 차단, 취소된 cell 수와 소요 시간, commit을 보여 줍니다.

## Edit by hand

queen이 사용하는 설정 명령입니다.

| 설정 | 명령 |
|---|---|
| 모델 | `hive bee set BEE model=MODEL` |
| 경로 | `hive config set routes.docs writer` |
| 일일 한도 | `hive bee set BEE budget.cells_per_day=20` |
| 예약 확인 | `hive every 10m --when 'COMMAND' --tell queen "TEXT"` |
| 컨텍스트 자동 관리 | `hive config set guards.context_default auto` |
| 예비 bee | `hive bee add NAME --harness agy --comb --dormant` |
| 주간 보고 | `hive report --since 7d` |

[용어집](glossary.md)으로 이동하세요.
