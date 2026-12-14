---
title: 시작하기
description: 준비물과 hive 설치, 첫 queen 세션을 안내합니다.
---

> 이 페이지는 영어 원문을 AI가 번역했습니다. 영어가 원본입니다.

# 시작하기

## 필요한 것

- arm64 또는 amd64의 macOS나 Linux.
- [Herdr](https://herdr.dev): 에이전트를 실행하는 터미널 앱입니다. hive는 에이전트를 시작하고 제어할 때 Herdr를 씁니다.
- `git`과 commit이 하나 이상 있는 git 프로젝트.
- 에이전트 harness. hive는 `omp`를 가장 잘 지원합니다. `agy`도 쓸 수 있지만 일부 기능이 제한됩니다.
- 모델 제공자의 사용 할당량. 각 bee는 별도 에이전트 세션입니다.

## hive 설치

README의 설치 방법을 사용하세요. 설치 프로그램으로 hive와 `omp`용 스킬을 설치할 수 있습니다.

## 세션을 queen으로 승격

Herdr에서 프로젝트를 열고 에이전트 세션을 시작한 뒤 이렇게 말하세요.

> “이 세션을 queen으로 만들어 줘.”

스킬이 `hive adopt`를 실행해 프로젝트를 설정합니다. queen에게 첫 목표를 말하고 대화로 진행 상황을 확인하세요.

> **사용자:** 청구서 날짜를 2026-12-14 형식으로 표시하고 테스트를 추가해 줘.
>
> **queen:** `dev`에게 cell 하나를 맡길게요. 끝나면 알려 드리겠습니다.

bee 작업을 볼 수도 있지만 계속 지켜볼 필요는 없습니다. queen이 완료된 작업을 검토하고 main에 통합합니다. 만들 항목을 정하고 결과를 확인하는 것은 사용자입니다.

## Edit by hand

보통 queen이 설정을 관리합니다. `hive.yaml`의 최소 예시는 다음과 같습니다.

```yaml
project: sample
bees:
  dev:
    harness: omp
    comb: true
```

[일상 작업](day-to-day.md)으로 이동하세요.
