package entry

import (
	"github.com/graphvein/graphvein/internal/lang/facts"
)

// This file decides the branches a process-entry guard opens (toolchain
// rows GTS-43, GTS-47..GTS-49 of the TypeScript toolchain audit; the
// capture marks them, facts.TSBlock.Guard). A guard's truth differs per
// program: in the module's own program (the module is the process's entry
// file) and in a program that loads the module from another file. Each
// form of the closed list is decided where Node v24.22.2 decides it
// (oracle observations of round 0); where a runner, the module format or
// the way the module was loaded leaves it open, the branch may run in the
// module's own program (conditional) and is refused in a program that
// loads the module: what it registers is not claimed there (a
// registration no run of that program is proven to make is not claimed
// as conditional; the Go family's rule for registrations no entry point
// reaches, entry-go.md).

// Decisions of a guarded branch for one program.
const (
	tsGuardMay    = iota // the branch may run: conditional
	tsGuardRuns          // the branch runs whenever its block is reached
	tsGuardSkips         // the branch never runs in this program
	tsGuardRefuse        // not decided in a program that loads the module: nothing it registers is claimed
)

// blockState classifies a block of a record for the current program:
// never (a literal decides it never runs, or a process-entry guard in this
// program), def (a parameter default), cond (it may not run), loop (it may
// run several times), refuse (a guard the pass cannot decide in a program
// loading the module: cond too). A guarded branch that always runs adds
// no condition.
func (p *tsPass) blockState(f *tsFile, rec, block int) (never, def, cond, loop, refuse bool) {
	return p.blockStateBelow(f, rec, block, -1)
}

// blockStateBelow is blockState over the blocks from block up to stop,
// stop excluded (-1: up to the record's body).
func (p *tsPass) blockStateBelow(f *tsFile, rec, block, stop int) (never, def, cond, loop, refuse bool) {
	blocks := f.e.Funcs[rec].Blocks
	for b := block; b != stop; b = blocks[b].Parent {
		if blocks[b].Guard != "" && blocks[b].Kind != facts.TSBlockNever && p.prog != nil {
			switch p.guardDecision(f, rec, b) {
			case tsGuardRuns:
			case tsGuardSkips:
				never = true
			case tsGuardRefuse:
				cond, refuse = true, true
			default:
				cond = true
			}
		} else {
			switch blocks[b].Kind {
			case facts.TSBlockNever:
				never = true
			case facts.TSBlockDefault:
				def = true
			case facts.TSBlockThen, facts.TSBlockElse, facts.TSBlockCase, facts.TSBlockTest, facts.TSBlockCatch, facts.TSBlockTry,
				facts.TSBlockAnd, facts.TSBlockOr, facts.TSBlockNullish:
				cond = true
			case facts.TSBlockLoop, facts.TSBlockStep:
				cond, loop = true, true
			}
		}
		if b == 0 {
			return
		}
	}
	return
}

