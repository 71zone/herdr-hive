---
title: Einstieg
description: Voraussetzungen, Installation von hive und deine erste queen.
---

> Diese Seite wurde mithilfe von KI aus dem Englischen übersetzt. Englisch ist die Quelle.

# Einstieg

## Was du brauchst

- macOS oder Linux auf arm64 oder amd64.
- [Herdr](https://herdr.dev), die Terminal-App für Agenten. hive braucht Herdr, um Agenten zu starten und zu steuern.
- `git` und ein Projekt mit mindestens einem Commit.
- Ein Agenten-Harness. hive funktioniert am besten mit `omp`. Auch `agy` funktioniert, aber mit weniger Funktionen.
- Kontingent bei deinem Modellanbieter. Jede bee nutzt eine eigene Agentensitzung.

## hive installieren

Nutze die Installationsmethode aus der README. Der Installer kann hive und den Skill für `omp` einrichten.

## Eine Sitzung zur queen machen

Öffne das Projekt in Herdr und starte eine Agentensitzung. Sag ihr:

> „Mach diese Sitzung zur queen.“

Der Skill führt `hive adopt` aus und richtet das Projekt ein. Nenne der queen dein erstes Ziel. Verfolge den Fortschritt im Chat mit ihr.

> **Du:** Zeige Rechnungsdaten im Format 2026-12-14 und ergänze einen Test.
>
> **queen:** Ich gebe `dev` eine cell. Ich melde mich, wenn sie fertig ist.

Du kannst eine bee beobachten, musst es aber nicht. Die queen prüft fertige Arbeit und integriert sie in main. Du entscheidest, was gebaut wird, und kannst das Ergebnis prüfen.

## Edit by hand

Normalerweise verwaltet die queen die Konfiguration. Ein minimales Beispiel für `hive.yaml`:

```yaml
project: sample
bees:
  dev:
    harness: omp
    comb: true
```

Weiter: [Der Alltag](day-to-day.md).
