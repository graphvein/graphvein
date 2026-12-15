package entry

import (
	"strings"
	"sync"
)

// The runtime audit's classes (the Python runtime
// audit, rows PYR-n) as the evaluator reads them: how a standard-library call
// ends, whether it runs the code it is given, and whether it reaches
// objects by name (pyRuntimeData, generated).

var (
	pyRuntimeOnce  sync.Once
	pyRuntimeTable map[string]string
	pyRuntimeMods  map[string]bool
)

func pyRuntimeLoad() {
	pyRuntimeTable, pyRuntimeMods = map[string]string{}, map[string]bool{}
	for _, line := range strings.Split(pyRuntimeData, "\n") {
		head, names, ok := strings.Cut(line, ": ")
		if !ok {
			continue
		}
		f := strings.Fields(head)
		if len(f) != 3 {
			continue
		}
		pyRuntimeMods[f[0]] = true
		for _, n := range strings.Fields(names) {
			pyRuntimeTable[f[0]+"\x00"+n] = f[1]
		}
	}
}

// pyRuntimeSplit splits a dotted standard-library path into the longest
// module the audit lists and the member.
func pyRuntimeSplit(name string) (string, string) {
	pyRuntimeOnce.Do(pyRuntimeLoad)
	for i := strings.LastIndex(name, "."); i > 0; i = strings.LastIndex(name[:i], ".") {
		if pyRuntimeMods[name[:i]] {
			return name[:i], name[i+1:]
		}
	}
	return name, ""
}

// pyRuntimeClass returns the audit's class of a module member, and false
// for a name the audit does not list (a call the pass cannot follow).
func pyRuntimeClass(module, member string) (string, bool) {
	pyRuntimeOnce.Do(pyRuntimeLoad)
	c, ok := pyRuntimeTable[module+"\x00"+member]
	return c, ok
}

// PythonRuntimeClass returns the class the generated runtime table gives a
// standard-library member and whether it lists it; PythonRuntimeNames the
// number of names it lists. The private audit test keeps the table equal
// to the runtime audit through them.
func PythonRuntimeClass(module, name string) (string, bool) { return pyRuntimeClass(module, name) }

// PythonRuntimeNames is the number of names the runtime table lists.
func PythonRuntimeNames() int {
	pyRuntimeOnce.Do(pyRuntimeLoad)
	return len(pyRuntimeTable)
}
