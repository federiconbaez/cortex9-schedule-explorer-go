package gotest

import (
	"reflect"
	"testing"

	"github.com/federiconbaez/cortex9-schedule-explorer-go/internal/ports"
)

func TestParseFindings(t *testing.T) {
	out := `=== RUN   TestOK
    explore.go:41: SCHEDX OK: 10 planificaciones
--- PASS: TestOK (0.00s)
=== RUN   TestDeadlock
    explore.go:73: SCHEDX FALLA: deadlock (semilla 37, profundidad 3, traza 00000000000000ab)
          g1 bloqueada en Lock (bank.go:17)
          g2 bloqueada en Lock (bank.go:17)
        reproducir: schedx test ./x -seed 37 -runs 1 -depth 3
--- FAIL: TestDeadlock (0.01s)
=== RUN   TestWrong
    w_test.go:9: saldo 10, esperaba 20
    explore.go:73: SCHEDX FALLA: test fallido (semilla 2, profundidad 3, traza 00000000000000cd)
--- FAIL: TestWrong (0.00s)
FAIL
`
	want := []ports.Finding{
		{Test: "TestDeadlock", Kind: "deadlock", Seed: 37, Trace: "00000000000000ab", Detail: "g1 bloqueada en Lock (bank.go:17)\ng2 bloqueada en Lock (bank.go:17)"},
		{Test: "TestWrong", Kind: "test fallido", Seed: 2, Trace: "00000000000000cd", Detail: "saldo 10, esperaba 20"},
	}
	if got := Parse(out); !reflect.DeepEqual(got, want) {
		t.Fatalf("Parse:\n%#v\nquiero\n%#v", got, want)
	}
}
