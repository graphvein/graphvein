// Command rust_methods is the rust-analyzer half of Graphvein's Rust
// method-call oracle (T099). It has two phases:
//
//	-phase project   cargo metadata (with dependencies) on stdin ->
//	                 rust-project.json on stdout: every package target as a
//	                 crate, no build script and no proc-macro dylib, so
//	                 rust-analyzer runs nothing of the checkout or its
//	                 dependencies (it then only reads sources).
//	-phase refs      a SCIP index (rust-analyzer scip) -> JSON lines on
//	                 stdout, one per reference occurrence of a function or
//	                 method symbol: the reference position and the
//	                 definition position of the symbol, when the index
//	                 holds one.
//
// It is never run by CI or the default tests; run.sh drives it and
// internal/lang/rust's TestRustMethodCallOracle compares the result with
// Graphvein's call edges. Standard library only: the SCIP protobuf is read
// with a minimal wire-format decoder.
package main

import (
	"bufio"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"sort"
	"strings"
)

func main() {
	phase := flag.String("phase", "", "project or refs")
	sysroot := flag.String("sysroot", "", "rustc --print sysroot (phase project)")
	members := flag.String("members", "", "comma-separated workspace packages to index (phase project; default all)")
	noDev := flag.Bool("nodev", false, "libraries and binaries only: no dev-dependencies, test targets or cfg(test) (phase project; less memory)")
	flag.Parse()
	var err error
	switch *phase {
	case "project":
		err = project(os.Stdin, os.Stdout, *sysroot, *members, *noDev)
	case "refs":
		err = refs(os.Stdin, os.Stdout)
	default:
		err = errors.New("usage: -phase project|refs")
	}
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}

type metadata struct {
	Packages []struct {
		ID       string `json:"id"`
		Name     string `json:"name"`
		Edition  string `json:"edition"`
		Source   *string
		Features map[string][]string `json:"features"`
		Targets  []struct {
			Name       string   `json:"name"`
			Kind       []string `json:"kind"`
			SrcPath    string   `json:"src_path"`
			Edition    string   `json:"edition"`
			CrateTypes []string `json:"crate_types"`
		} `json:"targets"`
		ManifestPath string `json:"manifest_path"`
	} `json:"packages"`
	WorkspaceMembers []string `json:"workspace_members"`
	Resolve          struct {
		Nodes []struct {
			ID   string `json:"id"`
			Deps []struct {
				Name     string `json:"name"`
				Pkg      string `json:"pkg"`
				DepKinds []struct {
					Kind   *string `json:"kind"`
					Target *string `json:"target"`
				} `json:"dep_kinds"`
			} `json:"deps"`
			Features []string `json:"features"`
		} `json:"nodes"`
	} `json:"resolve"`
}

type projectCrate struct {
	DisplayName       string   `json:"display_name"`
	RootModule        string   `json:"root_module"`
	Edition           string   `json:"edition"`
	Deps              []dep    `json:"deps"`
	Cfg               []string `json:"cfg"`
	IsWorkspaceMember bool     `json:"is_workspace_member"`
	IsProcMacro       bool     `json:"is_proc_macro"`
}

type dep struct {
	Crate int    `json:"crate"`
	Name  string `json:"name"`
}

