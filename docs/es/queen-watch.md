---
title: Vigilancia de la queen
description: Por qué la keeper avisa a la queen cuando hace demasiado trabajo.
---

> Esta traducción la hizo una IA a partir de la página en inglés. El inglés es la fuente original.

# Vigilancia de la queen

La queen debe planificar y asignar trabajo a las bees, no hacerlo ella misma. La vigilancia de la queen ayuda a que siga esta regla.

## Cómo funciona

La keeper cuenta las llamadas consecutivas a herramientas que hace la queen sin crear una cell. Una llamada es una acción del agente, como leer un archivo o ejecutar un comando.

- **Warm**: tras 6 llamadas, la keeper recuerda a la queen que delegue.
- **Burnt**: tras 21 llamadas, la keeper la interrumpe con Escape y le pide que delegue el resto.

Cada aviso también indica qué bees están inactivas. La keeper envía cada nivel una vez por serie de llamadas y espera al menos 5 minutos antes de repetirlo.

## Por qué existe

El trabajo que hace la queen consume su contexto y su cuota. Un contexto largo vuelve más lentos y menos precisos sus siguientes pasos. Una bee trabaja en su propio comb y crea un commit que la keeper comprueba.

## Qué hace la queen

La queen crea una cell con `hive cell add` y espera el aviso de finalización. No necesitas ejecutar este comando.

## Qué reinicia el contador

- Un comando del flujo de cells, como `hive cell`, `hive tell`, `hive answer`, `hive keep`, `hive compact`, `hive reset`, `hive signal` o `hive schedule`.
- Un mensaje tuyo a la queen.

Los mensajes de la keeper no reinician el contador. `wait`, `todo`, `retain`, `recall` y `reflect` no cuentan.

## Relajar el límite

Pide a la queen que cambie `guards.queen_watch` en `hive.yaml`:

```yaml
guards:
  queen_watch:
    warm_after: 10
    burnt_after: 40
    burnt_action: notify
```

`mode: log` solo registra un evento, sin avisar. `mode: off` desactiva la vigilancia.

La queen puede ejecutar `hive config check` para validar el cambio. `hive doctor` muestra los valores y el contador actual.

## Preguntas frecuentes

- **¿La interrupción pierde trabajo?** No. La sesión, los archivos y las cells permanecen.
- **¿La vigilancia observa a las bees?** No. Solo observa a la queen.
- **¿Funciona con cualquier harness?** No. Solo con una queen `omp`.
- **¿Puede repetirse el aviso?** Sí, al empezar otra serie y tras esperar al menos 5 minutos.
- **¿La keeper envía lo que escribió la queen?** No. Solo incluye recuentos y nombres de bees.

Sigue con [Cuando algo falla](when-things-go-wrong.md).