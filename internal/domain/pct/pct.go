// Package pct implementa la política de planificación PCT (Probabilistic Concurrency Testing,
// Burckhardt et al., ASPLOS 2010) y el diagnóstico de una corrida. Es puro: no crea goroutines.
package pct

import "sort"

// Rng es SplitMix64: chico, rápido y reproducible.
type Rng struct{ s uint64 }

// NewRng crea un generador con semilla.
func NewRng(seed uint64) *Rng { return &Rng{s: seed} }

// Next devuelve el próximo valor.
func (r *Rng) Next() uint64 {
	r.s += 0x9E3779B97F4A7C15
	z := r.s
	z = (z ^ (z >> 30)) * 0xBF58476D1CE4E5B9
	z = (z ^ (z >> 27)) * 0x94D049BB133111EB
	return z ^ (z >> 31)
}

// Intn devuelve un entero en [0, n).
func (r *Rng) Intn(n int) int { return int(r.Next() % uint64(n)) }

// Policy elige qué goroutine corre en cada paso.
type Policy struct {
	rng     *Rng
	depth   int
	prio    map[int]int64
	changes []int // pasos donde baja la prioridad de la que corre (ordenados)
	next    int   // próximo punto de cambio a aplicar
	step    int
	hash    uint64
}

// New crea una política de profundidad depth (d ≥ 1) para corridas de unos k pasos.
// Elige d−1 puntos de cambio distintos, uniformes en [1, k].
func New(seed uint64, depth, k int) *Policy {
	if depth < 1 {
		depth = 1
	}
	if k < 1 {
		k = 1
	}
	p := &Policy{rng: NewRng(seed), depth: depth, prio: map[int]int64{}, hash: 0xcbf29ce484222325}
	seen := map[int]bool{}
	for len(p.changes) < depth-1 && len(seen) < k {
		c := 1 + p.rng.Intn(k)
		if !seen[c] {
			seen[c] = true
			p.changes = append(p.changes, c)
		}
	}
	sort.Ints(p.changes)
	return p
}

// Spawn le asigna prioridad inicial a una goroutine nueva: un valor aleatorio distinto, mayor que depth.
func (p *Policy) Spawn(id int) {
	for {
		v := int64(p.depth) + 1 + int64(p.rng.Next()>>24)
		dup := false
		for _, x := range p.prio {
			if x == v {
				dup = true
				break
			}
		}
		if !dup {
			p.prio[id] = v
			return
		}
	}
}

// Choose avanza un paso: en el j-ésimo punto de cambio la goroutine que corría baja a la prioridad d−j,
// menor que cualquier inicial y que las bajadas anteriores, así d−1 cambios permiten d−1 desalojos
// encadenados. Después corre la habilitada de mayor prioridad.
// enabled no puede estar vacío.
func (p *Policy) Choose(running int, enabled []int) int {
	p.step++
	for p.next < len(p.changes) && p.changes[p.next] == p.step {
		p.next++
		p.prio[running] = int64(p.depth - p.next)
	}
	best := enabled[0]
	for _, id := range enabled[1:] {
		if p.prio[id] > p.prio[best] {
			best = id
		}
	}
	p.hash = (p.hash ^ uint64(best+1)) * 0x100000001b3
	return best
}

// Pick elige al azar entre n alternativas listas (como hace select entre casos listos).
func (p *Policy) Pick(n int) int {
	i := p.rng.Intn(n)
	p.hash = (p.hash ^ uint64(i+1000)) * 0x100000001b3
	return i
}

// Steps es la cantidad de pasos tomados.
func (p *Policy) Steps() int { return p.step }

// Hash identifica la traza: misma semilla y mismo programa, mismo hash.
func (p *Policy) Hash() uint64 { return p.hash }
