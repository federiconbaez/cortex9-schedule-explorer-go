// Package rt es el runtime controlado que usa el código reescrito: corre una goroutine por vez y, en cada
// operación de sincronización, le pregunta a la política PCT del dominio a quién le toca.
//
// schedx copia este paquete (y el dominio) dentro del módulo bajo prueba como internal/schedxrt.
package rt

import (
	"fmt"
	"path/filepath"
	"runtime"

	"strings"

	"github.com/federiconbaez/cortex9-schedule-explorer-go/internal/domain/pct"
)

type opKind int

const (
	opRun opKind = iota
	opLock
	opRLock
	opWait
	opSend
	opRecv
	opSelect
	opJoin
)

var opNames = map[opKind]string{
	opRun: "ejecución", opLock: "Lock", opRLock: "RLock", opWait: "WaitGroup.Wait",
	opSend: "envío a canal", opRecv: "recepción de canal", opSelect: "select", opJoin: "fin del test",
}

type caseSpec struct {
	ch   *core
	send bool
	val  any
}

type op struct {
	kind       opKind
	mu         *mutexCore
	wg         *WaitGroup
	ch         *core
	val        any
	cases      []caseSpec
	hasDefault bool
	pos        string
	// Resultado cuando la operación la completa la contraparte (rendezvous).
	done   bool
	chosen int
	rval   any
	rok    bool
}

type gor struct {
	id     int
	wake   chan bool // true: la corrida se abortó
	op     op
	exited bool
}

type sched struct {
	pol      *pct.Policy
	gs       []*gor
	cur      *gor
	main     *gor
	fail     *pct.Failure
	aborted  bool
	maxSteps int
	free     bool // fuera de una exploración: nada puede bloquear
}

// abortSignal desenrolla la goroutine del test cuando la corrida termina por una falla.
type abortSignal struct{}

var current *sched

func active() *sched {
	if current == nil {
		return freeSched
	}
	return current
}

// freeSched atiende operaciones fuera de Explore (por ejemplo en init): ejecuta lo que no bloquea.
var freeSched = func() *sched {
	s := &sched{free: true, pol: pct.New(0, 1, 1)}
	g := &gor{id: 0, wake: make(chan bool, 1)}
	s.gs, s.cur, s.main = []*gor{g}, g, g
	return s
}()

func here(skip int) string {
	_, file, line, ok := runtime.Caller(skip + 1)
	if !ok {
		return "?"
	}
	return fmt.Sprintf("%s:%d", filepath.Base(file), line)
}

func (s *sched) spawn() *gor {
	g := &gor{id: len(s.gs), wake: make(chan bool, 1)}
	s.gs = append(s.gs, g)
	s.pol.Spawn(g.id)
	return g
}

func (s *sched) waitingReceiver(ch *core, except *gor) (*gor, int) {
	for _, g := range s.gs {
		if g == except || g.exited || g.op.done {
			continue
		}
		switch g.op.kind {
		case opRecv:
			if g.op.ch == ch {
				return g, -1
			}
		case opSelect:
			for i, c := range g.op.cases {
				if !c.send && c.ch == ch {
					return g, i
				}
			}
		}
	}
	return nil, 0
}

func (s *sched) waitingSender(ch *core, except *gor) (*gor, int) {
	for _, g := range s.gs {
		if g == except || g.exited || g.op.done {
			continue
		}
		switch g.op.kind {
		case opSend:
			if g.op.ch == ch {
				return g, -1
			}
		case opSelect:
			for i, c := range g.op.cases {
				if c.send && c.ch == ch {
					return g, i
				}
			}
		}
	}
	return nil, 0
}

func (s *sched) canSend(ch *core, g *gor) bool {
	if ch == nil {
		return false
	}
	if ch.closed || len(ch.buf) < ch.cap {
		return true
	}
	r, _ := s.waitingReceiver(ch, g)
	return r != nil
}

func (s *sched) canRecv(ch *core, g *gor) bool {
	if ch == nil {
		return false
	}
	if len(ch.buf) > 0 || ch.closed {
		return true
	}
	snd, _ := s.waitingSender(ch, g)
	return snd != nil
}

func (s *sched) enabled(g *gor) bool {
	if g.exited {
		return false
	}
	o := &g.op
	if o.done {
		return true
	}
	switch o.kind {
	case opLock:
		return !o.mu.locked && o.mu.readers == 0
	case opRLock:
		return !o.mu.locked
	case opWait:
		return o.wg.n == 0
	case opSend:
		return s.canSend(o.ch, g)
	case opRecv:
		return s.canRecv(o.ch, g)
	case opSelect:
		if o.hasDefault {
			return true
		}
		for _, c := range o.cases {
			if (c.send && s.canSend(c.ch, g)) || (!c.send && s.canRecv(c.ch, g)) {
				return true
			}
		}
		return false
	case opJoin:
		for _, x := range s.gs {
			if x != g && !x.exited {
				return false
			}
		}
		return true
	}
	return true
}

