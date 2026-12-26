package routes_test

import (
	"os"
	"path/filepath"
	"sort"
	"strings"
	"testing"

	"github.com/graphvein/graphvein/internal/contract"
	"github.com/graphvein/graphvein/internal/store"
)

// springOracleRoute is a stored route as the oracle compares it: by the
// path the source proves (`pattern`), which is what Spring lists.
type springOracleRoute struct {
	method, pattern, handler string
	full, slash, conditional bool
	conditions               bool
	match                    any
}

func springOracleRoutes(snapshot store.Snapshot, module string) (list []springOracleRoute, refusals []contract.Diagnostic) {
	for _, n := range snapshot.Nodes {
		if n.Kind != "route" || !strings.HasPrefix(n.File, module+"/src/main/") {
			continue
		}
		a := n.Attributes
		handler, _ := a["handler"].(string)
		r := springOracleRoute{method: a["method"].(string), pattern: a["pattern"].(string), match: a["trailing_slash_match"], conditions: a["params"] != nil}
		// method:<file>#Outer.Inner.name[@overload(...)]
		_, name, _ := strings.Cut(handler, "#")
		name, _, _ = strings.Cut(name, "@")
		i := strings.LastIndexByte(name, '.')
		pkg := strings.TrimPrefix(filepath.ToSlash(filepath.Dir(n.File)), module+"/src/main/java/")
		r.handler = strings.ReplaceAll(pkg, "/", ".") + "." + strings.ReplaceAll(name[:i], ".", "$") + "#" + name[i+1:]
		for _, p := range a["paths"].([]any) {
			r.full = true
			r.slash = p.(map[string]any)["trailing_slash"] == true
			r.conditional = p.(map[string]any)["conditional"] == true
		}
		list = append(list, r)
	}
	for _, d := range snapshot.Diagnostics {
		if strings.HasPrefix(d.File, module+"/src/main/") && strings.HasPrefix(d.Code, "route_") {
			refusals = append(refusals, d)
		}
	}
	return list, refusals
}

// springSample is a request path the pattern takes: numbers for variables,
// two segments for a final catch-all.
func springSample(pattern string) string {
	parts := strings.Split(pattern, "/")
	for i, s := range parts {
		switch {
		case s == "**" || strings.HasPrefix(s, "{*"):
			parts[i] = "7/8"
		case s == "*" || strings.HasPrefix(s, "{"):
			parts[i] = "7"
		}
	}
	return strings.Join(parts, "/")
}

func springOtherSlash(path string) string {
	if strings.HasSuffix(path, "/") {
		return strings.TrimSuffix(path, "/")
	}
	return path + "/"
}

func springProbeMethod(method string) string {
	if method == "ANY" {
		return "PUT"
	}
	return method
}

// TestSpringOracle is the Go half of scripts/oracle/spring_mvc.sh.
func TestSpringOracle(t *testing.T) {
	phase, dir := os.Getenv("GRAPHVEIN_SPRING_ORACLE_PHASE"), os.Getenv("GRAPHVEIN_SPRING_ORACLE_DIR")
	if phase == "" || dir == "" {
		t.Skip("run by scripts/oracle/spring_mvc.sh")
	}
	snapshot := indexSpring(t, "../../../testdata/fixtures/spring-mvc")
	if phase == "probes" {
		for _, module := range []string{"shop", "billing", "inventory", "moved", "answers"} {
			list, _ := springOracleRoutes(snapshot, module)
			seen := map[string]bool{}
			for _, r := range list {
				if !r.full {
					continue
				}
				path := springSample(r.pattern)
				seen[springProbeMethod(r.method)+" "+path] = true
				if r.method == "GET" {
					seen["HEAD "+path] = true
				}
				if path != "/" {
					seen[springProbeMethod(r.method)+" "+springOtherSlash(path)] = true
				}
			}
			var lines []string
			for line := range seen {
				lines = append(lines, line)
			}
			sort.Strings(lines)
			if err := os.WriteFile(filepath.Join(dir, module+".probes"), []byte(strings.Join(lines, "\n")+"\n"), 0o644); err != nil {
				t.Fatal(err)
			}
		}
		return
	}
	outputs, err := filepath.Glob(filepath.Join(dir, "*.out"))
	if err != nil || len(outputs) == 0 {
		t.Fatalf("no oracle output (%v)", err)
	}
	for _, file := range outputs {
		module, version, _ := strings.Cut(filepath.Base(file), ".")
		if strings.Contains(module, "-") || module == "scan" {
			continue // the generated parts have tests of their own
		}
		t.Run(filepath.Base(file), func(t *testing.T) { compareSpring(t, snapshot, module, version, file) })
	}
}

