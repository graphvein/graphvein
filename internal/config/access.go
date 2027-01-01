package config

import (
	"fmt"
	"regexp"
	"strings"

	"go.yaml.in/yaml/v3"
)

// Access holds the login check declarations of graphvein.yaml (ADR 0131,
// rows LC-23 and LC-24 of docs/contract/claims/login-checks.md). They are
// statements of the user, applied when a request reads the routes: the
// index never takes them, so a change needs no new index run.
type Access struct {
	// Checks are functions the user marked as a login check.
	Checks []AccessCheck
	// Open are routes the user marked as open on purpose.
	Open []AccessOpen
	// Tables are objects the user named as the permissions of its procedures
	// or routes (ADR 0154).
	Tables []AccessTable
}

// AccessTable is one access.tables entry: the constant Table in File, whose
// keys are procedures or routes and whose values are what a caller needs. The
// values of Open need no login.
type AccessTable struct {
	Table string   `json:"table"`
	File  string   `json:"file"`
	Open  []string `json:"open,omitempty"`
	Line  int      `json:"-"`
}

// AccessCheck is one access.checks entry.
type AccessCheck struct {
	// Function is the function's qualified name in File.
	Function string `json:"function"`
	File     string `json:"file"`
	// Hash is the function's content hash when it was marked; "" for an
	// entry written by hand. A changed function keeps its mark.
	Hash string `json:"hash,omitempty"`
	Line int    `json:"-"`
}

// AccessOpen is one access.open entry.
type AccessOpen struct {
	// Route is the method and the full path as the API page shows them:
	// "POST /api/send".
	Route  string `json:"route"`
	Reason string `json:"reason,omitempty"`
	Line   int    `json:"-"`
}

const maxAccessText = 500

var accessRoute = regexp.MustCompile(`^[A-Z]+ /[^\x00\r\n]*$`)

func decodeAccess(n *yaml.Node) (Access, error) {
	var a Access
	if n.Kind != yaml.MappingNode {
		return a, fmt.Errorf("access must be a mapping")
	}
	seen := map[string]bool{}
	for i := 0; i+1 < len(n.Content); i += 2 {
		k, v := n.Content[i], n.Content[i+1]
		if k.Kind != yaml.ScalarNode || k.Tag != "!!str" || k.Value != "checks" && k.Value != "open" && k.Value != "tables" {
			return a, fmt.Errorf("line %d: unknown access key %s (expected checks, open and tables)", k.Line, k.Value)
		}
		if seen[k.Value] {
			return a, fmt.Errorf("line %d: duplicate access key %s", k.Line, k.Value)
		}
		seen[k.Value] = true
		if v.Kind != yaml.SequenceNode {
			return a, fmt.Errorf("line %d: access.%s must be a list", v.Line, k.Value)
		}
		if len(v.Content) > maxDeclarations {
			return a, fmt.Errorf("line %d: access.%s holds at most %d entries", v.Line, k.Value, maxDeclarations)
		}
		entries := map[string]int{}
		for _, item := range v.Content {
			if k.Value == "tables" {
				t, err := decodeAccessTable(item)
				if err != nil {
					return a, err
				}
				if at, dup := entries[t.File+"\x00"+t.Table]; dup {
					return a, fmt.Errorf("line %d: access.tables lists %s of %s again (first at line %d)", item.Line, t.Table, t.File, at)
				}
				entries[t.File+"\x00"+t.Table] = item.Line
				a.Tables = append(a.Tables, t)
				continue
			}
			if k.Value == "checks" {
				f, err := accessFields(item, "access.checks", []string{"function", "file"}, "hash")
				if err != nil {
					return a, err
				}
				c := AccessCheck{Function: f["function"], File: f["file"], Hash: f["hash"], Line: item.Line}
				if err := CheckAccessCheck(c); err != nil {
					return a, fmt.Errorf("line %d: %w", item.Line, err)
				}
				if at, dup := entries[c.File+"\x00"+c.Function]; dup {
					return a, fmt.Errorf("line %d: access.checks lists %s of %s again (first at line %d)", item.Line, c.Function, c.File, at)
				}
				entries[c.File+"\x00"+c.Function] = item.Line
				a.Checks = append(a.Checks, c)
				continue
			}
			f, err := accessFields(item, "access.open", []string{"route"}, "reason")
			if err != nil {
				return a, err
			}
			o := AccessOpen{Route: f["route"], Reason: f["reason"], Line: item.Line}
			if err := CheckAccessOpen(o); err != nil {
				return a, fmt.Errorf("line %d: %w", item.Line, err)
			}
			if at, dup := entries[o.Route]; dup {
				return a, fmt.Errorf("line %d: access.open lists %s again (first at line %d)", item.Line, o.Route, at)
			}
			entries[o.Route] = item.Line
			a.Open = append(a.Open, o)
		}
	}
	return a, nil
}

