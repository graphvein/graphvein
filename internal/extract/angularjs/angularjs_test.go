package angularjs

import (
	"encoding/json"
	"math/rand/v2"
	"os"
	"regexp"
	"strconv"
	"strings"
	"testing"

	"github.com/graphvein/graphvein/internal/extract/identity"
	"github.com/graphvein/graphvein/internal/lang/facts"
)

// TestRows keeps the rows and docs/extract/angularjs-http.md 1:1, with the
// refusals' reasons.
func TestRows(t *testing.T) {
	data, err := os.ReadFile("../../../docs/extract/angularjs-http.md")
	if err != nil {
		t.Fatal(err)
	}
	var doc, code []string
	for _, line := range strings.Split(string(data), "\n") {
		if !strings.HasPrefix(line, "| AJ-") {
			continue
		}
		cells := strings.Split(strings.Trim(line, "|"), "|")
		row := strings.TrimSpace(cells[0])
		if strings.HasPrefix(row, "AJ-R") {
			row += " " + strings.Trim(strings.TrimSpace(cells[len(cells)-1]), "`")
		}
		doc = append(doc, row)
	}
	for _, r := range Rows {
		code = append(code, strings.TrimSpace(r.ID+" "+r.Reason))
	}
	if strings.Join(doc, "\n") != strings.Join(code, "\n") {
		t.Errorf("document rows\n%v\ncode\n%v", doc, code)
	}
}

// TestPages reads the application and strict injection of the pages that
// scripts/oracle/angularjs_http.sh starts with AngularJS itself.
func TestPages(t *testing.T) {
	data, err := os.ReadFile("testdata/pages.json")
	if err != nil {
		t.Fatal(err)
	}
	var cases []struct {
		Name, HTML, App string
		Strict          bool
	}
	if err := json.Unmarshal(data, &cases); err != nil {
		t.Fatal(err)
	}
	for _, c := range cases {
		s := &server{files: map[string]string{}}
		p, _ := s.page("/index.html", "index.html", map[string][]byte{"index.html": []byte(c.HTML)})
		if p.app != c.App || p.strict != c.Strict {
			t.Errorf("%s: app %q strict %v, want %q %v", c.Name, p.app, p.strict, c.App, c.Strict)
		}
	}
}

func TestPathTemplate(t *testing.T) {
	lit := func(s string) facts.AngularJSPiece { return facts.AngularJSPiece{Literal: true, Text: s} }
	par := func(s string) facts.AngularJSPiece { return facts.AngularJSPiece{Text: s} }
	for _, c := range []struct {
		pieces   []facts.AngularJSPiece
		want     string
		trailing bool
	}{
		{[]facts.AngularJSPiece{lit("/a/b")}, "/a/b", false},
		{[]facts.AngularJSPiece{lit("/a/b/")}, "/a/b", true},
		{[]facts.AngularJSPiece{lit("/")}, "/", false},
		{[]facts.AngularJSPiece{lit("/a/"), par("id"), lit("/c")}, "/a/{id}/c", false},
		{[]facts.AngularJSPiece{lit("/a/x-"), par("id"), lit("."), par("ext")}, "/a/{id}", false},
		{[]facts.AngularJSPiece{lit("/a?q=/"), par("q")}, "/a", false},
		{[]facts.AngularJSPiece{lit("/a/../b#x")}, "/b", false},
		{[]facts.AngularJSPiece{lit("/a//b")}, "/a//b", false},
		{[]facts.AngularJSPiece{lit("/a//")}, "/a//", false},
		{[]facts.AngularJSPiece{lit("a/b")}, "", false},
		{[]facts.AngularJSPiece{lit("//host/a")}, "", false},
		{[]facts.AngularJSPiece{lit("/"), par("rest")}, "", false},
		{[]facts.AngularJSPiece{lit(`/\host`)}, "", false},
		{[]facts.AngularJSPiece{par("base"), lit("/a")}, "", false},
		{nil, "", false},
	} {
		got, trailing, ok := pathTemplate(c.pieces)
		if got != c.want || trailing != c.trailing || ok != (c.want != "") {
			t.Errorf("%v: %q %v %v, want %q %v", c.pieces, got, trailing, ok, c.want, c.trailing)
		}
	}
}