func compareSpring(t *testing.T, snapshot store.Snapshot, module, version, file string) {
	data, err := os.ReadFile(file)
	if err != nil {
		t.Fatal(err)
	}
	major5 := strings.HasPrefix(version, "5.")
	list, refusals := springOracleRoutes(snapshot, module)
	mapped := map[string]bool{}
	answers := map[string]string{}
	for _, line := range strings.Split(strings.TrimSpace(string(data)), "\n") {
		f := strings.Split(line, "\t")
		switch f[0] {
		case "F":
			t.Fatalf("Spring did not start: %s", line)
		case "M":
			pattern := f[2]
			if pattern == "" {
				pattern = "/"
			}
			for _, method := range strings.Split(f[1], ",") {
				mapped[method+" "+pattern+" "+f[3]] = true
			}
		case "P":
			answers[f[1]+" "+f[2]] = f[4]
		}
	}
	mappings, requests, listed, absent := 0, 0, 0, 0
	for _, r := range list {
		if !r.full {
			// The pattern below a prefix that is not read: Spring's
			// mapping of the method ends with it.
			found := false
			for key := range mapped {
				f := strings.SplitN(key, " ", 3)
				if f[0] == r.method && f[2] == r.handler && strings.HasSuffix(f[1], r.pattern) {
					found = true
					delete(mapped, key)
				}
			}
			if !found {
				t.Errorf("%s %s of %s: no Spring mapping ends with it", r.method, r.pattern, r.handler)
			}
			mappings++
			continue
		}
		key := r.method + " " + r.pattern + " " + r.handler
		if !mapped[key] {
			if r.conditional {
				absent++
				continue
			}
			t.Errorf("%s is stored, Spring does not map it", key)
			continue
		}
		delete(mapped, key)
		mappings++
		if (module == "shop" && r.match != true) || ((module == "billing" || module == "answers") && r.match != false) || (module == "inventory" && r.match != nil) {
			t.Errorf("%s: trailing_slash_match %v", key, r.match)
		}
		if r.conditions {
			continue // the request needs the parameters
		}
		path := springSample(r.pattern)
		check := func(method, path string, want bool) {
			requests++
			got, asked := answers[method+" "+path]
			if !asked || (got == r.handler) != want {
				t.Errorf("%s %s: Spring answers with %q, stored %s (%v)", method, path, got, key, want)
			}
		}
		check(springProbeMethod(r.method), path, true)
		if r.method == "GET" {
			check("HEAD", path, true)
		}
		catchAll := strings.HasSuffix(r.pattern, "/**") || strings.Contains(r.pattern, "{*")
		if other := springOtherSlash(path); path != "/" {
			check(springProbeMethod(r.method), other, catchAll || !r.slash && major5 && !storedPattern(list, r.method, springOtherSlash(r.pattern)))
		}
	}
	for key := range mapped {
		_, handler, _ := strings.Cut(key[strings.IndexByte(key, ' ')+1:], " ")
		class, method, _ := strings.Cut(handler, "#")
		class = class[strings.LastIndexAny(class, ".$")+1:]
		found := false
		for _, d := range refusals {
			found = found || strings.Contains(d.Message, " "+method+" (") || strings.Contains(d.Message, "class "+class+" (") || strings.Contains(d.Message, " "+class+" (") || d.Code == "route_prefix_unresolved" && strings.Contains(key, "/third")
		}
		if !found {
			t.Errorf("Spring maps %s, which is neither stored nor listed", key)
		}
		listed++
	}
	t.Logf("spring_oracle: %s %s: %d mappings equal, %d conditional and absent, %d requests answered as stored, %d Spring mappings listed as not read", module, version, mappings, absent, requests, listed)
}

func storedPattern(list []springOracleRoute, method, pattern string) bool {
	for _, r := range list {
		if r.method == method && r.pattern == pattern {
			return true
		}
	}
	return false
}
