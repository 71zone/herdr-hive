---
title: Queen 감시
description: queen이 직접 일을 오래 할 때 keeper가 알리는 방법입니다.
---

> 이 페이지는 영어 원문을 AI가 번역했습니다. 영어가 원본입니다.

# Queen 감시

queen은 계획을 세우고 bee에게 일을 맡겨야 합니다. keeper는 queen이 이 원칙을 따르는지 확인합니다.

## 작동 방식

keeper는 cell을 만들지 않고 이어진 도구 호출 수를 셉니다.

- **Warm**: 6회 연속이면 bee에게 일을 맡기라고 한 번 알립니다.
- **Burnt**: 21회 연속이면 Escape로 queen을 중단시키고 나머지를 위임하라고 알립니다.

한 번의 연속 호출 동안 각 단계는 한 번만 알립니다. 알림 간격은 최소 5분입니다.

## 필요한 이유

queen이 직접 일하면 queen의 컨텍스트와 할당량을 씁니다. 컨텍스트가 가득 차면 답변이 느리고 부정확해집니다. bee는 자신의 comb에서 작업하고 keeper가 commit을 확인합니다.

## 기준 변경

`hive.yaml`의 `guards.queen_watch`를 변경합니다.

```yaml
guards:
  queen_watch:
    warm_after: 10
    burnt_after: 40
    burnt_action: notify
```

`mode: log`는 이벤트만 기록합니다. `mode: off`는 감시를 끕니다. 변경 후 queen에게 `hive config check`를 실행하게 하세요.

## 자주 묻는 질문

- 중단되면 작업이 사라지나요? 아닙니다. 세션, 파일, cell은 그대로입니다.
- bee도 감시하나요? 아닙니다. queen만 감시합니다.
- 모든 harness에서 작동하나요? 아닙니다. `omp` queen에서만 작동합니다.
- keeper가 queen의 글을 보내나요? 아닙니다. 횟수와 bee 이름만 보냅니다.
