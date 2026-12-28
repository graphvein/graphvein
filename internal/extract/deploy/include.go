package deploy

import (
	"bytes"
	"fmt"
	"path"
	"sort"

	"github.com/graphvein/graphvein/internal/contract"
	"go.yaml.in/yaml/v3"
)

// Compose files another Compose file names (row SO-23 of
// docs/contract/claims/security-overview.md): `include` and a service's
// `extends.file`. Such a file is read like one a command names, whatever its
// own name. Nothing is merged.

// NamedUnreadCode is the diagnostic of a file `include` or `extends` names and
// the index does not hold. It stands on the file that names it.
const NamedUnreadCode = "deploy_compose_named_unread"

// fileRef is one name of a Compose file inside another.
type fileRef struct {
	key, written string
}

// composeRefs are the files a Compose file names. A file the parser refuses
// names none here; readCompose reports it.
func composeRefs(source []byte) []fileRef {
	if !bytes.Contains(source, []byte("include")) && !bytes.Contains(source, []byte("extends")) {
		return nil
	}
	var doc yaml.Node
	if yaml.Unmarshal(source, &doc) != nil || len(doc.Content) != 1 {
		return nil
	}
	var out []fileRef
	add := func(key string, n *yaml.Node) {
		if n = resolve(n); n.Kind == yaml.SequenceNode {
			for _, c := range n.Content {
				if s, ok := scalar(c); ok {
					out = append(out, fileRef{key, s})
				}
			}
		} else if s, ok := scalar(n); ok {
			out = append(out, fileRef{key, s})
		}
	}
	member := func(n *yaml.Node, key string) *yaml.Node {
		if n = resolve(n); n.Kind != yaml.MappingNode {
			return nil
		}
		fields, err := pairs(n)
		if err != nil {
			return nil
		}
		for _, f := range fields {
			if f.key.Value == key {
				return resolve(f.value)
			}
		}
		return nil
	}
	root := doc.Content[0]
	if include := member(root, "include"); include != nil && include.Kind == yaml.SequenceNode {
		for _, c := range include.Content {
			if p := member(c, "path"); p != nil {
				add("include", p)
			} else {
				add("include", c)
			}
		}
	}
	if services := member(root, "services"); services != nil && services.Kind == yaml.MappingNode {
		for i := 1; i < len(services.Content); i += 2 {
			if extends := member(services.Content[i], "extends"); extends != nil {
				if f := member(extends, "file"); f != nil {
					add("extends", f)
				}
			}
		}
	}
	return out
}

// followRefs adds the files the Compose files in files name, and those that
// name others in turn. It returns a diagnostic for each name the index holds no
// file for.
func followRefs(files map[string]bool, sources map[string][]byte) []contract.Diagnostic {
	var queue []string
	for f := range files {
		queue = append(queue, f)
	}
	sort.Strings(queue)
	var out []contract.Diagnostic
	seen := map[contract.Diagnostic]bool{}
	for len(queue) > 0 {
		file := queue[0]
		queue = queue[1:]
		for _, ref := range composeRefs(sources[file]) {
			target, local := resolvePath(path.Dir(file), ref.written)
			if _, held := sources[target]; local && held {
				tag("SO-23")
				if !files[target] {
					files[target] = true
					queue = append(queue, target)
				}
				continue
			}
			tag("SO-23/not-read")
			does := "includes"
			if ref.key == "extends" {
				does = "extends a service of"
			}
			// Another address can hold a password, so only a path is shown.
			what := "a file named by an address, a variable or a path outside this repository"
			if local {
				what = target + ", which is not in the index"
			}
			d := contract.Diagnostic{Type: "diagnostic", File: file, Severity: "info", Code: NamedUnreadCode,
				Message: fmt.Sprintf("%s %s %s, so its services and ports are missing.", file, does, what)}
			if !seen[d] {
				seen[d] = true
				out = append(out, d)
			}
		}
	}
	return out
}
