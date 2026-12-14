---
title: Der Alltag
description: Ein normaler Arbeitstag mit deiner queen.
---

> Diese Seite wurde mithilfe von KI aus dem Englischen übersetzt. Englisch ist die Quelle.

# Der Alltag

Jeden Tag sprichst du nur mit der queen, in deiner Sprache. Sie gibt cells an die bees weiter. So kannst du dich auf die Ziele konzentrieren.

## Arbeit übergeben

> **Du:** Vor dem Release: Leere Namen im Formular ablehnen, die letzten Änderungen dokumentieren und den neuen Zahlungscode prüfen.
>
> **queen:** Ich erstelle drei cells. `dev` korrigiert das Formular, `writer` aktualisiert das Änderungsprotokoll und `reviewer` schreibt einen Bericht.

Bees sehen den Chat zwischen dir und der queen nicht. Sie brauchen eine klare Beschreibung. Bei Unklarheiten fragt die queen zuerst nach.

## Wenn eine bee etwas braucht

Bleibt eine bee mit einer Frage stehen, meldet der keeper das der queen. Sie antwortet selbst oder fragt dich nach einer Entscheidung und nennt ihre Empfehlung.

Eine bee kann der queen auch selbst eine Nachricht senden, etwa wenn Tests bereits vor der Änderung fehlschlugen.

## Fortschritt verfolgen

Öffne den Herdr-Tab einer bee, wenn du die Arbeit sehen möchtest. Du kannst auch die queen nach dem Stand fragen, direkt mit einer bee sprechen oder die queen bitten, etwas mit einer bee zu klären.

## Wenn die Arbeit zurückkommt

Der keeper prüft einen Commit, einen sauberen Arbeitsbaum und dass nichts gepusht wurde. Die queen prüft fertige Commits und integriert angenommene Arbeit in main. Du kannst das Ergebnis prüfen und das nächste Ziel auswählen.

Wenn eine cell stockt, erinnert der keeper die bee zweimal und blockiert sie dann. Die queen erklärt den Grund und schlägt die nächsten Schritte vor.

## Nach einer Pause

Nach einem Neustart öffnest du im Projekt eine `omp`-Sitzung und sagst: „Mach diese Sitzung zur queen.“ Sie nimmt die vorhandene Konfiguration wieder auf.

## Edit by hand

Diese Befehle führt normalerweise die queen aus.

| Befehl | Bedeutung |
|---|---|
| `hive status` | Zeigt bees und aktuelle cells. |
| `hive read BEE --plain` | Zeigt das letzte Gespräch einer bee. |
| `hive tell BEE "TEXT"` | Sendet einer bee eine Nachricht. |
| `hive answer ID CHOICE` | Beantwortet eine offene Entscheidung. |
| `hive forage on` / `off` | Schaltet automatische Entscheidungen um. |
| `hive harvest` | Fasst die Ereignisse deiner Abwesenheit zusammen. |
| `hive doctor` | Zeigt Probleme und mögliche Reparaturen. |

Weiter: [Nachrichten](messages.md) und [Probleme lösen](when-things-go-wrong.md).
