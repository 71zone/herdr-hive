---
title: O que é hive
description: Como queen, bees, combs e keeper trabalham juntos.
---

> Esta página foi traduzida por IA a partir da página em inglês. O inglês é a fonte original.

# O que é hive

hive executa vários agentes de programação no mesmo projeto enquanto você conversa com apenas um. O programa `hive` controla agentes dentro do [Herdr](https://herdr.dev).

## Como funciona

Inicie uma sessão comum de agente no projeto e promova-a a **queen (agente de coordenação)**. Ela planeja, delega e informa o andamento, mas não escreve código.

Cada trabalho que você pede vira uma **cell (unidade de trabalho)**. Os agentes que executam as cells são as **bees (agentes de trabalho)**. A queen escolhe uma bee para cada cell.

Cada bee trabalha em seu próprio **comb (espaço de trabalho)**, um git worktree em uma branch separada. Assim, uma bee não vê alterações incompletas da outra.

A **keeper (processo de monitoramento em segundo plano)** distribui as cells, verifica os resultados e avisa a queen quando algo termina ou trava. Também lembra uma bee parada e evita que a queen assuma o trabalho de programação.

Cada cell concluída precisa terminar com **exatamente um commit**. A keeper confere a contagem. Assim, cada mudança pode ser verificada, testada ou revertida separadamente.

```mermaid
flowchart TD
  you([Você]) -->|conversa no seu idioma| queen[queen]
  keeper[keeper] -.->|lembretes e relatórios| queen
  queen -->|cell| beeA[bee no comb A]
  queen -->|cell| beeB[bee no comb B]
  keeper -.->|acompanha| beeA
  keeper -.->|acompanha| beeB
  beeA -->|um commit| integration([queen integra em main])
  beeB -->|um commit| integration
```

## Um objetivo do início ao fim

Imagine duas bees: `dev`, que escreve código, e `writer`, que cuida da documentação.

> **Você:** Adicione um botão para baixar CSV na lista de faturas e documente o recurso.
>
> **queen:** Vou dividir em três cells: `dev` cria a exportação e o botão. Depois, `writer` atualiza o guia.

A queen cria cada cell com `hive cell add`. A keeper respeita as dependências, confere se a bee criou somente um commit e avisa a queen.

Quando uma bee tem uma dúvida, a keeper avisa a queen. Ela responde quando pode ou pede sua decisão.

A queen revisa os commits e integra o trabalho aprovado em main. Você escolhe o que será feito e pode conferir o resultado. hive não faz push pela bee.

## O que hive impõe

- Uma cell comum só termina com exatamente um commit novo e a árvore de trabalho limpa.
- `git push` é bloqueado na aba de cada bee.
- Se uma bee parar, a keeper a lembra duas vezes e depois bloqueia a cell.

Uma bee sem comb trabalha na sua cópia real do projeto. Dê um comb a cada bee que escrever código.

## Próximas leituras

- [Começar](get-started.md)
- [Dia a dia](day-to-day.md)
- [Glossário](glossary.md)