// guardDecision decides one guarded branch (block b of record rec of f)
// for the current program.
//
// own: the module is the program's entry file as written (not compiled
// output the package's build maps to it, GTS-16 or GTS-46: a bundle
// inlines the modules it imports: in an ES module bundle the
// import.meta.url of an inlined module is the bundle's, so its location
// guard holds there). cjs: the pass reads the module as CommonJS (no ESM syntax,
// a `.cjs`/`.cts` file outside a `"type": "module"` package, or a program
// ts-node runs as CommonJS); otherwise `require` and `module` are not
// defined under Node (a ReferenceError) unless a runner compiles the
// program to CommonJS (babel-node, ts-node, tsx in a CommonJS package),
// which the rows do not read: such a branch is decided only where both
// readings agree.
func (p *tsPass) guardDecision(f *tsFile, rec, b int) int {
	blk := f.e.Funcs[rec].Blocks[b]
	own := f.path == p.prog.entry && !p.mappedEntry[p.prog.entry]
	mapped := p.mappedEntry[p.prog.entry] || p.prog.builtBy[f.path] != ""
	undecided := tsGuardRefuse
	if own {
		undecided = tsGuardMay
	}
	if mapped || blk.Guard == facts.TSGuardRead {
		return undecided
	}
	// A guard reads the free names of Node's module scope: a binding of
	// one of them in scope (`const require = createRequire(..)`) is
	// another value.
	for _, name := range tsGuardNames[blk.Guard] {
		if _, _, declared := f.resolveName(rec, blk.Parent, name); declared {
			return undecided
		}
	}
	cjs := p.commonJS(f.path)
	m := p.prog.mods[f.path]
	viaRequire := m != nil && m.viaRequire
	// holds is the branch's decision when the form is true (and its other
	// operands hold); fails when the form is false.
	holds, fails := tsGuardMay, tsGuardMay
	switch blk.Guard {
	case facts.TSGuardMain:
		// require.main === module: true in the entry run as CommonJS by
		// node, ts-node, tsx and babel-node; false in a module another
		// loads (require.main is the entry's module, or undefined when
		// the entry is an ES module); in an ES module under Node the read
		// throws (neither branch runs).
		switch {
		case own && cjs:
			holds, fails = tsGuardRuns, tsGuardSkips
		case own:
			holds, fails = tsGuardMay, tsGuardSkips
		case cjs:
			holds, fails = tsGuardSkips, tsGuardRuns
		default:
			holds, fails = tsGuardSkips, undecided
		}
	case facts.TSGuardParent:
		// !module.parent: module.parent is null in the entry (undefined
		// with a --import preload, as tsx runs it), the requiring module
		// in a module a require() loads first, and undefined in a module
		// an ES module import or import() loads first (Node's ESM loader),
		// which a compiling runner turns into a require.
		switch {
		case own && cjs:
			holds, fails = tsGuardRuns, tsGuardSkips
		case own:
			holds, fails = tsGuardMay, tsGuardSkips
		case viaRequire && cjs:
			holds, fails = tsGuardSkips, tsGuardRuns
		case viaRequire:
			holds, fails = tsGuardSkips, undecided
		default:
			holds, fails = undecided, undecided
		}
	case facts.TSGuardMetaMain:
		// import.meta.main: true in the entry from Node 24.2.0 (undefined
		// before; the pass does not know the Node release); false or
		// undefined in a module another loads.
		switch {
		case own:
			holds, fails = tsGuardMay, tsGuardMay
		case !cjs:
			holds, fails = tsGuardSkips, tsGuardRuns
		default:
			holds, fails = tsGuardSkips, undecided
		}
	case facts.TSGuardArgvCJS, facts.TSGuardArgvESM:
		// The module's own path or URL against process.argv[1]: in the
		// entry it depends on how the program is invoked (a symlinked bin
		// gives the link's path; a realpath variant still differs under a
		// runner that rewrites argv), so it may hold; in a module another
		// loads it never holds (argv[1] is the entry's path).
		formatOK := cjs == (blk.Guard == facts.TSGuardArgvCJS)
		switch {
		case own:
			holds, fails = tsGuardMay, tsGuardMay
		case formatOK:
			holds, fails = tsGuardSkips, tsGuardRuns
		default:
			holds, fails = tsGuardSkips, undecided
		}
	default:
		return undecided
	}
	d := holds
	if blk.GuardNot {
		d = fails
	}
	if blk.GuardPart && d == tsGuardRuns {
		// Another operand of the condition may still fail.
		d = tsGuardMay
	}
	return d
}

// tsGuardNames are the free names each form reads.
var tsGuardNames = map[string][]string{
	facts.TSGuardMain:    {"require", "module"},
	facts.TSGuardParent:  {"module"},
	facts.TSGuardArgvCJS: {"__filename", "process"},
	facts.TSGuardArgvESM: {"process"},
}

// guarded reports a file with a branch on the process entry's identity
// (its own program is read when a package script runs it, GTS-50).
func (f *tsFile) guarded() bool {
	for i := range f.e.Funcs {
		for _, b := range f.e.Funcs[i].Blocks {
			if b.Guard != "" {
				return true
			}
		}
	}
	return false
}
