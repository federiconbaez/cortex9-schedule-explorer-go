// Package rewrite reescribe un paquete Go para que su concurrencia pase por el runtime controlado.
// Las ediciones son textuales y anidadas sobre el AST tipado: no se agregan saltos de línea, así que
// los archivos:línea de los diagnósticos coinciden con el código original.
package rewrite

import (
	"fmt"
	"go/ast"
	"go/token"
	"go/types"
	"slices"
	"sort"
	"strconv"
	"strings"
)

// RtName es el nombre con el que el código reescrito importa el runtime.
const RtName = "schedxrt"

type edit struct {
	start, end int
	text       func() string
}

type fileRewriter struct {
	fset     *token.FileSet
	tf       *token.File
	src      []byte
	info     *types.Info
	pkg      *types.Package
	edits    []edit
	errs     []string
	replaced map[*ast.Ident]bool // identificadores de paquete cuyo selector se reemplazó
	recv2    map[*ast.UnaryExpr]bool
	inSelect map[ast.Node]bool
	active   map[int]bool // ediciones que se están renderizando
	isTest   bool
}

func (r *fileRewriter) off(p token.Pos) int { return r.tf.Offset(p) }

func (r *fileRewriter) add(from, to token.Pos, text func() string) {
	r.edits = append(r.edits, edit{r.off(from), r.off(to), text})
}

func (r *fileRewriter) reject(n ast.Node, format string, args ...any) {
	msg := fmt.Sprintf("%s: %s", r.fset.Position(n.Pos()), fmt.Sprintf(format, args...))
	if !slices.Contains(r.errs, msg) {
		r.errs = append(r.errs, msg)
	}
}

// render devuelve src[s:e) con las ediciones contenidas aplicadas (las anidadas las aplica cada edición).
func (r *fileRewriter) render(s, e int) string {
	var b strings.Builder
	i := s
	for k, ed := range r.edits {
		if ed.start < i || ed.end > e || r.active[k] {
			continue
		}
		b.Write(r.src[i:ed.start])
		r.active[k] = true // una edición puede abarcar el mismo rango que el nodo que renderiza
		b.WriteString(ed.text())
		delete(r.active, k)
		i = ed.end
	}
	b.Write(r.src[i:e])
	return b.String()
}

func (r *fileRewriter) node(n ast.Node) string { return r.render(r.off(n.Pos()), r.off(n.End())) }

func (r *fileRewriter) qualifier(p *types.Package) string {
	if p == r.pkg {
		return ""
	}
	return p.Name()
}

func (r *fileRewriter) chanOf(e ast.Expr) (*types.Chan, bool) {
	t := r.info.TypeOf(e)
	if t == nil {
		return nil, false
	}
	c, ok := t.Underlying().(*types.Chan)
	return c, ok
}

func (r *fileRewriter) pkgSel(e ast.Expr) (path, name string, id *ast.Ident) {
	sel, ok := e.(*ast.SelectorExpr)
	if !ok {
		return "", "", nil
	}
	x, ok := sel.X.(*ast.Ident)
	if !ok {
		return "", "", nil
	}
	pn, ok := r.info.Uses[x].(*types.PkgName)
	if !ok {
		return "", "", nil
	}
	return pn.Imported().Path(), sel.Sel.Name, x
}

func isBuiltin(info *types.Info, e ast.Expr, name string) bool {
	id, ok := ast.Unparen(e).(*ast.Ident)
	if !ok || id.Name != name {
		return false
	}
	_, ok = info.Uses[id].(*types.Builtin)
	return ok
}

var replaceable = map[string]map[string]bool{
	"sync":    {"Mutex": true, "RWMutex": true, "WaitGroup": true, "Once": true},
	"time":    {"Sleep": true},
	"runtime": {"Gosched": true},
}

var unsupported = map[string]map[string]string{
	"sync": {
		"Cond": "sync.Cond no está soportado", "NewCond": "sync.Cond no está soportado",
		"OnceFunc": "sync.OnceFunc no está soportado (usá sync.Once)", "OnceValue": "sync.OnceValue no está soportado (usá sync.Once)",
		"OnceValues": "sync.OnceValues no está soportado (usá sync.Once)",
	},
}

