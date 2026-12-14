---
title: Dia a dia
description: Um dia comum de trabalho com a queen.
---

> Esta página foi traduzida por IA a partir da página em inglês. O inglês é a fonte original.

# Dia a dia

Todos os dias, converse apenas com a queen, no seu idioma. Ela distribui as cells para as bees. Você decide o que construir; a queen coordena o trabalho.

## Pedir trabalho

> **Você:** Antes do lançamento, rejeite nomes vazios no cadastro, atualize o histórico e revise o novo código de pagamento.
>
> **queen:** Vou criar três cells. `dev` corrige o formulário, `writer` atualiza o histórico e `reviewer` escreve um relatório.

As bees não veem sua conversa com a queen. Ela descreve o trabalho necessário em cada cell e pergunta se algo não estiver claro.

## Quando uma bee precisa de ajuda

Se uma bee parar para fazer uma pergunta, a keeper avisa a queen. Ela responde ou apresenta as opções e sua recomendação para você decidir.

Uma bee também pode enviar uma nota à queen, como avisar que os testes já falhavam antes da mudança.

## Acompanhar o progresso

Você pode abrir a aba da bee no Herdr para ver o trabalho ou perguntar à queen. Se necessário, fale diretamente com a bee ou peça à queen para conversar com ela.

## Quando o trabalho volta

A keeper verifica se há exatamente um commit, se a árvore de trabalho está limpa e se nada foi enviado. A queen revisa os commits concluídos e integra o trabalho aprovado em main. Você pode conferir o resultado e escolher o próximo objetivo.

Se uma cell travar, a keeper lembra a bee duas vezes e depois a bloqueia. A queen explica o motivo e sugere o próximo passo.

## Retomar depois de uma pausa

Após reiniciar, abra uma sessão `omp` no projeto e diga: “Faça desta sessão a queen.” Ela retoma a configuração existente.

## Edit by hand

Normalmente, a queen executa estes comandos.

| Comando | Significado |
|---|---|
| `hive status` | Mostra bees e cells recentes. |
| `hive read BEE --plain` | Mostra a conversa recente de uma bee. |
| `hive tell BEE "TEXT"` | Envia uma mensagem à bee. |
| `hive answer ID CHOICE` | Responde a uma decisão pendente. |
| `hive forage on` / `off` | Ativa ou desativa decisões automáticas. |
| `hive harvest` | Resume o que aconteceu durante sua ausência. |
| `hive doctor` | Lista problemas e possíveis correções. |

Próximas páginas: [Mensagens](messages.md) e [Quando algo dá errado](when-things-go-wrong.md).
