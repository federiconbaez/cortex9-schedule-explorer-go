package rt

import "time"

type mutexCore struct {
	locked  bool
	readers int
}

// Mutex reemplaza a sync.Mutex. El valor cero es un mutex libre.
type Mutex struct{ c mutexCore }

// Lock toma el mutex; si está tomado, la goroutine queda bloqueada hasta que se libere.
func (m *Mutex) Lock() {
	active().yield(op{kind: opLock, mu: &m.c, pos: here(1)})
	m.c.locked = true
}

// TryLock toma el mutex si está libre.
func (m *Mutex) TryLock() bool {
	active().yield(op{kind: opRun, pos: here(1)})
	if m.c.locked {
		return false
	}
	m.c.locked = true
	return true
}

// Unlock libera el mutex.
func (m *Mutex) Unlock() {
	if !m.c.locked {
		panic("sync: unlock of unlocked mutex")
	}
	m.c.locked = false
	active().yield(op{kind: opRun, pos: here(1)})
}

// RWMutex reemplaza a sync.RWMutex.
type RWMutex struct{ c mutexCore }

// Lock toma el mutex en modo escritura.
func (m *RWMutex) Lock() {
	active().yield(op{kind: opLock, mu: &m.c, pos: here(1)})
	m.c.locked = true
}

// Unlock libera el modo escritura.
func (m *RWMutex) Unlock() {
	if !m.c.locked {
		panic("sync: Unlock of unlocked RWMutex")
	}
	m.c.locked = false
	active().yield(op{kind: opRun, pos: here(1)})
}

// RLock toma el mutex en modo lectura.
func (m *RWMutex) RLock() {
	active().yield(op{kind: opRLock, mu: &m.c, pos: here(1)})
	m.c.readers++
}

// RUnlock libera una lectura.
func (m *RWMutex) RUnlock() {
	if m.c.readers == 0 {
		panic("sync: RUnlock of unlocked RWMutex")
	}
	m.c.readers--
	active().yield(op{kind: opRun, pos: here(1)})
}

// WaitGroup reemplaza a sync.WaitGroup.
type WaitGroup struct{ n int }

// Add suma delta al contador.
func (wg *WaitGroup) Add(delta int) {
	if wg.n+delta < 0 {
		panic("sync: negative WaitGroup counter")
	}
	wg.n += delta
	active().yield(op{kind: opRun, pos: here(1)})
}

// Done resta uno al contador.
func (wg *WaitGroup) Done() {
	if wg.n == 0 {
		panic("sync: negative WaitGroup counter")
	}
	wg.n--
	active().yield(op{kind: opRun, pos: here(1)})
}

// Wait bloquea hasta que el contador llegue a cero.
func (wg *WaitGroup) Wait() { active().yield(op{kind: opWait, wg: wg, pos: here(1)}) }

// Go corre f en una goroutine controlada contada por el grupo.
func (wg *WaitGroup) Go(f func()) {
	wg.n++
	Go(func() {
		defer wg.Done()
		f()
	})
}

// Once reemplaza a sync.Once.
type Once struct {
	m    Mutex
	done bool
}

// Do ejecuta f una sola vez; las llamadas concurrentes esperan a que termine.
func (o *Once) Do(f func()) {
	o.m.Lock()
	defer o.m.Unlock()
	if !o.done {
		defer func() { o.done = true }()
		f()
	}
}

// Sleep es un punto de planificación: el tiempo no avanza, solo cambia quién corre.
func Sleep(time.Duration) { active().yield(op{kind: opRun, pos: here(1)}) }