func (r *fileRewriter) visit(n ast.Node) bool {
	switch n := n.(type) {
	case *ast.SelectorExpr:
		path, name, id := r.pkgSel(n)
		if id == nil {
			return true
		}
		if msg, bad := unsupported[path][name]; bad {
			r.reject(n, "%s", msg)
		}
		if replaceable[path][name] {
			r.replaced[id] = true
			r.add(n.Pos(), n.End(), func() string { return RtName + "." + name })
			return false
		}
	case *ast.ChanType:
		r.add(n.Pos(), n.End(), func() string { return "*" + RtName + ".Chan[" + r.node(n.Value) + "]" })
	case *ast.CallExpr:
		r.call(n)
	case *ast.UnaryExpr:
		if n.Op == token.ARROW && !r.inSelect[n] {
			r.local(n.X)
			method := ".Recv()"
			if r.recv2[n] {
				method = ".Recv2()"
			}
			r.add(n.Pos(), n.End(), func() string { return "(" + r.node(n.X) + ")" + method })
		}
	case *ast.SendStmt:
		if !r.inSelect[n] {
			r.local(n.Chan)
			r.add(n.Pos(), n.End(), func() string { return r.node(n.Chan) + ".Send(" + r.node(n.Value) + ")" })
		}
	case *ast.AssignStmt:
		if len(n.Lhs) == 2 && len(n.Rhs) == 1 {
			if u, ok := ast.Unparen(n.Rhs[0]).(*ast.UnaryExpr); ok && u.Op == token.ARROW {
				r.recv2[u] = true
			}
		}
	case *ast.ValueSpec:
		if len(n.Names) == 2 && len(n.Values) == 1 {
			if u, ok := ast.Unparen(n.Values[0]).(*ast.UnaryExpr); ok && u.Op == token.ARROW {
				r.recv2[u] = true
			}
		}
	case *ast.RangeStmt:
		if _, ok := r.chanOf(n.X); ok {
			r.local(n.X)
			r.add(n.X.Pos(), n.X.End(), func() string { return "(" + r.node(n.X) + ").All()" })
		}
	case *ast.GoStmt:
		r.goStmt(n)
	case *ast.LabeledStmt:
		if _, ok := n.Stmt.(*ast.SelectStmt); ok {
			r.reject(n, "select con etiqueta no soportado: sacá la etiqueta o ponela en el for que lo contiene")
		}
	case *ast.SelectStmt:
		r.selectStmt(n)
	case *ast.FuncDecl:
		r.testFunc(n)
	}
	return true
}

func (r *fileRewriter) call(n *ast.CallExpr) {
	switch {
	case isBuiltin(r.info, n.Fun, "make") && len(n.Args) > 0:
		ct, ok := ast.Unparen(n.Args[0]).(*ast.ChanType)
		if !ok {
			return
		}
		r.add(n.Pos(), n.End(), func() string {
			size := "0"
			if len(n.Args) > 1 {
				size = r.node(n.Args[1])
			}
			return RtName + ".MakeChan[" + r.node(ct.Value) + "](" + size + ")"
		})
	case len(n.Args) == 1 && (isBuiltin(r.info, n.Fun, "close") || isBuiltin(r.info, n.Fun, "len") || isBuiltin(r.info, n.Fun, "cap")):
		if _, ok := r.chanOf(n.Args[0]); !ok {
			return
		}
		r.local(n.Args[0])
		method := map[string]string{"close": "Close", "len": "Len", "cap": "Cap"}[ast.Unparen(n.Fun).(*ast.Ident).Name]
		r.add(n.Pos(), n.End(), func() string { return "(" + r.node(n.Args[0]) + ")." + method + "()" })
	default:
		if sel, ok := n.Fun.(*ast.SelectorExpr); ok && sel.Sel.Name == "Parallel" && r.isTestingT(sel.X) {
			r.reject(n, "t.Parallel no está soportado: la exploración corre una planificación por vez")
		}
		if _, ok := r.chanOf(n); ok {
			if fn := typeutilCallee(r.info, n); fn != nil && fn.Pkg() != nil && fn.Pkg() != r.pkg {
				r.reject(n, "el canal lo crea %s.%s, fuera del paquete: schedx no puede controlarlo", fn.Pkg().Name(), fn.Name())
			}
		}
	}
}

func typeutilCallee(info *types.Info, call *ast.CallExpr) types.Object {
	switch f := ast.Unparen(call.Fun).(type) {
	case *ast.Ident:
		return info.Uses[f]
	case *ast.SelectorExpr:
		if s, ok := info.Selections[f]; ok {
			return s.Obj()
		}
		return info.Uses[f.Sel]
	}
	return nil
}

func (r *fileRewriter) isTestingT(e ast.Expr) bool {
	t := r.info.TypeOf(e)
	p, ok := t.(*types.Pointer)
	if !ok {
		return false
	}
	nt, ok := p.Elem().(*types.Named)
	return ok && nt.Obj().Pkg() != nil && nt.Obj().Pkg().Path() == "testing" && nt.Obj().Name() == "T"
}

