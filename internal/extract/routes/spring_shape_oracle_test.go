package routes_test

import (
	"encoding/json"
	"fmt"
	"net/url"
	"os"
	"path/filepath"
	"slices"
	"sort"
	"strings"
	"testing"

	"github.com/graphvein/graphvein/internal/extract/routeshape"
)

// springProbe is one request made from a route's shape. Missing names the
// value it leaves out.
type springProbe struct {
	route, missing string
	presence       routeshape.Presence
}

func springProbeText(s *routeshape.Schema) string {
	if s == nil {
		return "x"
	}
	switch s.Type {
	case routeshape.TypeInteger, routeshape.TypeNumber:
		return "7"
	case routeshape.TypeBoolean:
		return "true"
	case routeshape.TypeEnum:
		return fmt.Sprint(s.Enum[0])
	case routeshape.TypeArray:
		return springProbeText(s.Items)
	}
	return "0b6c5b6e-7f0a-4f4e-8a51-0a4a5b1f5f10" // also a UUID
}

// springProbeJSON is a value of a schema with every field Graphvein read.
func springProbeJSON(s routeshape.Schema, models map[string]routeshape.Schema, depth int) any {
	switch s.Type {
	case routeshape.TypeRef:
		if depth > 2 {
			return nil
		}
		return springProbeJSON(models[s.Ref], models, depth+1)
	case routeshape.TypeObject:
		out := map[string]any{}
		for _, f := range s.Fields {
			if f.Schema.Type != routeshape.TypeUnknown {
				out[f.Name] = springProbeJSON(f.Schema, models, depth)
			}
			if strings.HasSuffix(f.Name, "date") || f.Name == "birthday" {
				out[f.Name] = "2026-01-02"
			}
			if strings.HasSuffix(f.Name, "At") {
				out[f.Name] = "2026-01-02T03:04:05Z"
			}
		}
		return out
	case routeshape.TypeArray:
		return []any{springProbeJSON(*s.Items, models, depth)}
	case routeshape.TypeInteger, routeshape.TypeNumber:
		return 7
	case routeshape.TypeBoolean:
		return true
	case routeshape.TypeEnum:
		return s.Enum[0]
	case routeshape.TypeString:
		return "text"
	}
	return nil
}

