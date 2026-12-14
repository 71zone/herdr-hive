---
title: Queen-Wache
description: Wie der keeper eine queen erinnert, die zu viel selbst erledigt.
---

> Diese Seite wurde mithilfe von KI aus dem Englischen übersetzt. Englisch ist die Quelle.

# Queen-Wache

Die queen soll planen und Arbeit an bees übergeben. Der keeper prüft, ob sie sich daran hält.

## So funktioniert es

Der keeper zählt aufeinanderfolgende Tool-Aufrufe ohne neue cell.

- **Warm**: Nach 6 Aufrufen erinnert er die queen einmal ans Delegieren.
- **Burnt**: Nach 21 Aufrufen unterbricht er sie mit Escape und verlangt, den Rest abzugeben.

Pro Folge sendet jede Stufe nur eine Nachricht, mit mindestens fünf Minuten Abstand.

## Warum es das gibt

Eigene Arbeit verbraucht das Kontingent und den Kontext der queen. Ein voller Kontext macht Antworten langsamer und ungenauer. Eine bee arbeitet im eigenen comb. Der keeper prüft ihren Commit.

## Einstellungen ändern

Ändere `guards.queen_watch` in `hive.yaml`:

```yaml
guards:
  queen_watch:
    warm_after: 10
    burnt_after: 40
    burnt_action: notify
```

`mode: log` protokolliert Ereignisse ohne Nachricht. `mode: off` schaltet die Wache aus. Danach kann die queen `hive config check` ausführen.

## Häufige Fragen

- Geht Arbeit durch eine Unterbrechung verloren? Nein. Sitzung, Dateien und cells bleiben erhalten.
- Überwacht die Wache bees? Nein, nur die queen.
- Funktioniert sie mit jedem Harness? Nein, nur mit einer `omp`-queen.
- Sendet der keeper den Text der queen? Nein, nur Zähler und bee-Namen.
