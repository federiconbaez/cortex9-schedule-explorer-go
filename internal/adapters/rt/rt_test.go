package rt

import (
	"strings"
	"testing"

	"github.com/federiconbaez/cortex9-schedule-explorer-go/internal/domain/pct"
)

// firstFailure corre seeds 0..runs-1 y devuelve la primera falla.
func firstFailure(t *testing.T, runs int, body func()) (Result, bool) {
	for seed := uint64(0); seed < uint64(runs); seed++ {
		if r := RunOnce(t, seed, 3, 64, 5000, body); r.Failure != nil {
			return r, true
		}
	}
	return Result{}, false
}

func lockOrder() {
	var a, b Mutex
	n := 0
	var wg WaitGroup
	wg.Add(2)
	Go(func() {
		defer wg.Done()
		a.Lock()
		b.Lock()
		n++
		b.Unlock()
		a.Unlock()
	})
	Go(func() {
		defer wg.Done()
		b.Lock()
		a.Lock()
		n++
		a.Unlock()
		b.Unlock()
	})
	wg.Wait()
}

func TestFindsLockOrderDeadlockAndReplays(t *testing.T) {
	r, ok := firstFailure(t, 200, lockOrder)
	if !ok || r.Failure.Kind != pct.Deadlock {
		t.Fatalf("esperaba deadlock, obtuve %+v", r.Failure)
	}
	if !strings.Contains(r.Failure.Detail, "bloqueada en Lock (rt_test.go:") {
		t.Fatalf("el diagnóstico no ubica la línea: %s", r.Failure.Detail)
	}
	again := RunOnce(t, r.Seed, 3, 64, 5000, lockOrder)
	if again.Hash != r.Hash || again.Failure == nil || again.Failure.Detail != r.Failure.Detail {
		t.Fatalf("la semilla %d no reproduce la misma traza", r.Seed)
	}
}

func TestCorrectProgramsPass(t *testing.T) {
	bodies := map[string]func(){
		"mismo orden de locks": func() {
			var a, b Mutex
			var wg WaitGroup
			n := 0
			for range 3 {
				wg.Go(func() { a.Lock(); b.Lock(); n++; b.Unlock(); a.Unlock() })
			}
			wg.Wait()
			if n != 3 {
				panic("faltan incrementos")
			}
		},
		"pipeline con canales": func() {
			in, out := MakeChan[int](0), MakeChan[int](2)
			Go(func() {
				for v := range in.All() {
					out.Send(v * 2)
				}
				out.Close()
			})
			Go(func() {
				for i := range 4 {
					in.Send(i)
				}
				in.Close()
			})
			sum := 0
			for v := range out.All() {
				sum += v
			}
			if sum != 12 {
				panic("suma incorrecta")
			}
		},
		"select entre datos y cierre": func() {
			done, data := MakeChan[struct{}](0), MakeChan[string](1)
			Go(func() { data.Send("x"); done.Close() })
			got := ""
			for {
				sel := NewSelect()
				SelectRecv(sel, data)
				SelectRecv(sel, done)
				if sel.Wait(false) == 0 {
					got = SelectValue[string](sel)
					continue
				}
				if got == "" {
					got = data.Recv() // el cierre ocurre después del envío: el dato está en el buffer
				}
				if got != "x" {
					panic("dato perdido")
				}
				return
			}
		},
		"once y rwmutex": func() {
			var once Once
			var rw RWMutex
			n := 0
			var wg WaitGroup
			for range 3 {
				wg.Go(func() {
					once.Do(func() { n++ })
					rw.RLock()
					_ = n
					rw.RUnlock()
				})
			}
			wg.Wait()
			rw.Lock()
			if n != 1 {
				panic("once corrió más de una vez")
			}
			rw.Unlock()
		},
	}
	for name, body := range bodies {
		if r, bad := firstFailure(t, 300, body); bad {
			t.Errorf("%s: falla espuria con semilla %d: %s\n%s", name, r.Seed, r.Failure.Kind, r.Failure.Detail)
		}
	}
}

func TestDiagnosesLeakPanicAndDoubleClose(t *testing.T) {
	cases := []struct {
		name string
		want pct.Kind
		text string
		body func()
	}{
		{"goroutine colgada", pct.Leak, "recepción de canal", func() {
			ch := MakeChan[int](0)
			Go(func() { ch.Recv() })
		}},
		{"panic en goroutine", pct.Panic, "boom", func() {
			Go(func() { panic("boom") })
			Gosched()
		}},
		{"doble close", pct.Panic, "close of closed channel", func() {
			ch := MakeChan[int](0)
			var wg WaitGroup
			for range 2 {
				wg.Go(func() { ch.Close() })
			}
			wg.Wait()
		}},
		{"envío a canal nil", pct.Deadlock, "envío a canal", func() {
			var ch *Chan[int]
			ch.Send(1)
		}},
		{"espera activa", pct.StepLimit, "pasos", func() {
			for {
				Gosched()
			}
		}},
	}
	for _, c := range cases {
		r, ok := firstFailure(t, 50, c.body)
		if !ok || r.Failure.Kind != c.want || !strings.Contains(r.Failure.Detail, c.text) {
			t.Errorf("%s: esperaba %s con %q, obtuve %+v", c.name, c.want, c.text, r.Failure)
		}
	}
}

func TestSelectChoiceIsExplored(t *testing.T) {
	seen := map[int]bool{}
	for seed := uint64(0); seed < 40; seed++ {
		RunOnce(t, seed, 3, 64, 5000, func() {
			a, b := MakeChan[int](1), MakeChan[int](1)
			a.Send(1)
			b.Send(2)
			sel := NewSelect()
			SelectRecv(sel, a)
			SelectRecv(sel, b)
			seen[sel.Wait(false)] = true
		})
	}
	if !seen[0] || !seen[1] {
		t.Fatalf("con dos casos listos el select debería elegir ambos alguna vez: %v", seen)
	}
}

func TestBlockingOutsideExplorationPanicsClearly(t *testing.T) {
	defer func() {
		if r := recover(); r == nil || !strings.Contains(r.(string), "fuera de una exploración") {
			t.Fatalf("esperaba panic explicativo, obtuve %v", r)
		}
	}()
	var m Mutex
	m.Lock() // libre: no bloquea
	m.Lock()
}

func TestExploreReportsOK(t *testing.T) {
	ExploreWith(t, Config{Runs: 50, Depth: 2, MaxSteps: 1000}, func() {
		var mu Mutex
		n := 0
		var wg WaitGroup
		for range 2 {
			wg.Go(func() { mu.Lock(); n++; mu.Unlock() })
		}
		wg.Wait()
		if n != 2 {
			t.Errorf("n=%d", n)
		}
	})
}
