---
title: Glossar
description: Hive-Begriffe zum Nachschlagen.
---

> Diese Seite wurde mithilfe von KI aus dem Englischen übersetzt. Englisch ist die Quelle.

# Glossar

Begriffe in alphabetischer Reihenfolge. [Was ist hive?](what-is-hive.md) erklärt ihr Zusammenspiel.

- **Bee**: Arbeitsagentin, die cells von der queen erhält.
- **Cell**: Arbeitseinheit, die mit genau einem Commit endet.
- **Comb**: eigener git worktree und Branch einer bee.
- **Digest**: keeper-Nachricht mit mehreren gebündelten Hinweisen.
- **Dormant**: bee, die erst bei Bedarf startet.
- **Forage**: Automatik, bei der die queen leicht rückgängig zu machende Entscheidungen trifft und protokolliert.
- **Harness**: Agentenprogramm einer Sitzung: `omp` oder `agy`.
- **Harvest**: Zusammenfassung der Ereignisse und fertigen cells während deiner Abwesenheit.
- **Herdr**: Terminal-App, die jeden Agenten in einem eigenen Tab ausführt.
- **Hive**: Gesamte Einrichtung eines Projekts mit queen, bees, cells und Konfiguration.
- **hive.yaml**: Datei mit queen, bees und Einstellungen.
- **Keeper**: Hintergrundprozess, der cells verteilt, Commits prüft und die queen informiert.
- **Queen**: Agentensitzung, mit der du sprichst. Sie plant und delegiert.
- **Queen-Wache**: keeper-Prüfung, die eine zu lange selbst arbeitende queen erinnert. [Details](queen-watch.md).
- **Reserve**: Ersatz-bee für cells einer bee mit erschöpftem Kontingent.
- **Schedule**: Zeitplan, nach dem der keeper Nachrichten sendet oder cells hinzufügt.
- **Swarm**: Übergabe von cells an die Reserve bei erschöpftem Kontingent.

Zurück zur [Startseite](index.md).
