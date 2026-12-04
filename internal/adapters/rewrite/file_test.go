package rewrite

import (
	"go/ast"
	"go/importer"
	"go/parser"
	"go/token"
	"go/types"
	"strings"
	"testing"
)

func rewrite(t *testing.T, src string, isTest bool) (string, error) {
	t.Helper()
	fset := token.NewFileSet()
	f, err := parser.ParseFile(fset, "x.go", src, parser.ParseComments)
	if err != nil {
		t.Fatal(err)
	}
	info := &types.Info{
		Types: map[ast.Expr]types.TypeAndValue{}, Defs: map[*ast.Ident]types.Object{}, Uses: map[*ast.Ident]types.Object{},
		Implicits: map[ast.Node]types.Object{}, Selections: map[*ast.SelectorExpr]*types.Selection{},
	}
	pkg, err := (&types.Config{Importer: importer.ForCompiler(fset, "source", nil)}).Check("p", fset, []*ast.File{f}, info)
	if err != nil {
		t.Fatalf("la fuente de prueba no compila: %v", err)
	}
	out, err := File(fset, f, []byte(src), info, pkg, "m/internal/schedxrt", isTest)
	if err == nil && strings.Count(string(out), "\n") != strings.Count(src, "\n") {
		t.Fatalf("cambió la cantidad de líneas:\n%s", out)
	}
	return string(out), err
}

func mustContain(t *testing.T, got string, wants ...string) {
	t.Helper()
	for _, w := range wants {
		if !strings.Contains(got, w) {
			t.Errorf("falta %q en:\n%s", w, got)
		}
	}
}

func TestRewritesSelectForms(t *testing.T) {
	got, err := rewrite(t, `package p

func f(in chan int, out chan<- chan int, done chan struct{}) (n int) {
	for {
		select {
		case v, ok := <-in:
			if !ok {
				return
			}
			n += v
		case out <- make(chan int, 1):
		case <-done:
			return
		default:
		}
	}
}
`, false)
	if err != nil {
		t.Fatal(err)
	}
	mustContain(t, got,
		"in *schedxrt.Chan[int], out *schedxrt.Chan[*schedxrt.Chan[int]], done *schedxrt.Chan[struct{}]",
		"{ schedxS := schedxrt.NewSelect(); schedxrt.SelectRecv(schedxS, in); schedxrt.SelectSend(schedxS, out, schedxrt.MakeChan[int](1)); schedxrt.SelectRecv(schedxS, done); switch schedxS.Wait(true) {",
		"case 0: v, ok := schedxrt.SelectValue[int](schedxS), schedxS.OK();",
		"case 1:", "case 2:", "default:",
		`package p; import schedxrt "m/internal/schedxrt"`)
}

func TestRewritesGoStatementsAndChannelOps(t *testing.T) {
	got, err := rewrite(t, `package p

import (
	"runtime"
	"sync"
	"time"
)

type S struct{ mu sync.Mutex }

func (s *S) work(xs ...int) {}

func f(s *S, ch chan string) (string, bool) {
	go s.work(1, 2)
	xs := []int{3}
	go s.work(xs...)
	go func(a int) { ch <- "x" }(len(xs))
	time.Sleep(time.Millisecond)
	runtime.Gosched()
	v, ok := <-ch
	_ = len(ch) + cap(ch)
	close(ch)
	return v, ok
}
`, false)
	if err != nil {
		t.Fatal(err)
	}
	mustContain(t, got,
		"struct{ mu schedxrt.Mutex }",
		"{ schedxF, schedxA0, schedxA1 := s.work, 1, 2; schedxrt.Go(func() { schedxF(schedxA0, schedxA1) }) }",
		"schedxrt.Go(func() { schedxF(schedxA0...) })",
		`func(a int) { ch.Send("x") }`,
		"schedxrt.Sleep(time.Millisecond)", "schedxrt.Gosched()",
		"v, ok := (ch).Recv2()", "(ch).Len() + (ch).Cap()", "(ch).Close()",
		`_ "runtime"`, `_ "sync"`, "\t\"time\"")
}

func TestWrapsTestsInExplore(t *testing.T) {
	got, err := rewrite(t, `package p

import "testing"

func TestA(t *testing.T) { t.Log("a") }

func TestB(*testing.T) {}

func helper(t *testing.T) {}

func BenchmarkC(b *testing.B) {}
`, true)
	if err != nil {
		t.Fatal(err)
	}
	mustContain(t, got,
		`func TestA(t *testing.T) { schedxrt.Explore(t, func() { t.Log("a") })}`,
		"func TestB(schedxT *testing.T) { schedxrt.Explore(schedxT, func() {})}",
		"func helper(t *testing.T) {}", "func BenchmarkC(b *testing.B) {}")
}

func TestRejectsUncontrollableCode(t *testing.T) {
	cases := map[string]string{
		"sync.Cond": `package p
import "sync"
var c = sync.NewCond(&sync.Mutex{})`,
		"time.After": `package p
import "time"
func f() { <-time.After(time.Second) }`,
		"t.Parallel": `package p
import "testing"
func TestX(t *testing.T) { t.Parallel() }`,
		"etiqueta": `package p
func f(c chan int) {
L:
	select {
	case <-c:
		break L
	}
}`,
		"go con una función predefinida": `package p
func f() { go println() }`,
	}
	for want, src := range cases {
		_, err := rewrite(t, src, true)
		if err == nil || !strings.Contains(err.Error(), want) || !strings.Contains(err.Error(), "x.go:") {
			t.Errorf("%s: esperaba un rechazo con posición, obtuve %v", want, err)
		}
	}
}
