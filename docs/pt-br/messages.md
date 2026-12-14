---
title: Mensagens
description: O significado das mensagens do hive e o que fazer.
---

> Esta página foi traduzida por IA a partir da página em inglês. O inglês é a fonte original.

# Mensagens

A keeper envia mensagens para a aba da queen. Cada uma começa com `[hive]`. Em geral, a queen cuida delas. Notificações da área de trabalho começam com `hive:`.

`#N` indica o número da cell; `BEE` indica o nome da bee.

- **`[hive] cell #N done (BEE): ...`**: a cell terminou e a keeper conferiu o commit. A queen revisa e integra o trabalho.
- **`[hive] cell #N blocked (BEE): ...`**: a cell parou. A mensagem explica o motivo.
- **`[hive] cell #N comb_behind (BEE): ...`**: não foi possível atualizar o comb para main. Pergunte à queen o motivo.
- **`[hive] digest: N notices (...)`**: várias mensagens foram agrupadas. Leia cada linha.
- **`[hive] cell #N (BEE) has run ...`**: a cell está demorando mais que o normal. Pergunte à queen como está o andamento.
- **`[hive] bee BEE stalled on cell #N ...`**: a tela da bee não mudou por dez minutos.
- **`[hive] queen watch (warm): ...`**: a queen trabalhou por muito tempo. O aviso pede que ela delegue a cell.
- **`[hive] queen watch (burnt): ...`**: a keeper interrompe a queen e pede que delegue o restante. Consulte [Monitoramento da queen](queen-watch.md).
- **`[hive] schedule #N: ...`**: um agendamento enviou uma mensagem.
- **`[hive] bee BEE asks (cell #N): ...`**: uma bee espera uma resposta. Peça à queen para verificar.
- **`[hive] bee BEE used 80% of its daily budget ...`**: a bee está perto do limite diário.
- **`[hive] cell #N (BEE) held: ...`**: a cell espera por causa do limite diário.
- **`[hive] swarm: ...`**: as cells foram para a bee reserva por falta de cota.
- **`[hive] signal: ...`**: uma bee ou a queen enviou uma nota.

## Notificações da área de trabalho

- `hive: cell #N blocked`: a cell parou.
- `hive: bee BEE is waiting for an answer`: uma bee espera uma resposta.
- `hive: decision waiting`: a queen espera sua decisão.

Próxima página: [Quando algo dá errado](when-things-go-wrong.md).
