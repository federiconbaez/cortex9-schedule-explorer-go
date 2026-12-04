# CONTRATO — cortex9-schedule-explorer-go (`schedx`)

## Dolor
Los bugs de concurrencia que no son *data races* (deadlocks por orden de locks, check-then-act bajo mutex,
cierres dobles de canales, `WaitGroup.Add` en el lugar equivocado, goroutines que quedan colgadas) no los ve `-race`
y aparecen una vez cada mil corridas en CI. Cuando aparecen, no se pueden reproducir.

## Mecanismo
1. **Reescritura** (adaptador): `schedx test PKG` reescribe el paquete y sus tests en un *overlay* de `go test`
   (los archivos del usuario no se tocan). Reemplaza `sync.Mutex`, `sync.RWMutex`, `sync.WaitGroup`, `sync.Once`,
   canales (`make`, `<-`, `close`, `range`, `select`, `len`, `cap`), `go` y `time.Sleep` por primitivas controladas,
   y envuelve cada `TestXxx` en una exploración. Lo que no puede controlar (`sync.Cond`, `sync.OnceFunc`, canales
   creados fuera del paquete como `time.After` o `ctx.Done()`, `t.Parallel`) se rechaza con la posición, sin
   reescribir a medias. `sync/atomic` se permite pero no es punto de planificación.
2. **Runtime** (adaptador): corre una sola goroutine por vez; en cada operación de sincronización le pregunta al
   dominio a quién le toca entre las goroutines habilitadas.
3. **Dominio (puro)**: política **PCT** (Burckhardt et al., 2010) de profundidad `d`: prioridades aleatorias distintas
   al crear cada goroutine y `d−1` puntos de cambio en los primeros `k` pasos; en el `j`-ésimo, la goroutine que corre
   baja a la prioridad `d−j`, menor que cualquier inicial y que las bajadas anteriores. Corre siempre la habilitada de mayor prioridad. Generador SplitMix con semilla: misma semilla,
   misma planificación. También es puro el diagnóstico: deadlock (nadie habilitado y alguien bloqueado), goroutines
   colgadas al terminar el test, límite de pasos y hash de la traza.

## Puertos
- `Rewriter`: paquete → archivos reescritos (overlay).
- `Runner`: correr `go test` sobre el overlay con una configuración de exploración; con `-runs 1 -seed N` es el
  *replay*, que devuelve la misma traza.
- La elección de la próxima goroutine no es un puerto: el runtime llama directo a la política del dominio, porque
  ambos se copian juntos al módulo bajo prueba.

## CLI
```
schedx test [-runs 1000] [-depth 3] [-seed N] [-run REGEX] [-tags T] [-maxsteps N] [-json] [-v] PKG
schedx rewrite [-tags T] -o DIR PKG   # muestra lo reescrito
```
Códigos: 0 sin bugs en las corridas pedidas; 1 bug encontrado (se imprime la semilla y el comando para
reproducirlo); 2 error de reescritura o de uso.

## Aceptación
- 8 bugs sembrados en `examples/bugs` (orden de locks, filósofos, check-then-act, verificación y cierre doble,
  `Add` dentro de la goroutine, goroutine colgada, inicialización fuera de orden, lost update):
  `schedx` encuentra **8 de 8** en ≤ 1000 corridas y **la semilla reproduce** la misma traza.
- `go test -race -count=50` sobre los mismos tests encuentra **estrictamente menos**; el demo lo mide en cada CI
  e imprime la tabla.
- Tests de dominio de PCT (determinismo, puntos de cambio, cobertura de órdenes) y del diagnóstico.
