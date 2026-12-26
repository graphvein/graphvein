package clientsnotread

import (
	"fmt"
	"strings"
	"testing"
	"time"

	"github.com/graphvein/graphvein/internal/contract"
	"github.com/graphvein/graphvein/internal/testscope"
)

// siteText renders the records of one file: "client[/library] [scope]
// line METHOD path" per site, "…" before a path whose start is not known.
func siteText(records []Record) string {
	var out []string
	for _, r := range records {
		name := r.Client
		if r.Library != "" {
			name += "/" + r.Library
		}
		if r.Scope != "" {
			name += " (" + r.Scope + ")"
		}
		for _, s := range r.Sites {
			text := fmt.Sprintf("%s %d", name, s.Line)
			if s.Method != "" {
				text += " " + s.Method
			}
			if s.PrefixUnknown {
				text += " …" + s.Path
			} else if s.Path != "" {
				text += " " + s.Path
			}
			out = append(out, text)
		}
	}
	return strings.Join(out, "; ")
}

// TestClientRows has at least one accepted and one refused form per client
// row; the row a branch reports must be the row the case names.
func TestClientRows(t *testing.T) {
	for _, c := range []struct{ name, row, file, source, want string }{
		{"object", "UC-C1", "web/a.js", "function f(id) {\n  $http({ url: '/api/user/history/' + id, method: 'GET' }).then(g);\n}", "angularjs_http 2 GET /api/user/history/{}"},
		{"variable", "UC-C1", "web/a.js", "function f(id) {\n  var url = '/api/cart/add/' + id + '/1';\n  $http({ url: url, method: 'PUT' });\n}", "angularjs_http 3 PUT /api/cart/add/{}/1"},
		{"variable written twice", "UC-C1", "web/a.js", "function f(id) {\n  var url = '/a';\n  if (id) { url = '/b'; }\n  $http({ url: url });\n}", "angularjs_http 4"},
		{"shorthand", "UC-C1", "web/a.js", "$http.post('/api/login', data);", "angularjs_http 1 POST /api/login"},
		{"unknown base", "UC-C1", "web/a.js", "$http.get(base + '/users/' + id + '?x=1');", "angularjs_http 1 GET …/users/{}"},
		{"absolute", "UC-C1", "web/a.js", "$http.get('https://api.example.org/users');", "angularjs_http 1 GET /users"},
		{"no literal", "UC-C1", "web/a.js", "$http.get(url);", "angularjs_http 1 GET"},
		{"another member", "UC-CD", "web/a.js", "$http.defaults(x);", ""},
		{"resource", "UC-C2", "web/a.js", "var U = $resource('/api/users/:id');", "angularjs_resource 1 /api/users/{}"},
		{"ajax", "UC-C3", "web/a.js", "$.ajax({ url: '/save', type: 'POST' });", "jquery 1 POST /save"},
		{"ajax default", "UC-C3", "web/a.js", "jQuery.ajax({ url: '/list' });", "jquery 1 GET /list"},
		{"ajax method not known", "UC-C3", "web/a.js", "$.ajax({ url: '/list', method: m });", "jquery 1 /list"},
		{"getJSON", "UC-C3", "web/a.js", "$.getJSON('/list', f);", "jquery 1 GET /list"},
		{"not a request", "UC-CD", "web/a.js", "$.each(list, f);", ""},
		{"open", "UC-C4", "web/a.js", "x.open('post', '/upload');", "xml_http_request 1 POST /upload"},
		{"window open", "UC-CD", "web/a.js", "window.open('/help', '_blank');", ""},
		{"beacon", "UC-C5", "web/a.js", "navigator.sendBeacon('/log', d);", "send_beacon 1 POST /log"},
		{"event source", "UC-C6", "web/a.ts", "const url = `/events/${id}`;\nconst s = new EventSource(url, { withCredentials: true });", "event_source 2 GET /events/{}"},
		{"event source, name declared twice", "UC-C6", "web/a.ts", "function a() { const url = `/a`; }\nfunction b(){ const url = `/b`; new EventSource(url); }", "event_source 2 GET"},
		{"event source in a comment", "UC-CD", "web/a.ts", "// new EventSource('/a')\nf();", ""},
		{"library", "UC-C7", "web/a.ts", "import request from 'superagent';", "javascript_library/superagent 1"},
		{"read library", "UC-CD", "web/a.ts", "import axios from 'axios';\nf();", ""},
		{"java", "UC-C8", "s/A.java", "package a;\nimport org.apache.http.client.methods.HttpPost;\n", "java 2"},
		{"java, no client", "", "s/A.java", "import java.util.List;\n", ""},
		{"csharp", "UC-C9", "s/A.cs", "var c = new HttpClient();", "csharp 1"},
		{"php", "UC-C10", "s/a.php", "<?php $c = curl_init($url);", "php 1"},
		{"ruby", "UC-C11", "s/a.rb", "Net::HTTP.get(uri)", "ruby 1"},
		{"dart", "UC-C12", "s/a.dart", "import 'package:http/http.dart' as http;", "dart 1"},
		{"go", "UC-C13", "s/a.go", "import (\n\t\"github.com/go-resty/resty/v2\"\n)", "go_library 2"},
		{"rust", "UC-C14", "s/a.rs", "let r = surf::get(u).await?;", "rust_library 1"},
		{"vue", "UC-C15", "web/A.vue", "<script>\nawait axios.post(`/api/items/${id}`)\nfetch('/api/items')\n</script>", "component_file 2 POST /api/items/{}; component_file 3 /api/items"},
		{"vue, a name that ends in fetch", "", "web/A.vue", "<script>prefetch('/a')</script>", ""},
		{"html script", "UC-C15", "web/a.html", "<p>fetch('/no')</p>\n<script>fetch('/yes')</script>", "component_file 2 /yes"},
		{"htmx", "UC-C16", "web/a.html", "<div hx-get=\"/items/{{ .ID }}\">", "htmx 1 GET /items/{}"},
		{"htmx in a comment", "", "web/a.html", "<!-- <div hx-get=\"/items\"> -->", ""},
		{"form", "UC-C17", "web/a.html", "<form action=\"/login\" method=\"post\">", "html_form 1 POST /login"},
		{"jsp form, url tag", "UC-C17", "w/a.jsp", "<form action=\"<c:url value=\"/orders\"/>\" method=\"post\">", "html_form 1 POST …/orders"},
		{"jsp form, url tag in single quotes", "UC-C17", "w/a.jsp", "<form action='<spring:url value=\"/orders/new\" />'>", "html_form 1 GET …/orders/new"},
		{"jsp form, context path", "UC-C17", "w/a.jsp", "<form action=\"${pageContext.request.contextPath}/orders\">", "html_form 1 GET …/orders"},
		{"jsp form, expression", "UC-C17", "w/a.jsp", "<form action=\"<%= request.getContextPath() %>/orders\">", "html_form 1 GET …/orders"},
		{"jsp form tag", "UC-C17", "w/a.jsp", "<form:form action=\"/orders\" method=\"post\">", "html_form 1 POST /orders"},
		{"jsp form, another tag", "UC-C17", "w/a.jsp", "<form action=\"<s:property value='x'/>\">", "html_form 1 GET"},
		{"jsp comment", "", "w/a.jsp", "<%-- <form action=\"/old\"> --%>", ""},
		{"jsp script", "UC-C15", "w/a.jsp", "<script>\n$.post('/orders', d);\n</script>", "component_file 2 /orders"},
		{"form without an action", "", "web/a.html", "<form method=\"post\">", ""},
	} {
		t.Run(c.row+" "+c.name, func(t *testing.T) {
			rows := map[string]bool{}
			claimTag = func(r string) { rows[r] = true }
			defer func() { claimTag = nil }()
			records, diags := Link(input(t, map[string]string{c.file: c.source}))
			if got := siteText(records[c.file]); got != c.want {
				t.Errorf("records %q, want %q", got, c.want)
			}
			if c.row != "" && !rows[c.row] {
				t.Errorf("rows %v, want %s", rows, c.row)
			}
			if (len(diags) == 1) != (c.want != "") {
				t.Errorf("diagnostics %v", diags)
			}
		})
	}
}

