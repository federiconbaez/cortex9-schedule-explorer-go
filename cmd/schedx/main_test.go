package main

import (
	"bytes"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"

	"github.com/federiconbaez/cortex9-schedule-explorer-go/internal/app"
)

func schedx(t *testing.T, args ...string) (int, string) {
	t.Helper()
	var out, errb bytes.Buffer
	code := run(args, &out, &errb)
	return code, out.String() + errb.String()
}

func chdirRoot(t *testing.T) {
	t.Helper()
	t.Chdir(filepath.Join("..", ".."))
}

var bugs = []struct{ pkg, kind string }{
	{"lockorder", "deadlock"},
	{"philosophers", "deadlock"},
	{"checkthenact", "test fallido"},
	{"doubleclose", "panic"},
	{"wgadd", "test fallido"},
	{"leak", "goroutines colgadas"},
	{"initorder", "test fallido"},
	{"lostupdate", "test fallido"},
}

// Aceptación: los 8 bugs sembrados se encuentran en ≤ 1000 corridas y la semilla reproduce la traza.
func TestFindsAllSeededBugsAndReplays(t *testing.T) {
	chdirRoot(t)
	for _, b := range bugs {
		pkg := "./examples/bugs/" + b.pkg
		code, out := schedx(t, "test", "-json", "-tags", "bugs", pkg)
		var rep app.Report
		if err := json.Unmarshal([]byte(out), &rep); err != nil {
			t.Fatalf("%s: JSON inválido: %v\n%s", b.pkg, err, out)
		}
		if code != 1 || rep.Status != app.StatusBug || len(rep.Findings) != 1 || rep.Findings[0].Kind != b.kind {
			t.Errorf("%s: esperaba un bug %q con código 1, obtuve %d %+v", b.pkg, b.kind, code, rep)
			continue
		}
		f := rep.Findings[0]
		code, out = schedx(t, "test", "-json", "-tags", "bugs", "-runs", "1", "-seed", fmt.Sprint(f.Seed), pkg)
		var again app.Report
		_ = json.Unmarshal([]byte(out), &again)
		if code != 1 || len(again.Findings) != 1 || again.Findings[0].Trace != f.Trace || again.Findings[0].Detail != f.Detail {
			t.Errorf("%s: la semilla %d no reproduce la traza %s: %+v", b.pkg, f.Seed, f.Trace, again)
		}
	}
}

func TestCorrectCodePassesAndReportsReplayCommand(t *testing.T) {
	chdirRoot(t)
	for _, pkg := range []string{"./examples/fixed/bank", "./examples/fixed/pipeline"} {
		if code, out := schedx(t, "test", "-runs", "300", pkg); code != 0 || !strings.Contains(out, "sin fallas") {
			t.Errorf("%s: esperaba 0, obtuve %d:\n%s", pkg, code, out)
		}
	}
	code, out := schedx(t, "test", "-tags", "bugs", "./examples/bugs/lockorder")
	want := regexp.MustCompile(`reproducir: schedx test -seed \d+ -runs 1 -depth 3 -tags bugs -run '\^TestOpposingTransfers\$' ./examples/bugs/lockorder`)
	if code != 1 || !want.MatchString(out) || !strings.Contains(out, "bloqueada en Lock (bank.go:") {
		t.Fatalf("salida de texto inesperada (%d):\n%s", code, out)
	}
}

func TestRejectsWhatItCannotControl(t *testing.T) {
	chdirRoot(t)
	code, out := schedx(t, "test", "./cmd/schedx/testdata/unsupported")
	for _, want := range []string{"wait.go:12:8: sync.Cond no está soportado", "wait.go:20:9: el canal lo crea time.After"} {
		if !strings.Contains(out, want) {
			t.Errorf("falta %q en:\n%s", want, out)
		}
	}
	if code != 2 {
		t.Errorf("código %d, esperaba 2", code)
	}
}

func TestRewriteKeepsLinesAndUsage(t *testing.T) {
	chdirRoot(t)
	dir := t.TempDir()
	if code, out := schedx(t, "rewrite", "-o", dir, "./examples/fixed/pipeline"); code != 0 {
		t.Fatalf("rewrite: %d %s", code, out)
	}
	orig, _ := os.ReadFile("examples/fixed/pipeline/pipeline.go")
	got, err := os.ReadFile(filepath.Join(dir, "examples/fixed/pipeline/pipeline.go"))
	if err != nil {
		t.Fatal(err)
	}
	if bytes.Count(orig, []byte("\n")) != bytes.Count(got, []byte("\n")) {
		t.Fatalf("la reescritura cambió la cantidad de líneas:\n%s", got)
	}
	for _, want := range []string{"schedxrt.MakeChan[int](workers)", "schedxrt.Go(func()", "schedxS.Wait(false)", "(in).All()", "schedxrt.Sleep(time.Millisecond)"} {
		if !bytes.Contains(got, []byte(want)) {
			t.Errorf("falta %q en la reescritura:\n%s", want, got)
		}
	}
	if code, _ := schedx(t); code != 2 {
		t.Errorf("sin argumentos debería salir con 2")
	}
	if code, _ := schedx(t, "test", "-runs", "0", "./examples/fixed/bank"); code != 2 {
		t.Errorf("-runs 0 debería salir con 2")
	}
}