func (s *sched) snapshot() []pct.Goroutine {
	var out []pct.Goroutine
	for _, g := range s.gs {
		out = append(out, pct.Goroutine{ID: g.id, Op: opNames[g.op.kind], Pos: g.op.pos, Exited: g.exited})
	}
	return out
}

// yield registra la operación de la goroutine actual y le cede el turno a quien elija la política.
// Vuelve cuando a esta goroutine le toca de nuevo y su operación está habilitada.
func (s *sched) yield(o op) *op {
	me := s.cur
	me.op = o
	if s.free {
		if !s.enabled(me) {
			panic("schedx: operación bloqueante (" + opNames[o.kind] + ") fuera de una exploración, en " + o.pos)
		}
		return &me.op
	}
	s.dispatch(me)
	return &me.op
}

func (s *sched) dispatch(me *gor) {
	if s.pol.Steps() >= s.maxSteps {
		s.failWith(pct.Failure{Kind: pct.StepLimit, Detail: fmt.Sprintf("  más de %d pasos: posible livelock o espera activa", s.maxSteps)})
		s.abortFrom(me)
	}
	var ids []int
	for _, g := range s.gs {
		if s.enabled(g) {
			ids = append(ids, g.id)
		}
	}
	if len(ids) == 0 {
		if me == s.main && me.op.kind == opJoin {
			f, _ := pct.DiagnoseLeak(s.snapshot(), s.main.id)
			s.failWith(f)
		} else {
			s.failWith(pct.DiagnoseDeadlock(s.snapshot()))
		}
		s.abortFrom(me)
	}
	next := s.gs[s.pol.Choose(me.id, ids)]
	if next == me {
		return
	}
	s.cur = next
	next.wake <- false
	s.park(me)
}

func (s *sched) park(me *gor) {
	if <-me.wake {
		if me == s.main {
			panic(abortSignal{})
		}
		select {} // la corrida terminó: esta goroutine no vuelve a correr
	}
}

func (s *sched) failWith(f pct.Failure) {
	if s.fail == nil {
		s.fail = &f
	}
}

// abortFrom termina la corrida desde la goroutine me: despierta al test para que desenrolle.
func (s *sched) abortFrom(me *gor) {
	s.aborted = true
	if me == s.main {
		panic(abortSignal{})
	}
	s.main.wake <- true
	select {}
}

func (s *sched) exit(me *gor) {
	me.exited = true
	var ids []int
	for _, g := range s.gs {
		if s.enabled(g) {
			ids = append(ids, g.id)
		}
	}
	if len(ids) == 0 {
		s.failWith(pct.DiagnoseDeadlock(s.snapshot()))
		s.aborted = true
		s.main.wake <- true
		return
	}
	next := s.gs[s.pol.Choose(me.id, ids)]
	s.cur = next
	next.wake <- false
}

func panicText(r any) string {
	stack := strings.Split(string(debugStack()), "\n")
	var keep []string
	for i := 0; i+1 < len(stack); i++ {
		if strings.Contains(stack[i], "schedxrt.") || strings.Contains(stack[i], "internal/adapters/rt.") || strings.HasPrefix(stack[i], "runtime/") || strings.Contains(stack[i], "panic(") {
			continue
		}
		if strings.HasPrefix(stack[i+1], "\t") && !strings.Contains(stack[i+1], "/src/runtime/") {
			fn := stack[i]
			if j := strings.LastIndex(fn, "("); j > 0 && strings.HasSuffix(fn, ")") {
				fn = fn[:j]
			}
			fn = fn[strings.LastIndex(fn, "/")+1:]
			keep = append(keep, "    "+fn+"  "+filepath.Base(strings.Fields(stack[i+1])[0]))
		}
		if len(keep) == 4 {
			break
		}
	}
	return fmt.Sprintf("  %v\n%s", r, strings.Join(keep, "\n"))
}

func debugStack() []byte {
	buf := make([]byte, 1<<16)
	return buf[:runtime.Stack(buf, false)]
}

// Go crea una goroutine controlada.
func Go(fn func()) {
	s := active()
	if s.free {
		panic("schedx: go fuera de una exploración")
	}
	child := s.spawn()
	go func() {
		if <-child.wake {
			select {}
		}
		defer func() {
			if r := recover(); r != nil {
				s.failWith(pct.Failure{Kind: pct.Panic, Detail: fmt.Sprintf("  en g%d:\n%s", child.id, panicText(r))})
				s.aborted = true
				child.exited = true
				s.main.wake <- true
				return
			}
			s.exit(child)
		}()
		fn()
	}()
	s.yield(op{kind: opRun, pos: here(1)})
}

// Gosched cede el turno.
func Gosched() { active().yield(op{kind: opRun, pos: here(1)}) }