func TestResolve(t *testing.T) {
	for _, c := range [][3]string{
		{"/a/index.html", "js/x.js", "/a/js/x.js"}, {"/a/index.html", "/x.js?v=1", "/x.js"}, {"/a/", "../x.js", "/x.js"}, {"/a/b.html", "./x/", "/a/x/"},
		{"/a", "https://h/x.js", ""}, {"/a", "//h/x.js", ""}, {"/a", `/\h/x.js`, ""}, {"/a", "data:text/javascript,1", ""},
	} {
		if got, _ := resolve(c[0], c[1]); got != c[2] {
			t.Errorf("%s from %s: %q, want %q", c[1], c[0], got, c[2])
		}
	}
}

// TestAudit searches a served file for the texts that change a page's
// requests; AngularJS's own files are not searched, others are.
func TestAudit(t *testing.T) {
	const banner = "/**\n * @license AngularJS v1.8.3\n * (c) 2010-2020 Google LLC. http://angularjs.org\n * License: MIT\n */\n"
	const jquery = "/*! jQuery v3.6.0 | (c) OpenJS Foundation and other contributors | jquery.org/license */\n"
	const minified = "/*\n AngularJS v1.6.7\n (c) 2010-2017 Google, Inc. http://angularjs.org\n License: MIT\n*/\n"
	for _, c := range []struct{ file, src, want string }{
		{"js/angular.js", banner + "$provide; interceptors", ""}, {"js/angular-route.min.js", minified + "$provide", ""},
		{"js/angular.js", "$provide", "AJ-R2"}, {"js/app.js", banner + "$provide", "AJ-R2"},
		{"a.js", "p.interceptors.push(x)", "AJ-R1"}, {"a.js", "m.value('$http', x)", "AJ-R2"}, {"a.js", "var o = {'$http': x}", "AJ-R2"}, {"a.js", "$httpBackend", "AJ-R2"},
		{"a.js", "angular.module('a').service(prefix + 'x', f)", "AJ-R2"}, {"a.js", "chart.service(x)", ""},
		{"a.js", "window['XMLHttpRequest'] = x", "AJ-R3"}, {"a.js", "XMLHttpRequest.prototype.open = x", "AJ-R3"}, {"a.js", "if (window.XMLHttpRequest == null) new XMLHttpRequest()", ""},
		{"a.js", "$http.get = f", "AJ-R2"}, {"a.js", "this.$http['get'] = f", "AJ-R2"}, {"a.html", "<script>angular.extend($http, {get: f})</script>", "AJ-R2"}, {"a.js", "if ($http.get == f) $http.defaults.headers.common.X = 1", ""},
		{"jquery-3.6.0.min.js", jquery + "createElement('base')", ""}, {"vendor/jquery.js", "/*!\n * jQuery JavaScript Library v3.6.0\n */\ncreateElement('base')", ""},
		{"jquery.js", "createElement('base')", "AJ-R6"}, {"jquery.plugin.js", jquery + "createElement('base')", "AJ-R6"}, {"jquery.min.js", jquery + "$provide", "AJ-R2"},
		{"a.js", "document.createElement('base')", "AJ-R6"}, {"a.js", "s = '<base href=\"' + location.pathname + '\">'", ""},
		{"a.js", "m.controller('c', ['$http', function (h) { h.get('/a') }])", ""},
	} {
		if got, note := audit(c.file, []byte(c.src), nil); got != c.want || (note == "") != (got == "") {
			t.Errorf("%s %q: %q (%s), want %q", c.file, c.src, got, note, c.want)
		}
	}
}

// TestCopies maps repository files to the container and back: a later copy
// hides an earlier one's file.
func TestCopies(t *testing.T) {
	s := &server{PageServer: identity.PageServer{Copies: []identity.PageCopy{{From: "web/static", To: "/srv"}, {From: "web/other.html", To: "/srv/index.html"}, {From: ".", To: "/all"}}}}
	sources := map[string][]byte{"web/static/index.html": nil, "web/static/a.js": nil, "web/other.html": nil}
	for at, want := range map[string]string{"/srv/index.html": "web/other.html", "/srv/a.js": "web/static/a.js", "/srv/b.js": "", "/all/web/other.html": "web/other.html", "/srvx/a.js": ""} {
		if got := s.source(at, sources); got != want {
			t.Errorf("%s is %q, want %q", at, got, want)
		}
	}
}

