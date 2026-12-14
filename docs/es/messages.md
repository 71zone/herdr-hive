---
title: Mensajes
description: Qué significa cada mensaje de hive y cómo actuar.
---

> Esta traducción la hizo una IA a partir de la página en inglés. El inglés es la fuente original.

# Mensajes

La keeper envía mensajes a la pestaña de la queen. Cada uno empieza por `[hive]`. Normalmente, la queen se ocupa de ellos. Puedes leerlos para ver qué ocurre. Algunos también aparecen como notificaciones con el prefijo `hive:`.

En esta lista, `#N` es el número de una cell y `BEE` el nombre de una bee.

- **`[hive] cell #N done (BEE): ...`**: la bee terminó y la keeper aceptó su commit. La queen revisa e integra el trabajo aceptado.
- **`[hive] cell #N blocked (BEE): ...`**: la cell se detuvo. El mensaje explica por qué. Pregunta a la queen cómo resolverlo.
- **`[hive] cell #N comb_behind (BEE): ...`**: el comb no tiene los últimos commits de main y hive no puede actualizarlo. La queen resolverá el trabajo antiguo de la bee.
- **`[hive] digest: N notices (...)`**: la keeper reunió varios avisos en un mensaje. Cada línea sigue siendo un aviso independiente.
- **`[hive] cell #N (BEE) has run ...`**: la cell tarda más de lo normal. Pide a la queen que revise la bee.
- **`[hive] bee BEE stalled on cell #N ...`**: la pantalla de la bee no cambió en 10 minutos. La queen puede revisarla y escribirle.
- **`[hive] queen watch (warm): ...`**: la queen hizo 6 llamadas a herramientas sin crear una cell. Debe delegar el trabajo.
- **`[hive] queen watch (burnt): ...`**: hizo 21 llamadas sin crear una cell. La keeper la interrumpe y le pide que delegue. Consulta [Vigilancia de la queen](queen-watch.md).
- **`[hive] schedule #N: ...`**: se ha enviado el mensaje de un horario creado por ti o por la queen. Sigue sus indicaciones.
- **`[hive] bee BEE asks (cell #N): ...`**: la bee espera una respuesta. La queen responde o te consulta.
- **`[hive] bee BEE used 80% of its daily budget ...`**: la bee se acerca al límite diario. No hace falta actuar.
- **`[hive] cell #N (BEE) held: ...`**: la bee alcanzó su límite diario. Las nuevas cells esperan hasta medianoche. Pregunta a la queen si quieres actuar antes.
- **`[hive] bee BEE finished cell #N. Decide before its next cell: ...`**: la queen debe decidir si conserva, resume o reinicia el contexto de la bee.
- **`[hive] swarm: ...`**: una bee agotó su cuota y sus cells pasan a la bee de reserva. No suele requerir acción.
- **`[hive] signal: ...`**: una bee o la queen envió una nota. Léela.

## Notificaciones del escritorio

- `hive: cell #N blocked`: equivale al aviso de cell bloqueada.
- `hive: bee BEE is waiting for an answer`: una bee espera una respuesta.
- `hive: decision waiting`: la queen necesita que decidas. Respóndele en el chat.

Sigue con [Cuando algo falla](when-things-go-wrong.md).