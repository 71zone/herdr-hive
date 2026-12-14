---
title: El día a día
description: Trabaja cada día hablando con la queen.
---

> Esta traducción la hizo una IA a partir de la página en inglés. El inglés es la fuente original.

# El día a día

Cada día solo tienes que hablar con la queen en tu idioma. Ella divide tus objetivos en cells y las asigna a las bees. Si una bee necesita ayuda, avisa a la queen. Esta es tu sesión principal, así que tú solo decides qué construir. La queen revisa e integra el trabajo terminado. Puedes comprobar los resultados.

## Asignar trabajo

Habla con la queen como con una compañera que conoce el proyecto:

> **Tú:** Antes del lanzamiento: el formulario de registro acepta nombres vacíos, faltan los cambios de la semana pasada en el registro y quiero que alguien revise el nuevo código de pagos.
>
> **Queen:** Tres cells:
> - #31 para `dev`: rechazar nombres vacíos y añadir una prueba.
> - #32 para `writer`: añadir los cambios de la semana pasada al registro.
> - #33 para `reviewer`: revisar el código de pagos y escribir un informe, sin commit.
>
> Cada bee tiene su comb; las tres empiezan ahora. Te avisaré cuando terminen.

La queen escribe instrucciones claras porque las bees no ven vuestro chat. Si falta información, te pregunta primero.

## Cuando una bee necesita ayuda

Las bees no te preguntan directamente. Si una se detiene para preguntar, la keeper avisa a la queen. Ella responde si la información está en el proyecto. Si necesita tu criterio, te presenta las opciones, su significado y su recomendación:

> **Queen:** `dev` pregunta qué hacer con un nombre que solo contiene espacios. Puede rechazarlo como vacío o quitar los espacios y aceptar el resto. Recomiendo rechazarlo para mantener el mismo criterio que en el campo de correo. Es fácil cambiarlo después.
>
> **Tú:** Recházalo.
>
> **Queen:** De acuerdo, `dev` continúa.

Una bee también puede enviar una nota a la queen, por ejemplo: «Las pruebas ya fallaban en main antes de mi cambio». Ella la lee y decide qué hacer.

Si no estás en tu mesa, hive puede mostrarte una notificación cuando una cell se bloquea o necesita que decidas.

## Seguir a una bee

Cada bee tiene su propia pestaña en Herdr. Puedes abrirla para ver cómo lee archivos, ejecuta pruebas y crea commits. O puedes preguntar a la queen:

> **Tú:** ¿Qué está haciendo `dev`?
>
> **Queen:** Está con #31. Ha cambiado la validación del formulario y ejecuta las pruebas de registro.

También puedes escribir en la pestaña de una bee. Responderá como cualquier agente. La cell debe acabar con un solo commit; mantén breve lo que añadas. Si hace falta una conversación larga, pide a la queen que hable con la bee y te transmita la respuesta. Así mantiene la decisión en su contexto.

## Cuando vuelve el trabajo

Antes de marcar una cell como terminada, la keeper comprueba que haya un commit nuevo, no queden cambios pendientes y no se haya hecho push. Entonces la queen te informa:

> **Queen:** #31 ha terminado: un commit en la rama de `dev`. #32 también terminó. #33 sigue en curso.

La queen revisa e integra en main cada cambio aceptado. Puedes comprobar los resultados y decidir qué construir después. El push depende de ti: las bees no pueden hacerlo y la queen tampoco lo hace sin que se lo pidas.

Si una cell se atasca, la keeper avisa a la bee dos veces y luego la bloquea. La queen te explica el motivo y propone reanudarla, cambiarla o cerrarla.

## Ausentarte un tiempo

Antes de una pausa larga, puedes decir: «Queen, activa forage». Mientras está activo, la queen decide las cuestiones fáciles de revertir y anota cómo deshacer cada decisión. Las decisiones irreversibles, como borrar datos o cambiar la tecnología, esperan a que vuelvas.

Al volver, pregunta:

> **Tú:** Ya he vuelto. ¿Qué ha pasado?
>
> **Queen:** Hay una decisión pendiente: `dev` quiere cambiar el nombre de la columna `user_name`; no la he decidido. Mientras no estabas elegí la opción b para la pregunta del calendario; se deshace con ese commit. Las cells #34 a #37 terminaron y #38 se bloqueó por una prueba que falla en main.

## Empezar otro día

La queen, las bees y la keeper siguen mientras Herdr y tu ordenador estén activos. Tras reiniciar, abre una sesión `omp` en el proyecto y di «convierte esta sesión en la queen». Retomará `hive.yaml`, iniciará la keeper y las bees, y reutilizará sus combs. Una cell que estaba en curso puede quedar bloqueada; pide a la queen que la reanude.

Si la queen trabaja demasiado en vez de delegar, la keeper se lo recuerda. Consulta [Vigilancia de la queen](queen-watch.md).

## Comandos que ejecuta la queen por ti

| Comando | Qué hace |
|---|---|
| `hive status` | Muestra las bees y las cells recientes. |
| `hive read BEE --plain` | Lee la conversación reciente de una bee. |
| `hive tell BEE "TEXT"` | Envía un mensaje a una bee. |
| `hive answer ID CHOICE` | Responde a una decisión pendiente. |
| `hive forage on` / `off` | Activa o desactiva el modo automático. |
| `hive harvest` | Resume lo ocurrido durante tu ausencia. |
| `hive doctor` | Enumera problemas y cómo solucionarlos. |

`hive help` muestra todos los comandos.

Sigue con [Mensajes](messages.md) y [Cuando algo falla](when-things-go-wrong.md).