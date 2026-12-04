// Package gotest implementa ports.Runner invocando go test con -overlay.
package gotest

import (
	"bufio"
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"

	"github.com/federiconbaez/cortex9-schedule-explorer-go/internal/ports"
)

// Runner corre go test; si Verbose, copia la salida en Out.
type Runner struct{ Out io.Writer }

var _ ports.Runner = Runner{}

// Run escribe el overlay en un directorio temporal y corre go test sobre el paquete.
func (r Runner) Run(ov ports.Overlay, o ports.RunOptions) (ports.RunResult, error) {
	tmp, err := os.MkdirTemp("", "schedx-")
	if err != nil {
		return ports.RunResult{}, err
	}
	defer func() { _ = os.RemoveAll(tmp) }()
	replace := map[string]string{}
	i := 0
	for name, data := range ov.Files {
		dst := filepath.Join(tmp, strconv.Itoa(i)+".go")
		i++
		if err := os.WriteFile(dst, data, 0o600); err != nil {
			return ports.RunResult{}, err
		}
		replace[name] = dst
	}
	ovJSON, _ := json.Marshal(map[string]any{"Replace": replace})
	ovPath := filepath.Join(tmp, "overlay.json")
	if err := os.WriteFile(ovPath, ovJSON, 0o600); err != nil {
		return ports.RunResult{}, err
	}
	run := o.Run
	if run == "" {
		run = "^Test"
	}
	args := []string{"test", "-overlay", ovPath, "-count=1", "-v", "-vet=off", "-timeout", "10m", "-run", run}
	if o.Tags != "" {
		args = append(args, "-tags", o.Tags)
	}
	args = append(args, ov.Package)
	cmd := exec.Command("go", args...)
	cmd.Dir = ov.ModuleDir
	cmd.Env = append(os.Environ(),
		"SCHEDX_RUNS="+strconv.Itoa(o.Runs), "SCHEDX_DEPTH="+strconv.Itoa(o.Depth),
		"SCHEDX_SEED="+strconv.FormatUint(o.Seed, 10), "SCHEDX_MAXSTEPS="+strconv.Itoa(o.MaxSteps),
		"SCHEDX_REPLAY="+o.Replay)
	var buf bytes.Buffer
	var w io.Writer = &buf
	if o.Verbose && r.Out != nil {
		w = io.MultiWriter(&buf, r.Out)
	}
	cmd.Stdout, cmd.Stderr = w, w
	err = cmd.Run()
	var exit *exec.ExitError
	if err != nil && !errors.As(err, &exit) {
		return ports.RunResult{}, fmt.Errorf("no se pudo correr go test: %w", err)
	}
	return ports.RunResult{Passed: err == nil, Findings: Parse(buf.String()), Output: buf.String()}, nil
}

var (
	runRe  = regexp.MustCompile(`^=== RUN\s+(\S+)`)
	logRe  = regexp.MustCompile(`^\s+\S+\.go:\d+: (.*)$`)
	failRe = regexp.MustCompile(`SCHEDX FALLA: (.+) \(semilla (\d+), profundidad \d+, traza ([0-9a-f]+)\)`)
)

// Parse extrae las fallas que reportó el runtime en la salida de go test -v.
func Parse(out string) []ports.Finding {
	var found []ports.Finding
	test := ""
	var cur *ports.Finding
	var logs []string // mensajes del test en curso: explican un "test fallido"
	sc := bufio.NewScanner(strings.NewReader(out))
	sc.Buffer(make([]byte, 1<<20), 1<<20)
	for sc.Scan() {
		line := sc.Text()
		if m := runRe.FindStringSubmatch(line); m != nil {
			test, logs = m[1], nil
		}
		if m := failRe.FindStringSubmatch(line); m != nil {
			seed, _ := strconv.ParseUint(m[2], 10, 64)
			found = append(found, ports.Finding{Test: test, Kind: m[1], Seed: seed, Trace: m[3], Detail: strings.Join(logs, "\n")})
			cur = &found[len(found)-1]
			continue
		}
		if m := logRe.FindStringSubmatch(line); m != nil && cur == nil {
			logs = append(logs, m[1])
			continue
		}
		if cur == nil {
			continue
		}
		t := strings.TrimSpace(line)
		if t == "" || strings.HasPrefix(t, "---") || strings.HasPrefix(t, "===") || strings.HasPrefix(t, "reproducir:") || !strings.HasPrefix(line, "        ") {
			cur = nil
			continue
		}
		if cur.Detail != "" {
			cur.Detail += "\n"
		}
		cur.Detail += t
	}
	return found
}
