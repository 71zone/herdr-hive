---
title: Bien démarrer
description: Prérequis, installation de hive et première heure avec une queen.
---

> Cette traduction a été faite par une IA à partir de la page anglaise. La page anglaise fait foi.

# Bien démarrer

Ce guide vous mène d’un projet vierge à un hive actif avec une queen et deux bees. Vous pourrez ensuite donner votre premier objectif. Prévoyez environ quinze minutes, surtout pour répondre aux questions de la queen.

## Prérequis

- **macOS ou Linux**, en arm64 ou amd64.
- **[Herdr](https://herdr.dev)**, l’application de terminal qui héberge chaque agent dans son propre onglet. Hive en a besoin pour démarrer, lire et solliciter les agents. La queen doit aussi tourner dans Herdr.
- **git** et un projet git contenant au moins un commit. Les bees utilisent des git worktrees, qui ont besoin d’un commit de départ.
- **Un harness d’agent ; `omp` est recommandé**. Le harness exécute chaque session d’agent. Hive prend en charge `omp` et `agy` (Antigravity CLI), mais fonctionne mieux avec `omp`. `agy` offre moins de fonctions :
  - La surveillance de la queen ne fonctionne qu’avec une queen `omp`.
  - Hive ne détecte le modèle réellement utilisé par une bee que dans une session `omp`. Avec `agy`, hive fait confiance au modèle de démarrage et ne repère pas un changement.
  - Seul `omp` permet de lire la dernière réponse d’une bee avec `hive read BEE --last-message` et de régler son niveau de réflexion avec `--thinking`.
- **Un quota chez votre fournisseur de modèles**. Chaque bee est une session complète qui utilise le quota de votre offre. Consultez [Coût et quota](cost-and-quota.md) pour en limiter l’usage.

Une configuration courante comprend une queen et des bees `omp`, ainsi qu’une bee `agy` inactive en secours.

## Installer hive

Exécutez cette commande une fois dans un terminal :

```sh
curl -fsSL https://raw.githubusercontent.com/71zone/herdr-hive/main/install.sh | sh -s -- --skill omp
```

Elle installe `hive` dans `~/.local/bin` et le skill hive pour `omp`. Ce skill apprend à une session d’agent à devenir queen. Vous n’avez pas besoin d’apprendre les commandes : la queen les exécute.

## Promouvoir une session en queen

1. Ouvrez Herdr et démarrez une session `omp` dans le dossier du projet. Choisissez un modèle performant : la queen planifie le travail et garde le modèle utilisé au démarrage.
2. Dites à l’agent : **« fais de cette session la queen »**.

La queen vérifie qu’elle tourne dans Herdr et trouve `hive`, puis configure le projet. Elle crée `hive.yaml` pour décrire le hive et `.hive/` pour partager les spécifications, rapports et notes. Elle ajoute `.hive/` à `.gitignore` ; cette petite modification apparaît dans git.

## Choisir les bees

La queen vous pose quelques questions, souvent dans un ou deux formulaires préremplis :

> **Queen :** Quelles bees faut-il pour ce projet ?
>
> **Vous :** Une pour le code et une pour la documentation, toutes deux sous omp. Ajoute une bee agy de secours pour le code si le quota omp est épuisé.
>
> **Queen :** Voici le plan :
> - `dev` : omp, comb dédié, secours `dev-backup`.
> - `writer` : omp, comb dédié.
> - `dev-backup` : agy, comb dédié, inactive jusqu’à l’épuisement du quota de `dev`.
>
> Forage, le mode automatique pour les décisions faciles à annuler : activé ou désactivé ?
>
> **Vous :** Désactivé pour l’instant.

La queen écrit les bees dans `hive.yaml`, valide le fichier et démarre le hive. Herdr ouvre un onglet pour chaque bee active. La queen affiche leur état et leur branche.

Prenez le temps de choisir :

- **Avec ou sans comb.** Donnez un comb à chaque bee qui code. Sans comb, elle travaille dans votre checkout et une seule cell peut y tourner à la fois.
- **Un secours avec un autre harness.** Quand un fournisseur signale l’épuisement du quota, la keeper transfère les cells ouvertes à la bee de secours, qui repart du dernier commit. Deux bees chez le même fournisseur peuvent atteindre la limite ensemble.
- **Inactive.** Une bee inactive ne consomme rien avant d’être nécessaire.

## Votre premier objectif

Dites ce que vous souhaitez, avec vos mots :

> **Vous :** La page des factures affiche les dates comme 12/14/26. Affichez-les au format 2026-12-14 et ajoutez un test.
>
> **Queen :** Une cell pour `dev` : modifier le format des dates et ajouter un test. Numéro #1.

Vous pouvez ouvrir l’onglet `dev` pour la voir lire les fichiers, lancer les tests et créer un commit. Ce n’est pas nécessaire. Quand elle a terminé, la keeper en informe la queen, qui vous répond :

> **Queen :** #1 est terminée. `dev` a créé le commit `fix: show invoice dates as YYYY-MM-DD` sur la branche `hive/dev-20261214-101500`. Les tests passent. Voulez-vous vérifier le résultat ou donner le prochain objectif ?

La queen examine et intègre le commit dans main. Vous pouvez vérifier le résultat et choisir la suite. Rien n’est envoyé au dépôt distant.

## Si le démarrage échoue

Demandez à la queen : « Quelque chose ne va pas. Peux-tu vérifier ? » Elle lance `hive doctor`, qui liste les problèmes et les corrections sûres. Consultez [En cas de problème](when-things-go-wrong.md).

## Modifier à la main

Si vous préférez gérer la configuration, `hive.yaml` décrit la queen, les bees et leurs réglages :

```yaml
repo: .
bees:
  dev:
    harness: omp
    comb: true
  writer:
    harness: omp
    comb: true
```

La queen peut créer et valider ce fichier pour vous. Ensuite, lisez [Au quotidien](day-to-day.md).