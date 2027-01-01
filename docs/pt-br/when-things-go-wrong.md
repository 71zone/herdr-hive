---
title: Quando algo dá errado
description: Problemas comuns, seus significados e como agir.
---

> Esta página foi traduzida por IA a partir da página em inglês. O inglês é a fonte original.

# Quando algo dá errado

Peça à queen que verifique o problema primeiro. Ela executa `hive doctor` e aplica correções seguras.

## Uma bee fica parada por muito tempo

Se `hive status` mostra a bee como idle, mas a cell continua running, peça à queen para verificar. A keeper lembra a bee duas vezes e depois bloqueia a cell. Após 30 minutos, ela bloqueia imediatamente.

## Uma cell foi bloqueada

Peça à queen que explique o motivo. Resolva a causa e peça para retomar a cell.

## Um comb está desatualizado

main tem commits novos que não estão no comb. Peça à queen que revise as mudanças e sincronize o comb.

## A queen foi interrompida

Após 21 chamadas de ferramenta sem criar uma cell, a keeper interrompe a queen. O trabalho não se perde. Peça que ela delegue o restante.

## Uma bee usa o modelo errado

Peça à queen para comparar o modelo em `hive.yaml` com o modelo da sessão. Uma bee ocupada não é interrompida; uma bee idle pode ser reiniciada.

## Atualizar hive

Peça à queen que cuide da atualização. Espere as cells terminarem, reinicie a keeper e as bees, e então verifique com `hive doctor`.

## A keeper não está em execução

`hive status`, `hive cell add` e `hive cell list` avisam quando a keeper não está em execução. Se as cells ficam em `todo` sem mensagens, peça à queen que execute `hive doctor --fix` ou `hive up --keeper-only`. Os dois iniciam só a keeper; `hive up` também inicia todas as bees que não são dormant.

## O computador está lento

Builds e testes simultâneos aumentam a carga. Peça à queen para executar apenas os testes do código alterado e deixar bees pouco usadas em repouso.

Próxima página: [Mensagens](messages.md).