// project writes a rust-project.json for the resolved dependency graph:
// the library target of each package (proc-macro libraries included, as
// declarations only: no dylib path, so no macro expands) and, for
// workspace members, every other target with the library as a dependency.
// cfg: the resolved features, plus `test` for workspace members (the
// structure oracle's configuration). Build-script dependencies are not
// modelled (no build script runs).
func project(r io.Reader, w io.Writer, sysroot, only string, noDev bool) error {
	var m metadata
	if err := json.NewDecoder(r).Decode(&m); err != nil {
		return fmt.Errorf("reading cargo metadata: %w", err)
	}
	selected := map[string]bool{}
	for _, name := range strings.Split(only, ",") {
		if name != "" {
			selected[name] = true
		}
	}
	names := map[string]string{}
	for _, p := range m.Packages {
		names[p.ID] = p.Name
	}
	member := map[string]bool{}
	for _, id := range m.WorkspaceMembers {
		if len(selected) == 0 || selected[names[id]] {
			member[id] = true
		}
	}
	features := map[string][]string{}
	type nodeDep struct{ name, pkg string }
	deps := map[string][]nodeDep{}
	devDeps := map[string][]nodeDep{}
	for _, n := range m.Resolve.Nodes {
		features[n.ID] = n.Features
		for _, d := range n.Deps {
			normal, dev := false, false
			for _, k := range d.DepKinds {
				switch {
				case k.Kind == nil:
					normal = true
				case *k.Kind == "dev":
					dev = true
				}
			}
			if normal {
				deps[n.ID] = append(deps[n.ID], nodeDep{d.Name, d.Pkg})
			}
			if dev {
				devDeps[n.ID] = append(devDeps[n.ID], nodeDep{d.Name, d.Pkg})
			}
		}
	}
	keep := map[string]bool{}
	var walk func(id string)
	walk = func(id string) {
		if keep[id] {
			return
		}
		keep[id] = true
		for _, d := range deps[id] {
			walk(d.pkg)
		}
		if member[id] && !noDev {
			for _, d := range devDeps[id] {
				walk(d.pkg)
			}
		}
	}
	for id := range member {
		walk(id)
	}
	var crates []projectCrate
	lib := map[string]int{}
	type pending struct {
		index int
		pkg   string
		dev   bool
	}
	var links []pending
	for _, p := range m.Packages {
		if !keep[p.ID] {
			continue
		}
		cfg := []string{}
		for _, f := range features[p.ID] {
			cfg = append(cfg, fmt.Sprintf("feature=%q", f))
		}
		if member[p.ID] && !noDev {
			cfg = append(cfg, "test")
		}
		sort.Strings(cfg)
		for _, t := range p.Targets {
			isLib, procMacro, build := false, false, false
			for _, k := range t.Kind {
				switch k {
				case "lib", "rlib", "dylib", "staticlib", "cdylib":
					isLib = true
				case "proc-macro":
					isLib, procMacro = true, true
				case "custom-build":
					build = true
				}
			}
			if build || !isLib && (!member[p.ID] || noDev && !contains(t.Kind, "bin")) {
				continue
			}
			edition := t.Edition
			if edition == "" {
				edition = p.Edition
			}
			c := projectCrate{DisplayName: t.Name, RootModule: t.SrcPath, Edition: edition, Cfg: cfg, IsWorkspaceMember: member[p.ID], IsProcMacro: procMacro}
			crates = append(crates, c)
			i := len(crates) - 1
			if isLib {
				lib[p.ID] = i
			}
			links = append(links, pending{i, p.ID, member[p.ID] && !isLib})
		}
	}
	for _, l := range links {
		seen := map[string]bool{}
		add := func(ds []nodeDep) {
			for _, d := range ds {
				j, ok := lib[d.pkg]
				if !ok || seen[d.name] || j == l.index {
					continue
				}
				seen[d.name] = true
				crates[l.index].Deps = append(crates[l.index].Deps, dep{j, strings.ReplaceAll(d.name, "-", "_")})
			}
		}
		add(deps[l.pkg])
		if member[l.pkg] && !noDev {
			add(devDeps[l.pkg])
		}
		if own, ok := lib[l.pkg]; ok && own != l.index && !seen[crates[own].DisplayName] {
			crates[l.index].Deps = append(crates[l.index].Deps, dep{own, strings.ReplaceAll(crates[own].DisplayName, "-", "_")})
		}
		if crates[l.index].Deps == nil {
			crates[l.index].Deps = []dep{}
		}
	}
	out := map[string]any{
		"sysroot":     sysroot,
		"sysroot_src": filepath.Join(sysroot, "lib", "rustlib", "src", "rust", "library"),
		"crates":      crates,
	}
	enc := json.NewEncoder(w)
	enc.SetIndent("", " ")
	return enc.Encode(out)
}

// Minimal protobuf wire decoding (varint, length-delimited, fixed).
type field struct {
	num   int
	wire  int
	value uint64
	bytes []byte
}

func fields(b []byte) ([]field, error) {
	var out []field
	for len(b) > 0 {
		key, n := uvarint(b)
		if n <= 0 {
			return nil, errors.New("bad key")
		}
		b = b[n:]
		f := field{num: int(key >> 3), wire: int(key & 7)}
		switch f.wire {
		case 0:
			v, n := uvarint(b)
			if n <= 0 {
				return nil, errors.New("bad varint")
			}
			f.value, b = v, b[n:]
		case 1:
			if len(b) < 8 {
				return nil, errors.New("short fixed64")
			}
			b = b[8:]
		case 2:
			l, n := uvarint(b)
			if n <= 0 || uint64(len(b)-n) < l {
				return nil, errors.New("bad length")
			}
			f.bytes, b = b[n:n+int(l)], b[n+int(l):]
		case 5:
			if len(b) < 4 {
				return nil, errors.New("short fixed32")
			}
			b = b[4:]
		default:
			return nil, fmt.Errorf("wire type %d", f.wire)
		}
		out = append(out, f)
	}
	return out, nil
}