// TestClientExclusions are rows UC-X5 and UC-X6 and the scope label.
func TestClientExclusions(t *testing.T) {
	in := input(t, map[string]string{
		"web/a.js":                      "$http.get('/a');\n$http.get('/b');",
		"web/same-line.js":              "fetch('/a/b'); $.get('/users/list')",
		"web/jquery-3.7.1.js":           "x.open('GET', '/c');",
		"web/angular-route.min.js":      "x.open('GET', '/c');",
		"web/jquery.users.js":           "$.get('/users');",
		"web/angular-app.js":            "$http.get('/app');",
		"web/src/vendor/orders.js":      "$http.get('/d');",
		"node_modules/lib/a.js":         "$http.get('/d');",
		"out/_next/static/chunks/a1.js": strings.Repeat("a();", 300) + "$http.get('/g');",
		"web/a.test.js":                 "$http.get('/e');",
		"docs/examples/requests/app.js": "$http.get('/f');",
	})
	in.Calls = []contract.Node{
		{Kind: "client_call", File: "web/a.js", Span: &contract.Span{StartLine: 1, EndLine: 1, EndColumn: 15}},
		{Kind: "client_call", File: "web/same-line.js", Span: &contract.Span{StartLine: 1, EndLine: 1, EndColumn: 13}},
	}
	rows := map[string]bool{}
	claimTag = func(r string) { rows[r] = true }
	defer func() { claimTag = nil }()
	records, _ := Link(in)
	want := map[string]string{"web/a.js": "angularjs_http 2 GET /b", "web/same-line.js": "jquery 1 GET /users/list", "web/jquery.users.js": "jquery 1 GET /users", "web/angular-app.js": "angularjs_http 1 GET /app",
		"web/src/vendor/orders.js": "angularjs_http 1 GET /d", "web/a.test.js": "angularjs_http (test) 1 GET /e", "docs/examples/requests/app.js": "angularjs_http (documentation) 1 GET /f"}
	if testscope.ClassifyDocs("docs/examples/requests/app.js", in.Docs) != testscope.Documentation {
		t.Fatal("the documentation fixture path is not documentation")
	}
	for f := range in.Sources {
		if got := siteText(records[f]); got != want[f] {
			t.Errorf("%s: %q, want %q", f, got, want[f])
		}
	}
	if !rows["UC-X5"] || !rows["UC-X6"] {
		t.Errorf("rows %v", rows)
	}
	// Without a call from source a bundle is all there is to read.
	in.Calls = nil
	records, _ = Link(in)
	if got := siteText(records["out/_next/static/chunks/a1.js"]); got != "angularjs_http 1 GET /g" {
		t.Errorf("bundle without its sources: %q", got)
	}
}

