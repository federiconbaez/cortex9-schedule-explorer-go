// Package app orquesta: reescribir el paquete, explorar planificaciones y resumir.
package app

import (
	"os"
	"path/filepath"

	"github.com/federiconbaez/cortex9-schedule-explorer-go/internal/ports"
)

// Estados del reporte.
const (
	StatusOK    = "ok"
	StatusBug   = "bug"
	StatusError = "error"
)

// Report es el resultado de schedx test.
type Report struct {
	Pattern  string          `json:"pattern"`
	Package  string          `json:"package"`
	Status   string          `json:"status"`
	Runs     int             `json:"runs"`
	Depth    int             `json:"depth"`
	Findings []ports.Finding `json:"findings"`
	Error    string          `json:"error,omitempty"`
	Output   string          `json:"-"`
}

// Service une los puertos.
type Service struct {
	Rewriter ports.Rewriter
	Runner   ports.Runner
}

// Test reescribe el paquete y corre la exploración.
func (s Service) Test(dir, pattern string, o ports.RunOptions) Report {
	rep := Report{Pattern: pattern, Package: pattern, Runs: o.Runs, Depth: o.Depth, Findings: []ports.Finding{}}
	ov, err := s.Rewriter.Rewrite(dir, pattern, o.Tags)
	if err != nil {
		rep.Status, rep.Error = StatusError, err.Error()
		return rep
	}
	rep.Package = ov.Package
	res, err := s.Runner.Run(ov, o)
	switch {
	case err != nil:
		rep.Status, rep.Error = StatusError, err.Error()
	case len(res.Findings) > 0:
		rep.Status, rep.Findings = StatusBug, res.Findings
	case !res.Passed:
		rep.Status, rep.Error = StatusError, "go test falló sin un reporte de schedx (¿no compila o falla fuera de la exploración?)"
	default:
		rep.Status = StatusOK
	}
	rep.Output = res.Output
	return rep
}

// Rewrite escribe en out lo que schedx compilaría, con las rutas relativas al módulo.
func (s Service) Rewrite(dir, pattern, tags, out string) ([]string, error) {
	ov, err := s.Rewriter.Rewrite(dir, pattern, tags)
	if err != nil {
		return nil, err
	}
	var written []string
	for name, data := range ov.Files {
		rel, err := filepath.Rel(ov.ModuleDir, name)
		if err != nil {
			return nil, err
		}
		dst := filepath.Join(out, rel)
		if err := os.MkdirAll(filepath.Dir(dst), 0o755); err != nil {
			return nil, err
		}
		if err := os.WriteFile(dst, data, 0o644); err != nil {
			return nil, err
		}
		written = append(written, rel)
	}
	return written, nil
}