// TestSpringShapeOracle is run by scripts/oracle/spring_shape.sh only.
func TestSpringShapeOracle(t *testing.T) {
	phase, dir := os.Getenv("GRAPHVEIN_SPRING_SHAPE_PHASE"), os.Getenv("GRAPHVEIN_SPRING_SHAPE_DIR")
	if phase == "" {
		t.Skip("run scripts/oracle/spring_shape.sh")
	}
	shapes := springShapesOf(t, indexSpring(t, "../../../testdata/fixtures/route-shape-spring/shop"))
	names := make([]string, 0, len(shapes))
	for n := range shapes {
		names = append(names, n)
	}
	sort.Strings(names)
	var probes []springProbe
	var lines []string
	for _, name := range names {
		s := shapes[name].Shape
		method, path, _ := strings.Cut(name, " ")
		if name == "GET /{code}" {
			path = "/moved/{code}"
		}
		if s.Query.State == routeshape.NotRead || strings.HasSuffix(path, "/maybe") || strings.HasSuffix(path, "/file") {
			continue // the request needs something the probe can't write
		}
		if len(s.Body.Items) > 0 && s.Body.Items[0].Schema.Type == routeshape.TypeUnknown {
			continue
		}
		models := map[string]routeshape.Schema{}
		for _, m := range s.Models {
			models[m.Name] = m.Schema
		}
		for _, p := range s.Path.Items {
			path = strings.ReplaceAll(path, "{"+p.Name+"}", springProbeText(p.Schema))
		}
		path = strings.ReplaceAll(path, "**", "a/b")
		type value struct {
			section string
			p       routeshape.Param
		}
		var values []value
		for section, items := range map[string][]routeshape.Param{"query": s.Query.Items, "header": s.Header.Items, "cookie": s.Cookie.Items} {
			for _, p := range items {
				values = append(values, value{section, p})
			}
		}
		sort.Slice(values, func(i, j int) bool {
			return values[i].section+values[i].p.Name < values[j].section+values[j].p.Name
		})
		for missing := -1; missing < len(values); missing++ {
			query, headers := url.Values{}, []string{}
			for i, v := range values {
				if i == missing {
					continue
				}
				switch v.section {
				case "query":
					query.Set(v.p.Name, springProbeText(v.p.Schema))
				case "header":
					headers = append(headers, v.p.Name+"="+springProbeText(v.p.Schema))
				case "cookie":
					headers = append(headers, "Cookie="+v.p.Name+"="+springProbeText(v.p.Schema))
				}
			}
			body := ""
			if len(s.Body.Items) > 0 {
				c := s.Body.Items[0]
				if c.ContentType != nil {
					headers = append(headers, "Content-Type="+*c.ContentType)
					data, _ := json.Marshal(springProbeJSON(*c.Schema, models, 0))
					body = string(data)
				} else {
					body = "text of any body"
					headers = append(headers, "Content-Type=text/plain")
				}
			}
			target := path
			if len(query) > 0 {
				target += "?" + query.Encode()
			}
			lines = append(lines, strings.Join([]string{fmt.Sprint(len(probes)), method, target, strings.Join(headers, "|"), body}, "\t"))
			probe := springProbe{route: name}
			if missing >= 0 {
				probe.missing, probe.presence = values[missing].p.Name, values[missing].p.Presence
			}
			probes = append(probes, probe)
		}
	}
	if phase == "probes" {
		if err := os.WriteFile(filepath.Join(dir, "probes.tsv"), []byte(strings.Join(lines, "\n")+"\n"), 0o644); err != nil {
			t.Fatal(err)
		}
		return
	}
	data, err := os.ReadFile(filepath.Join(dir, "spring.tsv"))
	if err != nil {
		t.Fatal(err)
	}
	fields := map[string]map[string]string{}
	answers := map[string][]string{}
	for _, line := range strings.Split(string(data), "\n") {
		f := strings.Split(line, "\t")
		switch f[0] {
		case "type":
			fields[f[1]+" "+f[2]] = map[string]string{}
		case "field":
			fields[f[1]+" "+f[2]][f[3]] = f[4]
		case "probe":
			answers[f[1]] = f[2:]
		}
	}
	// The JSON of every model.
	compared := map[string]bool{}
	values := 0
	for _, name := range names {
		for _, m := range shapes[name].Shape.Models {
			view := "in"
			if m.Provenance.Kind == routeshape.Returned {
				view = "out"
			}
			key := view + " " + strings.TrimSuffix(m.Name, "_Response")
			if compared[key] {
				continue
			}
			compared[key] = true
			spring, ok := fields[key]
			if !ok {
				t.Errorf("%s: Jackson has no such type", key)
				continue
			}
			listed := map[string]bool{}
			for _, f := range m.Schema.Fields {
				listed[f.Name] = true
				values++
				kind, ok := spring[f.Name]
				if !ok {
					t.Errorf("%s: Jackson has no field %s", key, f.Name)
					continue
				}
				want := string(f.Schema.Type)
				switch f.Schema.Type {
				case routeshape.TypeUnknown:
					continue
				case routeshape.TypeRef:
					want = "object"
				case routeshape.TypeEnum:
					var list []string
					for _, e := range f.Schema.Enum {
						list = append(list, fmt.Sprint(e))
					}
					slices.Sort(list)
					want = "enum " + strings.Join(list, ",")
				}
				if kind != want {
					t.Errorf("%s: field %s is %s, Jackson says %s", key, f.Name, want, kind)
				}
			}
			for f := range spring {
				if !listed[f] && m.Schema.Additional != routeshape.AdditionalUnknown {
					t.Errorf("%s: field %s of Jackson isn't listed", key, f)
				}
			}
		}
	}
	// What Spring answers with and without each value.
	for i, p := range probes {
		got, ok := answers[fmt.Sprint(i)]
		if !ok {
			t.Errorf("%s: no answer", p.route)
			continue
		}
		s := shapes[p.route].Shape
		refused := got[0] == "400"
		switch {
		case p.missing != "" && p.presence == routeshape.Required && !refused:
			t.Errorf("%s without %s: %s, want 400", p.route, p.missing, got[0])
		case p.missing != "" && p.presence == routeshape.Optional && refused:
			t.Errorf("%s without %s: 400, but it is optional", p.route, p.missing)
		case p.missing == "":
			i := slices.IndexFunc(s.Responses.Items, func(r routeshape.Response) bool { return r.Status == got[0] })
			unread := slices.ContainsFunc(s.Responses.Gaps, func(g routeshape.Gap) bool { return g.Cause == routeshape.CauseStatusNotRead })
			if i < 0 && !unread {
				t.Errorf("%s: Spring answers %s, which isn't listed", p.route, got[0])
			}
			if i >= 0 && s.Responses.Items[i].ContentType != nil && got[1] != "" && !strings.HasPrefix(got[1], *s.Responses.Items[i].ContentType) {
				t.Errorf("%s: Spring answers %s, listed %s", p.route, got[1], *s.Responses.Items[i].ContentType)
			}
		}
	}
	t.Logf("compared %d types with %d fields and %d requests", len(compared), values, len(probes))
}
