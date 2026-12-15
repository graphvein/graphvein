package gateway

import (
	"bufio"
	"encoding/json"
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"testing"
)

// The oracle tests check the readers against the outside runs of the
// real gateways (testdata/oracle/GW-*.jsonl: nginx 1.30.8 and 1.31.10,
// Traefik v3.8.x, Envoy 1.40.2 with its router check tool): every case a
// reader can express is resolved and compared with the observed upstream
// and path. A reader may refuse a case (no claim); it must never claim
// an upstream, path or local answer the gateway did not give. Any
// disagreement is a precision stop.

type observation struct {
	Case     string  `json:"case"`
	Upstream *string `json:"observed_upstream"`
	Path     *string `json:"observed_path"`
	Status   any     `json:"status"`
}

type oracleCase struct {
	Case    string `json:"case"`
	Fixture string `json:"fixture"`
	Host    string `json:"host"`
	Path    string `json:"path"`
	Method  string `json:"method"`
}

func readObservations(t *testing.T, name string) map[string]observation {
	t.Helper()
	f, err := os.Open(filepath.Join("testdata", "oracle", name))
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	out := map[string]observation{}
	sc := bufio.NewScanner(f)
	sc.Buffer(make([]byte, 1<<20), 1<<20)
	for sc.Scan() {
		var o observation
		if err := json.Unmarshal(sc.Bytes(), &o); err != nil {
			t.Fatal(err)
		}
		out[o.Case] = o
	}
	return out
}

func readCases(t *testing.T, dir string) []oracleCase {
	t.Helper()
	data, err := os.ReadFile(filepath.Join("testdata", "oracle", dir, "cases.json"))
	if err != nil {
		t.Fatal(err)
	}
	var cs []oracleCase
	if err := json.Unmarshal(data, &cs); err != nil {
		t.Fatal(err)
	}
	return cs
}

// splitRequest is the path template and Host a case's request gives.
func splitRequest(c oracleCase) (path, host, port string) {
	path = c.Path
	if i := strings.Index(path, "?"); i >= 0 {
		path = path[:i]
	}
	host = c.Host
	if i := strings.LastIndex(host, ":"); i >= 0 {
		host, port = host[:i], host[i+1:]
	}
	return path, strings.ToLower(host), port
}

func pathOnly(p string) string {
	if i := strings.Index(p, "?"); i >= 0 {
		return p[:i]
	}
	return p
}

// upstreamName names an echo upstream by its port (U1 is 9101).
func upstreamName(port string) string {
	n, err := strconv.Atoi(port)
	if err != nil || n < 9101 || n > 9106 {
		return port
	}
	return "U" + strconv.Itoa(n-9100)
}

type tally struct {
	agree, refused, disagree int
	notExpressible           []string
}

func (tl *tally) check(t *testing.T, id string, o observation, got Result, forwardTo func(Result) []string, marker func(Result) string) {
	t.Helper()
	obs := ""
	if o.Upstream != nil {
		obs = *o.Upstream
	}
	forwarded := obs != "" && obs != "none"
	if marker != nil {
		// nginx: a marker such as "A" or "ROOT" is a local answer.
		forwarded = echoUpstream.MatchString(obs)
	}
	switch got.Kind {
	case NotRead:
		tl.refused++
		t.Logf("%s: refused (%s: %s), observed %q", id, got.Rows, got.Form, obs)
		return
	case Answered:
		if forwarded && marker == nil {
			tl.disagree++
			t.Errorf("%s: answered by the gateway (%s), observed upstream %s", id, got.Form, obs)
			return
		}
		if marker != nil && obs != "none" && obs != "" && !forwarded {
			if m := marker(got); m != obs {
				tl.disagree++
				t.Errorf("%s: answered locally with %q, observed %q", id, m, obs)
				return
			}
		}
		tl.agree++
	case Forward:
		names := forwardTo(got)
		ok := false
		for _, n := range names {
			if n == obs {
				ok = true
			}
		}
		if !ok {
			tl.disagree++
			t.Errorf("%s: forwarded to %v, observed %q", id, names, obs)
			return
		}
		if o.Path != nil && pathOnly(*o.Path) != got.Path {
			tl.disagree++
			t.Errorf("%s: forwarded path %q, observed %q", id, got.Path, *o.Path)
			return
		}
		tl.agree++
	}
}

func (tl *tally) report(t *testing.T, name string, total int) {
	t.Logf("%s: %d cases observed; %d resolved and agreeing, %d refused (no claim), %d disagreeing; not expressible as a request: %v",
		name, total, tl.agree, tl.refused, tl.disagree, tl.notExpressible)
	if tl.disagree > 0 {
		t.Fatalf("%s: %d disagreements with the real gateway (precision stop)", name, tl.disagree)
	}
}

var echoUpstream = regexp.MustCompile(`^U[1-6]$`)

var returnMarker = regexp.MustCompile(`return 200 "([^"\\]*)`)

