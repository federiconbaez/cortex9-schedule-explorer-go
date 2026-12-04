// Command schedx explora planificaciones de goroutines con PCT para encontrar deadlocks, goroutines colgadas
// y otros bugs de concurrencia que -race no ve, y los reproduce con una semilla.
package main

import (
	"encoding/json"
	"flag"
	"fmt"
	"io"
	"os"
	"strings"

	"github.com/federiconbaez/cortex9-schedule-explorer-go/internal/adapters/gotest"
	"github.com/federiconbaez/cortex9-schedule-explorer-go/internal/adapters/rewrite"
	"github.com/federiconbaez/cortex9-schedule-explorer-go/internal/app"
	"github.com/federiconbaez/cortex9-schedule-explorer-go/internal/ports"
)

const usage = `uso:
  schedx test [-runs 1000] [-depth 3] [-seed N] [-run REGEX] [-tags T] [-maxsteps N] [-json] [-v] PKG
  schedx rewrite [-tags T] -o DIR PKG

códigos de salida: 0 sin bugs, 1 bug encontrado, 2 error de uso o de reescritura
`

func main() { os.Exit(run(os.Args[1:], os.Stdout, os.Stderr)) }

func run(args []string, stdout, stderr io.Writer) int {
	if len(args) == 0 {
		_, _ = fmt.Fprint(stderr, usage)
		return 2
	}
	svc := app.Service{Rewriter: rewrite.Loader{}, Runner: gotest.Runner{Out: stdout}}
	switch args[0] {
	case "test":
		return cmdTest(svc, args[1:], stdout, stderr)
	case "rewrite":
		return cmdRewrite(svc, args[1:], stdout, stderr)
	case "-h", "--help", "help":
		_, _ = fmt.Fprint(stdout, usage)
		return 0
	}
	_, _ = fmt.Fprintf(stderr, "schedx: subcomando desconocido %q\n%s", args[0], usage)
	return 2
}

func cmdTest(svc app.Service, args []string, stdout, stderr io.Writer) int {
	fs := flag.NewFlagSet("test", flag.ContinueOnError)
	fs.SetOutput(stderr)
	o := ports.RunOptions{}
	fs.IntVar(&o.Runs, "runs", 1000, "planificaciones por test")
	fs.IntVar(&o.Depth, "depth", 3, "profundidad PCT (d−1 cambios de prioridad)")
	fs.Uint64Var(&o.Seed, "seed", 0, "primera semilla")
	fs.IntVar(&o.MaxSteps, "maxsteps", 20000, "pasos máximos por corrida")
	fs.StringVar(&o.Run, "run", "", "regex de tests (como go test -run)")
	fs.StringVar(&o.Tags, "tags", "", "build tags")
	asJSON := fs.Bool("json", false, "salida JSON")
	fs.BoolVar(&o.Verbose, "v", false, "mostrar la salida de go test")
	if err := fs.Parse(args); err != nil {
		return 2
	}
	if fs.NArg() != 1 || o.Runs < 1 || o.Depth < 1 {
		_, _ = fmt.Fprint(stderr, usage)
		return 2
	}
	pkg := fs.Arg(0)
	o.Replay = replayCommand(pkg, o)
	rep := svc.Test(".", pkg, o)
	if *asJSON {
		enc := json.NewEncoder(stdout)
		enc.SetIndent("", "  ")
		_ = enc.Encode(rep)
	} else {
		printReport(stdout, rep, o)
	}
	switch rep.Status {
	case app.StatusOK:
		return 0
	case app.StatusBug:
		return 1
	}
	if !*asJSON && !o.Verbose && rep.Output != "" {
		_, _ = fmt.Fprint(stderr, rep.Output)
	}
	return 2
}

func replayCommand(pkg string, o ports.RunOptions) string {
	parts := []string{"schedx test"}
	if o.Tags != "" {
		parts = append(parts, "-tags "+o.Tags)
	}
	if o.Run != "" {
		parts = append(parts, "-run '"+o.Run+"'")
	}
	return strings.Join(append(parts, pkg), " ")
}

func printReport(w io.Writer, rep app.Report, o ports.RunOptions) {
	switch rep.Status {
	case app.StatusOK:
		_, _ = fmt.Fprintf(w, "ok   %s: %d planificaciones por test (profundidad %d), sin fallas\n", rep.Package, rep.Runs, rep.Depth)
	case app.StatusError:
		_, _ = fmt.Fprintf(w, "error %s:\n%s\n", rep.Package, rep.Error)
	case app.StatusBug:
		for _, f := range rep.Findings {
			_, _ = fmt.Fprintf(w, "BUG  %s %s: %s (semilla %d, traza %s)\n", rep.Package, f.Test, f.Kind, f.Seed, f.Trace)
			if f.Detail != "" {
				_, _ = fmt.Fprintf(w, "%s\n", indent(f.Detail))
			}
			cmd := strings.Replace(replayCommand(rep.Pattern, o), "schedx test", fmt.Sprintf("schedx test -seed %d -runs 1 -depth %d", f.Seed, o.Depth), 1)
			if o.Run == "" {
				cmd = strings.Replace(cmd, " "+rep.Pattern, " -run '^"+f.Test+"$' "+rep.Pattern, 1)
			}
			_, _ = fmt.Fprintf(w, "     reproducir: %s\n", cmd)
		}
	}
}

func indent(s string) string { return "     " + strings.ReplaceAll(s, "\n", "\n     ") }

func cmdRewrite(svc app.Service, args []string, stdout, stderr io.Writer) int {
	fs := flag.NewFlagSet("rewrite", flag.ContinueOnError)
	fs.SetOutput(stderr)
	out := fs.String("o", "", "directorio de salida")
	tags := fs.String("tags", "", "build tags")
	if err := fs.Parse(args); err != nil {
		return 2
	}
	if fs.NArg() != 1 || *out == "" {
		_, _ = fmt.Fprint(stderr, usage)
		return 2
	}
	files, err := svc.Rewrite(".", fs.Arg(0), *tags, *out)
	if err != nil {
		_, _ = fmt.Fprintf(stderr, "schedx: %v\n", err)
		return 2
	}
	_, _ = fmt.Fprintf(stdout, "%d archivos escritos en %s\n", len(files), *out)
	return 0
}
