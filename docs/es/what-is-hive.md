---
title: Qué es hive
description: Cómo colaboran la queen, las bees, los combs y la keeper.
---

> Esta traducción la hizo una IA a partir de la página en inglés. El inglés es la fuente original.

# Qué es hive

Hive te permite coordinar varios agentes de programación en un proyecto mientras hablas con uno solo. Es un pequeño programa de línea de comandos llamado `hive` que controla agentes en las pestañas de [Herdr](https://herdr.dev).

## Cómo funciona

Abres una sesión normal de agente en tu proyecto y la conviertes en la **queen** (agente coordinadora). A partir de ahí, planifica, delega y te informa. No escribe código.

Cada encargo se convierte en una **cell** (unidad de trabajo): un cambio pequeño y claro con título y descripción breve. Los agentes que hacen las cells son las **bees** (agentes trabajadores). Cada bee es una sesión en su propia pestaña de Herdr. La queen decide quién recibe cada cell.

Una bee que escribe código trabaja en su propio **comb** (copia de trabajo aislada): un git worktree del proyecto con su propia rama. Dos bees pueden editar el mismo archivo sin ver los cambios sin terminar de la otra. Ninguna toca tu checkout.

La **keeper** (proceso en segundo plano) es un proceso que `hive` inicia por ti. Asigna cada cell, comprueba el resultado e informa a la queen cuando termina o se atasca. También avisa a una bee que se detiene, bloquea una cell que no avanza y detecta si se agota la cuota del modelo. Incluso recuerda a la queen que delegue en vez de hacer el trabajo. Así, la queen puede centrarse en coordinar y tú decides qué construir.

Cada cell terminada debe quedar en **un solo commit**. La keeper cuenta. Cero commits o tres no cuentan como terminado, así que la bee debe corregirlo. De este modo, cada cambio queda separado y puedes leerlo, probarlo o revertirlo.

```mermaid
flowchart TD
  you([Tú]) -->|hablas en tu idioma| queen[Queen]
  keeper[Keeper] -.->|avisos e informes| queen
  queen -->|cell| beeA[Bee A en su comb]
  queen -->|cell| beeB[Bee B en su comb]
  keeper -.->|vigila| beeA
  keeper -.->|vigila| beeB
  beeA -->|un commit| integration([La queen integra en main])
  beeB -->|un commit| integration
```

## De un objetivo a un resultado

Imagina que tu hive tiene dos bees: `dev` escribe código y `writer` prepara documentación. Cada una tiene su comb.

> **Tú:** Los clientes quieren descargar sus facturas como CSV. Añade un botón de descarga a la lista de facturas y documéntalo.
>
> **Queen:** Lo dividiré en tres cells:
> - #21 para `dev`: añadir un endpoint de exportación CSV con una prueba.
> - #22 para `dev`, después de #21: añadir el botón a la lista.
> - #23 para `writer`, después de #22: añadir una sección «Exportar a CSV» a la guía.
>
> Empezamos.

La queen crea cada cell con `hive cell add`. La keeper asigna #21 a `dev` enseguida. #22 y #23 esperan a que terminen las cells previas.

Cuando `dev` termina #21, la keeper comprueba que su comb contiene exactamente un commit nuevo y ningún cambio pendiente. Después avisa a la queen:

```text
[hive] cell #21 done (dev): 4f1c2ab feat: add csv export endpoint
```

La queen te cuenta el resultado con palabras sencillas y empieza la siguiente cell. Si `dev` pregunta, por ejemplo, «¿el CSV usa comas o punto y coma?», la keeper detecta que espera y avisa a la queen. Ella responde con la información del proyecto o te pregunta.

Al final hay tres commits en dos ramas, uno por cell. La queen revisa e integra en main el trabajo aceptado. Tú decides qué construir y puedes comprobar cada resultado. Hive no hace push por las bees.

## Lo que hive impone y lo que solo pide

El programa aplica algunas reglas estrictas:

- Una cell solo termina con exactamente un commit nuevo y un árbol de trabajo limpio. La excepción es una cell marcada «no commit», como una auditoría que solo entrega un informe.
- `git push` está bloqueado en todas las pestañas de las bees.
- Si una bee se detiene, la keeper la avisa dos veces y después bloquea la cell e informa a la queen.

Otras reglas solo aparecen en las instrucciones de la bee: permanecer en su comb, no tocar secretos y no desplegar. Los agentes omiten por defecto las solicitudes de permiso, así que usa hive en proyectos en los que confías.

Una bee sin comb trabaja en tu checkout real. Hive ejecuta allí una sola cell a la vez y avisa a la queen. Asigna un comb a cada bee que programe.

## Siguiente

- Configura tu hive: [Primeros pasos](get-started.md).
- Mira cómo es una jornada: [El día a día](day-to-day.md).
- Busca una palabra en el [glosario](glossary.md).