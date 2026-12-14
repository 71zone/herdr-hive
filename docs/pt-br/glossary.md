---
title: Glossário
description: Consulte os termos usados pelo hive.
---

> Esta página foi traduzida por IA a partir da página em inglês. O inglês é a fonte original.

# Glossário

Termos em ordem alfabética. [O que é hive](what-is-hive.md) explica como eles se relacionam.

- **Bee**: agente de trabalho que recebe cells da queen.
- **Cell**: unidade de trabalho concluída com exatamente um commit.
- **Comb**: git worktree e branch exclusivos de uma bee.
- **Digest**: mensagem da keeper que reúne vários avisos.
- **Dormant**: bee que só inicia quando necessário.
- **Forage**: automação em que a queen toma decisões fáceis de desfazer e as registra.
- **Harness**: programa do agente em uma sessão: `omp` ou `agy`.
- **Harvest**: resumo do que ocorreu e das cells concluídas durante sua ausência.
- **Herdr**: terminal que executa cada agente em uma aba separada.
- **Hive**: configuração completa de um projeto: queen, bees, cells e ajustes.
- **hive.yaml**: arquivo que lista a queen, as bees e as configurações.
- **Keeper**: processo em segundo plano que distribui cells, confere commits e avisa a queen.
- **Queen**: sessão de agente com quem você conversa. Ela planeja e delega o trabalho.
- **Monitoramento da queen**: verificação da keeper que lembra uma queen que trabalha por muito tempo. [Detalhes](queen-watch.md).
- **Reserve**: bee de reserva que assume as cells de outra bee sem cota.
- **Schedule**: agendamento para a keeper enviar uma mensagem ou adicionar uma cell.
- **Swarm**: transferência de cells para uma bee reserva quando a cota acaba.

Voltar à [página inicial](index.md).
