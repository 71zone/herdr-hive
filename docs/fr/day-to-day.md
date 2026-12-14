---
title: Au quotidien
description: Travaillez chaque jour en parlant à la queen.
---

> Cette traduction a été faite par une IA à partir de la page anglaise. La page anglaise fait foi.

# Au quotidien

Chaque jour, vous parlez seulement à la queen, dans votre langue. Elle répartit vos objectifs en cells pour les bees. Une bee qui bloque la prévient. La queen est votre session principale ; vous avez donc moins à gérer. Elle examine et intègre le travail terminé. Vous choisissez quoi construire et pouvez vérifier le résultat.

## Confier du travail

Parlez à la queen comme à une collègue qui connaît le projet :

> **Vous :** Avant la sortie : le formulaire d’inscription accepte les noms vides, le journal des modifications oublie les correctifs de la semaine dernière et je voudrais une autre revue du nouveau code de paiement.
>
> **Queen :** Trois cells :
> - #31 à `dev` : refuser les noms vides et ajouter un test.
> - #32 à `writer` : ajouter les correctifs de la semaine passée au journal.
> - #33 à `reviewer` : examiner le code de paiement et rédiger un rapport, sans commit.
>
> Chaque bee a son comb ; les trois peuvent commencer. Je vous dirai quand elles auront terminé.

La queen rédige des consignes précises, car les bees ne voient pas votre conversation. Si votre objectif manque de clarté, elle pose une question d’abord.

## Quand une bee a besoin d’aide

Les bees ne vous contactent pas directement. Quand une bee s’arrête pour poser une question, la keeper en informe la queen. Elle répond si le projet contient la réponse. Si votre avis est nécessaire, elle vous présente les options, leurs conséquences et sa recommandation :

> **Queen :** `dev` demande quoi faire d’un nom qui ne contient que des espaces. Il peut être rejeté comme vide ou nettoyé puis accepté. Je recommande de le rejeter, comme pour le champ e-mail. C’est facile à changer ensuite.
>
> **Vous :** Rejette-le.
>
> **Queen :** D’accord, `dev` reprend.

Une bee peut aussi envoyer une note à la queen, par exemple : « Les tests échouaient déjà sur main avant ma modification. » Elle la lit et décide quoi faire.

Si vous êtes absent, hive peut afficher une notification de bureau lorsqu’une cell est bloquée ou attend une décision.

## Suivre une bee

Chaque bee a son onglet Herdr. Vous pouvez le consulter pour voir les lectures, tests et commits. Sinon, demandez à la queen :

> **Vous :** Que fait `dev` en ce moment ?
>
> **Queen :** Elle travaille sur #31. Elle a modifié la validation du formulaire et lance les tests d’inscription.

Vous pouvez aussi écrire dans l’onglet d’une bee. Elle vous répond comme tout agent. La cell doit toujours produire un commit unique ; gardez votre intervention limitée. Pour une discussion plus longue, demandez à la queen de parler à la bee et de vous transmettre sa réponse. La décision restera dans son contexte.

## Au retour du travail

Avant de valider une cell terminée, la keeper vérifie qu’il y a un nouveau commit, aucun changement non validé et aucun push. La queen vous informe ensuite :

> **Queen :** #31 est terminée avec un commit sur la branche de `dev`. #32 aussi. #33 est encore en cours.

La queen examine et intègre dans main chaque changement accepté. Vous pouvez vérifier le résultat et choisir la suite. Le push reste votre décision : les bees ne peuvent pas le faire et la queen attend votre demande.

Si une cell bloque, la keeper relance la bee deux fois, puis bloque la cell. La queen vous explique le problème et propose de la reprendre, de modifier sa demande ou de l’abandonner.

## S’absenter un moment

Avant une longue pause, dites : « Queen, active forage. » La queen décide alors des questions faciles à annuler et note comment revenir en arrière. Elle attend votre avis pour les décisions irréversibles, comme supprimer des données ou changer de technologie.

À votre retour, demandez :

> **Vous :** Je suis de retour. Que s’est-il passé ?
>
> **Queen :** Une décision vous attend : `dev` veut renommer la colonne `user_name`, et je n’ai pas tranché. Pendant votre absence, j’ai choisi l’option b pour le calendrier ; le commit correspondant permet de l’annuler. Les cells #34 à #37 sont terminées et #38 est bloquée par un test en échec sur main.

## Reprendre le lendemain

La queen, les bees et la keeper tournent tant que Herdr et votre ordinateur restent actifs. Après un redémarrage, ouvrez une session `omp` dans le projet et dites « fais de cette session la queen ». Elle reprend `hive.yaml`, relance la keeper et les bees, puis réutilise les combs. Une cell en cours peut être bloquée ; demandez à la queen de la reprendre.

Si la queen travaille trop au lieu de déléguer, la keeper le lui rappelle. Consultez [Surveillance de la queen](queen-watch.md).

## Commandes exécutées par la queen

| Commande | Rôle |
|---|---|
| `hive status` | Affiche les bees et les cells récentes. |
| `hive read BEE --plain` | Lit la conversation récente d’une bee. |
| `hive tell BEE "TEXT"` | Envoie un message à une bee. |
| `hive answer ID CHOICE` | Répond à une décision en attente. |
| `hive forage on` / `off` | Active ou désactive le mode automatique. |
| `hive harvest` | Résume ce qui s’est passé pendant votre absence. |
| `hive doctor` | Liste les problèmes et leurs corrections. |

`hive help` affiche toutes les commandes.

Suite : [Messages](messages.md) et [En cas de problème](when-things-go-wrong.md).