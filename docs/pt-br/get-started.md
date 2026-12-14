---
title: Começar
description: O que preparar, como instalar hive e iniciar sua primeira queen.
---

> Esta página foi traduzida por IA a partir da página em inglês. O inglês é a fonte original.

# Começar

## O que você precisa

- macOS ou Linux, em arm64 ou amd64.
- [Herdr](https://herdr.dev), o terminal que hospeda os agentes. hive usa Herdr para iniciar e controlar os agentes.
- `git` e um projeto git com pelo menos um commit.
- Um harness de agente. hive funciona melhor com `omp`. `agy` também funciona, com menos recursos.
- Cota do provedor do modelo. Cada bee usa uma sessão de agente completa.

## Instalar hive

Use o método de instalação da README. O instalador pode instalar hive e o skill para `omp`.

## Transformar uma sessão em queen

Abra o projeto no Herdr e inicie uma sessão de agente. Diga:

> “Faça desta sessão a queen.”

O skill executa `hive adopt` e configura o projeto. Conte à queen seu primeiro objetivo e acompanhe o progresso conversando com ela.

> **Você:** Mostre as datas das faturas como 2026-12-14 e adicione um teste.
>
> **queen:** Vou passar uma cell para `dev` e avisar quando terminar.

Você pode acompanhar a bee, mas não precisa. A queen revisa o trabalho concluído e o integra em main. Você escolhe o que construir e pode conferir o resultado.

## Edit by hand

Normalmente, a queen gerencia a configuração. Exemplo mínimo de `hive.yaml`:

```yaml
project: sample
bees:
  dev:
    harness: omp
    comb: true
```

Próxima página: [Dia a dia](day-to-day.md).
