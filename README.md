# schedx — explorador de planificaciones para Go

`go test -race` encuentra *data races*. No encuentra un deadlock por orden de locks, un check-then-act bajo mutex,
un `close` doble, un `WaitGroup.Add` en el lugar equivocado ni una goroutine que queda colgada: esos bugs no tienen
accesos sin sincronizar, solo un **orden** malo, y aparecen una vez cada mil corridas en CI. `schedx` corre tus
tests bajo cientos de planificaciones elegidas con **PCT** (Probabilistic Concurrency Testing), encuentra ese orden
y te da una **semilla** que lo reproduce siempre.

```
$ schedx test ./examples/bugs/lockorder -tags bugs
BUG  .../examples/bugs/lockorder TestOpposingTransfers: deadlock (semilla 12, traza d8100ca38d7eb7d0)
     g0 bloqueada en WaitGroup.Wait (bank_test.go:16)
     g1 bloqueada en Lock (bank.go:18)
     g2 bloqueada en Lock (bank.go:18)
     reproducir: schedx test -seed 12 -runs 1 -depth 3 -tags bugs -run '^TestOpposingTransfers$' ./examples/bugs/lockorder
```

## Instalación

```
go install github.com/federiconbaez/cortex9-schedule-explorer-go/cmd/schedx@latest
```

## Uso

```
schedx test [-runs 1000] [-depth 3] [-seed N] [-run REGEX] [-tags T] [-maxsteps N] [-json] [-v] PKG
schedx rewrite [-tags T] -o DIR PKG
```

- `test` corre cada `TestXxx` del paquete `-runs` veces, cada una con una planificación distinta (semillas
  `seed`, `seed+1`, …), y se detiene en la primera falla de cada test.
- `-depth d` es la profundidad PCT: cuántos desalojos “a propósito” se insertan (`d−1`). La mayoría de los bugs
  reales tienen profundidad 2 o 3.
- `-json` devuelve `{pattern, package, status, runs, depth, findings: [{test, kind, seed, trace, detail}]}`.
- `rewrite` escribe lo que `schedx` compila, para leerlo o depurarlo. Las líneas coinciden con las del original.

Códigos de salida: **0** sin fallas, **1** bug encontrado, **2** error de uso, de compilación o código que
`schedx` no puede controlar.

Fallas que detecta: `deadlock` (nadie puede avanzar), `goroutines colgadas` (el test terminó y quedaron goroutines
bloqueadas), `panic` (incluido `close of closed channel` y `negative WaitGroup counter`), `test fallido`
(`t.Error`/`t.Fatal` bajo esa planificación) y `límite de pasos` (espera activa o livelock).

## Cómo funciona

1. **Reescritura sin tocar tus archivos.** `schedx` carga el paquete con sus tests (`go/packages`, con tipos) y
   arma un *overlay* de `go test`: `sync.Mutex`, `RWMutex`, `WaitGroup`, `Once`, los canales (`make`, `<-`,
   `close`, `len`, `cap`, `range`, `select`), `go`, `time.Sleep` y `runtime.Gosched` pasan a primitivas controladas,
   y cada `TestXxx` queda envuelto en una exploración. Las ediciones son anidadas y no agregan saltos de línea, por
   eso los `archivo:línea` del diagnóstico son los tuyos.
2. **Una goroutine por vez.** El runtime controlado pasa un “testigo”: en cada operación de sincronización la
   goroutine que corre se detiene y el planificador elige a la próxima entre las habilitadas.
3. **PCT.** Cada goroutine nace con una prioridad aleatoria y siempre corre la habilitada de mayor prioridad; en
   `d−1` pasos elegidos al azar, la que corre baja por debajo de todas. Esto garantiza probabilidad ≥ 1/(n·k^(d−1))
   de encontrar un bug de profundidad `d` en cada corrida (n goroutines, k pasos), mucho más que el azar del
   scheduler real. Todo sale de un generador con semilla: misma semilla, misma traza.

## Resultados (`make demo`, en cada CI)

| bug sembrado | qué es | schedx (≤ 1000 corridas) | `go test -race -count=50` |
|---|---|---|---|
| `lockorder` | transferencias opuestas toman locks en orden inverso | deadlock, semilla 12 | a veces (cuelga hasta el timeout) |
| `philosophers` | 3 filósofos toman primero el tenedor izquierdo | deadlock, semilla 42 | a veces |
| `checkthenact` | cache: verifica bajo `RLock`, escribe bajo `Lock` sin volver a verificar | test fallido, semilla 12 | a veces |
| `doubleclose` | `Stop` verifica y cierra en pasos separados | panic, semilla 12 | a veces |
| `wgadd` | `wg.Add(1)` dentro de la goroutine | test fallido, semilla 4 | no |
| `leak` | primera respuesta por un canal sin buffer: las demás réplicas quedan colgadas | goroutines colgadas, semilla 0 | no (pasa en verde) |
| `initorder` | el loop arranca antes de que se configure el handler | test fallido, semilla 0 | no |
| `lostupdate` | leer y escribir el saldo en secciones críticas separadas | test fallido, semilla 12 | a veces |

`schedx` encuentra los 8 y cada semilla reproduce la misma traza; en las mediciones de desarrollo `-race` encontró 3
de 8 en 50 corridas (cuáles, varía de corrida en corrida: justamente el problema). `examples/fixed` tiene versiones
correctas (locks ordenados por id, un pipeline con `select` y cancelación) que pasan las 1000 planificaciones.

## Límites

- Rechaza, con la posición, lo que no puede controlar: `sync.Cond`, `sync.OnceFunc`/`OnceValue(s)`, canales creados
  fuera del paquete (`time.After`, `ctx.Done()`, `signal.Notify`), `t.Parallel`, `select` con etiqueta y `go` sobre
  una función predefinida. No reescribe a medias.
- Se reescribe solo el paquete bajo prueba: los locks de otros paquetes son reales y no son puntos de planificación.
  `sync/atomic` funciona pero tampoco lo es; una espera activa sobre un atómico no termina por `-maxsteps`.
- `time.Sleep` no espera: solo cede el turno. Un test que dependa del reloj para “dar tiempo” a otra goroutine va a
  fallar bajo `schedx`, y está bien: ese test ya era frágil.
- Una corrida es secuencial. El costo es el de tu test por `-runs`.

## Arquitectura

```
internal/domain/pct      política PCT, generador con semilla, hash de traza y diagnóstico (puro)
internal/ports           Rewriter (paquete → overlay) y Runner (go test sobre el overlay; con -runs 1 es replay)
internal/adapters/rt     runtime controlado: primitivas, paso del testigo, Explore
internal/adapters/rewrite reescritura tipada con go/packages
internal/adapters/gotest go test -overlay y lectura de los reportes
internal/app             orquestación y reporte
cmd/schedx               CLI
```

El runtime y la política se copian dentro del módulo bajo prueba como `internal/schedxrt` (vía `embed`), por eso
el runtime llama directo al dominio en vez de pasar por un puerto. `scripts/check-hexagonal.sh` verifica en CI que
el dominio no importe E/S ni capas externas.

## Desarrollo

```
make lint   # gofmt, go vet, capas, golangci-lint
make test   # go test -race ./...
make demo   # los 8 bugs, replay y comparación con -race
```
