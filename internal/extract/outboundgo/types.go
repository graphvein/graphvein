package outboundgo

import (
	"path"

	"github.com/graphvein/graphvein/internal/lang/facts"
)

// goType is a named type as the pass reads it: a standard library type
// (std, the import path) or a type of a package of the module (dir), with
// the pointer mark of *T.
type goType struct {
	std, dir, name string
	ptr            bool
}

func (t goType) httpClient() bool { return t.std == "net/http" && t.name == "Client" }

// maxTypeSteps bounds one static type inference.
const maxTypeSteps = 32

// isClient reports whether a receiver's static type is *http.Client or
// http.Client (rows OB-GO2 and OB-GO3), proven by a declared type, a
// composite literal, new(http.Client), http.DefaultClient, a function of
// the module whose one result type is one of those, or a field of the
// method's receiver type (or of a parameter's) declared so. A static type
// holds whatever a local is later assigned, so only the declaration is
// read.
func (l *linker) isClient(s scope, e facts.GoOutExpr) bool {
	steps := 0
	t, ok := l.typeOf(s, e, &steps)
	return ok && t.httpClient()
}

func (l *linker) typeOf(s scope, e facts.GoOutExpr, steps *int) (goType, bool) {
	*steps++
	if *steps > maxTypeSteps {
		return goType{}, false
	}
	switch e.Kind {
	case facts.GoOutLocal:
		if s.fn == nil || e.Local < 1 || e.Local > len(s.fn.Locals) {
			return goType{}, false
		}
		v := s.fn.Locals[e.Local-1]
		if v.Type != nil {
			return l.typeExpr(s.file, *v.Type)
		}
		if len(v.Values) > 0 {
			return l.valueType(s, v.Values[0], steps)
		}
	case facts.GoOutFree:
		return l.packageVarType(s.file, e.Name, steps)
	case facts.GoOutCall, facts.GoOutAddr, facts.GoOutComposite:
		// A receiver written as the value itself: f().Do(req).
		return l.valueType(s, e, steps)
	case facts.GoOutSelect:
		if e.X == nil {
			return goType{}, false
		}
		if std, name := l.selectedStd(s.file, e); std == "net/http" && name == "DefaultClient" {
			return goType{std: "net/http", name: "Client", ptr: true}, true
		}
		if e.X.Kind == facts.GoOutFree && l.isImport(s.file, e.X.Name) {
			return goType{}, false
		}
		owner, ok := l.typeOf(s, *e.X, steps)
		if !ok || owner.dir == "" {
			return goType{}, false
		}
		return l.fieldType(owner, e.Name)
	}
	return goType{}, false
}

// valueType is the static type of a defining value.
func (l *linker) valueType(s scope, v facts.GoOutExpr, steps *int) (goType, bool) {
	switch v.Kind {
	case facts.GoOutAddr:
		if v.X != nil && v.X.Kind == facts.GoOutComposite && v.X.X != nil {
			t, ok := l.typeExpr(s.file, *v.X.X)
			if ok && !t.ptr {
				t.ptr = true
				return t, true
			}
		}
	case facts.GoOutComposite:
		if v.X != nil {
			return l.typeExpr(s.file, *v.X)
		}
	case facts.GoOutCall:
		if v.Result != 0 || v.X == nil {
			return goType{}, false
		}
		if v.X.Kind == facts.GoOutFree && v.X.Name == "new" && len(v.Args) == 1 && l.packageOf(s.file) != nil && !l.packageDeclares(s.file, "new") {
			t, ok := l.typeExpr(s.file, v.Args[0])
			if ok && !t.ptr {
				t.ptr = true
				return t, true
			}
			return goType{}, false
		}
		return l.resultType(s.file, *v.X)
	case facts.GoOutSelect, facts.GoOutLocal, facts.GoOutFree:
		if v.Result == 0 {
			return l.typeOf(s, v, steps)
		}
	}
	return goType{}, false
}

// resultType is the one declared result type of the function a callee
// names: F of the file's package, or pkg.F of a package of the module
// (the Signatures of the payload).
func (l *linker) resultType(file string, callee facts.GoOutExpr) (goType, bool) {
	var dir, name string
	switch {
	case callee.Kind == facts.GoOutFree:
		pkg := l.packageOf(file)
		if pkg == nil || l.isImport(file, callee.Name) {
			return goType{}, false
		}
		dir, name = pkg.dir, callee.Name
	case callee.Kind == facts.GoOutSelect && callee.X != nil && callee.X.Kind == facts.GoOutFree:
		d, ok := l.moduleBinding(file, callee.X.Name)
		if !ok {
			return goType{}, false
		}
		dir, name = d, callee.Name
	default:
		return goType{}, false
	}
	pkg := l.packageAt(dir)
	if pkg == nil {
		return goType{}, false
	}
	var found *facts.GoSignature
	var foundFile string
	for _, f := range pkg.files {
		for i, sig := range l.files[f].Go.Signatures {
			if sig.Name == name {
				if found != nil {
					return goType{}, false
				}
				found, foundFile = &l.files[f].Go.Signatures[i], f
			}
		}
	}
	if found == nil {
		return goType{}, false
	}
	return l.declaredType(foundFile, found.Result)
}

