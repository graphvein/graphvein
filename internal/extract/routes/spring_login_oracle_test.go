package routes_test

import (
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
	"testing"

	"github.com/graphvein/graphvein/internal/extract/logincheck"
)

// TestSpringLoginOracle is run by scripts/oracle/spring_login.sh only.
func TestSpringLoginOracle(t *testing.T) {
	phase, dir := os.Getenv("GRAPHVEIN_SPRING_LOGIN_PHASE"), os.Getenv("GRAPHVEIN_SPRING_LOGIN_DIR")
	if phase == "" {
		t.Skip("run scripts/oracle/spring_login.sh")
	}
	for _, app := range springLoginApps {
		if app == "kotlin" {
			continue // Maven alone does not build it
		}
		results := springLoginsOf(t, indexSpring(t, "../../../testdata/fixtures/login-check-spring/"+app))
		var names []string
		for n := range results {
			names = append(names, n)
		}
		sort.Strings(names)
		type probe struct {
			route string
			slash bool
		}
		var probes []probe
		var lines []string
		for _, n := range names {
			method, path, _ := strings.Cut(n, " ")
			path = regexp.MustCompile(`\{id\}`).ReplaceAllString(path, "7")
			path = regexp.MustCompile(`\{\w+\}`).ReplaceAllString(path, "x")
			for _, slash := range []bool{false, true} {
				if slash {
					path = strings.TrimSuffix(path, "/") + "/"
				}
				lines = append(lines, fmt.Sprintf("%d\t%s\t%s", len(probes), method, path))
				probes = append(probes, probe{n, slash})
			}
		}
		if phase == "probes" {
			if err := os.WriteFile(filepath.Join(dir, app+".probes"), []byte(strings.Join(lines, "\n")+"\n"), 0o644); err != nil {
				t.Fatal(err)
			}
			continue
		}
		data, err := os.ReadFile(filepath.Join(dir, app+".answers"))
		if err != nil {
			t.Fatal(err)
		}
		answers := map[string]string{}
		for _, line := range strings.Split(string(data), "\n") {
			id, answer, _ := strings.Cut(line, "\t")
			answers[id] = answer
		}
		compared, unknown := 0, 0
		for i, p := range probes {
			r := results[p.route]
			got := answers[fmt.Sprint(i)]
			status, to, _ := strings.Cut(got, " ")
			refused := status == "401" || status == "403" || status == "302"
			if r.State == logincheck.NotKnown {
				unknown++
				if !p.slash {
					t.Logf("%s %s: not known, Spring answers %s", app, p.route, got)
				}
				continue
			}
			if p.slash && r.State == logincheck.NoneSeen && app != "older" {
				continue // from Spring 6 no route answers this path
			}
			compared++
			switch {
			case r.State == logincheck.Seen && status == "200" && p.route == "GET /assumed/signed-in":
				// The filter signs guests in: the assumption is wrong here, as
				// the confidence says.
				t.Logf("%s %s: seen under %q, Spring serves the request", app, p.route, r.Checks[0].Assumptions[0].Text)
			case r.State == logincheck.Seen && status == "200":
				t.Errorf("%s %s (slash %v): a check is seen, Spring serves the request", app, p.route, p.slash)
			case r.State == logincheck.NoneSeen && refused:
				t.Errorf("%s %s (slash %v): none seen, Spring answers %s", app, p.route, p.slash, got)
			case r.State == logincheck.Seen && !p.slash && r.Checks[0].Answers != nil:
				want := r.Checks[0].Answers[0]
				if status == "302" {
					to = strings.TrimPrefix(to, "http://")
					to, _, _ = strings.Cut(to[strings.IndexByte(to, '/'):], ";")
					status = "redirect to " + to
				}
				if status != want {
					t.Errorf("%s %s: listed %s, Spring answers %s", app, p.route, want, got)
				}
			}
		}
		t.Logf("compared %d requests of %s, %d on routes that are not known", compared, app, unknown)
	}
}
