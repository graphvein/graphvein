package identity

// SetClaimTag sets the test-only row hook.
func SetClaimTag(f func(string)) { claimTag = f }

// RawValue is a resolved environment value before classification, for
// the oracle comparison only (never stored).
type RawValue struct {
	Text string
	// Set is false for a key without a value (a bare key nothing resolves).
	Set bool
	// Shell lists the variables read as unset; Dotenv is the `.env` a
	// variable came from: either makes the value depend on the shell.
	Shell  []string
	Dotenv string
	Failed bool
}

// RawEnvironment resolves every Compose service's environment (the
// `environment` and `env_file` layers, which Compose loads) with Compose's
// precedence, keyed by the group's first file, the service and the key.
// A group Compose refuses to load is absent.
func RawEnvironment(sources map[string][]byte, local func(string) ([]byte, bool)) map[string]map[string]map[string]RawValue {
	f := &files{sources: sources, local: local, cache: map[string]*envFile{}, read: map[string]string{}}
	out := map[string]map[string]map[string]RawValue{}
	for _, cs := range composeServices(sources, map[string]bool{}, f) {
		g := cs.group.files[0]
		if out[g] == nil {
			out[g] = map[string]map[string]RawValue{}
		}
		env := map[string]RawValue{}
		for k, e := range evalService(cs.m, cs.pe, f, false).entries {
			env[k] = RawValue{Text: e.v.text, Set: e.set, Shell: e.v.shell, Dotenv: e.v.dotenv, Failed: e.v.failed}
		}
		out[g][cs.m.name] = env
	}
	return out
}

// ComposeExtends reads the extends attributes of each service's node, by
// name.
func ComposeExtends(sources map[string][]byte) map[string][3]any {
	f := &files{sources: sources, local: func(string) ([]byte, bool) { return nil, false }, cache: map[string]*envFile{}, read: map[string]string{}}
	out := map[string][3]any{}
	for _, cs := range composeServices(sources, map[string]bool{}, f) {
		if n, ok := composeNode(cs, f, sources, map[string]bool{}); ok {
			out[cs.m.name] = [3]any{n.Attributes["extends"], n.Attributes["extends_file"], n.Attributes["extends_file_unread"]}
		}
	}
	return out
}
