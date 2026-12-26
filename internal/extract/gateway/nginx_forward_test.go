package gateway

import (
	"fmt"
	"net"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"testing"
	"time"
)

// forwardSamples are the arguments a directive of the lists is tried with;
// the others are tried with "on", a size or a time, whichever nginx takes.
var forwardSamples = map[string]string{
	"location": "/other/ { root /srv; }", "root": "/srv", "alias": "/srv/", "index": "index.html", "autoindex_format": "json", "charset": "utf-8", "charset_types": "text/css",
	"access_log": "off", "error_log": "/dev/null", "open_log_file_cache": "max=10", "open_file_cache": "max=10", "error_page": "404 /404.html", "expires": "1d",
	"add_header": "X-A b always", "add_trailer": "X-A b", "if_modified_since": "off", "default_type": "text/plain", "types": "{ text/css css; }",
	"limit_req": "zone=probe burst=100", "limit_conn": "probed 100", "limit_req_status": "429", "limit_conn_status": "429", "limit_req_log_level": "warn", "limit_conn_log_level": "warn",
	"allow": "all", "resolver": "127.0.0.1", "set": "$probe x", "set_real_ip_from": "127.0.0.1", "real_ip_header": "X-Real-IP", "valid_referers": "none", "mirror": "/mirror",
	"keepalive_disable": "none", "lingering_close": "always", "gzip_types": "text/css", "gzip_proxied": "any", "gzip_buffers": "4 8k", "gunzip_buffers": "4 8k", "gzip_http_version": "1.1", "gzip_disable": "msie6",
	"gzip_comp_level": "2", "output_buffers": "2 32k", "ssi_types": "text/css", "sub_filter": "a b", "sub_filter_types": "text/css", "add_before_body": "/before", "add_after_body": "/after", "addition_types": "text/css",
	"client_body_temp_path": "BODY", "proxy_temp_path": "PROXY", "proxy_http_version": "1.1", "proxy_set_header": "X-A $host", "proxy_set_body": "x", "proxy_pass_header": "Server", "proxy_hide_header": "X-A",
	"proxy_ignore_headers": "Expires", "proxy_bind": "127.0.0.1", "proxy_buffers": "8 8k", "proxy_buffer_size": "8k", "proxy_busy_buffers_size": "16k", "proxy_temp_file_write_size": "16k",
	"proxy_store": "off", "proxy_store_access": "user:rw", "proxy_redirect": "off", "proxy_cookie_domain": "a b", "proxy_cookie_path": "/a /b", "proxy_cookie_flags": "a secure", "proxy_next_upstream": "error timeout",
	"proxy_cache_bypass": "$host", "proxy_cache_key": "$uri", "proxy_cache_valid": "200 1m", "proxy_cache_use_stale": "error", "proxy_cache_methods": "GET", "proxy_no_cache": "$host",
	"proxy_ssl_name": "a", "proxy_ssl_ciphers": "DEFAULT", "proxy_ssl_protocols": "TLSv1.2", "proxy_ssl_verify": "off", "proxy_ssl_conf_command": "Options PrioritizeChaCha",
	"open_file_cache_min_uses": "1", "proxy_next_upstream_tries": "1", "proxy_cache_min_uses": "1", "proxy_ssl_verify_depth": "1", "ssi_value_length": "300", "directio": "4m", "aio": "threads",
	"listen": "", "try_files": "$uri =404", "server_name": "shop.example", "ssl_protocols": "TLSv1.2", "ssl_ciphers": "DEFAULT", "ssl_session_cache": "none", "ssl_ecdh_curve": "auto", "ssl_conf_command": "Options PrioritizeChaCha",
	"large_client_header_buffers": "4 16k", "http2_max_concurrent_streams": "10", "upstream": "u { server 127.0.0.1:1; }", "map": "$uri $m { default a; }", "geo": "$g { default a; }",
	"split_clients": "$uri $s { * a; }", "log_format": "f x", "limit_req_zone": "$uri zone=r:1m rate=100r/s", "limit_conn_zone": "$uri zone=c:1m", "proxy_cache_path": "CACHE keys_zone=k:1m",
	"server": "{ listen 127.0.0.1:1; server_name unused; }",
}