// packageDeclares reports whether file's package declares name at
// package level (a declaration shadows a predeclared identifier).
func (l *linker) packageDeclares(file, name string) bool {
	pkg := l.packageOf(file)
	if pkg == nil {
		return true
	}
	for _, f := range pkg.files {
		for _, p := range l.files[f].Go.Predeclared {
			if p == name {
				return true
			}
		}
	}
	return false
}

// packageVarType is the static type of a package-level var of file's
// package, from its declared type or initializer.
func (l *linker) packageVarType(file, name string, steps *int) (goType, bool) {
	if l.isImport(file, name) {
		return goType{}, false
	}
	pkg := l.packageOf(file)
	if pkg == nil {
		return goType{}, false
	}
	var found *facts.GoOutVar
	var foundFile string
	for _, f := range pkg.files {
		o := l.files[f].Go.Outbound
		if o == nil {
			continue
		}
		for i := range o.Vars {
			if o.Vars[i].Name == name {
				if found != nil {
					return goType{}, false
				}
				found, foundFile = &o.Vars[i], f
			}
		}
	}
	if found == nil {
		return goType{}, false
	}
	if found.Type != nil {
		return l.typeExpr(foundFile, *found.Type)
	}
	if found.Value != nil {
		return l.valueType(scope{file: foundFile}, *found.Value, steps)
	}
	return goType{}, false
}

// typeExpr reads a type written in file: T, *T, pkg.T and *pkg.T.
func (l *linker) typeExpr(file string, e facts.GoOutExpr) (goType, bool) {
	switch e.Kind {
	case facts.GoOutStar:
		if e.X == nil {
			return goType{}, false
		}
		t, ok := l.typeExpr(file, *e.X)
		if !ok || t.ptr {
			return goType{}, false
		}
		t.ptr = true
		return t, true
	case facts.GoOutSelect:
		if e.X == nil || e.X.Kind != facts.GoOutFree {
			return goType{}, false
		}
		if std := l.binding(file, e.X.Name); std != "" {
			return goType{std: std, name: e.Name}, true
		}
		if dir, ok := l.moduleBinding(file, e.X.Name); ok {
			return goType{dir: dir, name: e.Name}, true
		}
	case facts.GoOutFree:
		if l.isImport(file, e.Name) {
			return goType{}, false
		}
		if pkg := l.packageOf(file); pkg != nil {
			return goType{dir: pkg.dir, name: e.Name}, true
		}
	}
	return goType{}, false
}

// declaredType reads a type of the GoExpr payload (struct fields,
// signatures) written in file.
func (l *linker) declaredType(file string, e facts.GoExpr) (goType, bool) {
	switch e.Kind {
	case facts.GoPointer:
		if e.Object == nil {
			return goType{}, false
		}
		t, ok := l.declaredType(file, *e.Object)
		if !ok || t.ptr {
			return goType{}, false
		}
		t.ptr = true
		return t, true
	case facts.GoSelector:
		if e.Object == nil || e.Object.Kind != facts.GoIdentifier {
			return goType{}, false
		}
		if std := l.binding(file, e.Object.Name); std != "" {
			return goType{std: std, name: e.Name}, true
		}
		if dir, ok := l.moduleBinding(file, e.Object.Name); ok {
			return goType{dir: dir, name: e.Name}, true
		}
	case facts.GoIdentifier:
		if l.isImport(file, e.Name) {
			return goType{}, false
		}
		return goType{dir: path.Dir(file), name: e.Name}, l.packageOf(file) != nil
	}
	return goType{}, false
}

// fieldType is the declared type of field name of the struct type t (or
// *t) of a package of the module: a named field, or an embedded field
// whose type's name is name.
func (l *linker) fieldType(t goType, name string) (goType, bool) {
	pkg := l.packageAt(t.dir)
	if pkg == nil {
		return goType{}, false
	}
	var result goType
	found := 0
	for _, f := range pkg.files {
		for _, st := range l.files[f].Go.Structs {
			if st.Name != t.name || len(st.TypeParams) > 0 {
				continue
			}
			found++
			for _, field := range st.Fields {
				match := false
				for _, n := range field.Names {
					match = match || n == name
				}
				if field.Embedded {
					ft, ok := l.declaredType(f, field.Type)
					match = ok && ft.name == name
				}
				if !match {
					continue
				}
				ft, ok := l.declaredType(f, field.Type)
				if !ok {
					return goType{}, false
				}
				if field.Embedded && field.Pointer {
					ft.ptr = true
				}
				result = ft
			}
		}
	}
	if found != 1 || result.name == "" {
		return goType{}, false
	}
	return result, true
}
