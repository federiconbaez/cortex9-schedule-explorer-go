package rewrite

import (
	"fmt"
	"io/fs"
	"os"
	"path"
	"path/filepath"
	"strings"

	"golang.org/x/tools/go/packages"

	schedx "github.com/federiconbaez/cortex9-schedule-explorer-go"
	"github.com/federiconbaez/cortex9-schedule-explorer-go/internal/ports"
)

// Loader implementa ports.Rewriter con go/packages.
type Loader struct{}

var _ ports.Rewriter = Loader{}

const loadMode = packages.NeedName | packages.NeedFiles | packages.NeedCompiledGoFiles | packages.NeedSyntax |
	packages.NeedTypes | packages.NeedTypesInfo | packages.NeedModule | packages.NeedImports

// Rewrite carga el paquete con sus tests y devuelve el overlay con lo reescrito y el runtime.
func (Loader) Rewrite(dir, pattern, tags string) (ports.Overlay, error) {
	cfg := &packages.Config{Mode: loadMode, Dir: dir, Tests: true}
	if tags != "" {
		cfg.BuildFlags = []string{"-tags=" + tags}
	}
	pkgs, err := packages.Load(cfg, pattern)
	if err != nil {
		return ports.Overlay{}, err
	}
	var errs []string
	packages.Visit(pkgs, nil, func(p *packages.Package) {
		for _, e := range p.Errors {
			errs = append(errs, e.Error())
		}
	})
	if len(errs) > 0 {
		return ports.Overlay{}, fmt.Errorf("el paquete no compila:\n%s", strings.Join(errs, "\n"))
	}
	var base []*packages.Package
	for _, p := range pkgs {
		if !strings.Contains(p.ID, " ") && !strings.HasSuffix(p.ID, ".test") && !strings.HasSuffix(p.PkgPath, "_test") {
			base = append(base, p)
		}
	}
	if len(base) != 1 {
		return ports.Overlay{}, fmt.Errorf("schedx trabaja sobre un paquete por vez y %q resolvió a %d", pattern, len(base))
	}
	b := base[0]
	if b.Module == nil {
		return ports.Overlay{}, fmt.Errorf("%s no está dentro de un módulo", b.PkgPath)
	}
	targets := []*packages.Package{b}
	for _, p := range pkgs {
		if p.ID == b.PkgPath+" ["+b.PkgPath+".test]" {
			targets[0] = p
		}
		if p.PkgPath == b.PkgPath+"_test" {
			targets = append(targets, p)
		}
	}
	rtPath := b.Module.Path + "/internal/" + RtName
	ov := ports.Overlay{ModuleDir: b.Module.Dir, Package: b.PkgPath, Files: map[string][]byte{}}
	for _, p := range targets {
		for i, f := range p.Syntax {
			name := p.CompiledGoFiles[i]
			if _, done := ov.Files[name]; done {
				continue
			}
			src, err := os.ReadFile(name)
			if err != nil {
				return ports.Overlay{}, err
			}
			out, err := File(p.Fset, f, src, p.TypesInfo, p.Types, rtPath, strings.HasSuffix(name, "_test.go"))
			if err != nil {
				errs = append(errs, err.Error())
				continue
			}
			ov.Files[name] = out
		}
	}
	if len(errs) > 0 {
		return ports.Overlay{}, fmt.Errorf("no se puede controlar la concurrencia de %s:\n%s", b.PkgPath, strings.Join(errs, "\n"))
	}
	return ov, addRuntime(ov, filepath.Join(b.Module.Dir, "internal", RtName), rtPath)
}

func addRuntime(ov ports.Overlay, dir, rtPath string) error {
	copyDir := func(src, dst string) error {
		ents, err := fs.ReadDir(schedx.RuntimeSources, src)
		if err != nil {
			return err
		}
		for _, e := range ents {
			if strings.HasSuffix(e.Name(), "_test.go") {
				continue
			}
			data, err := fs.ReadFile(schedx.RuntimeSources, path.Join(src, e.Name()))
			if err != nil {
				return err
			}
			data = []byte(strings.ReplaceAll(string(data), `"`+schedx.SelfModule+`/internal/domain/pct"`, `"`+rtPath+`/pct"`))
			ov.Files[filepath.Join(dst, e.Name())] = data
		}
		return nil
	}
	if err := copyDir("internal/adapters/rt", dir); err != nil {
		return err
	}
	return copyDir("internal/domain/pct", filepath.Join(dir, "pct"))
}