func forwardLists() map[string]map[string]bool {
	return map[string]map[string]bool{"common": forwardCommon, "location": forwardLocation, "server": forwardServer, "http": forwardHTTP}
}

func forwardConfig(port int, upstream, inHTTP, inServer, inLocation string) string {
	return fmt.Sprintf(`daemon off;
master_process off;
error_log /dev/null;
pid PID;
events { worker_connections 64; }
http {
 access_log off;
 client_body_temp_path BODY; proxy_temp_path PROXY; fastcgi_temp_path F; uwsgi_temp_path U; scgi_temp_path S;
 limit_req_zone $uri zone=probe:1m rate=100r/s;
 limit_conn_zone $uri zone=probed:1m;
 %s
 server {
  listen 127.0.0.1:%d;
  %s
  location /api/orders/ {
   proxy_pass %s/;
   %s
  }
 }
}
`, inHTTP, port, inServer, upstream, inLocation)
}

// TestNginxForward reads a proxied location beside each directive of the
// lists and beside those that may answer, refuse or change a request.
func TestNginxForward(t *testing.T) {
	route := func(inHTTP, inServer, inLocation string) Result {
		conf := strings.NewReplacer("BODY", "/tmp/b", "PROXY", "/tmp/p", "CACHE", "/tmp/c").Replace(forwardConfig(80, "http://orders:3000", inHTTP, inServer, inLocation))
		conf = conf[strings.Index(conf, "events"):]
		for _, own := range []string{"fastcgi_temp_path F;", "uwsgi_temp_path U;", "scgi_temp_path S;"} {
			conf = strings.Replace(conf, own, "", 1)
		}
		table := ReadNginx(map[string]NginxFile{nginxMain: {Repo: "nginx.conf", Content: []byte(conf)}}, "80", nil)
		if table.Unread != "" {
			t.Fatalf("%s: %s", conf, table.Unread)
		}
		return table.Route(Request{Port: "80", Scheme: "http", Path: "/api/orders/list"})
	}
	sample := func(name string) string {
		if s, ok := forwardSamples[name]; ok {
			return line(name, s)
		}
		return line(name, "on")
	}
	for context, list := range forwardLists() {
		for name := range list {
			var got Result
			switch {
			case name == "proxy_pass" || name == "listen":
				continue
			case context == "http" || name == "types_hash_max_size":
				got = route(sample(name), "", "")
			case context == "server":
				got = route("", sample(name), "")
			default:
				got = route("", "", strings.Replace(sample(name), "location /other/", "types", 1))
			}
			if name == "location" {
				got = route("", sample(name), "")
			}
			if got.Kind != Forward || got.Path != "/list" {
				t.Errorf("%s %s: %+v", context, name, got)
			}
		}
	}
	for _, d := range refusedDirectives {
		for i, got := range []Result{route("", "", d.text), route("", d.text, ""), route(d.text, "", "")} {
			if d.only != "" && !strings.Contains(d.only, []string{"location", "server", "http"}[i]) {
				continue
			}
			if got.Kind == Forward {
				t.Errorf("%q at level %d is read as a forward", d.text, i)
			}
		}
	}
	for _, off := range []string{"auth_basic off;", "auth_request off;", "proxy_cache off;", "satisfy all;", "auth_delay 1s;", "auth_request_set $user $upstream_http_x_user;"} {
		if got := route("", "", off); got.Kind != Forward {
			t.Errorf("%s: %+v", off, got)
		}
	}
}

func line(name, args string) string {
	if strings.HasSuffix(args, "}") {
		return name + " " + args
	}
	return name + " " + args + ";"
}