// local rechaza operaciones sobre canales que vienen de otro paquete (time.After, ctx.Done, ...).
func (r *fileRewriter) local(e ast.Expr) {
	switch x := ast.Unparen(e).(type) {
	case *ast.SelectorExpr:
		if s, ok := r.info.Selections[x]; ok && s.Obj().Pkg() != nil && s.Obj().Pkg() != r.pkg {
			r.reject(e, "el canal %s pertenece a %s: schedx no puede controlarlo", r.node(e), s.Obj().Pkg().Path())
		}
	case *ast.CallExpr:
		if fn := typeutilCallee(r.info, x); fn != nil && fn.Pkg() != nil && fn.Pkg() != r.pkg {
			r.reject(e, "el canal lo crea %s.%s, fuera del paquete: schedx no puede controlarlo", fn.Pkg().Name(), fn.Name())
		}
	}
}

func (r *fileRewriter) goStmt(n *ast.GoStmt) {
	c := n.Call
	if id, ok := ast.Unparen(c.Fun).(*ast.Ident); ok {
		if _, b := r.info.Uses[id].(*types.Builtin); b {
			r.reject(n, "go con una función predefinida (%s) no está soportado", id.Name)
			return
		}
	}
	r.add(n.Pos(), n.End(), func() string {
		names := []string{"schedxF"}
		vals := []string{r.node(c.Fun)}
		for i, a := range c.Args {
			names = append(names, "schedxA"+strconv.Itoa(i))
			vals = append(vals, r.node(a))
		}
		ell := ""
		if c.Ellipsis.IsValid() {
			ell = "..."
		}
		return fmt.Sprintf("{ %s := %s; %s.Go(func() { schedxF(%s%s) }) }",
			strings.Join(names, ", "), strings.Join(vals, ", "), RtName, strings.Join(names[1:], ", "), ell)
	})
}

func (r *fileRewriter) selectStmt(n *ast.SelectStmt) {
	hasDefault := false
	var regs []func() string
	idx := 0
	for _, s := range n.Body.List {
		cc := s.(*ast.CommClause)
		if cc.Comm == nil {
			hasDefault = true
			continue
		}
		i := idx
		idx++
		var reg, decl func() string
		switch c := cc.Comm.(type) {
		case *ast.SendStmt:
			r.inSelect[c] = true
			r.local(c.Chan)
			reg = func() string {
				return fmt.Sprintf("%s.SelectSend(schedxS, %s, %s); ", RtName, r.node(c.Chan), r.node(c.Value))
			}
			decl = func() string { return "" }
		case *ast.ExprStmt:
			u := ast.Unparen(c.X).(*ast.UnaryExpr)
			r.inSelect[u] = true
			r.local(u.X)
			reg = func() string { return fmt.Sprintf("%s.SelectRecv(schedxS, %s); ", RtName, r.node(u.X)) }
			decl = func() string { return "" }
		case *ast.AssignStmt:
			u := ast.Unparen(c.Rhs[0]).(*ast.UnaryExpr)
			r.inSelect[u] = true
			r.local(u.X)
			ch, _ := r.chanOf(u.X)
			elem := r.typeStr(ch.Elem())
			reg = func() string { return fmt.Sprintf("%s.SelectRecv(schedxS, %s); ", RtName, r.node(u.X)) }
			decl = func() string {
				lhs := make([]string, len(c.Lhs))
				for j, l := range c.Lhs {
					lhs[j] = r.node(l)
				}
				vals := RtName + ".SelectValue[" + elem + "](schedxS)"
				if len(lhs) == 2 {
					vals += ", schedxS.OK()"
				}
				if c.Tok == token.DEFINE && allBlank(lhs) {
					return ""
				}
				return fmt.Sprintf(" %s %s %s;", strings.Join(lhs, ", "), c.Tok, vals)
			}
		default:
			r.reject(cc, "forma de select no soportada")
			return
		}
		r.add(cc.Case, cc.Colon+1, func() string { return fmt.Sprintf("case %d:%s", i, decl()) })
		regs = append(regs, reg)
	}
	for _, s := range n.Body.List {
		if cc := s.(*ast.CommClause); cc.Comm == nil {
			r.add(cc.Case, cc.Colon+1, func() string { return "default:" })
		}
	}
	r.add(n.Pos(), n.End(), func() string {
		var b strings.Builder
		b.WriteString("{ schedxS := " + RtName + ".NewSelect(); ")
		for _, reg := range regs {
			b.WriteString(reg())
		}
		fmt.Fprintf(&b, "switch schedxS.Wait(%t) ", hasDefault)
		b.WriteString(r.node(n.Body))
		b.WriteString(" }")
		return b.String()
	})
}

