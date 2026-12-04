package rt

import "iter"

type core struct {
	cap    int
	buf    []any
	closed bool
}

// Chan reemplaza a chan T. Un *Chan nil se comporta como un canal nil: bloquea para siempre.
type Chan[T any] struct{ c *core }

// MakeChan reemplaza a make(chan T, n).
func MakeChan[T any](n int) *Chan[T] {
	if n < 0 {
		panic("makechan: size out of range")
	}
	return &Chan[T]{c: &core{cap: n}}
}

func (ch *Chan[T]) core() *core {
	if ch == nil {
		return nil
	}
	return ch.c
}

func (s *sched) doSend(me *gor, c *core, v any) {
	if c.closed {
		panic("send on closed channel")
	}
	if r, idx := s.waitingReceiver(c, me); r != nil {
		r.op.done, r.op.chosen, r.op.rval, r.op.rok = true, idx, v, true
		return
	}
	c.buf = append(c.buf, v)
}

func (s *sched) doRecv(me *gor, c *core) (any, bool) {
	if len(c.buf) > 0 {
		v := c.buf[0]
		c.buf = c.buf[1:]
		if snd, idx := s.waitingSender(c, me); snd != nil {
			c.buf = append(c.buf, sentValue(snd, idx))
			snd.op.done, snd.op.chosen = true, idx
		}
		return v, true
	}
	if snd, idx := s.waitingSender(c, me); snd != nil {
		snd.op.done, snd.op.chosen = true, idx
		return sentValue(snd, idx), true
	}
	return nil, false // cerrado y vacío
}

func sentValue(g *gor, idx int) any {
	if idx < 0 {
		return g.op.val
	}
	return g.op.cases[idx].val
}

// Send reemplaza a ch <- v.
func (ch *Chan[T]) Send(v T) {
	s := active()
	o := s.yield(op{kind: opSend, ch: ch.core(), val: v, pos: here(1)})
	if !o.done {
		s.doSend(s.cur, ch.c, v)
	}
}

// Recv reemplaza a <-ch.
func (ch *Chan[T]) Recv() T {
	v, _ := ch.recv(here(1))
	return v
}

// Recv2 reemplaza a v, ok := <-ch.
func (ch *Chan[T]) Recv2() (T, bool) { return ch.recv(here(1)) }

func (ch *Chan[T]) recv(pos string) (T, bool) {
	s := active()
	o := s.yield(op{kind: opRecv, ch: ch.core(), pos: pos})
	var v any
	ok := o.rok
	if o.done {
		v = o.rval
	} else {
		v, ok = s.doRecv(s.cur, ch.c)
	}
	if !ok {
		var zero T
		return zero, false
	}
	return v.(T), true
}

// Close reemplaza a close(ch).
func (ch *Chan[T]) Close() {
	c := ch.core()
	if c == nil {
		panic("close of nil channel")
	}
	if c.closed {
		panic("close of closed channel")
	}
	c.closed = true
	active().yield(op{kind: opRun, pos: here(1)})
}

// Len reemplaza a len(ch).
func (ch *Chan[T]) Len() int {
	if c := ch.core(); c != nil {
		return len(c.buf)
	}
	return 0
}

// Cap reemplaza a cap(ch).
func (ch *Chan[T]) Cap() int {
	if c := ch.core(); c != nil {
		return c.cap
	}
	return 0
}

// All reemplaza a range ch.
func (ch *Chan[T]) All() iter.Seq[T] {
	return func(yield func(T) bool) {
		for {
			v, ok := ch.recv(here(1))
			if !ok || !yield(v) {
				return
			}
		}
	}
}

// Select reemplaza a una sentencia select: se registran los casos en orden y Wait devuelve el elegido.
type Select struct {
	cases []caseSpec
	val   any
	ok    bool
}

// NewSelect empieza un select.
func NewSelect() *Select { return &Select{} }

// SelectRecv registra un caso de recepción.
func SelectRecv[T any](s *Select, ch *Chan[T]) { s.cases = append(s.cases, caseSpec{ch: ch.core()}) }

// SelectSend registra un caso de envío.
func SelectSend[T any](s *Select, ch *Chan[T], v T) {
	s.cases = append(s.cases, caseSpec{ch: ch.core(), send: true, val: v})
}

// Wait bloquea hasta que algún caso esté listo y devuelve su índice, o -1 si hay default y ninguno lo está.
// Si hay varios listos, la elección también la hace la política (como el azar de Go).
func (sel *Select) Wait(hasDefault bool) int {
	s := active()
	o := s.yield(op{kind: opSelect, cases: sel.cases, hasDefault: hasDefault, pos: here(1)})
	if o.done {
		sel.val, sel.ok = o.rval, o.rok
		return o.chosen
	}
	var ready []int
	for i, c := range sel.cases {
		if (c.send && s.canSend(c.ch, s.cur)) || (!c.send && s.canRecv(c.ch, s.cur)) {
			ready = append(ready, i)
		}
	}
	if len(ready) == 0 {
		return -1
	}
	i := ready[s.pol.Pick(len(ready))]
	c := sel.cases[i]
	if c.send {
		s.doSend(s.cur, c.ch, c.val)
	} else {
		sel.val, sel.ok = s.doRecv(s.cur, c.ch)
	}
	return i
}

// SelectValue devuelve el valor recibido por el caso elegido (el cero de T si el canal estaba cerrado).
func SelectValue[T any](sel *Select) T {
	if !sel.ok {
		var zero T
		return zero
	}
	return sel.val.(T)
}

// OK informa si la recepción elegida trajo un valor (false: canal cerrado).
func (sel *Select) OK() bool { return sel.ok }
