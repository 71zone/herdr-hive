---
title: Coût et quota
description: Réduisez l’usage du quota en demandant des réglages à la queen.
---

> Cette traduction a été faite par une IA à partir de la page anglaise. La page anglaise fait foi.

# Coût et quota

Chaque bee est une session d’agent complète et utilise le quota de votre fournisseur. Quatre bees actives peuvent épuiser le quota journalier avant midi.

Vous n’avez pas besoin de modifier de fichier. Demandez à la queen d’ajuster les réglages et de les vérifier. Les commandes se trouvent à la fin pour les personnes qui préfèrent agir à la main.

## « Queen, passe les bees à un modèle moins cher. »

La plupart des cells sont petites et précises ; un modèle moins cher suffit souvent. Gardez le modèle puissant pour la queen, qui planifie et rédige les cells.

> **Vous :** Queen, passe `dev` et `writer` à un modèle moins cher. Ne change pas `reviewer`.
>
> **Queen :** C’est fait. `dev` et `writer` utilisent le nouveau modèle dans `hive.yaml`. `writer` était inactive ; je l’ai redémarrée. `dev` travaille sur #41 et changera de modèle quand la cell sera terminée.

Une bee garde son modèle pendant la cell en cours. Hive ne l’interrompt pas pour le changer.

## « Queen, confie toutes les cells de documentation à `writer`. »

La queen peut définir une route pour qu’un type de cell soit toujours confié à la même bee. Vous indiquez le type de travail ; hive choisit la bee.

> **Vous :** Queen, envoie la documentation à `writer` et la recherche à `scout`.
>
> **Queen :** Les deux routes sont ajoutées.

## « Queen, limite `dev` à 20 cells par jour. »

Un budget limite le nombre de cells ou de minutes de travail par jour. La queen reçoit un avertissement à 80 %. À 100 %, les nouvelles cells attendent minuit, heure locale.

> **Vous :** Queen, limite `dev` à 20 cells ou 4 heures par jour.
>
> **Queen :** C’est réglé. Je vous préviendrai lorsque `dev` atteindra 80 %.

Si une cell en attente ne peut pas attendre, demandez à la queen de la lancer ou de la confier à une autre bee. Hive compte les cells et le temps entre leur début et leur fin. Il ne voit pas les tokens utilisés ; ce budget est donc un frein approximatif, pas une facture.

## « Queen, préviens-moi à la fin de CI. Ne vérifie pas sans arrêt. »

Chaque vérification utilise du quota. Demandez à la queen de la programmer. La keeper exécute une petite commande à intervalle régulier et ne réveille la queen que si le résultat change. Sans changement, aucun quota d’agent n’est utilisé.

> **Vous :** Queen, préviens-moi lorsque CI sur main est terminé.
>
> **Queen :** La keeper vérifiera le dernier résultat toutes les 10 minutes et m’avertira s’il change. Je vous transmettrai la nouvelle.

Vous pouvez aussi programmer un rappel à une heure donnée ou un rapport hebdomadaire.

## « Queen, décide du contexte à garder pour chaque bee. »

Après chaque cell, une bee conserve toute la conversation. Un contexte long rend la suite plus lente et plus coûteuse. La queen choisit généralement de le garder, de le résumer ou de redémarrer la session de la bee.

> **Vous :** Queen, décide toi-même après chaque cell.
>
> **Queen :** C’est fait. Je résumerai le contexte si la prochaine cell poursuit le même travail et redémarrerai la bee pour un sujet différent.

## « Queen, donne à `dev` une bee de secours chez un autre fournisseur. »

Quand un fournisseur signale que le quota d’une bee est épuisé, la keeper transfère ses cells ouvertes à la bee de secours. Laissez-la inactive pour qu’elle ne consomme rien avant d’être nécessaire. Choisissez un autre harness ou fournisseur pour éviter la même limite.

> **Vous :** Queen, ajoute une bee agy inactive en secours de `dev`.
>
> **Queen :** `dev-backup` est ajoutée comme réserve de `dev`, avec un comb et le harness agy. Elle reste inactive jusqu’à son besoin.

La bee de secours repart du dernier commit de la bee remplacée. Les changements non validés sont perdus et la cell reprend depuis ce commit. Quand votre quota principal revient, demandez à la queen de réactiver `dev`.

Hive détecte l’épuisement du quota à partir du texte affiché par l’agent. Les motifs `agy` viennent d’un vrai écran de quota ; ceux d’`omp` n’ont pas encore été vérifiés sur un écran réel. Si une bee atteint sa limite sans réaction, envoyez le texte affiché à la queen.

## « Queen, quel a été le bilan des bees cette semaine ? »

> **Vous :** Queen, quel a été le bilan des bees cette semaine ?
>
> **Queen :** `dev` : 34 cells terminées, 2 bloquées ; une cell prend généralement 9 minutes. `writer` : 12 terminées. `scout` : 5 terminées, 4 bloquées. La plupart ont dépassé le délai pendant de longues recherches. Je conseille d’allonger le délai ou de préciser les demandes.

Le rapport hebdomadaire indique le nombre de cells terminées, bloquées ou annulées par bee, leur durée habituelle et les commits. Les cells souvent bloquées consomment du quota sans aboutir. Commencez par en chercher la cause.

## Autres économies

- **Moins de bees à la fois.** Davantage de bees signifie plus de travail parallèle et un quota horaire plus élevé. Demandez à la queen de rendre dormante une bee peu utilisée.
- **Des cells plus petites.** Une demande précise se termine vite et nécessite rarement un nouvel essai. Si la queen rédige des cells trop longues, demandez-lui de les découper.
- **Laissez la queen déléguer.** Le travail qu’elle fait elle-même utilise le contexte le plus coûteux. La [surveillance de la queen](queen-watch.md) lui rappelle de déléguer.

## Modifier à la main

`BEE`, `MODEL` et `ID` sont des valeurs à remplacer.

| Réglage | Commande |
|---|---|
| Changer de modèle | `hive bee set BEE model=MODEL`, puis `hive bee sync` |
| Définir une route | `hive config set routes.docs writer` |
| Fixer le budget journalier | `hive bee set BEE budget.cells_per_day=20` et `hive bee set BEE budget.minutes_per_day=240` |
| Lancer une cell en attente | `hive cell resume ID` |
| Programmer une vérification | `hive every 10m --when 'gh run list --limit 1 --json conclusion -q .[0].conclusion' --tell queen "CI result changed"` |
| Lister ou supprimer les horaires | `hive schedule list`, `hive schedule rm ID` |
| Laisser hive gérer le contexte | `hive config set guards.context_default auto` |
| Ajouter une bee de secours inactive | `hive bee add dev-backup --harness agy --comb --dormant`, puis `hive bee set dev reserve=dev-backup` |
| Réactiver une bee après le rétablissement du quota | `hive revive BEE` |
| Lire le rapport hebdomadaire | `hive report` ou `hive report --since 14d` |

`hive bee set` et `hive config set` valident chaque changement avec le schéma, affichent le diff et laissent `hive.yaml` intact en cas d’erreur. Ajoutez `--dry-run` pour voir le diff sans appliquer le changement.

Suite : [Glossaire](glossary.md).