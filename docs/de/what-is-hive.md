---
title: Was ist hive?
description: So arbeiten queen, bees, combs und keeper zusammen.
---

> Diese Seite wurde mithilfe von KI aus dem Englischen übersetzt. Englisch ist die Quelle.

# Was ist hive?

hive führt mehrere Coding-Agenten für ein Projekt aus. Du sprichst dabei nur mit einem Agenten. Das Programm `hive` steuert Agenten in [Herdr](https://herdr.dev).

## So funktioniert es

Du startest eine normale Agentensitzung im Projekt und machst sie zur **queen (koordinierende Agentin)**. Sie plant, delegiert und berichtet, schreibt aber keinen Code.

Jede Aufgabe wird zu einer **cell (Arbeitseinheit)**. Die ausführenden Agenten heißen **bees (Arbeitsagenten)**. Die queen weist jeder bee eine cell zu.

Jede bee arbeitet in einem eigenen **comb (Arbeitsbereich)**, einem git worktree auf einem eigenen Branch. So sehen bees nicht die unfertigen Änderungen der anderen.

Der **keeper (Hintergrundwächter)** verteilt cells, prüft Ergebnisse und meldet der queen, wenn Arbeit fertig ist oder stockt. Er erinnert auch eine bee oder queen, die nicht weiterkommt.

Jede fertige cell muss **genau einen Commit** enthalten. Der keeper zählt nach. So lässt sich jede Änderung einzeln prüfen, testen oder zurücknehmen.

```mermaid
flowchart TD
  you([Du]) -->|sprich in deiner Sprache| queen[queen]
  keeper[keeper] -.->|Erinnerungen und Berichte| queen
  queen -->|cell| beeA[bee in comb A]
  queen -->|cell| beeB[bee in comb B]
  keeper -.->|überwacht| beeA
  keeper -.->|überwacht| beeB
  beeA -->|ein Commit| integration([queen integriert in main])
  beeB -->|ein Commit| integration
```

## Ein Ziel, vom Anfang bis zum Ende

Stell dir zwei bees vor: `dev` schreibt Code, `writer` Dokumentation.

> **Du:** Ergänze auf der Rechnungsliste einen CSV-Download und dokumentiere ihn.
>
> **queen:** Ich teile das in drei cells: `dev` erstellt den CSV-Endpunkt, danach den Download-Button. Anschließend dokumentiert `writer` die Funktion.

Die queen erstellt cells mit `hive cell add`. Der keeper startet abhängige cells erst, wenn ihre Voraussetzungen erfüllt sind. Nach Abschluss prüft er den einzelnen Commit und informiert die queen.

Wenn eine bee eine Frage hat, meldet der keeper sie der queen. Sie antwortet selbst oder fragt dich nach deiner Entscheidung.

Die queen prüft die fertigen Commits und integriert angenommene Arbeit in main. Du entscheidest, was gebaut wird, und kannst das Ergebnis prüfen. hive pusht nicht für eine bee.

## Was hive erzwingt

- Eine normale cell ist erst mit genau einem neuen Commit und sauberem Arbeitsbaum fertig.
- `git push` ist in jeder bee-Sitzung gesperrt.
- Bei Stillstand erinnert der keeper die bee zweimal und blockiert dann die cell.

Eine bee ohne comb arbeitet in deinem echten Checkout. Gib jeder programmierenden bee einen comb.

## Weiterlesen

- [Einstieg](get-started.md)
- [Der Alltag](day-to-day.md)
- [Glossar](glossary.md)