// refusedDirectives keep a request from the upstream, or change it: only
// lists the blocks nginx allows them in ("" for all three).
var refusedDirectives = []struct{ text, only string }{
	{"return 410;", "location server"}, {"deny all;", ""}, {"limit_except POST { deny all; }", "location"}, {"limit_except GET { deny all; }", "location"}, {"try_files $uri =404;", "location"},
	{"internal;", "location"}, {"proxy_method POST;", ""}, {"auth_basic $realm;", ""}, {"auth_basic __gv_unread__;", ""}, {"auth_request $check;", ""}, {"auth_request http://login/check;", ""}, {"auth_request /check?a=1;", ""},
	{"auth_request /check$uri;", ""}, {"auth_request_set $args a;", ""}, {"satisfy any;", ""}, {"rewrite ^ /x break;", "location server"}, {"if ($uri) { return 403; }", "location server"},
	{"stub_status;", "location"}, {"empty_gif;", "location"}, {"proxy_cache k;", ""}, {"vendor_module on;", ""},
}

// loginCases are the login checks of row NG-19 in each block: how many
// checks the reader names for the proxied location, or that it refuses the
// location.
var loginCases = []struct {
	name, http, server, location string
	checks                       int
	refused                      bool
}{
	{name: "basic", location: "auth_basic Shop; auth_basic_user_file USERS;", checks: 1},
	{name: "basic in the server", server: "auth_basic 'The shop'; auth_basic_user_file USERS;", checks: 1},
	{name: "basic around the server", http: "auth_basic Shop; auth_basic_user_file USERS;", checks: 1},
	{name: "basic switched off", server: "auth_basic Shop; auth_basic_user_file USERS;", location: "auth_basic off;"},
	{name: "basic in both blocks", server: "auth_basic Shop; auth_basic_user_file USERS;", location: "auth_basic Orders;", checks: 1},
	{name: "request", server: loginLocation, location: "auth_request /check;", checks: 1},
	{name: "request in the server", server: loginLocation + "auth_request /check;", checks: 1},
	{name: "request around the server", http: "auth_request /check;", server: loginLocation, checks: 1},
	{name: "request switched off", server: loginLocation + "auth_request /check;", location: "auth_request off;"},
	{name: "request with its answer in a header", server: loginLocation, location: "auth_request /check; auth_request_set $user $upstream_http_x_user; proxy_set_header X-User $user;", checks: 1},
	{name: "request of a path below", server: "location /login/ { internal; proxy_pass UPSTREAM/; }", location: "auth_request /login/check;", checks: 1},
	{name: "both", server: loginLocation + "auth_request /check;", location: "auth_basic Shop; auth_basic_user_file USERS;", checks: 2},
	{name: "request nothing answers", location: "auth_request /nowhere;", refused: true},
	{name: "request a redirect answers", server: "location /login/ { proxy_pass UPSTREAM/check; }", location: "auth_request /login;", refused: true},
	{name: "either is enough", location: "auth_basic Shop; auth_basic_user_file USERS; satisfy any; deny all;", refused: true},
	{name: "answer in a rewrite", server: loginLocation, location: "auth_request /check; auth_request_set $to $upstream_http_x_to; rewrite ^ $to break;", refused: true},
}

const loginLocation = "location = /check { internal; proxy_pass UPSTREAM/check; proxy_pass_request_body off; proxy_set_header Content-Length ''; } "