// decodeAccessTable reads one access.tables entry.
func decodeAccessTable(n *yaml.Node) (AccessTable, error) {
	t := AccessTable{Line: n.Line}
	plain := &yaml.Node{Kind: n.Kind, Tag: n.Tag, Line: n.Line, Column: n.Column}
	for i := 0; n.Kind == yaml.MappingNode && i+1 < len(n.Content); i += 2 {
		if n.Content[i].Value != "open" {
			plain.Content = append(plain.Content, n.Content[i], n.Content[i+1])
			continue
		}
		list := n.Content[i+1]
		if list.Kind != yaml.SequenceNode || t.Open != nil {
			return t, fmt.Errorf("line %d: access.tables open must be one list of values", list.Line)
		}
		for _, v := range list.Content {
			if v.Kind != yaml.ScalarNode || v.Value == "" || len(v.Value) > maxAccessText || strings.ContainsAny(v.Value, "\x00\r\n") {
				return t, fmt.Errorf("line %d: access.tables open holds values as the table writes them", v.Line)
			}
			t.Open = append(t.Open, v.Value)
		}
	}
	f, err := stringFields(plain, "access.tables", []string{"table", "file"}, nil)
	if err != nil {
		return t, err
	}
	t.Table, t.File = f["table"], f["file"]
	if err := CheckAccessCheck(AccessCheck{Function: t.Table, File: t.File}); err != nil {
		return t, fmt.Errorf("line %d: %s", n.Line, strings.NewReplacer("access.checks function", "access.tables table", "access.checks", "access.tables").Replace(err.Error()))
	}
	return t, nil
}

// accessFields reads an entry with the fields of want and an optional one.
func accessFields(n *yaml.Node, section string, want []string, optional string) (map[string]string, error) {
	for i := 0; n.Kind == yaml.MappingNode && i+1 < len(n.Content); i += 2 {
		if n.Content[i].Value == optional {
			want = append(want, optional)
			break
		}
	}
	return stringFields(n, section, want, nil)
}

// CheckAccessCheck validates one access.checks entry.
func CheckAccessCheck(c AccessCheck) error {
	switch {
	case c.Function == "" || len(c.Function) > maxAccessText || strings.ContainsAny(c.Function, "\x00\r\n"):
		return fmt.Errorf("access.checks function must be a one-line name")
	case c.File == "" || len(c.File) > maxAccessText || strings.ContainsAny(c.File, "\x00\r\n\\") || strings.HasPrefix(c.File, "/") || strings.HasPrefix(c.File, "../") || strings.Contains(c.File, "/../"):
		return fmt.Errorf("access.checks file must be a path in the repository with /")
	case c.Hash != "" && !hashValue.MatchString(c.Hash):
		return fmt.Errorf("access.checks hash must be sha256:<64 hex digits>")
	}
	return nil
}

// CheckAccessOpen validates one access.open entry.
func CheckAccessOpen(o AccessOpen) error {
	switch {
	case len(o.Route) > maxAccessText || !accessRoute.MatchString(o.Route):
		return fmt.Errorf("access.open route must be a method and a path, such as POST /api/send")
	case len(o.Reason) > maxAccessText || strings.ContainsAny(o.Reason, "\x00\r\n"):
		return fmt.Errorf("access.open reason must be one line of at most %d characters", maxAccessText)
	}
	return nil
}

// SetAccessCheck marks a function as a login check.
func SetAccessCheck(data []byte, c AccessCheck) ([]byte, error) {
	if err := CheckAccessCheck(c); err != nil {
		return nil, err
	}
	return editConfig(data, func(root *yaml.Node) error {
		list, err := declarationList(root, "access", "checks")
		if err != nil {
			return err
		}
		kv := []any{"function", str(c.Function), "file", str(c.File)}
		if c.Hash != "" {
			kv = append(kv, "hash", str(c.Hash))
		}
		replaceOrAppend(list, mappingNode(kv...), func(n *yaml.Node) bool {
			return scalarField(n, "function") == c.Function && scalarField(n, "file") == c.File
		})
		return nil
	})
}

// RemoveAccessCheck removes the mark of a function.
func RemoveAccessCheck(data []byte, file, function string) ([]byte, error) {
	return RemoveDeclaration(data, "access.checks", func(n *yaml.Node) bool {
		return EntryField(n, "function") == function && EntryField(n, "file") == file
	})
}

// SetAccessOpen marks a route as open on purpose.
func SetAccessOpen(data []byte, o AccessOpen) ([]byte, error) {
	if err := CheckAccessOpen(o); err != nil {
		return nil, err
	}
	return editConfig(data, func(root *yaml.Node) error {
		list, err := declarationList(root, "access", "open")
		if err != nil {
			return err
		}
		kv := []any{"route", str(o.Route)}
		if o.Reason != "" {
			kv = append(kv, "reason", str(o.Reason))
		}
		replaceOrAppend(list, mappingNode(kv...), func(n *yaml.Node) bool { return scalarField(n, "route") == o.Route })
		return nil
	})
}

// RemoveAccessOpen removes the mark of a route.
func RemoveAccessOpen(data []byte, route string) ([]byte, error) {
	return RemoveDeclaration(data, "access.open", func(n *yaml.Node) bool { return EntryField(n, "route") == route })
}
