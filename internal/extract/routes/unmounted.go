package routes

import (
	"reflect"
	"strings"

	"github.com/graphvein/graphvein/internal/contract"
)

// UnmountedPath is the path a production route is registered with, in
// segments, where no path of it is stored: nothing Graphvein reads mounts its
// router (`route_unmounted`), or its path is withheld. The route may be served
// at this path, below any other or not at all, so a call or a view may only
// use it to say what is not known (rows UP-27 and UC-R4), never to link.
//
// A parameter is `{name}` and a catch-all `{*name}`, whatever the framework
// writes. nil for every other route: one with a path, one whose unknown prefix
// is stored, one an earlier mount hides, and one of a test.
func UnmountedPath(n contract.Node) []string {
	if n.Attributes["scope"] == "test" || n.Attributes[ShadowedAttribute] != nil || n.Attributes[UnknownPrefixAttribute] != nil {
		return nil
	}
	// A linker's own list type, or []any once stored.
	if list := reflect.ValueOf(n.Attributes["paths"]); list.Kind() == reflect.Slice && list.Len() > 0 {
		return nil
	}
	pattern, _ := n.Attributes["pattern"].(string)
	at := strings.IndexByte(pattern, '/')
	if at < 0 {
		return nil
	}
	var out []string
	// A regular expression inside braces may hold a slash.
	depth, segment := 0, ""
	end := func() {
		if segment != "" {
			out = append(out, unmountedSegment(segment))
		}
		segment = ""
	}
	for _, c := range pattern[at:] {
		switch {
		case c == '/' && depth == 0:
			end()
			continue
		case c == '{':
			depth++
		case c == '}':
			depth--
		}
		segment += string(c)
	}
	end()
	return out
}

func unmountedSegment(s string) string {
	switch {
	case strings.HasPrefix(s, "*") || strings.HasPrefix(s, "{*") || strings.HasSuffix(s, "...}") || strings.HasSuffix(s, ":path}"):
		return "{*rest}"
	case strings.ContainsAny(s, "{:*("):
		return "{" + strings.Trim(s, "{}:") + "}"
	}
	return s
}
