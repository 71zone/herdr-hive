---
title: Primeros pasos
description: Requisitos, instalación de hive y primera hora con la queen.
---

> Esta traducción la hizo una IA a partir de la página en inglés. El inglés es la fuente original.

# Primeros pasos

Esta guía te lleva desde cero hasta un hive en marcha con una queen y dos bees. Después, podrás asignar tu primer objetivo. Reserva unos quince minutos. La mayor parte consiste en responder a la queen.

## Qué necesitas

- **macOS o Linux**, arm64 o amd64.
- **[Herdr](https://herdr.dev)**, la aplicación de terminal que ejecuta cada agente en su propia pestaña. Hive la necesita para iniciar, leer y avisar a los agentes. La queen también debe ejecutarse en Herdr.
- **git** y un proyecto git con al menos un commit. Las bees trabajan en git worktrees, que necesitan un commit inicial.
- **Un harness de agente; recomendamos `omp`**. El harness ejecuta cada sesión de agente. Hive admite `omp` y `agy` (Antigravity CLI), pero funciona mejor con `omp`. `agy` tiene menos funciones:
  - La vigilancia de la queen solo funciona con una queen `omp`.
  - Hive solo detecta el modelo real de una bee en una sesión `omp`. Con `agy`, confía en el modelo de inicio y no detecta los cambios de modelo.
  - Solo `omp` permite leer la última respuesta de una bee con `hive read BEE --last-message` y definir su nivel de razonamiento con `--thinking`.
- **Cuota del proveedor de modelos**. Cada bee es una sesión completa y consume la cuota de tu plan. Consulta [Coste y cuota](cost-and-quota.md) para reducir el uso.

Una combinación habitual es una queen y varias bees `omp`, más una bee `agy` inactiva como respaldo.

## Instalar hive

Ejecuta una vez este comando en un terminal:

```sh
curl -fsSL https://raw.githubusercontent.com/71zone/herdr-hive/main/install.sh | sh -s -- --skill omp
```

Instala `hive` en `~/.local/bin` y el skill de hive para `omp`. El skill enseña a una sesión de agente a ser queen. No necesitas aprender los comandos de `hive`; los ejecuta la queen.

## Convertir una sesión en queen

1. Abre Herdr y una sesión `omp` en la carpeta del proyecto. Elige un modelo potente: la queen planifica el trabajo y conserva el modelo con el que la iniciaste.
2. Di al agente: **«convierte esta sesión en la queen»**.

La queen comprueba que está en Herdr y que encuentra `hive`, y prepara el proyecto. Crea `hive.yaml` con la configuración y `.hive/` para compartir especificaciones, informes y notas. Añade `.hive/` a `.gitignore`; verás ese pequeño cambio en git.

## Elige las bees

La queen te hace unas preguntas, normalmente en uno o dos formularios con sugerencias:

> **Queen:** ¿Qué bees necesita este proyecto?
>
> **Tú:** Una para programar y otra para la documentación. Ambas con omp. Añade una bee agy de respaldo para la programadora si se agota la cuota de omp.
>
> **Queen:** El plan:
> - `dev`: omp, comb propio, respaldo `dev-backup`.
> - `writer`: omp, comb propio.
> - `dev-backup`: agy, comb propio e inactiva hasta que `dev` se quede sin cuota.
>
> Forage, el modo automático para decisiones pequeñas y reversibles: ¿activado o desactivado?
>
> **Tú:** Desactivado por ahora.

La queen guarda las bees en `hive.yaml`, valida el archivo y arranca el hive. Herdr abre una pestaña para cada bee activa. La queen muestra una tabla con el estado y la rama de cada una.

Piensa bien estas opciones:

- **Con comb o sin él.** Asigna un comb a cada bee que programe. Una bee sin comb trabaja en tu checkout, donde solo puede ejecutarse una cell a la vez.
- **Un respaldo con otro harness.** Si el proveedor agota la cuota, la keeper mueve las cells abiertas al respaldo, que continúa desde el último commit. Si ambas bees usan el mismo proveedor, la misma cuota puede detenerlas.
- **Inactiva.** Una bee inactiva no consume cuota hasta que se necesita.

## Tu primer objetivo

Explica lo que quieres con tus propias palabras:

> **Tú:** La página de facturas muestra fechas como 12/14/26. Cámbialas a 2026-12-14 y añade una prueba.
>
> **Queen:** Una cell para `dev`: cambiar el formato de fecha de la página de facturas y añadir una prueba. Número #1.

Puedes abrir la pestaña `dev` para ver cómo lee archivos, ejecuta pruebas y crea un commit. No hace falta que la vigiles. Cuando termina, la keeper avisa a la queen, que te responde:

> **Queen:** #1 ha terminado. `dev` creó un commit `fix: show invoice dates as YYYY-MM-DD` en la rama `hive/dev-20261214-101500`. Las pruebas pasan. ¿Quieres revisar el resultado o asignar lo siguiente?

La queen revisa e integra el commit en main. Tú puedes comprobar el resultado y elegir el próximo objetivo. No se ha hecho push.

## Si algo no arranca

Pregunta a la queen: «Algo no parece funcionar. ¿Puedes comprobarlo?». Ejecutará `hive doctor`, que muestra los problemas y sus soluciones seguras. Consulta [Cuando algo falla](when-things-go-wrong.md).

## Editar a mano

Si prefieres editar la configuración, `hive.yaml` enumera la queen, las bees y sus opciones:

```yaml
repo: .
bees:
  dev:
    harness: omp
    comb: true
  writer:
    harness: omp
    comb: true
```

La queen puede crear y validar este archivo por ti. Después, sigue con [El día a día](day-to-day.md).