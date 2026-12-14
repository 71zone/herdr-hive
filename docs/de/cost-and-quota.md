---
title: Kosten und Kontingent
description: Weniger Kontingent verbrauchen, indem du die queen bittest.
---

> Diese Seite wurde mithilfe von KI aus dem Englischen übersetzt. Englisch ist die Quelle.

# Kosten und Kontingent

Jede bee ist eine eigene Agentensitzung und verbraucht dein Anbieter-Kontingent. Bitte die queen, Einstellungen anzupassen.

## Ein günstigeres Modell verwenden

> „queen, stelle `dev` und `writer` auf ein günstigeres Modell. Lass den reviewer unverändert.“

Eine arbeitende bee behält ihr Modell bis zum Ende der cell. Eine untätige bee startet die queen mit dem neuen Modell.

## Arbeit routen

> „queen, weise alle docs-cells `writer` und research-cells `scout` zu.“

Die queen richtet Routen nach cell-Art ein.

## Tageslimit setzen

> „queen, begrenze `dev` auf 20 cells oder vier Stunden pro Tag.“

Bei 80 Prozent gibt es eine Meldung. Bei 100 Prozent warten neue cells bis Mitternacht vor Ort. Das ist eine grobe Grenze, keine Tokenabrechnung.

## Prüfungen planen

> „queen, sag mir Bescheid, wenn CI fertig ist. Prüfe nicht ständig nach.“

Der keeper prüft nach Zeitplan und weckt die queen nur bei geändertem Ergebnis. Bitte auch um Erinnerungen oder Wochenberichte.

## Kontext der bees verwalten

> „queen, verwalte den Kontext der bees nach jeder cell automatisch.“

Die queen lässt verwandte Arbeit zusammenfassen und startet für andere Arbeit eine frische Sitzung.

## Reserve-bee hinzufügen

> „queen, richte für `dev` eine ruhende Reserve bei einem anderen Anbieter ein.“

Bei erschöpftem Kontingent übergibt der keeper offene cells an die Reserve. Nicht gespeicherte Änderungen gehen verloren; die Arbeit startet beim letzten Commit neu.

## Wochenbericht abrufen

> „queen, wie lief die Arbeit der bees diese Woche?“

Der Bericht zeigt fertige, blockierte und abgebrochene cells, typische Dauer und Commits.

## Edit by hand

Die queen verwendet dafür diese Befehle.

| Einstellung | Befehl |
|---|---|
| Modell | `hive bee set BEE model=MODEL` |
| Route | `hive config set routes.docs writer` |
| Tageslimit | `hive bee set BEE budget.cells_per_day=20` |
| Zeitprüfung | `hive every 10m --when 'COMMAND' --tell queen "TEXT"` |
| Kontext automatisch verwalten | `hive config set guards.context_default auto` |
| Reserve-bee | `hive bee add NAME --harness agy --comb --dormant` |
| Wochenbericht | `hive report --since 7d` |

Weiter: [Glossar](glossary.md).
