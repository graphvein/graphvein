package rust

import (
	"context"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"sort"
	"strings"
	"testing"

	"github.com/graphvein/graphvein/internal/parse"
	"github.com/graphvein/graphvein/internal/parse/parsetest"
)

// TestRustMethodCallCensus counts the receiver forms of Rust method calls
// (T099 Part A): every `recv.m(..)` call site by the syntactic form of
// recv, and every path call by its first segment. Opt-in, never run by CI:
//
//	GRAPHVEIN_RUST_METHOD_CENSUS=dir[:dir]   checkouts (git ls-files '*.rs')
func TestRustMethodCallCensus(t *testing.T) {
	dirs := filepath.SplitList(os.Getenv("GRAPHVEIN_RUST_METHOD_CENSUS"))
	if len(dirs) == 0 {
		t.Skip("opt-in: set GRAPHVEIN_RUST_METHOD_CENSUS")
	}
	for _, dir := range dirs {
		out, err := exec.Command("git", "-C", dir, "ls-files", "*.rs").Output()
		if err != nil {
			t.Fatal(err)
		}
		var jobs []parse.Job
		for _, f := range strings.Fields(string(out)) {
			src, err := os.ReadFile(filepath.Join(dir, f))
			if err != nil {
				continue
			}
			jobs = append(jobs, parse.Job{Language: "rust", Source: src})
		}
		results, err := parse.Batch(context.Background(), jobs, parse.Options{CacheDir: parsetest.CacheDir(t)})
		if err != nil {
			t.Fatal(err)
		}
		counts := map[string]int{}
		for _, r := range results {
			if r.Err != nil || r.Root == nil {
				counts["file not parsed"]++
				continue
			}
			censusFile(r.Root, counts)
		}
		var keys []string
		for k := range counts {
			keys = append(keys, k)
		}
		sort.Strings(keys)
		fmt.Printf("== %s (%d files)\n", filepath.Base(dir), len(jobs))
		for _, k := range keys {
			fmt.Printf("%s\t%d\n", k, counts[k])
		}
	}
}

// censusBinding is what a local name was last bound to before a call.
type censusBinding struct{ form string }

func censusFile(root *parse.Node, counts map[string]int) {
	var visit func(n *parse.Node, implKind string, fnScope map[string][]censusBinding)
	visit = func(n *parse.Node, implKind string, scope map[string][]censusBinding) {
		if n == nil {
			return
		}
		switch n.Kind {
		case "impl_item":
			kind := "inherent"
			if n.Fields["trait"] != nil {
				kind = "trait-impl"
			}
			for _, c := range n.Children {
				visit(c, kind, nil)
			}
			return
		case "trait_item":
			for _, c := range n.Children {
				visit(c, "trait-default", nil)
			}
			return
		case "function_item":
			inner := map[string][]censusBinding{}
			if params := n.Fields["parameters"]; params != nil {
				for _, p := range params.Children {
					if p.Kind == "parameter" {
						if id := censusIdent(p.Fields["pattern"]); id != "" {
							inner[id] = append(inner[id], censusBinding{"param " + censusTypeForm(p.Fields["type"])})
						}
					}
				}
			}
			for _, c := range n.Children {
				visit(c, implKind, inner)
			}
			return
		case "let_declaration":
			for _, c := range n.Children {
				visit(c, implKind, scope)
			}
			if scope != nil {
				if id := censusIdent(n.Fields["pattern"]); id != "" {
					form := "let other"
					switch v := n.Fields["value"]; {
					case n.Fields["type"] != nil:
						form = "let annotated " + censusTypeForm(n.Fields["type"])
					case v != nil && v.Kind == "call_expression" && v.Fields["function"] != nil && v.Fields["function"].Kind == "scoped_identifier":
						form = "let = Path::f(..)"
					case v != nil && v.Kind == "struct_expression":
						form = "let = T {..}"
					case v != nil && v.Kind == "call_expression":
						form = "let = other call"
					}
					scope[id] = append(scope[id], censusBinding{form})
				} else {
					censusBindPattern(n.Fields["pattern"], scope)
				}
			}
			return
		case "closure_expression":
			if scope != nil {
				censusBindPattern(n.Fields["parameters"], scope)
			}
		case "for_expression", "if_let_expression", "match_arm", "let_condition":
			if scope != nil {
				censusBindPattern(n.Fields["pattern"], scope)
			}
		case "call_expression":
			f := n.Fields["function"]
			if f != nil && f.Kind == "generic_function" {
				f = f.Fields["function"]
			}
			switch {
			case f == nil:
			case f.Kind == "field_expression":
				counts["method "+censusReceiver(f.Fields["value"], implKind, scope)]++
			case f.Kind == "scoped_identifier":
				first := strings.Split(f.Text, "::")[0]
				switch {
				case first == "Self":
					counts["path Self::f"]++
				case first == "crate" || first == "super" || first == "self":
					counts["path crate/super/self::.."]++
				case first != "" && first[0] >= 'A' && first[0] <= 'Z':
					counts["path Type::f"]++
				default:
					counts["path module::f"]++
				}
			case f.Kind == "identifier":
				counts["plain f(..)"]++
			default:
				counts["call other callee"]++
			}
		}
		for _, c := range n.Children {
			visit(c, implKind, scope)
		}
	}
	visit(root, "", nil)
}