// typeStr escribe un tipo con los canales ya reemplazados por el runtime.
func (r *fileRewriter) typeStr(t types.Type) string {
	switch t := t.(type) {
	case *types.Chan:
		return "*" + RtName + ".Chan[" + r.typeStr(t.Elem()) + "]"
	case *types.Slice:
		return "[]" + r.typeStr(t.Elem())
	case *types.Pointer:
		return "*" + r.typeStr(t.Elem())
	case *types.Array:
		return fmt.Sprintf("[%d]%s", t.Len(), r.typeStr(t.Elem()))
	case *types.Map:
		return "map[" + r.typeStr(t.Key()) + "]" + r.typeStr(t.Elem())
	}
	return types.TypeString(t, r.qualifier)
}

func allBlank(xs []string) bool {
	for _, x := range xs {
		if x != "_" {
			return false
		}
	}
	return true
}

// testFunc envuelve el cuerpo de cada TestXxx(t *testing.T) en schedxrt.Explore.
func (r *fileRewriter) testFunc(fd *ast.FuncDecl) {
	if !r.isTest || fd.Recv != nil || fd.Body == nil || !strings.HasPrefix(fd.Name.Name, "Test") || fd.Name.Name == "TestMain" {
		return
	}
	params := fd.Type.Params.List
	if len(params) != 1 || len(params[0].Names) > 1 || !r.isTestingT(params[0].Type) {
		return
	}
	name := "schedxT"
	p := params[0]
	switch {
	case len(p.Names) == 0:
		r.add(p.Type.Pos(), p.Type.Pos(), func() string { return name + " " })
	case p.Names[0].Name == "_":
		r.add(p.Names[0].Pos(), p.Names[0].End(), func() string { return name })
	default:
		name = p.Names[0].Name
	}
	r.add(fd.Body.Lbrace+1, fd.Body.Lbrace+1, func() string { return " " + RtName + ".Explore(" + name + ", func() {" })
	r.add(fd.Body.Rbrace, fd.Body.Rbrace, func() string { return "})" })
}

// imports deja como import en blanco los paquetes que ya no se usan y agrega el runtime.
func (r *fileRewriter) imports(f *ast.File, rtPath string) {
	used := map[*types.PkgName]bool{}
	for id, obj := range r.info.Uses {
		if pn, ok := obj.(*types.PkgName); ok && !r.replaced[id] && r.tf.Base() <= int(id.Pos()) && int(id.Pos()) <= r.tf.Base()+r.tf.Size() {
			used[pn] = true
		}
	}
	for _, spec := range f.Imports {
		obj := r.info.Defs[spec.Name]
		if obj == nil {
			obj = r.info.Implicits[spec]
		}
		pn, ok := obj.(*types.PkgName)
		if !ok || used[pn] || (spec.Name != nil && (spec.Name.Name == "_" || spec.Name.Name == ".")) {
			continue
		}
		path := spec.Path.Value
		r.add(spec.Pos(), spec.End(), func() string { return "_ " + path })
	}
	r.add(f.Name.End(), f.Name.End(), func() string { return "; import " + RtName + " " + strconv.Quote(rtPath) })
}

// File reescribe un archivo. isTest indica si es un _test.go (sus TestXxx se envuelven).
func File(fset *token.FileSet, f *ast.File, src []byte, info *types.Info, pkg *types.Package, rtPath string, isTest bool) ([]byte, error) {
	r := &fileRewriter{
		fset: fset, tf: fset.File(f.Pos()), src: src, info: info, pkg: pkg, isTest: isTest,
		replaced: map[*ast.Ident]bool{}, recv2: map[*ast.UnaryExpr]bool{}, inSelect: map[ast.Node]bool{}, active: map[int]bool{},
	}
	ast.Inspect(f, func(n ast.Node) bool {
		if n == nil {
			return false
		}
		return r.visit(n)
	})
	if len(r.errs) > 0 {
		return nil, fmt.Errorf("%s", strings.Join(r.errs, "\n"))
	}
	r.imports(f, rtPath)
	sort.SliceStable(r.edits, func(i, j int) bool {
		a, b := r.edits[i], r.edits[j]
		if a.start != b.start {
			return a.start < b.start
		}
		if (a.start == a.end) != (b.start == b.end) {
			return a.start == a.end // inserciones antes que reemplazos en la misma posición
		}
		return a.end > b.end
	})
	return []byte(r.render(0, len(src))), nil
}
