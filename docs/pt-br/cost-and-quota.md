---
title: Custo e cota
description: Reduza o uso dos agentes pedindo ajuda à queen.
---

> Esta página foi traduzida por IA a partir da página em inglês. O inglês é a fonte original.

# Custo e cota

Cada bee é uma sessão de agente e consome a cota do provedor. Peça à queen para ajustar as configurações.

## Usar um modelo mais barato

> “queen, use um modelo mais barato para `dev` e `writer`. Mantenha o reviewer como está.”

Uma bee ocupada só troca de modelo depois de terminar a cell. A queen reinicia bees ociosas com o modelo novo.

## Direcionar o trabalho

> “queen, envie cells docs para `writer` e cells research para `scout`.”

A queen define rotas para cada tipo de cell.

## Definir um limite diário

> “queen, limite `dev` a 20 cells ou 4 horas por dia.”

A queen recebe um aviso aos 80%. Aos 100%, novas cells esperam até a meia-noite local. Esse limite é aproximado, não uma conta de tokens.

## Agendar verificações

> “queen, avise quando o CI terminar. Não fique verificando.”

A keeper verifica no horário definido e acorda a queen apenas quando o resultado muda. Também pode agendar lembretes e relatórios semanais.

## Gerenciar o contexto das bees

> “queen, gerencie automaticamente o contexto das bees depois de cada cell.”

A queen resume o contexto quando a próxima cell continua o mesmo trabalho e inicia uma sessão nova para outro assunto.

## Adicionar uma bee reserva

> “queen, adicione uma reserva inativa para `dev` em outro provedor.”

Quando a cota acaba, a keeper transfere as cells abertas para a reserva. Alterações sem commit se perdem, e o trabalho recomeça do último commit.

## Pedir um relatório semanal

> “queen, como as bees trabalharam nesta semana?”

O relatório mostra cells concluídas, bloqueadas e canceladas, duração típica e commits.

## Edit by hand

A queen usa estes comandos para ajustar as configurações.

| Configuração | Comando |
|---|---|
| Modelo | `hive bee set BEE model=MODEL` |
| Rota | `hive config set routes.docs writer` |
| Limite diário | `hive bee set BEE budget.cells_per_day=20` |
| Verificação agendada | `hive every 10m --when 'COMMAND' --tell queen "TEXT"` |
| Gerenciar contexto | `hive config set guards.context_default auto` |
| Bee reserva | `hive bee add NAME --harness agy --comb --dormant` |
| Relatório semanal | `hive report --since 7d` |

Próxima página: [Glossário](glossary.md).