func TestNginxOracle(t *testing.T) {
	obs := readObservations(t, "GW-NG.jsonl")
	seen := map[string]bool{}
	tl := &tally{}
	fixtures := map[string][]string{}
	for _, c := range readCases(t, "nginx") {
		seen[c.Case] = true
		o, ok := obs[c.Case]
		if !ok {
			t.Fatalf("case %s has no observation", c.Case)
		}
		file := filepath.Join("testdata", "oracle", "nginx", c.Fixture+".conf")
		src, err := os.ReadFile(file)
		if err != nil {
			t.Fatal(err)
		}
		fixtures[c.Fixture] = strings.Split(string(src), "\n")
		table := ReadNginx(map[string]NginxFile{nginxMain: {Repo: c.Fixture, Content: src}}, "80", nil)
		p, host, _ := splitRequest(c)
		got := table.Route(Request{Host: host, Port: "8080", Scheme: "http", Method: "GET", Path: p})
		lines := fixtures[c.Fixture]
		tl.check(t, c.Case, o, got, func(r Result) []string {
			if len(r.Upstream.Hosts) > 0 {
				var out []string
				for _, h := range r.Upstream.Hosts {
					_, port := splitHostPort(h)
					out = append(out, upstreamName(port))
				}
				return out
			}
			return []string{upstreamName(r.Upstream.Port)}
		}, func(r Result) string {
			_, line, _ := strings.Cut(r.Config, ":")
			n, _ := strconv.Atoi(line)
			for i := n - 1; i >= 0 && i < len(lines); i++ {
				if m := returnMarker.FindStringSubmatch(lines[i]); m != nil {
					return m[1]
				}
				if strings.Contains(lines[i], "}") {
					break
				}
			}
			return ""
		})
	}
	for id := range obs {
		if !seen[id] {
			tl.notExpressible = append(tl.notExpressible, id)
		}
	}
	tl.report(t, "nginx", len(obs))
}

func TestEnvoyOracle(t *testing.T) {
	obs := readObservations(t, "GW-EV.jsonl")
	seen := map[string]bool{}
	tl := &tally{}
	for _, c := range readCases(t, "envoy") {
		seen[c.Case] = true
		o, ok := obs[c.Case]
		if !ok {
			t.Fatalf("case %s has no observation", c.Case)
		}
		file := filepath.Join("testdata", "oracle", "envoy", c.Fixture+".yaml")
		src, err := os.ReadFile(file)
		if err != nil {
			t.Fatal(err)
		}
		routes, err := ReadEnvoyRouteConfig(c.Fixture, src)
		if err != nil {
			t.Fatal(err)
		}
		p := pathOnly(c.Path)
		// The query is not part of the template: the cases with a header
		// or query parameter condition are refused as request data.
		got := routes.Match(c.Host, p)
		if o.Upstream != nil && strings.HasPrefix(*o.Upstream, "U") && len(*o.Upstream) == 2 {
			// The live run names the echo upstream (U3 is cluster c3).
			v := "c" + (*o.Upstream)[1:]
			o.Upstream = &v
		}
		tl.check(t, c.Case, o, got, func(r Result) []string { return []string{r.Upstream.Service} }, nil)
	}
	for id := range obs {
		if !seen[id] {
			tl.notExpressible = append(tl.notExpressible, id)
		}
	}
	tl.report(t, "envoy", len(obs))
}

func traefikFileStatic(src []byte, name string) TraefikStatic {
	return TraefikStatic{EntryPoints: map[string]string{"web": "8081"}, ExposedByDefault: true, Files: []TraefikFile{{File: name + ".yml", Content: src}}}
}

// traefikDocker is fixture F-DOCKER (project trx) as the identity layer
// gives it: Compose interpolates `${DOMAIN}` from `.env` first.
func traefikDocker(exposed bool) *Table {
	st := TraefikStatic{EntryPoints: map[string]string{"web": "80"}, Docker: true, ExposedByDefault: exposed}
	cs := []TraefikContainer{
		{Service: "traefik"},
		{Service: "svc-a", Labels: map[string]string{"traefik.http.routers.a.rule": "PathPrefix(`/a`)", "traefik.http.services.a.loadbalancer.server.port": "80"}},
		{Service: "svc-norule", Labels: map[string]string{"traefik.enable": "true"}},
		{Service: "svc-nolabel"},
		{Service: "svc-twoports", Labels: map[string]string{"traefik.http.routers.two.rule": "PathPrefix(`/two`)"}},
		{Service: "svc-swarm", DeployLabels: map[string]string{"traefik.http.routers.sw.rule": "PathPrefix(`/sw`)"}},
		{Service: "svc-domain", Labels: map[string]string{"traefik.http.routers.dom.rule": "Host(`d.test`)"}},
		{Service: "svc-bound", Labels: map[string]string{"traefik.http.routers.b1.rule": "PathPrefix(`/b1`)", "traefik.http.routers.b1.service": "bsvc",
			"traefik.http.services.bsvc.loadbalancer.server.port": "80"}},
	}
	return ReadTraefik(st, cs, "trx")
}

func TestTraefikOracle(t *testing.T) {
	obs := readObservations(t, "GW-TR.jsonl")
	seen := map[string]bool{}
	tl := &tally{}
	for _, c := range readCases(t, "traefik") {
		seen[c.Case] = true
		o, ok := obs[c.Case]
		if !ok {
			t.Fatalf("case %s has no observation", c.Case)
		}
		var table *Table
		port := "8081"
		switch c.Fixture {
		case "F-DOCKER":
			table, port = traefikDocker(true), "80"
		case "F-DOCKER-RUN2":
			table, port = traefikDocker(false), "80"
		default:
			src, err := os.ReadFile(filepath.Join("testdata", "oracle", "traefik", c.Fixture+".yml"))
			if err != nil {
				t.Fatal(err)
			}
			table = ReadTraefik(traefikFileStatic(src, c.Fixture), nil, "")
		}
		p, host, _ := splitRequest(c)
		got := table.Route(Request{Host: host, Port: port, Scheme: "http", Method: c.Method, Path: p})
		tl.check(t, c.Case, o, got, func(r Result) []string {
			if r.Upstream.Service != "" {
				return []string{r.Upstream.Service}
			}
			return []string{upstreamName(r.Upstream.Port)}
		}, nil)
	}
	for id := range obs {
		if !seen[id] {
			tl.notExpressible = append(tl.notExpressible, id)
		}
	}
	tl.report(t, "traefik", len(obs))
}
