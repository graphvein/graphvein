package typescript

import (
	"context"
	"encoding/json"
	"os"
	"reflect"
	"strings"
	"testing"

	"github.com/graphvein/graphvein/internal/parse"
	"github.com/graphvein/graphvein/internal/parse/parsetest"
)

// TestAngularJSCalls checks the request rows AJ-1 to AJ-8 of
// docs/extract/angularjs-http.md and the forms beside them that prove
// nothing (AJ-U). A result is "<method> <url pieces>"; {x} is a parameter
// and an unread URL is "?".
func TestAngularJSCalls(t *testing.T) {
	const m = "angular.module('m', [])"
	in := func(body string) string { return m + ".run(function($http) {" + body + "});" }
	cases := []struct {
		name, source string
		want         []string
	}{
		{"implicit", in("$http({url: '/a', method: 'POST'})"), []string{"POST /a"}},
		{"lower-case method", in("$http({url: '/a', method: 'delete'})"), []string{"DELETE /a"}},
		{"jsonp method", in("$http({url: '/a', method: 'jsonp'})"), []string{"GET /a"}},
		{"array", m + ".controller('c', ['$q', '$http', function(q, h) { h.get('/a') }]);", []string{"GET /a"}},
		{"array of a declared function", "function c(h) { h.get('/a') } " + m + ".controller('c', ['$http', c]);", []string{"GET /a"}},
		{"$inject", "c.$inject = ['$http']; function c(h) { h.get('/a') } " + m + ".controller('c', c);", []string{"GET /a"}},
		{"$inject by key", "c['$inject'] = ['$http']; function c(h) { h.get('/a') } " + m + ".controller('c', c);", []string{"GET /a"}},
		{"named function, implicit", "function c($http) { $http.get('/a') } " + m + ".controller('c', c);", []string{"GET /a"}},
		{"kinds", m + ".factory('f', function($http) { $http.get('/f') }).service('s', function($http) { $http.get('/s') }).directive('d', function($http) { $http.get('/d') }).filter('l', function($http) { $http.get('/l') });",
			[]string{"GET /l", "GET /d", "GET /s", "GET /f"}},
		{"verbs", in("$http.get('/a'); $http.delete('/a'); $http.head('/a'); $http.jsonp('/a'); $http.post('/a', {}); $http.put('/a', {}); $http.patch('/a', {})"),
			[]string{"GET /a", "DELETE /a", "HEAD /a", "GET /a", "POST /a", "PUT /a", "PATCH /a"}},
		{"default method", in("$http({url: '/a'})"), []string{"GET /a"}},
		{"unread method", in("$http({url: '/a', method: verb})"), []string{" /a"}},
		{"window.angular", "window.angular.module('m', []); window.angular.module('m').run(function($http) { $http.get('/a') })", []string{"GET /a"}},
		{"function parameter", "(function(ng) { ng.module('m', []).run(function($http) { $http.get('/a') }) })(window.angular);", []string{"GET /a"}},
		{"module variable", "(function(angular) { var app = " + m + "; app.run(function($http) { $http.get('/a') }) }(angular));", []string{"GET /a"}},
		{"arrow", m + ".run(($http) => { $http.get('/a') })", []string{"GET /a"}},
		{"concatenation", in("$http.get('/a/' + id + '/b/' + user.name + `/c/${x}`)"), []string{"GET /a/{id}/b/{name}/c/{x}"}},
		{"variable", in("var url = '/a/' + id; $http.get(url)"), []string{"GET /a/{id}"}},
		{"variable around the call", in("const url = '/a/'; function f() { $http.get(url + 1) } f()"), []string{"GET /a/{}"}},
		{"shorthand", in("var url = '/a'; $http({url})"), []string{"GET /a"}},

		{"parameter named undefined", "(function(window, angular, undefined) { " + in("$http.get('/a')") + " })(window, window.angular);", []string{"GET /a"}},
		{"constant of the script", "const url = '/a'; " + in("$http.get(url)"), []string{"GET /a"}},
		{"variable of the script", "var url = '/a'; " + in("$http.get(url)"), []string{"GET ?"}},
		{"let of the script", "let url = '/a'; " + in("$http.get(url)"), []string{"GET ?"}},
		{"variable of a wrapped script", "(function() { var url = '/a'; " + in("$http.get(url)") + " })();", []string{"GET /a"}},

		{"no module", "function c($http) { $http.get('/a') } angular.module;", nil},
		{"own angular", "var angular = make(); " + in("$http.get('/a')"), nil},
		{"parameter without argument", "(function(angular) { " + in("$http.get('/a')") + " })();", nil},
		{"parameter with other argument", "(function(angular) { " + in("$http.get('/a')") + " })(other);", nil},
		{"module variable assigned again", "var app = " + m + "; app = other; app.run(function($http) { $http.get('/a') })", nil},
		{"module name not literal", "angular.module(name, []).run(function($http) { $http.get('/a') })", nil},
		{"config", m + ".config(function($http) { $http.get('/a') })", nil},
		{"provider", m + ".provider('p', function() { this.$get = function($http) { $http.get('/a') } })", nil},
		{"service arrow", m + ".service('s', ($http) => { $http.get('/a') })", nil},
		{"class", "class C { constructor($http) { $http.get('/a') } } " + m + ".controller('c', C)", nil},
		{"object map", m + ".controller({c: function($http) { $http.get('/a') }})", nil},
		{"other name", m + ".run(function(http) { http.get('/a') })", nil},
		{"array names another service", m + ".run(['$q', function($http) { $http.get('/a') }])", nil},
		{"array element not literal", m + ".run([name, '$http', function(a, h) { h.get('/a') }])", nil},
		{"$inject names another service", "c.$inject = ['$q']; function c($http) { $http.get('/a') } " + m + ".controller('c', c);", nil},
		{"$inject in a branch", "if (x) { c.$inject = ['$http']; } function c(h) { h.get('/a') } " + m + ".controller('c', c);", nil},
		{"$inject twice", "c.$inject = ['$http']; c.$inject = ['$http']; function c(h) { h.get('/a') } " + m + ".controller('c', c);", nil},
		{"default parameter", m + ".run(function($http, a = 1) { $http.get('/a') })", nil},
		{"parameter assigned", in("$http = other; $http.get('/a')"), nil},
		{"parameter hidden", in("function f($http) { $http.get('/a') }"), nil},
		{"passed on", in("send($http); var h = $http; h.get('/a')"), nil},
		{"configuration not literal", in("$http(options)"), nil},
		{"configuration spread", in("$http({...o, url: '/a'})"), nil},
		{"configuration key repeated", in("$http({url: '/a', url: '/b'})"), nil},
		{"other member", in("$http.pendingRequests('/a'); $http['get']('/a')"), nil},
		{"with", "with (o) { " + in("$http.get('/a')") + " }", nil},
		{"eval", in("eval(s); $http.get('/a')"), nil},

		{"URL from an expression", in("$http.get(base + '/a')"), []string{"GET ?"}},
		{"URL of a branch", in("$http.get(x ? '/a' : '/b')"), []string{"GET ?"}},
		{"variable assigned again", in("var url = '/a'; url = '/b'; $http.get(url)"), []string{"GET ?"}},
		{"variable declared in a branch", in("if (x) var url = '/a'; $http.get(url)"), []string{"GET ?"}},
		{"variable of another case", in("switch (x) { case 1: var url = '/a'; break; case 2: $http.get(url) }"), []string{"GET ?"}},
		{"variable declared later", in("$http.get(url); var url = '/a'"), []string{"GET ?"}},
	}
	if out := os.Getenv("GRAPHVEIN_ANGULARJS_WRITE"); out != "" {
		// The cases for scripts/oracle/angularjs_http.sh.
		type oracleCase struct {
			Name   string   `json:"name"`
			Source string   `json:"source"`
			Calls  []string `json:"calls"`
		}
		var list []oracleCase
		for _, c := range cases {
			list = append(list, oracleCase{c.name, c.source, c.want})
		}
		data, err := json.MarshalIndent(list, "", " ")
		if err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(out, data, 0o644); err != nil {
			t.Fatal(err)
		}
	}
	jobs := make([]parse.Job, len(cases))
	for i, c := range cases {
		jobs[i] = parse.Job{Language: "javascript", Source: []byte(c.source)}
	}
	results, err := parse.Batch(context.Background(), jobs, parse.Options{CacheDir: parsetest.CacheDir(t)})
	if err != nil {
		t.Fatal(err)
	}
	rows := map[string]bool{}
	SetAngularJSTag(func(row string) { rows[row] = true })
	defer SetAngularJSTag(nil)
	for i, c := range cases {
		if results[i].Err != nil {
			t.Errorf("%s: %v", c.name, results[i].Err)
			continue
		}
		f := Extract("a.js", []byte(c.source), results[i].Root)
		var got []string
		if f.AngularJS != nil {
			if !f.AngularJS.Valid() {
				t.Errorf("%s: payload not valid: %+v", c.name, f.AngularJS)
			}
			for _, call := range f.AngularJS.Calls {
				u := ""
				for _, p := range call.URL {
					if p.Literal {
						u += p.Text
					} else {
						u += "{" + p.Text + "}"
					}
				}
				if u == "" {
					u = "?"
				}
				got = append(got, call.Method+" "+u)
			}
		}
		if !reflect.DeepEqual(got, c.want) {
			t.Errorf("%s: got %q, want %q", c.name, got, c.want)
		}
	}
	for _, row := range strings.Fields("AJ-1 AJ-2/run AJ-2/controller AJ-2/factory AJ-2/service AJ-2/directive AJ-2/filter AJ-3 AJ-4 AJ-5 AJ-6 AJ-7 AJ-8") {
		if !rows[row] {
			t.Errorf("no case reaches row %s", row)
		}
	}
}