// TestTemplateAddresses: a template expression is taken out before the
// attribute is cut at a quote, and the path it writes is read.
func TestTemplateAddresses(t *testing.T) {
	for source, want := range map[string]Site{
		`<form action="{{ routePath "/subscribe" }}" method="post">`:           {Line: 1, Method: "POST", Path: "/subscribe", PrefixUnknown: true},
		`<form action="{{ routePath "/feed/%d/refresh" .ID }}" method="post">`: {Line: 1, Method: "POST", Path: "/feed/{}/refresh", PrefixUnknown: true},
		`<form action="{{ if eq .P "/a" }}/b{{ end }}">`:                       {Line: 1, Method: "GET"},
		`<form action="{% url "subscribe" %}">`:                                {Line: 1, Method: "GET"},
		`<form action="{{ broken "/a">`:                                        {Line: 1, Method: "GET"},
		`<form action="/feed/{{ .ID }}">`:                                      {Line: 1, Method: "GET", Path: "/feed/{}"},
		`<form action="https://api.github.com/users">`:                         {Line: 1, Method: "GET", Path: "/users", Origin: "https://api.github.com"},
		"\n<b hx-put='{{ route\n\"/x\" }}'></b>\n<i hx-get=\"/y\">":            {Line: 2, Method: "PUT"},
	} {
		records, _ := Link(input(t, map[string]string{"a.html": source}))
		if got := records["a.html"]; len(got) == 0 || got[0].Sites[0] != want {
			t.Errorf("%s: %+v, want %+v", source, got, want)
		}
	}
}

// TestServersAreNoClients: a library that serves and calls is a client only
// where its client part is used.
func TestServersAreNoClients(t *testing.T) {
	for _, c := range []struct{ file, source, want string }{
		{"a.go", "import \"github.com/valyala/fasthttp\"\n\nfunc main() { fasthttp.ListenAndServe(\":80\", h) }", ""},
		{"b.go", "import \"github.com/valyala/fasthttp\"\n\nvar c = &fasthttp.Client{}", "go_library 3"},
		{"c.go", "import \"github.com/valyala/fasthttp\"\n\nfunc f() { fasthttp.Get(nil, u) }", "go_library 3"},
		{"a.rs", "use hyper_util::rt::TokioIo;", ""},
		{"b.rs", "use hyper_util::client::legacy::Client;", "rust_library 1"},
	} {
		records, _ := Link(input(t, map[string]string{c.file: c.source}))
		if got := siteText(records[c.file]); got != c.want {
			t.Errorf("%s: %q, want %q", c.file, got, c.want)
		}
	}
}