func uvarint(b []byte) (uint64, int) {
	var x uint64
	for i := 0; i < len(b) && i < 10; i++ {
		x |= uint64(b[i]&0x7f) << (7 * i)
		if b[i] < 0x80 {
			return x, i + 1
		}
	}
	return 0, 0
}

func packed(f field) []int32 {
	if f.wire == 0 {
		return []int32{int32(f.value)}
	}
	var out []int32
	b := f.bytes
	for len(b) > 0 {
		v, n := uvarint(b)
		if n <= 0 {
			break
		}
		out = append(out, int32(v))
		b = b[n:]
	}
	return out
}

type occurrence struct {
	file   string
	rng    []int32
	symbol string
	def    bool
}

// Ref is one reference to a function or method symbol. Lines and columns
// are 0-based (SCIP; UTF-8 byte columns for rust-analyzer's default
// position encoding... see Encoding); Def is empty when the symbol has no
// definition occurrence in the index (an external or a local symbol).
type Ref struct {
	File     string `json:"file"`
	Line     int32  `json:"line"`
	Col      int32  `json:"col"`
	EndCol   int32  `json:"end_col"`
	Symbol   string `json:"symbol"`
	DefFile  string `json:"def_file,omitempty"`
	DefLine  int32  `json:"def_line"`
	DefCol   int32  `json:"def_col"`
	Encoding int    `json:"encoding"`
}

func refs(r io.Reader, w io.Writer) error {
	data, err := io.ReadAll(r)
	if err != nil {
		return err
	}
	top, err := fields(data)
	if err != nil {
		return fmt.Errorf("index: %w", err)
	}
	var occs []occurrence
	encoding := map[string]int{}
	for _, f := range top {
		if f.num != 2 || f.wire != 2 {
			continue
		}
		doc, err := fields(f.bytes)
		if err != nil {
			return fmt.Errorf("document: %w", err)
		}
		path := ""
		for _, d := range doc {
			if d.num == 1 {
				path = string(d.bytes)
			}
			if d.num == 6 {
				encoding[path] = int(d.value)
			}
		}
		for _, d := range doc {
			if d.num != 2 || d.wire != 2 {
				continue
			}
			of, err := fields(d.bytes)
			if err != nil {
				return fmt.Errorf("occurrence in %s: %w", path, err)
			}
			o := occurrence{file: path}
			for _, x := range of {
				switch x.num {
				case 1:
					o.rng = append(o.rng, packed(x)...)
				case 2:
					o.symbol = string(x.bytes)
				case 3:
					o.def = x.value&1 != 0
				}
			}
			if o.symbol != "" && len(o.rng) >= 3 {
				occs = append(occs, o)
			}
		}
	}
	defs := map[string]occurrence{}
	for _, o := range occs {
		if o.def && !strings.HasPrefix(o.symbol, "local ") {
			if _, dup := defs[o.symbol]; !dup {
				defs[o.symbol] = o
			}
		}
	}
	bw := bufio.NewWriter(w)
	enc := json.NewEncoder(bw)
	for _, o := range occs {
		if o.def || !strings.HasSuffix(o.symbol, ").") {
			continue
		}
		ref := Ref{File: o.file, Line: o.rng[0], Col: o.rng[1], Symbol: o.symbol, Encoding: encoding[o.file]}
		if len(o.rng) == 3 {
			ref.EndCol = o.rng[2]
		} else {
			ref.EndCol = o.rng[3]
		}
		if d, ok := defs[o.symbol]; ok {
			ref.DefFile, ref.DefLine, ref.DefCol = d.file, d.rng[0], d.rng[1]
		}
		if err := enc.Encode(ref); err != nil {
			return err
		}
	}
	return bw.Flush()
}

func contains(list []string, s string) bool {
	for _, x := range list {
		if x == s {
			return true
		}
	}
	return false
}
