---
title: En cas de problème
description: Huit problèmes fréquents et leurs solutions.
---

> Cette traduction a été faite par une IA à partir de la page anglaise. La page anglaise fait foi.

# En cas de problème

Demandez d’abord à la queen de lancer `hive doctor`. La commande liste chaque problème et sa correction. `hive doctor --fix` applique uniquement les corrections sûres.

## Une bee reste inactive trop longtemps

- **Signe** : `hive status` indique que la bee est inactive alors que sa cell tourne encore.
- **Cause** : la bee s’est arrêtée avant son commit. La keeper la relance deux fois, puis bloque la cell. Si elle a dépassé 30 minutes, la keeper la bloque tout de suite.
- **Action** : demandez à la queen de lire la conversation avec `hive read BEE --plain` et d’écrire à la bee.

## Une cell est bloquée

- **Signe** : un message `blocked` ou cet état dans `hive cell list`.
- **Cause** : la keeper a arrêté la cell. `hive cell show ID` indique pourquoi.
- **Action** : demandez à la queen de corriger la cause puis de lancer `hive cell resume ID`. Pour fermer la cell, elle peut lancer `hive cell done ID` ou `hive cell cancel ID`.

## Un comb est en retard

- **Signe** : message `comb_behind`.
- **Cause** : main a de nouveaux commits, mais hive ne peut pas mettre à jour le comb, qui contient des changements absents de main.
- **Action** : la queen peut intégrer ou abandonner l’ancien travail, puis lancer `hive comb sync BEE`.

## La queen a été interrompue

- **Signe** : la queen s’arrête et un message `queen watch (burnt)` apparaît.
- **Cause** : elle a fait 21 appels d’outils sans créer de cell. Aucun travail n’est perdu.
- **Action** : laissez-la déléguer aux bees. Pour assouplir la limite, consultez [Surveillance de la queen](queen-watch.md).

## Une bee utilise le mauvais modèle

- **Signe** : `hive bee list`, `hive status` ou `hive doctor` affiche un modèle différent de celui de `hive.yaml`.
- **Cause** : la session utilise un autre modèle. Après une réinitialisation, la keeper applique celui de `hive.yaml`.
- **Action** : demandez à la queen de lancer `hive bee sync BEE`. La commande redémarre les bees inactives avec le bon modèle. Elle n’interrompt pas une bee en activité.

## Vous voulez mettre hive à jour

- **Signe** : `hive status` ou `hive up` annonce une nouvelle version.
- **Cause** : après la mise à jour du binaire, la keeper en cours utilise encore l’ancienne version.
- **Action** : demandez à la queen de mettre hive à jour et attendez la fin des cells. Lancez ensuite `hive down`. La queen relance `hive adopt` et `hive up` pour démarrer la nouvelle version, puis `hive doctor` pour vérifier le skill.

## La keeper ne tourne pas

- **Signe** : les cells restent en `todo` et aucun message n’arrive. `hive status`, `hive cell add`, `hive cell list` et `hive doctor` signalent que la keeper est arrêtée. Une queen `omp` avec l’extension hive peut aussi recevoir `[hive] the keeper stopped`.
- **Cause** : le processus en arrière-plan s’est arrêté.
- **Action** : la queen lance `hive doctor --fix` ou `hive up --keeper-only`. Les deux ne relancent que la keeper. `hive up` lance aussi toutes les bees qui ne sont pas dormant.

## L’ordinateur ralentit à cause de tâches lourdes

- **Signe** : l’ordinateur est lent pendant les builds ou tests des bees.
- **Cause** : plusieurs bees lancent les builds et les tests à la fois.
- **Action** :
  - Demandez aux bees de lancer seulement les tests liés à leurs modifications. Ajoutez cette règle à `.hive/specs/_common.md` ; hive l’ajoute à chaque cell.
  - Utilisez moins de bees. Demandez à la queen de rendre une bee dormante avec `hive bee set BEE dormant=true`.

Suite : [Messages](messages.md).