// TestManyRequestsInOneFile guards the time of a file with thousands of
// requests: every lookup is made once per file, not once per request.
func TestManyRequestsInOneFile(t *testing.T) {
	var b strings.Builder
	b.WriteString("<script>\n")
	const n = 2000
	for i := range n {
		fmt.Fprintf(&b, "const u%d = '/users/%d';\nfetch(u%d);\n", i, i, i)
	}
	b.WriteString("</script>\n")
	oneLine := strings.ReplaceAll(b.String(), "\n", " ")
	start := time.Now()
	records, _ := Link(input(t, map[string]string{"a.vue": b.String(), "b.vue": oneLine}))
	if took := time.Since(start); took > 10*time.Second {
		t.Errorf("%d requests took %s", n, took)
	}
	for _, f := range []string{"a.vue", "b.vue"} {
		r := records[f][0]
		if len(r.Sites) != maxSites || r.NotListed != n-maxSites || r.Sites[1].Path != "/users/1" {
			t.Errorf("%s: %d listed, %d not, second %+v", f, len(r.Sites), r.NotListed, r.Sites[1])
		}
	}
}

// TestSitesBound checks that sites past the bound are counted.
func TestSitesBound(t *testing.T) {
	records, _ := Link(input(t, map[string]string{"a.js": strings.Repeat("$http.get('/a');\n", maxSites+3)}))
	r := records["a.js"][0]
	if len(r.Sites) != maxSites || r.NotListed != 3 {
		t.Errorf("%d sites, %d not listed", len(r.Sites), r.NotListed)
	}
	if v := Value(records["a.js"])[0].(map[string]any); v["sites_not_listed"] != 3 {
		t.Errorf("value %v", v["sites_not_listed"])
	}
}

// TestHelperRows are rows UC-H1 to UC-H4. In caller "alias:" is a call
// known under an assumption, "alias, read:" one a client pass read all the
// same, and "object:" a request read through an object that holds the helper.
func TestHelperRows(t *testing.T) {
	const helper = "async function _get(url) { return axios.get(url); }\n"
	for _, c := range []struct {
		row, source, caller, want string
	}{
		{"UC-H1", helper, "", HelperNoCallSite},
		{"UC-H1", helper, "web/a.test.ts", HelperNoCallSite},
		{"UC-H2", helper + "export default { get: _get };", "web/b.ts", HelperUsedAsValue},
		{"UC-H2", helper + "const api = { _get };", "web/b.ts", HelperUsedAsValue},
		{"UC-H2", helper + "useQuery(_get);", "web/b.ts", HelperUsedAsValue},
		{"UC-H3", helper + "export { _get as get };\n// _get\n_get('/a'); const s = '_get';", "web/b.ts", ""},
		{"UC-H3", helper + "export default _get;", "web/b.ts", ""},
		{"UC-H4", helper, "alias:web/b.ts", HelperAssumedSite},
		{"UC-H4", helper + "export default { get: _get };", "alias:web/b.ts", HelperAssumedSite},
		{"UC-H1", helper, "alias:web/a.test.ts", HelperNoCallSite},
		{"UC-H3", helper, "alias, read:web/b.ts", ""},
		{"UC-H3", helper, "object:web/b.ts", ""},
		{"UC-H1", helper, "object:web/a.test.ts", HelperNoCallSite},
		{"UC-H2", helper + "export default { get: _get };", "object:web/b.ts", HelperUsedAsValue},
	} {
		in := Input{Sources: map[string][]byte{"web/api.ts": []byte(c.source)}}
		in.Calls = []contract.Node{{Kind: "client_call", Identity: "client_call:web/api.ts#_get.GET%20url", File: "web/api.ts", Attributes: map[string]any{"status": "wrapper"}}}
		in.Edges = []contract.Edge{{Kind: "contains", Source: "function:web/api.ts#_get", Target: in.Calls[0].Identity}}
		how, file, known := strings.Cut(c.caller, ":")
		if !known {
			how, file = "", c.caller
		}
		site := contract.Span{StartLine: 4, StartColumn: 2, EndLine: 4, EndColumn: 9}
		if how == "object" || how == "alias, read" {
			call := contract.Node{Kind: "client_call", Identity: "client_call:" + file + "#f.GET%20x", File: file, Span: &site, Attributes: map[string]any{"status": "linked"}}
			if how == "object" {
				call.Attributes["wrapper"] = "function:web/api.ts#_get"
			}
			in.Calls = append(in.Calls, call)
		}
		if file != "" && how != "object" {
			e := contract.Edge{Kind: "calls", Source: "function:" + file + "#f", Target: "function:web/api.ts#_get", Provenance: "fact", Evidence: []contract.Evidence{{File: file, Span: site}}}
			if how != "" {
				e.Provenance = "inferred"
			}
			in.Edges = append(in.Edges, e)
		}
		rows := map[string]bool{}
		claimTag = func(r string) { rows[r] = true }
		Link(in)
		claimTag = nil
		if got, _ := in.Calls[0].Attributes[HelperAttribute].(string); got != c.want || !rows[c.row] {
			t.Errorf("%q called from %q: %q (rows %v), want %q by %s", c.source, c.caller, got, rows, c.want, c.row)
		}
	}
}
