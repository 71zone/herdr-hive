---
title: Monitoramento da queen
description: Como a keeper alerta quando a queen faz trabalho demais.
---

> Esta página foi traduzida por IA a partir da página em inglês. O inglês é a fonte original.

# Monitoramento da queen

A queen deve planejar e delegar o trabalho às bees. A keeper verifica se ela segue essa regra.

## Como funciona

A keeper conta chamadas de ferramenta seguidas sem criar uma cell.

- **Warm**: após 6 chamadas, lembra a queen uma vez de delegar.
- **Burnt**: após 21 chamadas, interrompe a queen com Escape e pede que delegue o restante.

Cada nível é enviado uma vez por sequência. Há pelo menos cinco minutos entre avisos.

## Por que existe

O trabalho feito pela queen consome seu contexto e sua cota. Um contexto cheio torna as respostas lentas e menos precisas. Uma bee trabalha em seu comb, e a keeper confere o commit.

## Ajustar a configuração

Altere `guards.queen_watch` em `hive.yaml`:

```yaml
guards:
  queen_watch:
    warm_after: 10
    burnt_after: 40
    burnt_action: notify
```

`mode: log` registra eventos sem avisar. `mode: off` desativa o monitoramento. Depois, peça à queen que execute `hive config check`.

## Perguntas frequentes

- A interrupção perde trabalho? Não. A sessão, os arquivos e as cells continuam como estavam.
- A keeper monitora as bees? Não. Apenas a queen.
- Funciona com qualquer harness? Não. Apenas com uma queen `omp`.
- A keeper envia o texto escrito pela queen? Não. Só envia contagens e nomes de bees.
