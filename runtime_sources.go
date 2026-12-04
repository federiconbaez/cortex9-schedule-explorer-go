// Package schedx guarda las fuentes del runtime controlado y de la política PCT para copiarlas
// dentro del módulo bajo prueba (como internal/schedxrt) al armar el overlay.
package schedx

import "embed"

// RuntimeSources contiene internal/adapters/rt y internal/domain/pct.
//
//go:embed internal/adapters/rt/*.go internal/domain/pct/*.go
var RuntimeSources embed.FS

// SelfModule es la ruta de este módulo; las fuentes copiadas importan la política con esta ruta.
const SelfModule = "github.com/federiconbaez/cortex9-schedule-explorer-go"
