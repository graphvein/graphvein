package routes

import (
	"github.com/graphvein/graphvein/internal/lang/facts"
	"github.com/graphvein/graphvein/internal/lang/golang"
)

// Constants of another module of the repository (contract row GR-P3). A
// package outside the importing module is read only for the value of a
// string constant, and only when the go command builds the importing module
// with the copy in the repository:
//
//   - both modules are used by the go.work that governs the importing one;
//   - the importing module's go.mod (or that go.work) replaces the other
//     module's path by its directory.
//
// A module that is only required by version is built from that version, not
// from the repository's copy: a router prefix read from the copy rests on
// assumption GR-V10 (text approved 2026-12-22), and any other constant is
// not read. A replace that leads elsewhere reads nothing.

// goModuleCopyAssumption is the path assumption of a prefix read from the
// repository's copy of a module the importing module requires by version.
const goModuleCopyAssumption = "GR-V10"

// moduleConstFiles are the files of an imported package of another module
// of the repository, with the relation GR-P3 reads its constants by
// (golang.ModuleCopies).
func (l *goLinker) moduleConstFiles(file, importPath string) ([]string, string) {
	dir, relation := l.copies.ImportDir(file, importPath)
	if relation == golang.ModuleNone {
		return nil, relation
	}
	name, files, refusal := golang.ImportPackage(file, dir, l.files)
	if refusal != "" || name == "" {
		return nil, golang.ModuleNone
	}
	return files, relation
}

// moduleConstant is the value of pkg.Name with pkg a package of another
// module of the repository (GR-P3).
func (l *goLinker) moduleConstant(at goAt, imp goImport, name string, seen map[string]bool) (string, bool, bool) {
	if at.rec == nil || imp.framework != "" {
		return "", false, false
	}
	files, relation := l.moduleConstFiles(at.rec.file, imp.path)
	if relation == golang.ModuleRequired && !l.copyRead {
		return "", false, false
	}
	v, literal, ok := l.constantOf(at.rec.file, files, name, seen)
	if ok {
		l.tag("GR-P3")
		l.tag("GR-P3/`" + relation + "`")
		l.copyUsed = l.copyUsed || relation == golang.ModuleRequired
	}
	return v, literal, ok
}

// objectPrefix is the constant prefix of a group or subrouter. copied
// reports one read from the repository's copy of a module required by
// version (assumption GR-V10).
func (l *goLinker) objectPrefix(o *goObject) (text string, literal, copied, ok bool) {
	return l.prefixConstant(o.at, o.prefix)
}

func (l *goLinker) prefixConstant(at goAt, e *facts.GoExpr) (text string, literal, copied, ok bool) {
	l.copyRead, l.copyUsed = true, false
	text, literal, ok = l.constant(at, e)
	copied = l.copyUsed
	l.copyRead, l.copyUsed = false, false
	return text, literal, copied, ok
}
