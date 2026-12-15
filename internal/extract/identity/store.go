package identity

import (
	"strings"

	"github.com/graphvein/graphvein/internal/extract/outbound"
)

// Withheld markers of a stored value beside the classifier's SEC rules.
const (
	// withheldShape: the value is kept by the classifier but is not a
	// host, host:port or plain http/https URL, so it is not read.
	withheldShape = "not_a_host"
	// withheldUnnamed: a single-label host that names no service of the
	// repository; only whether it names one matters, so it is not stored.
	withheldUnnamed = "names_no_service"
	// withheldSubstitution: a Dockerfile ENV value that uses variable
	// substitution, which the reader does not evaluate.
	withheldSubstitution = "substitution"
)

// storedValue classifies a resolved value and returns the only parts the
// index may keep: its shape and, for a host, host:port or URL that the
// classifier keeps, the scheme, host, port and path. Every other value is
// reduced to its kind and the rule that withheld it.
func storedValue(name string, v val, known map[string]bool) (map[string]any, any) {
	if v.secretRule != "" {
		return map[string]any{"kind": outbound.ShapeOther}, v.secretRule
	}
	shown, rule, withheld := outbound.Redact(name, v.text)
	if withheld {
		return map[string]any{"kind": outbound.ShapeOther}, rule
	}
	return shapeValue(shown, known)
}

// shapeValue is storedValue after the classifier kept the value.
func shapeValue(text string, known map[string]bool) (map[string]any, any) {
	s := outbound.ValueShape(text)
	switch s.Kind {
	case outbound.ShapeEmpty:
		return map[string]any{"kind": outbound.ShapeEmpty}, nil
	case outbound.ShapeOther:
		return map[string]any{"kind": outbound.ShapeOther}, withheldShape
	}
	if !strings.Contains(s.Host, ".") && !strings.HasPrefix(s.Host, "[") && !known[s.Host] && !outbound.LoopbackHost(s.Host) {
		return map[string]any{"kind": s.Kind}, withheldUnnamed
	}
	out := map[string]any{"kind": s.Kind, "host": s.Host}
	if s.Scheme != "" {
		out["scheme"] = s.Scheme
	}
	if s.Port != "" {
		out["port"] = s.Port
	}
	if s.Path != "" {
		out["path"] = s.Path
	}
	return out, nil
}

func anyStrings(list []string) []any {
	out := make([]any, 0, len(list))
	for _, s := range list {
		out = append(out, s)
	}
	return out
}
