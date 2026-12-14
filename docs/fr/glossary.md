---
title: Glossaire
description: Retrouver les termes de hive par ordre alphabétique.
---

> Cette traduction a été faite par une IA à partir de la page anglaise. La page anglaise fait foi.

# Glossaire

Les termes de hive par ordre alphabétique. [Qu’est-ce que hive ?](what-is-hive.md) explique leurs liens.

- **Bee (agent exécutant)** : agent dans son propre onglet Herdr. Il reçoit une cell à la fois.
- **Cell (unité de travail)** : petit travail qui se termine par un commit unique. États possibles : `todo`, `running`, `done`, `blocked` ou `cancelled`.
- **Comb (copie de travail isolée)** : git worktree du projet sur une branche dédiée `hive/<bee>-<time>`.
- **Digest** : message de la keeper qui regroupe plusieurs alertes rapprochées.
- **Dormant (inactive)** : bee qui ne démarre pas avec le hive et ne se lance qu’en cas de besoin, par exemple comme réserve.
- **Forage** : mode automatique. La queen prend les décisions faciles à annuler et les consigne.
- **Harness** : programme d’agent utilisé par une session : `omp` ou `agy`.
- **Harvest** : résumé de votre absence : décisions en attente, choix de forage et cells terminées ou bloquées.
- **Herdr** : application de terminal qui lance chaque agent dans un onglet distinct. Hive en a besoin.
- **Hive** : configuration complète d’un projet : queen, bees, cells et fichier `hive.yaml`.
- **hive.yaml** : fichier qui décrit la queen, les bees et les réglages du hive. La queen le modifie pour vous.
- **Keeper (processus en arrière-plan)** : processus qui confie les cells aux bees, vérifie leurs commits, les relance et informe la queen.
- **Queen (agent de coordination)** : session à laquelle vous parlez. Elle planifie, rédige les cells et les confie aux bees. Elle n’écrit pas de code.
- **Queen watch** : contrôle de la keeper qui rappelle à la queen de déléguer. Voir [Surveillance de la queen](queen-watch.md).
- **Reserve** : bee de secours qui reprend les cells d’une bee à court de quota.
- **Schedule** : minuteur de la keeper qui envoie un message ou crée une cell sans vérification continue d’un agent.
- **Swarm** : transfert des cells d’une bee à court de quota vers sa bee de réserve.

Retour à la [page d’accueil](index.md).