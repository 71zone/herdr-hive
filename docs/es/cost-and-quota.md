---
title: Coste y cuota
description: Reduce el uso de cuota pidiendo ajustes a la queen.
---

> Esta traducción la hizo una IA a partir de la página en inglés. El inglés es la fuente original.

# Coste y cuota

Cada bee es una sesión completa de agente y usa la cuota de tu proveedor. Cuatro bees activas pueden agotar la cuota diaria antes del mediodía.

No tienes que editar archivos. Pide a la queen que cambie y valide los ajustes. Los comandos están al final para quien prefiera editar a mano.

## «Queen, pasa las bees a un modelo más barato»

La mayoría de las cells son pequeñas y claras. Un modelo más barato suele bastar. Mantén el modelo potente para la queen, que planifica y redacta las cells.

> **Tú:** Queen, cambia `dev` y `writer` a un modelo más barato. Deja igual a `reviewer`.
>
> **Queen:** Hecho. `dev` y `writer` usan el nuevo modelo en `hive.yaml`. `writer` estaba inactiva y ya se reinició. `dev` trabaja en #41 y cambiará al terminar.

Una bee conserva el modelo actual durante una cell. Hive no interrumpe el trabajo para cambiarlo.

## «Queen, asigna todas las cells de documentación a `writer`»

La queen puede crear una ruta para asignar siempre el mismo tipo de cell a una bee. Solo indicas el tipo y hive elige a quién enviarla.

> **Tú:** Queen, asigna documentación a `writer` e investigación a `scout`.
>
> **Queen:** He añadido las dos rutas.

## «Queen, limita `dev` a 20 cells al día»

Un presupuesto limita las cells o los minutos de trabajo diarios. La queen recibe un aviso al alcanzar el 80 %. Al llegar al 100 %, las nuevas cells esperan hasta la medianoche local.

> **Tú:** Queen, limita `dev` a 20 cells o 4 horas al día.
>
> **Queen:** Listo. Te avisaré cuando `dev` llegue al 80 %.

Si una cell retenida no puede esperar, pide a la queen que la inicie o la asigne a otra bee. Hive cuenta las cells y el tiempo entre su inicio y fin. No puede ver los tokens, así que el presupuesto es una referencia, no una factura.

## «Queen, avísame cuando termine CI. No lo compruebes continuamente»

Cada comprobación consume cuota. Pide a la queen que la programe. La keeper ejecuta un comando en intervalos y solo avisa cuando cambia el resultado. Sin cambios, no consume cuota de agente.

> **Tú:** Queen, avísame cuando termine CI en main.
>
> **Queen:** La keeper comprobará el resultado cada 10 minutos y me avisará si cambia. Te lo contaré.

También puedes programar un recordatorio a una hora concreta o un informe semanal.

## «Queen, decide qué contexto conservar de cada bee»

Después de cada cell, la bee conserva toda la conversación. Un contexto largo hace que los pasos siguientes sean más lentos y caros. La queen suele decidir si conserva el contexto, lo resume o reinicia la sesión de la bee.

> **Tú:** Queen, decide tú después de cada cell.
>
> **Queen:** Listo. Resumiré el contexto cuando la siguiente cell continúe el mismo trabajo y reiniciaré la bee cuando sea un tema distinto.

## «Queen, dale a `dev` un respaldo con otro proveedor»

Cuando el proveedor agota la cuota de una bee, la keeper pasa sus cells abiertas a la bee de reserva. Déjala inactiva para que no use cuota hasta que haga falta. Elige otro harness o proveedor para evitar el mismo límite.

> **Tú:** Queen, añade una bee agy inactiva como respaldo de `dev`.
>
> **Queen:** He añadido `dev-backup`, con comb propio, harness agy y estado inactivo, como reserva de `dev`.

La bee de respaldo parte del último commit de la anterior. Se pierde cualquier cambio sin commit y la cell se repite desde ese commit. Cuando vuelva la cuota principal, pide a la queen que reactive `dev`.

Hive detecta la cuota agotada a partir del texto del agente. Los patrones de `agy` proceden de una pantalla real; los de `omp` aún no se han verificado con una pantalla real. Si la bee llega al límite y nada cambia, envía a la queen el mensaje del proveedor.

## «Queen, ¿qué hicieron las bees esta semana?»

> **Tú:** Queen, ¿qué hicieron las bees esta semana?
>
> **Queen:** `dev`: 34 cells terminadas, 2 bloqueadas; una suele tardar 9 minutos. `writer`: 12 terminadas. `scout`: 5 terminadas y 4 bloqueadas. Casi todas por tiempo de espera en búsquedas largas. Propongo ampliar el límite de investigación o concretar mejor las instrucciones.

El informe semanal muestra las cells terminadas, bloqueadas y canceladas por bee, su duración habitual y sus commits. Una bee que se bloquea mucho consume cuota sin entregar el trabajo. Conviene solucionar primero esa causa.

## Otras formas de ahorrar

- **Usa menos bees a la vez.** Más bees implican más trabajo paralelo y más cuota por hora. Pide a la queen que deje inactiva una bee que uses poco.
- **Divide las cells.** Una cell pequeña y precisa suele terminar antes y necesita menos intentos. Si la queen crea cells largas, pídele que las divida.
- **Deja que la queen delegue.** El trabajo que hace ella consume el contexto más costoso. La [vigilancia de la queen](queen-watch.md) le recuerda que delegue.

## Editar a mano

Los ejemplos usan `BEE`, `MODEL` e `ID` como valores de sustitución.

| Cambio | Comando |
|---|---|
| Cambiar el modelo | `hive bee set BEE model=MODEL`; después `hive bee sync` |
| Asignar una ruta | `hive config set routes.docs writer` |
| Definir el presupuesto diario | `hive bee set BEE budget.cells_per_day=20` y `hive bee set BEE budget.minutes_per_day=240` |
| Iniciar una cell retenida | `hive cell resume ID` |
| Programar una comprobación | `hive every 10m --when 'gh run list --limit 1 --json conclusion -q .[0].conclusion' --tell queen "CI result changed"` |
| Ver o quitar horarios | `hive schedule list`, `hive schedule rm ID` |
| Dejar que hive gestione el contexto | `hive config set guards.context_default auto` |
| Añadir una bee de reserva inactiva | `hive bee add dev-backup --harness agy --comb --dormant`, y `hive bee set dev reserve=dev-backup` |
| Reactivar una bee tras recuperar la cuota | `hive revive BEE` |
| Ver el informe semanal | `hive report` o `hive report --since 14d` |

`hive bee set` y `hive config set` validan cada cambio con el schema, muestran el diff y no modifican `hive.yaml` si hay errores. Añade `--dry-run` para ver el diff sin aplicarlo.

Sigue con el [glosario](glossary.md).