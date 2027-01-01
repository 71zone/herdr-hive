---
title: 문제 해결
description: 흔한 문제와 해결 방법입니다.
---

> 이 페이지는 영어 원문을 AI가 번역했습니다. 영어가 원본입니다.

# 문제 해결

먼저 queen에게 확인을 요청하세요. queen이 `hive doctor`를 실행하고 안전한 수정을 적용할 수 있습니다.

## bee가 너무 오래 멈춤

`hive status`에서 bee는 idle인데 cell은 running이면 queen에게 상태를 확인해 달라고 하세요. keeper가 두 번 독려한 뒤 cell을 막습니다. 30분이 지나면 바로 막습니다.

## cell이 차단됨

queen에게 이유를 물어보고 원인을 해결한 뒤 cell 재개를 요청하세요.

## comb이 뒤처짐

main에 새 commit이 있지만 comb에는 없는 상태입니다. queen에게 변경 사항을 확인하고 comb을 동기화해 달라고 하세요.

## queen이 중단됨

cell 없이 도구를 21회 연속 호출하면 keeper가 queen을 중단합니다. 작업은 사라지지 않습니다. queen에게 bee에 일을 맡기라고 하세요.

## bee가 다른 모델을 사용함

queen에게 `hive.yaml` 모델과 실제 세션 모델을 확인해 달라고 하세요. 작업 중인 bee는 중단하지 않습니다. idle bee는 재시작할 수 있습니다.

## hive 업데이트

queen에게 업데이트를 맡기세요. 실행 중인 cell이 끝나면 keeper와 bee를 다시 시작하고 `hive doctor`로 확인합니다.

## keeper가 실행되지 않음

keeper가 실행되지 않으면 `hive status`, `hive cell add`, `hive cell list`가 경고합니다. cell이 `todo`에 머물고 알림이 없다면 queen에게 `hive doctor --fix` 또는 `hive up --keeper-only`를 실행하게 하세요. 둘 다 keeper만 시작합니다. `hive up`은 dormant가 아닌 모든 bee도 시작합니다.

## 컴퓨터가 느림

여러 bee가 빌드와 테스트를 동시에 실행하면 부하가 커집니다. queen에게 변경 코드의 테스트만 실행하고 덜 쓰는 bee를 쉬게 해 달라고 하세요.

[메시지](messages.md)로 이동하세요.
