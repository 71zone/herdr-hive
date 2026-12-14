---
title: hive
description: Guías de uso y referencia técnica de hive.
layout: home
hero:
  name: hive
  text: Habla con una queen. El equipo hace el trabajo.
  tagline: Hablas con una queen (agente coordinadora). Divide tu objetivo en cells (unidades de trabajo) y las asigna a bees (agentes trabajadores), cada uno con su propio comb (copia de trabajo aislada). Cada cell termina en un solo commit.
  actions:
    - theme: brand
      text: Primeros pasos
      link: /es/get-started
    - theme: alt
      text: Qué es hive
      link: /es/what-is-hive
features:
  - title: Una queen al mando
    details: Defines objetivos y respondes preguntas en un chat, con tus propias palabras. La queen planifica, elige a las bees y te informa.
  - title: Cada cell termina en un commit
    details: Una cell solo termina cuando su bee crea un commit y deja limpio el árbol de trabajo. La queen revisa e integra el trabajo aceptado. Tú puedes comprobar el resultado.
  - title: Las bees trabajan por separado
    details: Cada bee programa en su propio comb, un git worktree en su propia rama. Así no modifica los archivos de otras bees. `git push` está bloqueado en las pestañas de las bees.
  - title: La keeper vigila
    details: Un proceso keeper (proceso en segundo plano) avisa a las bees que se detienen, bloquea cells sin avance y reasigna trabajo cuando se agota la cuota.
---

> Esta traducción la hizo una IA a partir de la página en inglés. El inglés es la fuente original.

## La idea en un minuto

Un agente de programación funciona mejor con una tarea pequeña y clara. Un objetivo impreciso o demasiados encargos a la vez pueden desviarlo.

Hive convierte esa idea en un método. Hablas con una sesión de agente, la queen. Divide tu objetivo en cells y las asigna a bees en sus propias pestañas de [Herdr](https://herdr.dev). La keeper inicia cada cell, comprueba el commit e informa a la queen.

Así puede ser una jornada:

> **Tú:** La página de facturas muestra las fechas como 14/12/26. Cámbialas a 2026-12-14 en todas partes y añade una prueba.
>
> **Queen:** Dos cells: #14 para `dev`, para cambiar el formato y añadir la prueba; #15 para `writer`, para actualizar las capturas de la guía después de #14.

Después, la queen te confirma que ambas terminaron y te indica sus commits.

## Qué leer después

1. [Qué es hive](what-is-hive.md): cómo trabajan juntas la queen, las bees y la keeper.
2. [Primeros pasos](get-started.md): qué necesitas y tu primera hora con una queen.
3. [El día a día](day-to-day.md): cómo es una jornada normal.
4. [Coste y cuota](cost-and-quota.md): cómo reducir el gasto al hablar con la queen.

Si algo parece extraño, consulta [Mensajes](messages.md) y [Cuando algo falla](when-things-go-wrong.md). El [glosario](glossary.md) sirve para buscar términos.

La [referencia técnica](../tech/index.md) solo está disponible en inglés. Consúltala si quieres cambiar o ampliar hive.