func censusIdent(p *parse.Node) string {
	if p == nil {
		return ""
	}
	if p.Kind == "identifier" {
		return p.Text
	}
	if p.Kind == "mut_pattern" || p.Kind == "ref_pattern" {
		for _, c := range p.Children {
			if c.Kind == "identifier" {
				return c.Text
			}
		}
	}
	return ""
}

func censusBindPattern(p *parse.Node, scope map[string][]censusBinding) {
	if p == nil {
		return
	}
	if p.Kind == "identifier" {
		scope[p.Text] = append(scope[p.Text], censusBinding{"pattern"})
		return
	}
	for _, c := range p.Children {
		censusBindPattern(c, scope)
	}
}

func censusTypeForm(t *parse.Node) string {
	if t == nil {
		return "(none)"
	}
	switch t.Kind {
	case "reference_type":
		inner := censusTypeForm(t.Fields["type"])
		if strings.Contains(t.Text, "mut ") {
			return "&mut " + inner
		}
		return "&" + inner
	case "type_identifier", "scoped_type_identifier":
		return "T"
	case "generic_type":
		base := facts0(t.Fields["type"])
		switch base {
		case "Box", "Rc", "Arc":
			return base + "<..>"
		case "Option", "Vec", "Result", "HashMap", "BTreeMap", "HashSet":
			return "std-container"
		}
		return "T<..>"
	case "abstract_type":
		return "impl Trait"
	case "dynamic_type":
		return "dyn Trait"
	case "primitive_type":
		return "primitive"
	}
	return "other-type"
}

func facts0(n *parse.Node) string {
	if n == nil {
		return ""
	}
	parts := strings.Split(n.Text, "::")
	return parts[len(parts)-1]
}

func censusReceiver(v *parse.Node, implKind string, scope map[string][]censusBinding) string {
	if v == nil {
		return "other"
	}
	switch v.Kind {
	case "self":
		if implKind == "" {
			return "self (outside impl)"
		}
		return "self in " + implKind
	case "field_expression":
		if val := v.Fields["value"]; val != nil && val.Kind == "self" {
			return "self.field"
		}
		return "x.field (other base)"
	case "identifier":
		bs := scope[v.Text]
		switch {
		case len(bs) == 0:
			return "ident unbound in fn (static/const/upvar)"
		case len(bs) > 1:
			return "ident rebound (shadowed)"
		}
		return "ident " + bs[0].form
	case "call_expression":
		return "chained call"
	case "try_expression":
		return "try expr (x?)"
	case "await_expression":
		return "await expr"
	case "macro_invocation":
		return "macro"
	case "parenthesized_expression", "reference_expression", "unary_expression":
		return "paren/ref/deref"
	case "string_literal", "integer_literal", "float_literal", "raw_string_literal", "char_literal", "boolean_literal":
		return "literal"
	case "scoped_identifier":
		return "path (const/static)"
	case "index_expression":
		return "index"
	case "struct_expression":
		return "struct literal"
	}
	return "other " + v.Kind
}
