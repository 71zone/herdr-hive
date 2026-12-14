---
title: hive
description: Guides d’utilisation et référence technique de hive.
layout: home
hero:
  name: hive
  text: Parlez à une queen. L’équipe fait le travail.
  tagline: Vous échangez avec une queen (agent de coordination). Elle découpe votre objectif en cells (unités de travail) et les confie à des bees (agents exécutants), chacune dans son comb (copie de travail isolée). Chaque cell se termine par un seul commit.
  actions:
    - theme: brand
      text: Bien démarrer
      link: /fr/get-started
    - theme: alt
      text: Qu’est-ce que hive ?
      link: /fr/what-is-hive
features:
  - title: Une seule queen à qui parler
    details: Vous donnez vos objectifs et répondez à ses questions dans un seul chat, avec vos mots. La queen planifie, choisit les bees et vous informe.
  - title: Une cell, un commit
    details: Une cell est terminée lorsque sa bee crée un commit et laisse un arbre de travail propre. La queen examine et intègre le travail accepté. Vous pouvez vérifier le résultat.
  - title: Chaque bee travaille à part
    details: Chaque bee code dans son propre comb, un git worktree sur sa branche. Elle ne touche pas aux fichiers des autres. `git push` est bloqué dans les onglets des bees.
  - title: La keeper surveille
    details: Un processus keeper (processus en arrière-plan) relance les bees à l’arrêt, bloque les cells sans progrès et réattribue le travail quand un quota est épuisé.
---

> Cette traduction a été faite par une IA à partir de la page anglaise. La page anglaise fait foi.

## L’idée en une minute

Un agent de programmation travaille mieux sur une tâche courte et précise. Un objectif vague ou trop de demandes à la fois peut le détourner du but.

Hive transforme cette idée en méthode. Vous parlez à une session d’agent, la queen. Elle découpe votre objectif en cells puis les confie à des bees dans leurs onglets [Herdr](https://herdr.dev). La keeper lance chaque cell, vérifie le commit et informe la queen.

Votre journée peut ressembler à ceci :

> **Vous :** La page des factures affiche les dates au format 14/12/26. Passez-les partout au format 2026-12-14 et ajoutez un test.
>
> **Queen :** Deux cells : #14 pour `dev`, qui change le format et ajoute le test ; #15 pour `writer`, qui met à jour les captures du guide après #14.

La queen vous confirme ensuite que les deux cells sont terminées et vous indique leurs commits.

## Par où commencer

1. [Qu’est-ce que hive ?](what-is-hive.md) : comment la queen, les bees et la keeper travaillent ensemble.
2. [Bien démarrer](get-started.md) : le nécessaire et votre première heure avec une queen.
3. [Au quotidien](day-to-day.md) : une journée de travail normale.
4. [Coût et quota](cost-and-quota.md) : réduire les dépenses en parlant à la queen.

En cas de doute, consultez [Messages](messages.md) et [En cas de problème](when-things-go-wrong.md). Le [glossaire](glossary.md) permet de retrouver un terme.

La [référence technique](../tech/index.md) est uniquement en anglais. Consultez-la pour modifier ou étendre hive.