// TestNginxLogin reads the login checks of a proxied location.
func TestNginxLogin(t *testing.T) {
	for _, c := range loginCases {
		conf := strings.NewReplacer("BODY", "/tmp/b", "PROXY", "/tmp/p", "UPSTREAM", "http://login:1").Replace(forwardConfig(80, "http://orders:3000", c.http, c.server, c.location))
		conf = conf[strings.Index(conf, "events"):]
		for _, own := range []string{"fastcgi_temp_path F;", "uwsgi_temp_path U;", "scgi_temp_path S;"} {
			conf = strings.Replace(conf, own, "", 1)
		}
		table := ReadNginx(map[string]NginxFile{nginxMain: {Repo: "nginx.conf", Content: []byte(conf)}}, "80", nil)
		got := table.Route(Request{Port: "80", Scheme: "http", Path: "/api/orders/list"})
		if c.refused {
			if got.Kind != NotRead {
				t.Errorf("%s: %+v", c.name, got)
			}
			continue
		}
		if got.Kind != Forward || got.Path != "/list" || len(got.Checks) != c.checks {
			t.Errorf("%s: %+v", c.name, got)
		}
		lines := strings.Split(conf, "\n")
		for _, at := range got.Checks {
			n, err := strconv.Atoi(strings.TrimPrefix(at, "nginx.conf:"))
			if err != nil || n > len(lines) || !strings.Contains(lines[n-1], "auth_") {
				t.Errorf("%s: check at %s", c.name, at)
			}
		}
	}
	proxied := "server { listen 80; location = /check { internal; proxy_pass http://login/; } location / { auth_request /check; auth_request_set $to $upstream_http_x_to; proxy_pass http://$to; } }"
	table := ReadNginx(map[string]NginxFile{nginxDefaultConf: {Repo: "a.conf", Content: []byte(proxied)}}, "80", nil)
	if got := table.Route(Request{Port: "80", Scheme: "http", Path: "/x"}); got.Kind != NotRead || got.Rows[0] != "NG-14" {
		t.Errorf("the check's answer in proxy_pass: %+v", got)
	}
}

