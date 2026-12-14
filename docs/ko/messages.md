---
title: 메시지
description: hive 알림의 의미와 대응 방법입니다.
---

> 이 페이지는 영어 원문을 AI가 번역했습니다. 영어가 원본입니다.

# 메시지

keeper는 queen 탭에 `[hive]`로 시작하는 알림을 보냅니다. 보통 queen이 처리합니다. 데스크톱 알림은 `hive:`로 시작합니다.

`#N`은 cell 번호이며 `BEE`는 bee 이름입니다.

- **`[hive] cell #N done (BEE): ...`**: cell이 완료되고 keeper가 commit을 확인했습니다. queen이 검토하고 통합합니다.
- **`[hive] cell #N blocked (BEE): ...`**: cell이 멈췄으며 메시지에 이유가 있습니다.
- **`[hive] cell #N comb_behind (BEE): ...`**: comb을 main에 맞추지 못했습니다. queen에게 이유를 물어보세요.
- **`[hive] digest: N notices (...)`**: 여러 알림을 묶었습니다. 각 줄을 읽으세요.
- **`[hive] cell #N (BEE) has run ...`**: cell이 평소보다 오래 걸립니다. queen에게 상태를 물어보세요.
- **`[hive] bee BEE stalled on cell #N ...`**: bee 화면이 10분 동안 바뀌지 않았습니다.
- **`[hive] queen watch (warm): ...`**: queen이 오래 직접 작업했습니다. cell을 위임하라는 알림입니다.
- **`[hive] queen watch (burnt): ...`**: keeper가 queen을 중단하고 나머지를 위임하라고 알립니다. [Queen 감시](queen-watch.md)를 참고하세요.
- **`[hive] schedule #N: ...`**: 예약 알림이 실행됐습니다.
- **`[hive] bee BEE asks (cell #N): ...`**: bee가 답을 기다립니다. queen에게 확인하세요.
- **`[hive] bee BEE used 80% of its daily budget ...`**: bee가 일일 한도에 가까워졌습니다.
- **`[hive] cell #N (BEE) held: ...`**: 일일 한도 때문에 cell이 대기 중입니다.
- **`[hive] swarm: ...`**: 할당량이 끝나 cell이 예비 bee로 넘어갔습니다.
- **`[hive] signal: ...`**: bee 또는 queen이 메모를 보냈습니다.

## 데스크톱 알림

- `hive: cell #N blocked`: cell이 멈췄습니다.
- `hive: bee BEE is waiting for an answer`: bee가 답을 기다립니다.
- `hive: decision waiting`: queen이 사용자의 결정을 기다립니다.

[문제 해결](when-things-go-wrong.md)로 이동하세요.
