---
title: Messages
description: Signification des messages de hive et actions possibles.
---

> Cette traduction a été faite par une IA à partir de la page anglaise. La page anglaise fait foi.

# Messages

La keeper envoie ses messages dans l’onglet de la queen. Chacun commence par `[hive]`. La queen les traite généralement. Vous pouvez les lire pour suivre l’activité. Certains apparaissent aussi en notification avec le préfixe `hive:`.

Dans cette liste, `#N` désigne une cell et `BEE` le nom d’une bee.

- **`[hive] cell #N done (BEE): ...`** : la bee a terminé et la keeper a accepté son commit. La queen examine puis intègre le travail accepté.
- **`[hive] cell #N blocked (BEE): ...`** : la cell s’est arrêtée. Le message en donne la raison. Demandez à la queen comment la résoudre.
- **`[hive] cell #N comb_behind (BEE): ...`** : le comb n’a pas les derniers commits de main et hive ne peut pas le mettre à jour. La queen traite l’ancien travail de la bee.
- **`[hive] digest: N notices (...)`** : la keeper a regroupé plusieurs alertes dans un message. Chaque ligne reste une alerte distincte.
- **`[hive] cell #N (BEE) has run ...`** : la cell dure plus longtemps que d’habitude. Demandez à la queen de vérifier la bee.
- **`[hive] bee BEE stalled on cell #N ...`** : l’écran de la bee n’a pas changé depuis 10 minutes. La queen peut la vérifier et lui écrire.
- **`[hive] queen watch (warm): ...`** : la queen a effectué 6 appels d’outils sans créer de cell. Elle doit déléguer.
- **`[hive] queen watch (burnt): ...`** : elle a effectué 21 appels sans créer de cell. La keeper l’interrompt et lui demande de déléguer. Voir [Surveillance de la queen](queen-watch.md).
- **`[hive] schedule #N: ...`** : un message prévu par vous ou la queen a été envoyé. Suivez ses instructions.
- **`[hive] bee BEE asks (cell #N): ...`** : la bee attend une réponse. La queen répond ou vous consulte.
- **`[hive] bee BEE used 80% of its daily budget ...`** : la bee approche de sa limite du jour. Aucune action n’est nécessaire.
- **`[hive] cell #N (BEE) held: ...`** : la bee a atteint sa limite. Ses nouvelles cells attendent minuit. Demandez à la queen si vous devez agir plus tôt.
- **`[hive] bee BEE finished cell #N. Decide before its next cell: ...`** : la queen doit choisir de conserver, résumer ou réinitialiser le contexte de la bee.
- **`[hive] swarm: ...`** : une bee a épuisé son quota et ses cells passent à la bee de réserve. Aucune action n’est généralement nécessaire.
- **`[hive] signal: ...`** : une bee ou la queen a envoyé une note. Lisez-la.

## Notifications du bureau

- `hive: cell #N blocked` : même chose que le message de cell bloquée.
- `hive: bee BEE is waiting for an answer` : une bee attend une réponse.
- `hive: decision waiting` : la queen attend votre décision. Répondez-lui dans le chat.

Suite : [En cas de problème](when-things-go-wrong.md).