// TestAngularJSChanges reads the writes to `$http` itself (row AJ-R2) and
// the calls of a module another script holds (row AJ-R9).
func TestAngularJSChanges(t *testing.T) {
	const m = "angular.module('m', [])"
	cases := []struct {
		name, source, want string
	}{
		{"member", m + ".run(function($http) { $http.get = f });", "$http.get"},
		{"minified", m + ".run(['$q', '$http', function(q, e) { e.get = f }]);", "e.get"},
		{"$inject", "c.$inject = ['$http']; function c(h) { h['post'] = f } " + m + ".run(c);", "h['post']"},
		{"no registration read", "x.when('/', {controller: ['$http', function(h) { h.get = f }]});", "h.get"},
		{"decorated by a provider", "this.$get = function($http) { delete $http.get };", "$http.get"},
		{"alias", m + ".run(function($http) { var h = $http; h.get = f });", "h.get"},
		{"property", m + ".service('s', function($http) { this.$http = $http; this.$http.get = f });", "this.$http.get"},
		{"destructured", m + ".run(function($http) { [$http.get] = [f] });", "$http.get"},
		{"extend", m + ".run(function($http) { angular.extend($http, {get: f}) });", "angular.extend"},
		{"assign", m + ".run(['$http', function(h) { Object.assign(h, {get: f}) }]);", "Object.assign"},
		{"deep extend", m + ".run(function($http) { $.extend(true, $http, o) });", "$.extend"},
		{"with", "with (o) { " + m + ".run(function($http) { $http.get = f }) }", "$http.get"},
		{"defaults", m + ".run(function($http) { $http.defaults.headers.common.X = 1; angular.extend($http.defaults, o); });", ""},
		{"read", m + ".run(function($http) { var g = $http.get; if ($http.get == g) angular.extend({}, $http) });", ""},
		{"another parameter", m + ".run(['$q', function(q) { q.get = f }]);", ""},
		{"held module", "app.controller('c', function($http) { $http.get('/a') });", "app"},
		{"held module, chained", "app.factory('f', g).run(['$http', function(h) { h.get('/a') }]);", "app"},
		{"module of a parameter", "(function(app) { app.run(function($http) { $http.get('/a') }) })(x);", ""},
	}
	jobs := make([]parse.Job, len(cases))
	for i, c := range cases {
		jobs[i] = parse.Job{Language: "javascript", Source: []byte(c.source)}
	}
	results, err := parse.Batch(context.Background(), jobs, parse.Options{CacheDir: parsetest.CacheDir(t)})
	if err != nil {
		t.Fatal(err)
	}
	for i, c := range cases {
		if results[i].Err != nil {
			t.Fatalf("%s: %v", c.name, results[i].Err)
		}
		got := ""
		if s := AngularJS([]byte(c.source), results[i].Root); s != nil {
			if !s.Valid() {
				t.Errorf("%s: payload not valid: %+v", c.name, s)
			}
			for _, w := range s.Changes {
				got += w.Text
			}
			for _, call := range s.Calls {
				got += call.Holder
			}
		}
		if got != c.want {
			t.Errorf("%s: got %q, want %q", c.name, got, c.want)
		}
	}
}
