---
title: Surveillance de la queen
description: Pourquoi la keeper avertit une queen qui fait trop de travail elle-même.
---

> Cette traduction a été faite par une IA à partir de la page anglaise. La page anglaise fait foi.

# Surveillance de la queen

La queen doit planifier et confier le travail aux bees, sans le faire elle-même. La surveillance l’aide à respecter cette règle.

## Fonctionnement

La keeper compte les appels d’outils consécutifs de la queen sans création de cell. Un appel est une action de l’agent, comme lire un fichier ou exécuter une commande.

- **Warm** : après 6 appels, la keeper rappelle à la queen de déléguer.
- **Burnt** : après 21 appels, la keeper interrompt la queen avec la touche Escape et lui demande de déléguer le reste.

Chaque message indique aussi les bees inactives. La keeper envoie chaque niveau une fois par série d’appels et attend au moins 5 minutes avant un nouvel avertissement.

## Pourquoi cette règle existe

Le travail de la queen utilise son contexte et son quota. Un contexte long ralentit ses prochaines étapes et réduit leur précision. Une bee travaille dans son propre comb et produit un commit vérifié par la keeper.

## Ce que fait la queen

La queen crée une cell avec `hive cell add`, puis attend le message de fin. Vous n’avez pas à exécuter cette commande.

## Ce qui remet le compteur à zéro

- Une commande du flux des cells, par exemple `hive cell`, `hive tell`, `hive answer`, `hive keep`, `hive compact`, `hive reset`, `hive signal` ou `hive schedule`.
- Un message que vous envoyez à la queen.

Les messages de la keeper ne remettent pas le compteur à zéro. `wait`, `todo`, `retain`, `recall` et `reflect` ne comptent pas.

## Assouplir la limite

Demandez à la queen de modifier `guards.queen_watch` dans `hive.yaml` :

```yaml
guards:
  queen_watch:
    warm_after: 10
    burnt_after: 40
    burnt_action: notify
```

`mode: log` enregistre seulement un événement. `mode: off` désactive la surveillance.

La queen peut lancer `hive config check` pour valider le changement. `hive doctor` affiche la configuration et le compteur.

## Questions fréquentes

- **L’interruption fait-elle perdre du travail ?** Non. La session, les fichiers et les cells restent en place.
- **La surveillance observe-t-elle les bees ?** Non. Elle ne suit que la queen.
- **Fonctionne-t-elle avec chaque harness ?** Non. La queen doit utiliser `omp`.
- **L’avertissement peut-il revenir ?** Oui, après une nouvelle série d’appels et un délai d’au moins 5 minutes.
- **La keeper transmet-elle le texte de la queen ?** Non. Les messages ne contiennent que des nombres et des noms de bees.

Suite : [En cas de problème](when-things-go-wrong.md).