package pct

import (
	"strings"
	"testing"
)

func run(seed uint64, depth, k int, n int) []int {
	p := New(seed, depth, k)
	for i := 0; i < n; i++ {
		p.Spawn(i)
	}
	var order []int
	running := 0
	enabled := []int{}
	for i := 0; i < n; i++ {
		enabled = append(enabled, i)
	}
	for len(enabled) > 0 {
		c := p.Choose(running, enabled)
		order = append(order, c)
		running = c
		// cada goroutine hace dos pasos y termina
		count := 0
		for _, x := range order {
			if x == c {
				count++
			}
		}
		if count == 2 {
			for i, x := range enabled {
				if x == c {
					enabled = append(enabled[:i], enabled[i+1:]...)
					break
				}
			}
		}
	}
	return order
}

func TestDeterministic(t *testing.T) {
	a := run(42, 3, 10, 3)
	b := run(42, 3, 10, 3)
	if strings.Join(strs(a), ",") != strings.Join(strs(b), ",") {
		t.Fatalf("%v != %v", a, b)
	}
}

func strs(xs []int) []string {
	var out []string
	for _, x := range xs {
		out = append(out, string(rune('0'+x)))
	}
	return out
}

func TestChangePointsPreemptTheRunningGoroutine(t *testing.T) {
	// Con d = 1 nunca hay cambio: la de mayor prioridad corre hasta terminar.
	o := run(7, 1, 10, 2)
	if o[0] != o[1] {
		t.Fatalf("sin puntos de cambio no debería haber desalojo: %v", o)
	}
	// Con d = 2 alguna semilla desaloja a mitad de camino.
	found := false
	for seed := uint64(0); seed < 50 && !found; seed++ {
		o := run(seed, 2, 4, 2)
		found = o[0] != o[1]
	}
	if !found {
		t.Fatal("d = 2 nunca desalojó")
	}
}

func TestCoversAllOrdersOfTwoGoroutines(t *testing.T) {
	seen := map[string]bool{}
	for seed := uint64(0); seed < 300; seed++ {
		seen[strings.Join(strs(run(seed, 3, 4, 2)), "")] = true
	}
	// 2 goroutines × 2 pasos: 6 intercalados posibles.
	if len(seen) != 6 {
		t.Fatalf("órdenes vistos %d: %v", len(seen), seen)
	}
}

func TestDiagnosis(t *testing.T) {
	gs := []Goroutine{{ID: 2, Op: "Lock", Pos: "a.go:3"}, {ID: 1, Op: "Lock", Pos: "a.go:9"}, {ID: 0, Exited: true}}
	f := DiagnoseDeadlock(gs)
	if f.Kind != Deadlock || !strings.HasPrefix(f.Detail, "  g1 bloqueada en Lock (a.go:9)") {
		t.Fatalf("%+v", f)
	}
	if _, ok := DiagnoseLeak([]Goroutine{{ID: 0, Op: "Join"}, {ID: 1, Exited: true}}, 0); ok {
		t.Fatal("sin goroutines colgadas")
	}
	l, ok := DiagnoseLeak([]Goroutine{{ID: 0, Op: "Join"}, {ID: 3, Op: "Send", Pos: "x.go:1"}}, 0)
	if !ok || l.Kind != Leak || !strings.Contains(l.Detail, "g3 bloqueada en Send") {
		t.Fatalf("%+v", l)
	}
}

func TestPickIsReproducible(t *testing.T) {
	a, b := New(9, 2, 5), New(9, 2, 5)
	for i := 0; i < 20; i++ {
		if a.Pick(3) != b.Pick(3) {
			t.Fatal("Pick no es determinista")
		}
	}
	if a.Hash() != b.Hash() {
		t.Fatal("hash distinto")
	}
}