// TestRegistrations counts a name in the set its method shares.
func TestRegistrations(t *testing.T) {
	for _, c := range []struct {
		kind, name, text string
		want             int
	}{
		{"controller", "C", "m.controller('C', f); n.controller(\"C\", g)", 2}, {"controller", "C", "m.controller('C', f).controller('CC', g).service('C', h)", 1},
		{"controller", "C", "m.controller('C', f); $controllerProvider.register('C', g)", 2}, {"controller", "C", "m.controller('C', f); m.controller({ 'C': g })", 2},
		{"controller", "C", "m.controller('C', f); m.controller({ D: g })", 1}, {"factory", "S", "m.factory('S', f); m.constant('S', 1); m.provider('S', p)", 3},
		{"filter", "F", "m.filter('F', f); m.service('F', g)", 1}, {"directive", "d", "m.directive('d', f); m.directive('d', g)", 1}, {"run", "", "m.run(f).run(g)", 1},
	} {
		if got := newRegistrationIndex([]string{c.text}).count(c.kind, c.name); got != c.want {
			t.Errorf("%s %s in %q: %d, want %d", c.kind, c.name, c.text, got, c.want)
		}
	}
}

// registrationsByName is the count with an expression per name, over every
// text.
func registrationsByName(kind, name string, texts []string) int {
	methods := registrars[kind]
	if methods == "" {
		return 1
	}
	quoted := regexp.QuoteMeta(name)
	one := regexp.MustCompile(`\.\s*(?:` + methods + `|register)\s*\(\s*(?:'` + quoted + `'|"` + quoted + `"|` + "`" + quoted + "`" + `)`)
	several := regexp.MustCompile(`\.\s*(?:` + methods + `|register)\s*\(\s*\{`)
	key := regexp.MustCompile(`(?:^|[^\w$])['"]?` + quoted + `['"]?\s*[:(,}]`)
	n := 0
	for _, text := range texts {
		n += len(one.FindAllStringIndex(text, -1))
		if at := several.FindStringIndex(text); at != nil && key.MatchString(text[at[1]:]) {
			n++
		}
	}
	return n
}

// TestRegistrationIndex compares the index with an expression per name, and
// bounds the texts it reads: one reading each, however many names.
func TestRegistrationIndex(t *testing.T) {
	parts := []string{".service(", ".factory( ", ".controller(", ".register(", ". filter(", "'", "\"", "`", "{", "}", "a", "b", "$c", "a-b", ":", ",", "(", " ", "\n", ".service('a'", ".service({ a: f", ".constant(\"a-b\"", "x"}
	r := rand.New(rand.NewPCG(1, 2))
	counted := 0
	for range 4000 {
		texts := make([]string, r.IntN(3)+1)
		for i := range texts {
			for range r.IntN(14) {
				texts[i] += parts[r.IntN(len(parts))]
			}
		}
		x := newRegistrationIndex(texts)
		for _, kind := range []string{"controller", "filter", "factory", "service", "directive"} {
			for _, name := range []string{"a", "b", "$c", "a-b"} {
				got, want := x.count(kind, name), registrationsByName(kind, name, texts)
				if got != want {
					t.Fatalf("%s %s in %q: %d, want %d", kind, name, texts, got, want)
				}
				counted += want
			}
		}
	}
	if counted < 8000 {
		t.Fatalf("only %d registrations", counted)
	}
	p := &servedPage{texts: []string{"m.service('S0', f); m.service({ S1: f });", "n.service('S2', f)"}}
	for i := range 1000 {
		p.registrations("service", "S"+strconv.Itoa(i))
	}
	if p.registered.reads != 2 {
		t.Errorf("%d readings of 2 texts", p.registered.reads)
	}
}

// TestNumbered gives repeated calls the first free number, looking at each
// number once.
func TestNumbered(t *testing.T) {
	taken, last, asked := map[string]bool{"a@3": true}, map[string]int{}, 0
	number := func(k int) string {
		asked++
		return "a@" + strconv.Itoa(k)
	}
	var got []string
	for range 1000 {
		id := numbered("a", taken, last, number)
		taken[id] = true
		got = append(got, id)
	}
	if strings.Join(got[:4], " ") != "a a@2 a@4 a@5" || len(taken) != 1001 || asked > 1001 {
		t.Errorf("%v, %d ids, %d numbers looked at", got[:4], len(taken), asked)
	}
}
