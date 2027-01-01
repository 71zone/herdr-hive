---
title: Cuando algo falla
description: Ocho problemas frecuentes y cómo resolverlos.
---

> Esta traducción la hizo una IA a partir de la página en inglés. El inglés es la fuente original.

# Cuando algo falla

Pide primero a la queen que ejecute `hive doctor`. Muestra cada problema y su solución. `hive doctor --fix` solo aplica soluciones seguras.

## Una bee lleva demasiado tiempo inactiva

- **Señal**: `hive status` muestra la bee inactiva, pero su cell sigue en curso.
- **Significado**: la bee se detuvo antes de crear un commit. La keeper la avisa dos veces y después bloquea la cell. Si lleva más de 30 minutos, la bloquea enseguida.
- **Qué hacer**: pide a la queen que lea la conversación con `hive read BEE --plain` y escriba a la bee.

## Una cell está bloqueada

- **Señal**: aparece el mensaje `blocked` o ese estado en `hive cell list`.
- **Significado**: la keeper detuvo la cell. `hive cell show ID` indica el motivo.
- **Qué hacer**: pide a la queen que corrija la causa y ejecute `hive cell resume ID`. Para cerrar la cell, puede usar `hive cell done ID` o `hive cell cancel ID`.

## Un comb está atrasado

- **Señal**: aparece `comb_behind`.
- **Significado**: main tiene commits nuevos, pero hive no puede actualizar el comb porque contiene cambios que main aún no tiene.
- **Qué hacer**: la queen puede integrar o descartar el trabajo anterior y ejecutar `hive comb sync BEE`.

## La queen fue interrumpida

- **Señal**: la queen se detiene y aparece `queen watch (burnt)`.
- **Significado**: hizo 21 llamadas a herramientas seguidas sin crear una cell. No se pierde trabajo.
- **Qué hacer**: deja que delegue en una bee. Consulta [Vigilancia de la queen](queen-watch.md) para ajustar el límite.

## Una bee usa otro modelo

- **Señal**: `hive bee list`, `hive status` o `hive doctor` muestran un modelo distinto al de `hive.yaml`.
- **Significado**: la sesión usa un modelo que no coincide con la configuración. Tras un reinicio, la keeper aplica el modelo de `hive.yaml`.
- **Qué hacer**: pide a la queen que ejecute `hive bee sync BEE`. Reinicia las bees inactivas con el modelo correcto. No detiene a una bee que trabaja.

## Quieres actualizar hive

- **Señal**: `hive status` o `hive up` indica que hay una versión nueva.
- **Significado**: el proceso keeper actual sigue usando la versión anterior tras actualizar el binario.
- **Qué hacer**: pide a la queen que actualice hive y espera a que terminen las cells. Después ejecuta `hive down`. La queen vuelve a ejecutar `hive adopt` y `hive up` para iniciar la nueva versión. Por último, pide que ejecute `hive doctor` para revisar el skill.

## La keeper no funciona

- **Señal**: las cells siguen en `todo` y no llegan mensajes. `hive status`, `hive cell add`, `hive cell list` y `hive doctor` avisan de que la keeper no funciona. Una queen `omp` con la extensión de hive también puede recibir `[hive] the keeper stopped`.
- **Significado**: se detuvo el proceso en segundo plano.
- **Qué hacer**: la queen puede ejecutar `hive doctor --fix` o `hive up --keeper-only`. Ambos inician solo la keeper. `hive up` inicia además todas las bees que no son dormant.

## El ordenador va lento por trabajos pesados

- **Señal**: el ordenador se ralentiza mientras las bees compilan o ejecutan pruebas.
- **Significado**: varias bees compilan y prueban a la vez.
- **Qué hacer**:
  - Pide a las bees que ejecuten solo las pruebas relacionadas con sus cambios. Añade esa regla a `.hive/specs/_common.md`; hive la incluye en cada cell.
  - Usa menos bees. Pide a la queen que marque una bee como inactiva con `hive bee set BEE dormant=true`.

Sigue con [Mensajes](messages.md).