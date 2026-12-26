package helpkind

import (
	"path"
	"regexp"
	"sort"
	"strings"

	"github.com/graphvein/graphvein/internal/secretclass"
)

// The environments section (rows HR-32..HR-35): the environments Graphvein
// can name from committed .env files the index stores, and per
// environment the bases and ports read there, each with its file and line.
// Only files the index stores are read (committed and not ignored), and
// only when their content hash is the stored one; a value passes the
// secret classifier before it is shown, suggested or written.

// EnvFile reports whether a stored path is an environment file: a base
// name ".env" or ".env.<name>".
func EnvFile(p string) bool {
	base := path.Base(p)
	return base == ".env" || strings.HasPrefix(base, ".env.") && len(base) > len(".env.")
}

// templateSuffixes mark example files: their values are examples.
var templateSuffixes = []string{"example", "sample", "template", "dist"}

// EnvironmentOf names a file's environment from its name only: ".env" is
// "default", ".env.<name>" is <name>, qualified by its folder when not at
// the root ("production (web)"); Example is true for a template file.
func EnvironmentOf(p string) (name, label string, example bool) {
	base := path.Base(p)
	name = "default"
	if strings.HasPrefix(base, ".env.") {
		name = strings.ToLower(strings.TrimPrefix(base, ".env."))
	}
	for _, s := range templateSuffixes {
		if name == s || strings.HasSuffix(name, "."+s) {
			example = true
		}
	}
	label = name
	if dir := path.Dir(p); dir != "." {
		label += " (" + dir + ")"
	}
	return name, label, example
}

// EnvEntry is one KEY=value line of an environment file.
type EnvEntry struct {
	Key   string
	Value string
	Line  int
}

var envLine = regexp.MustCompile(`^\s*(?:export\s+)?([A-Za-z_][A-Za-z0-9_.-]*)\s*=\s*(.*)$`)

// ParseEnv reads KEY=value lines (comments and blank lines skipped,
// matching quotes removed, an unquoted value cut at " #").
func ParseEnv(text string) []EnvEntry {
	var out []EnvEntry
	for i, line := range strings.Split(text, "\n") {
		line = strings.TrimRight(line, "\r")
		t := strings.TrimSpace(line)
		if t == "" || strings.HasPrefix(t, "#") {
			continue
		}
		m := envLine.FindStringSubmatch(line)
		if m == nil {
			continue
		}
		v := strings.TrimSpace(m[2])
		if len(v) >= 2 && (v[0] == '"' && v[len(v)-1] == '"' || v[0] == '\'' && v[len(v)-1] == '\'') {
			v = v[1 : len(v)-1]
		} else if at := strings.Index(v, " #"); at >= 0 {
			v = strings.TrimSpace(v[:at])
		}
		out = append(out, EnvEntry{Key: m[1], Value: v, Line: i + 1})
	}
	return out
}

// PortKeys are the port variables the section lists (as project
// suggestions read them).
var PortKeys = map[string]bool{"PORT": true, "HTTP_PORT": true, "SERVER_PORT": true, "APP_PORT": true, "API_PORT": true}

// envMember matches the environment reads of the base expressions the
// client and outbound passes store: TypeScript and Python (rows OB-E1,
// OB-E2, OB-E5), Go `os.Getenv` and `os.LookupEnv` (OB-E3) and Rust
// `env::var`, `env::var_os` and `env!` (OB-E4).
var envMember = regexp.MustCompile(`(?:process\.env|import\.meta\.env)\.([A-Za-z_][A-Za-z0-9_]*)|process\.env\[["']([A-Za-z_][A-Za-z0-9_]*)["']\]|os\.environ(?:\.get)?[\[(]["']([A-Za-z_][A-Za-z0-9_]*)["']|os\.(?:Getenv|LookupEnv)\("([A-Za-z_][A-Za-z0-9_]*)"\)|\benv::var(?:_os)?\("([A-Za-z_][A-Za-z0-9_]*)"\)|\benv!\("([A-Za-z_][A-Za-z0-9_]*)"\)`)

// EnvVariables are the environment variable names an expression reads, in
// order, once each.
func EnvVariables(expression string) []string {
	var out []string
	seen := map[string]bool{}
	for _, m := range envMember.FindAllStringSubmatch(expression, -1) {
		name := m[1] + m[2] + m[3] + m[4] + m[5] + m[6]
		if !seen[name] {
			seen[name] = true
			out = append(out, name)
		}
	}
	return out
}