// TestNginxForwardOracle starts nginx with a proxied location beside each
// directive of the lists, in every block nginx accepts it in, and checks
// that the upstream receives the request with its method and path. Opt-in:
// GRAPHVEIN_NGINX_ORACLE names an nginx binary.
func TestNginxForwardOracle(t *testing.T) {
	nginx := os.Getenv("GRAPHVEIN_NGINX_ORACLE")
	if nginx == "" {
		t.Skip("GRAPHVEIN_NGINX_ORACLE is not set")
	}
	var seen []string
	upstream := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/check" {
			// The login service behind auth_request.
			w.Header().Set("X-User", "ann")
			if _, err := r.Cookie("session"); err != nil {
				w.WriteHeader(http.StatusUnauthorized)
			}
			return
		}
		seen = append(seen, r.Method+" "+r.URL.Path)
		w.WriteHeader(http.StatusNoContent)
	}))
	defer upstream.Close()
	client := &http.Client{Timeout: 5 * time.Second, CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
	users := filepath.Join(t.TempDir(), "users")
	if err := os.WriteFile(users, []byte("ann:{PLAIN}pw\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	loggedIn := false
	// run returns what the upstream received for each method, and false
	// when nginx refuses the configuration.
	run := func(inHTTP, inServer, inLocation string) ([]string, []int, bool, string) {
		listener, err := net.Listen("tcp", "127.0.0.1:0")
		if err != nil {
			t.Fatal(err)
		}
		port := listener.Addr().(*net.TCPAddr).Port
		listener.Close()
		dir := t.TempDir()
		conf := strings.NewReplacer("PID", dir+"/pid", "BODY", dir+"/body", "PROXY", dir+"/proxy", "CACHE", dir+"/cache", "UPSTREAM", upstream.URL, "USERS", users, "_path F;", "_path "+dir+"/f;", "_path U;", "_path "+dir+"/u;", "_path S;", "_path "+dir+"/s;").
			Replace(forwardConfig(port, upstream.URL, inHTTP, inServer, inLocation))
		file := filepath.Join(dir, "nginx.conf")
		if err := os.WriteFile(file, []byte(conf), 0o644); err != nil {
			t.Fatal(err)
		}
		if out, err := exec.Command(nginx, "-t", "-p", dir, "-c", file).CombinedOutput(); err != nil {
			return nil, nil, false, string(out)
		}
		cmd := exec.Command(nginx, "-p", dir, "-c", file)
		if err := cmd.Start(); err != nil {
			t.Fatal(err)
		}
		defer func() { _ = cmd.Process.Kill(); _ = cmd.Wait() }()
		for i := 0; ; i++ {
			c, err := net.Dial("tcp", "127.0.0.1:"+strconv.Itoa(port))
			if err == nil {
				c.Close()
				break
			}
			if i > 200 {
				t.Fatalf("nginx does not listen:\n%s", conf)
			}
			time.Sleep(10 * time.Millisecond)
		}
		seen = nil
		var status []int
		for _, method := range []string{"GET", "HEAD", "POST", "DELETE"} {
			req, _ := http.NewRequest(method, "http://127.0.0.1:"+strconv.Itoa(port)+"/api/orders/list", nil)
			if loggedIn {
				req.SetBasicAuth("ann", "pw")
				req.AddCookie(&http.Cookie{Name: "session", Value: "1"})
			}
			res, err := client.Do(req)
			if err != nil {
				status = append(status, 0)
				continue
			}
			res.Body.Close()
			status = append(status, res.StatusCode)
		}
		// A mirrored request reaches no upstream here, so what is seen is
		// the request itself.
		return append([]string{}, seen...), status, true, ""
	}
	want := "GET /list HEAD /list POST /list DELETE /list"
	tried, disagreements := 0, 0
	var unavailable []string
	for context, list := range forwardLists() {
		var directives []string
		for n := range list {
			if n != "listen" && n != "proxy_pass" {
				directives = append(directives, n)
			}
		}
		sort.Strings(directives)
		for _, name := range directives {
			accepted := false
			candidates := []string{"on", "8k", "10s", "1"}
			if s, ok := forwardSamples[name]; ok {
				candidates = []string{s}
			}
			last := ""
			for _, args := range candidates {
				text := line(name, args)
				for i, at := range [][3]string{{"", "", text}, {"", text, ""}, {text, "", ""}} {
					if context == "server" && i == 0 || context == "http" && i != 2 {
						// The reader refuses the directive there.
						continue
					}
					got, status, ok, out := run(at[0], at[1], at[2])
					if !ok {
						last = out
						continue
					}
					accepted = true
					tried++
					if strings.Join(got, " ") != want {
						disagreements++
						t.Errorf("%s: the upstream received %q, status %v", text, got, status)
					}
				}
				if accepted {
					break
				}
			}
			if !accepted {
				first, _, _ := strings.Cut(last, "\n")
				unavailable = append(unavailable, name+" ("+first+")")
			}
		}
	}
	t.Logf("%d configurations, %d disagreements; %d directives not accepted by this build:\n%s", tried, disagreements, len(unavailable), strings.Join(unavailable, "\n"))
	for _, d := range refusedDirectives {
		for i, at := range [][3]string{{"", "", d.text}, {"", d.text, ""}, {d.text, "", ""}} {
			if got, status, ok, _ := run(at[0], at[1], at[2]); ok {
				t.Logf("refused by the reader: %q in %s: the upstream received %q, status %v", d.text, []string{"location", "server", "http"}[i], got, status)
			}
		}
	}
	// Row NG-19: a request that passes the login check arrives as it was
	// sent, one that does not never arrives.
	logins, wrong := 0, 0
	for _, c := range loginCases {
		for _, loggedIn = range []bool{true, false} {
			got, status, ok, out := run(c.http, c.server, c.location)
			if !ok {
				t.Errorf("%s: nginx refuses the configuration: %s", c.name, out)
				continue
			}
			if c.refused {
				t.Logf("refused by the reader: %s (logged in: %v): the upstream received %q, status %v", c.name, loggedIn, got, status)
				continue
			}
			logins++
			expected := want
			if !loggedIn && c.checks > 0 {
				expected = ""
			}
			if strings.Join(got, " ") != expected {
				wrong++
				t.Errorf("%s (logged in: %v): the upstream received %q, status %v", c.name, loggedIn, got, status)
			}
		}
	}
	t.Logf("%d login configurations, %d disagreements", logins, wrong)
}
