---
title: Nachrichten
description: Bedeutung der hive-Nachrichten und mögliche Reaktionen.
---

> Diese Seite wurde mithilfe von KI aus dem Englischen übersetzt. Englisch ist die Quelle.

# Nachrichten

Der keeper sendet Nachrichten in den Tab der queen. Jede beginnt mit `[hive]`. Meist reagiert die queen darauf. Desktop-Hinweise beginnen mit `hive:`.

`#N` steht für eine cell-Nummer, `BEE` für einen bee-Namen.

- **`[hive] cell #N done (BEE): ...`**: Die cell ist fertig und der keeper hat den Commit geprüft. Die queen prüft und integriert ihn.
- **`[hive] cell #N blocked (BEE): ...`**: Die cell wurde gestoppt. Die Nachricht nennt den Grund.
- **`[hive] cell #N comb_behind (BEE): ...`**: Der comb konnte nicht auf main aktualisiert werden. Frag die queen nach dem Grund.
- **`[hive] digest: N notices (...)`**: Mehrere Hinweise wurden gebündelt. Lies jede Zeile.
- **`[hive] cell #N (BEE) has run ...`**: Die cell dauert länger als üblich. Frag die queen nach dem Stand.
- **`[hive] bee BEE stalled on cell #N ...`**: Der Bildschirm der bee hat sich zehn Minuten nicht geändert.
- **`[hive] queen watch (warm): ...`**: Die queen hat zu lange selbst gearbeitet. Sie soll eine cell delegieren.
- **`[hive] queen watch (burnt): ...`**: Der keeper unterbricht die queen. Sie soll den Rest delegieren. Siehe [Queen-Wache](queen-watch.md).
- **`[hive] schedule #N: ...`**: Eine geplante Nachricht wurde ausgelöst.
- **`[hive] bee BEE asks (cell #N): ...`**: Eine bee wartet auf eine Antwort. Bitte die queen um Klärung.
- **`[hive] bee BEE used 80% of its daily budget ...`**: Die bee nähert sich ihrem Tageslimit.
- **`[hive] cell #N (BEE) held: ...`**: Eine cell wartet wegen des Tageslimits.
- **`[hive] swarm: ...`**: Cells wechseln wegen erschöpften Kontingents zur Reserve-bee.
- **`[hive] signal: ...`**: Eine bee oder die queen hat eine Nachricht gesendet.

## Desktop-Hinweise

- `hive: cell #N blocked`: Die cell wurde gestoppt.
- `hive: bee BEE is waiting for an answer`: Eine bee wartet auf Antwort.
- `hive: decision waiting`: Die queen wartet auf deine Entscheidung.

Weiter: [Probleme lösen](when-things-go-wrong.md).
