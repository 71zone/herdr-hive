---
title: Probleme lösen
description: Häufige Probleme erkennen und beheben.
---

> Diese Seite wurde mithilfe von KI aus dem Englischen übersetzt. Englisch ist die Quelle.

# Probleme lösen

Bitte die queen zuerst um eine Prüfung. Sie führt `hive doctor` aus und kann sichere Reparaturen anwenden.

## Eine bee ist zu lange untätig

Zeigt `hive status` eine untätige bee mit laufender cell, soll die queen den Status prüfen. Der keeper erinnert zweimal und blockiert die cell. Nach 30 Minuten blockiert er sie sofort.

## Eine cell ist blockiert

Frag die queen nach dem Grund, behebe ihn und bitte sie, die cell fortzusetzen.

## Ein comb ist veraltet

main enthält neue Commits, die nicht im comb sind. Die queen kann die Änderungen prüfen und den comb synchronisieren.

## Die queen wurde unterbrochen

Nach 21 Tool-Aufrufen ohne cell unterbricht der keeper die queen. Es geht keine Arbeit verloren. Bitte die queen, den Rest zu delegieren.

## Eine bee nutzt das falsche Modell

Bitte die queen, die Einstellung in `hive.yaml` mit dem laufenden Modell zu vergleichen. Eine arbeitende bee wird nicht unterbrochen; eine untätige kann neu gestartet werden.

## hive aktualisieren

Bitte die queen um das Update. Warte auf laufende cells, starte keeper und bees neu und lass `hive doctor` den Stand prüfen.

## Der keeper läuft nicht

`hive status`, `hive cell add` und `hive cell list` warnen, wenn der keeper nicht läuft. Bleiben cells auf `todo` und kommen keine Meldungen, soll die queen `hive doctor --fix` oder `hive up --keeper-only` ausführen. Beide starten nur den keeper; `hive up` startet außerdem alle bees, die nicht dormant sind.

## Der Computer ist langsam

Parallele Builds und Tests belasten den Rechner. Bitte die queen, nur Tests für geänderten Code auszuführen und selten genutzte bees ruhen zu lassen.

Weiter: [Nachrichten](messages.md).
