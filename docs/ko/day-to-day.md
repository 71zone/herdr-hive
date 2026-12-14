---
title: 일상 작업
description: queen과 함께 보내는 평범한 하루입니다.
---

> 이 페이지는 영어 원문을 AI가 번역했습니다. 영어가 원본입니다.

# 일상 작업

매일 자신의 언어로 queen과 대화하면 됩니다. queen이 cell을 bee에게 맡깁니다. 사용자는 만들 일을 생각하고 queen은 진행을 조율합니다.

## 작업 전달

> **사용자:** 출시 전에 가입 양식의 빈 이름을 거부하고, 지난주 변경 사항을 기록하고, 새 결제 코드를 검토해 줘.
>
> **queen:** 세 cell로 나누겠습니다. `dev`는 양식을 고치고, `writer`는 변경 기록을 보완하며, `reviewer`는 보고서를 작성합니다.

bee는 queen과 나눈 대화를 볼 수 없습니다. queen은 필요한 내용을 cell 설명에 담습니다. 목표가 불분명하면 먼저 질문합니다.

## bee가 도움이 필요할 때

bee가 질문하며 멈추면 keeper가 queen에게 알립니다. queen이 답하거나, 선택지와 추천을 알려 주며 사용자에게 판단을 요청합니다.

bee가 queen에게 직접 메모를 보낼 수도 있습니다. 예를 들어 변경 전부터 테스트가 실패했다고 알립니다.

## 진행 상황 확인

원하면 Herdr에서 bee 탭을 열어 작업을 봅니다. queen에게 상태를 물어도 됩니다. bee 탭에서 직접 대화하거나 queen에게 bee와 함께 검토하라고 할 수도 있습니다.

## 작업이 돌아오면

keeper는 commit 하나, 깨끗한 작업 트리, push가 없음을 확인합니다. queen은 완료된 작업을 검토하고 승인한 변경을 main에 통합합니다. 사용자는 결과를 확인하고 다음 목표를 정합니다.

cell이 막히면 keeper가 bee를 두 번 독려한 뒤 중단합니다. queen이 이유와 다음 선택지를 알려 줍니다.

## 다시 시작하기

컴퓨터를 다시 시작한 뒤 프로젝트에서 `omp` 세션을 열고 “이 세션을 queen으로 만들어 줘”라고 말하세요. queen은 기존 설정을 이어받습니다.

## Edit by hand

보통 queen이 실행하는 명령입니다.

| 명령 | 의미 |
|---|---|
| `hive status` | bee와 최근 cell을 표시합니다. |
| `hive read BEE --plain` | bee의 최근 대화를 표시합니다. |
| `hive tell BEE "TEXT"` | bee에게 메시지를 보냅니다. |
| `hive answer ID CHOICE` | 대기 중인 결정을 답합니다. |
| `hive forage on` / `off` | 자동 판단을 켜거나 끕니다. |
| `hive harvest` | 자리를 비운 동안의 일을 요약합니다. |
| `hive doctor` | 문제와 수정 방법을 표시합니다. |

[메시지](messages.md)와 [문제 해결](when-things-go-wrong.md)을 읽어 보세요.
