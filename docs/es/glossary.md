---
title: Glosario
description: Consulta alfabética de los términos de hive.
---

> Esta traducción la hizo una IA a partir de la página en inglés. El inglés es la fuente original.

# Glosario

Los términos de hive en orden alfabético. [Qué es hive](what-is-hive.md) explica cómo se relacionan.

- **Bee (agente trabajador)**: agente en su propia pestaña de Herdr. Recibe una cell cada vez.
- **Cell (unidad de trabajo)**: encargo pequeño que termina en un solo commit. Sus estados son `todo`, `running`, `done`, `blocked` y `cancelled`.
- **Comb (copia de trabajo aislada)**: git worktree del proyecto en una rama propia `hive/<bee>-<time>`.
- **Digest**: mensaje de la keeper que reúne avisos recibidos en poco tiempo.
- **Dormant (inactiva)**: bee que no arranca con el hive y solo se inicia cuando hace falta, por ejemplo como reserva.
- **Forage**: modo automático. La queen decide cuestiones fáciles de revertir y registra sus decisiones.
- **Harness**: programa de agente de una sesión: `omp` o `agy`.
- **Harvest**: resumen de lo ocurrido en tu ausencia: lo que espera, las decisiones de forage y las cells terminadas o bloqueadas.
- **Herdr**: aplicación de terminal que ejecuta cada agente en una pestaña. Hive la necesita.
- **Hive**: configuración completa de un proyecto: queen, bees, cells y el archivo `hive.yaml`.
- **hive.yaml**: archivo que enumera la queen, las bees y la configuración. La queen lo modifica por ti.
- **Keeper (proceso en segundo plano)**: proceso que asigna cells, comprueba commits, avisa a las bees atascadas e informa a la queen.
- **Queen (agente coordinadora)**: sesión con la que hablas. Planifica, redacta las cells y las asigna a las bees. No escribe código.
- **Queen watch**: control de la keeper que avisa cuando una queen tarda demasiado en delegar. Consulta [Vigilancia de la queen](queen-watch.md).
- **Reserve**: bee de respaldo que recibe las cells de otra cuando se agota su cuota.
- **Schedule**: temporizador de la keeper para enviar un mensaje o crear una cell sin comprobaciones constantes del agente.
- **Swarm**: traslado de cells de una bee sin cuota a su bee de reserva.

Vuelve a la [página inicial](index.md).