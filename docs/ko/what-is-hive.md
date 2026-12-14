---
title: hive란?
description: queen, bee, comb, keeper가 함께 일하는 방식입니다.
---

> 이 페이지는 영어 원문을 AI가 번역했습니다. 영어가 원본입니다.

# hive란?

hive는 여러 코딩 에이전트를 한 프로젝트에서 실행하면서, 사용자는 한 에이전트와만 대화하게 합니다. `hive`는 [Herdr](https://herdr.dev) 안에서 에이전트를 제어합니다.

## 작동 방식

프로젝트에서 일반 에이전트 세션을 시작한 뒤 **queen(조율 에이전트)** 으로 승격합니다. queen은 계획하고 위임하고 보고하지만 직접 코드를 작성하지 않습니다.

요청한 작업 하나가 **cell(작업 단위)** 이 됩니다. 작업을 맡는 에이전트는 **bee(작업 에이전트)** 입니다. queen이 cell마다 담당 bee를 정합니다.

각 bee는 자신의 **comb(작업 공간)** 에서 일합니다. comb은 별도 브랜치에 있는 git worktree입니다. 다른 bee의 미완성 변경을 볼 수 없습니다.

**keeper(백그라운드 감시 프로세스)** 는 cell을 전달하고 결과를 확인합니다. 완료되거나 막히면 queen에게 알립니다. 멈춘 bee와 직접 일을 시작하는 queen도 독려합니다.

완료된 cell은 **정확히 하나의 commit** 으로 끝나야 합니다. keeper가 개수를 확인하므로 변경을 각각 검토하고 테스트하거나 되돌릴 수 있습니다.

```mermaid
flowchart TD
  you([사용자]) -->|원하는 언어로 대화| queen[queen]
  keeper[keeper] -.->|알림과 보고| queen
  queen -->|cell| beeA[comb A의 bee]
  queen -->|cell| beeB[comb B의 bee]
  keeper -.->|감시| beeA
  keeper -.->|감시| beeB
  beeA -->|commit 하나| integration([queen이 main에 통합])
  beeB -->|commit 하나| integration
```

## 목표 하나를 끝까지

예를 들어 코드 담당 `dev`와 문서 담당 `writer`가 있다고 합시다.

> **사용자:** 청구서 목록에 CSV 다운로드를 추가하고 사용법도 문서화해 줘.
>
> **queen:** 세 cell로 나누겠습니다. `dev`가 CSV 기능을 만들고 다운로드 버튼을 추가합니다. 마지막으로 `writer`가 안내 문서를 씁니다.

queen은 내부에서 `hive cell add`로 cell을 만듭니다. keeper는 선행 cell이 끝난 뒤 다음 cell을 시작하고, 완료된 commit 하나를 확인해 queen에게 알립니다.

bee가 질문하면 keeper가 queen에게 전달합니다. queen이 답을 모르면 사용자에게 판단을 요청합니다.

queen은 완료된 commit을 검토하고 승인한 작업을 main에 통합합니다. 무엇을 만들지 정하고 결과를 확인하는 것은 사용자입니다. hive는 bee 대신 push하지 않습니다.

## hive가 강제하는 규칙

- 일반 cell은 새 commit이 정확히 하나이고 작업 트리가 깨끗해야 완료됩니다.
- bee 탭에서는 `git push`가 차단됩니다.
- bee가 멈추면 keeper가 두 번 알린 뒤 cell을 막습니다.

comb이 없는 bee는 실제 체크아웃에서 일합니다. 코드를 쓰는 bee마다 comb을 지정하세요.

## 이어서 읽기

- [시작하기](get-started.md)
- [일상 작업](day-to-day.md)
- [용어집](glossary.md)
