---
title: Qu’est-ce que hive ?
description: Comment la queen, les bees, les combs et la keeper collaborent.
---

> Cette traduction a été faite par une IA à partir de la page anglaise. La page anglaise fait foi.

# Qu’est-ce que hive ?

Hive vous permet de coordonner plusieurs agents de programmation sur un projet tout en parlant à un seul d’entre eux. C’est un petit programme en ligne de commande, `hive`, qui pilote les agents dans les onglets [Herdr](https://herdr.dev).

## Fonctionnement

Ouvrez une session d’agent ordinaire dans votre projet et promouvez-la en **queen** (agent de coordination). Elle planifie, délègue et vous informe. Elle n’écrit pas de code.

Chaque demande devient une **cell** (unité de travail) : un petit changement clair, avec un titre et une brève description. Les agents qui réalisent les cells sont les **bees** (agents exécutants). Chaque bee est une session distincte dans son propre onglet Herdr. La queen choisit la bee qui reçoit chaque cell.

Une bee qui code travaille dans son **comb** (copie de travail isolée) : un git worktree du projet sur sa propre branche. Deux bees peuvent modifier le même fichier sans voir les changements inachevés de l’autre. Aucune ne touche à votre checkout.

La **keeper** (processus en arrière-plan) est un processus lancé par `hive`. Elle attribue chaque cell, vérifie le résultat et prévient la queen quand une cell est terminée ou bloquée. Elle relance aussi une bee à l’arrêt, bloque une cell sans progrès et détecte l’épuisement du quota du modèle. Elle rappelle même à la queen de déléguer au lieu de faire le travail. La queen peut ainsi se concentrer sur la coordination, et vous décider quoi construire.

Chaque cell terminée doit contenir **exactement un commit**. La keeper les compte. Zéro commit ou trois commits ne valident pas la cell ; la bee doit corriger le résultat. Chaque changement reste ainsi autonome et facile à lire, tester ou annuler.

```mermaid
flowchart TD
  you([Vous]) -->|vous échangez dans votre langue| queen[Queen]
  keeper[Keeper] -.->|rappels et rapports| queen
  queen -->|cell| beeA[Bee A dans son comb]
  queen -->|cell| beeB[Bee B dans son comb]
  keeper -.->|surveille| beeA
  keeper -.->|surveille| beeB
  beeA -->|un commit| integration([La queen intègre dans main])
  beeB -->|un commit| integration
```

## De l’objectif au résultat

Imaginez un hive avec deux bees : `dev` écrit du code et `writer` rédige la documentation. Chacune a son comb.

> **Vous :** Les clients veulent télécharger leurs factures en CSV. Ajoutez un bouton de téléchargement dans la liste des factures et documentez-le.
>
> **Queen :** Je vais répartir le travail en trois cells :
> - #21 à `dev` : ajouter un endpoint d’export CSV avec un test.
> - #22 à `dev`, après #21 : ajouter le bouton à la liste des factures.
> - #23 à `writer`, après #22 : ajouter une section « Exporter en CSV » au guide.
>
> C’est parti.

La queen crée chaque cell avec `hive cell add`. La keeper envoie #21 à `dev` tout de suite. #22 et #23 attendent les cells dont elles dépendent.

Quand `dev` termine #21, la keeper vérifie que son comb contient exactement un nouveau commit et aucun changement non validé. Elle prévient ensuite la queen :

```text
[hive] cell #21 done (dev): 4f1c2ab feat: add csv export endpoint
```

La queen vous explique le résultat simplement et lance la suite. Si `dev` demande, par exemple, « le CSV doit-il utiliser des virgules ou des points-virgules ? », la keeper remarque l’attente et en informe la queen. Elle répond à partir du projet ou vous pose la question.

À la fin, trois commits figurent sur deux branches, un par cell. La queen examine et intègre dans main le travail accepté. Vous choisissez quoi construire et pouvez vérifier chaque résultat. Hive ne fait jamais de push à la place des bees.

## Ce que hive impose et ce qu’il demande seulement

Le programme impose certaines règles :

- Une cell est terminée avec exactement un nouveau commit et un arbre de travail propre. Exception : une cell « no commit », comme un audit qui produit seulement un rapport.
- `git push` est bloqué dans chaque onglet de bee.
- Si une bee s’arrête, la keeper la relance deux fois, puis bloque la cell et informe la queen.

D’autres règles ne sont que des consignes dans la demande : rester dans son comb, ne pas toucher aux secrets et ne pas déployer. Les agents ignorent les demandes d’autorisation par défaut. Utilisez donc hive sur des projets auxquels vous faites confiance.

Une bee sans comb travaille dans votre checkout réel. Hive n’y lance qu’une cell à la fois et en avertit la queen. Donnez un comb à chaque bee qui code.

## Suite

- Configurez votre hive : [Bien démarrer](get-started.md).
- Découvrez une journée normale : [Au quotidien](day-to-day.md).
- Consultez le [glossaire](glossary.md) pour retrouver un terme.