// EnvValue is one variable's value in one environment file, after the
// classifier: Value is empty and Hidden set when it is withheld.
type EnvValue struct {
	Environment string  `json:"environment"`
	Label       string  `json:"label"`
	Example     bool    `json:"example"`
	File        string  `json:"file"`
	Line        int     `json:"line"`
	Value       *string `json:"value"`
	// Hidden is the rule that withheld the value ("hidden: <rule>").
	Hidden *string `json:"hidden"`
	// Kind is base (a path or an http(s) URL), port, or other.
	Kind string `json:"kind"`
}

// EnvRow is one variable of the section with its values per environment.
type EnvRow struct {
	Key string `json:"key"`
	// Why the row is listed: named by a call's base, a port key, or a
	// value holding "://".
	Why    string     `json:"why"`
	Values []EnvValue `json:"values"`
	// UsedBy is the number of stored calls whose base names the key.
	UsedBy int `json:"used_by"`
}

// EnvFileDoc is one environment file of the section.
type EnvFileDoc struct {
	File        string `json:"file"`
	Environment string `json:"environment"`
	Label       string `json:"label"`
	Example     bool   `json:"example"`
	// State is read, changed (the checkout differs from the index: not
	// read) or missing.
	State string `json:"state"`
	Keys  int    `json:"keys"`
	// NotListed counts the keys read by name only.
	NotListed int `json:"not_listed"`
}

// Classified applies the shared classifier (secretclass.Redact) to one
// entry: the value as it may be shown when kept (a URL masked, its secret
// parts {redacted}), else the hidden rule.
func Classified(e EnvEntry) (value *string, hidden *string) {
	shown, rule, withheld := secretclass.Redact(e.Key, e.Value)
	if withheld {
		text := "hidden: " + secretclass.RuleText(rule) + " (" + rule + ")"
		return nil, &text
	}
	if strings.Contains(shown, "://") {
		shown = secretclass.MaskSegments(shown, secretclass.ShortToken)
	}
	return &shown, nil
}

// ValueKind is base, port or other.
func ValueKind(key, value string) string {
	switch {
	case strings.HasPrefix(value, "/") || strings.HasPrefix(value, "http://") || strings.HasPrefix(value, "https://"):
		return "base"
	case PortKeys[strings.ToUpper(key)]:
		return "port"
	}
	return "other"
}

// BuildRows lists the rows of the section from the files read: a key a
// call's base names (named), a port key, or a value holding "://"; every
// other key is counted per file only. Values are classified here, so a
// hidden value never leaves this function.
func BuildRows(files map[string][]EnvEntry, named map[string]int) ([]EnvRow, map[string]int) {
	rows := map[string]*EnvRow{}
	notListed := map[string]int{}
	paths := make([]string, 0, len(files))
	for p := range files {
		paths = append(paths, p)
	}
	sort.Strings(paths)
	for _, p := range paths {
		env, label, example := EnvironmentOf(p)
		for _, e := range files[p] {
			why := ""
			switch {
			case named[e.Key] > 0:
				why = "base"
			case PortKeys[strings.ToUpper(e.Key)]:
				why = "port"
			case strings.Contains(e.Value, "://"):
				why = "url"
			}
			if why == "" {
				notListed[p]++
				continue
			}
			r := rows[e.Key]
			if r == nil {
				r = &EnvRow{Key: e.Key, Why: why, UsedBy: named[e.Key], Values: []EnvValue{}}
				rows[e.Key] = r
			}
			value, hidden := Classified(e)
			kind := "other"
			if value != nil {
				kind = ValueKind(e.Key, *value)
			}
			r.Values = append(r.Values, EnvValue{Environment: env, Label: label, Example: example, File: p, Line: e.Line, Value: value, Hidden: hidden, Kind: kind})
		}
	}
	out := make([]EnvRow, 0, len(rows))
	for _, r := range rows {
		out = append(out, *r)
	}
	sort.Slice(out, func(i, j int) bool {
		if out[i].UsedBy != out[j].UsedBy {
			return out[i].UsedBy > out[j].UsedBy
		}
		return out[i].Key < out[j].Key
	})
	return out, notListed
}
