package pct

import (
	"fmt"
	"sort"
	"strings"
)

// Goroutine es lo que el diagnóstico necesita saber de cada goroutine.
type Goroutine struct {
	ID     int
	Op     string // operación en la que está bloqueada ("" si terminó)
	Pos    string // archivo:línea de esa operación
	Exited bool
}

// Kind clasifica una falla.
type Kind string

// Tipos de falla.
const (
	Deadlock  Kind = "deadlock"
	Leak      Kind = "goroutines colgadas"
	Panic     Kind = "panic"
	TestFail  Kind = "test fallido"
	StepLimit Kind = "límite de pasos"
)

// Failure es una falla diagnosticada.
type Failure struct {
	Kind   Kind
	Detail string
}

func blocked(gs []Goroutine, skip int) []string {
	var out []string
	sort.Slice(gs, func(i, j int) bool { return gs[i].ID < gs[j].ID })
	for _, g := range gs {
		if g.Exited || g.ID == skip {
			continue
		}
		out = append(out, fmt.Sprintf("  g%d bloqueada en %s (%s)", g.ID, g.Op, g.Pos))
	}
	return out
}

// DiagnoseDeadlock describe un estado sin goroutines habilitadas.
func DiagnoseDeadlock(gs []Goroutine) Failure {
	return Failure{Kind: Deadlock, Detail: strings.Join(blocked(gs, -1), "\n")}
}

// DiagnoseLeak describe las goroutines que siguen bloqueadas cuando el test ya terminó (main es la del test).
func DiagnoseLeak(gs []Goroutine, main int) (Failure, bool) {
	b := blocked(gs, main)
	if len(b) == 0 {
		return Failure{}, false
	}
	return Failure{Kind: Leak, Detail: strings.Join(b, "\n")}, true
}
