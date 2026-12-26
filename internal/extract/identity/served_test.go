package identity_test

import (
	"encoding/json"
	"reflect"
	"strings"
	"testing"

	"github.com/graphvein/graphvein/internal/contract"
	"github.com/graphvein/graphvein/internal/extract/identity"
	"github.com/graphvein/graphvein/internal/extract/outbound"
)

const (
	servedCompose = `services:
  web:
    build: web
    ports: ["8080:8080"]
  shop:
    build: shop
`
	servedDockerfile = `FROM alpine AS module
RUN touch /x.so
FROM nginx:1.25
ENV SHOP_HOST=shop
COPY --from=module /x.so /tmp/
COPY run.sh /root/
ENTRYPOINT ["/root/run.sh"]
COPY site.template /etc/nginx/conf.d/default.conf.template
COPY static /usr/share/nginx/html
`
	servedTemplate = `trace_module on;
add_header X-Trace on;
server {
  listen 8080;
  location / { root /usr/share/nginx/html; ssi on; }
  location /api/shop/ { proxy_pass http://${SHOP_HOST}:8080/; }
}
`
	servedRender = "envsubst '${SHOP_HOST}' < /etc/nginx/conf.d/default.conf.template > /etc/nginx/conf.d/default.conf\nsed -i '1,2d' /etc/nginx/conf.d/default.conf\n"
	servedStart  = "exec nginx -g \"daemon off;\"\n"
)

func servedSources(change map[string]string) map[string][]byte {
	out := map[string][]byte{}
	for p, c := range map[string]string{
		"compose.yml": servedCompose, "web/Dockerfile": servedDockerfile, "web/site.template": servedTemplate,
		"web/run.sh": "#!/bin/sh\n" + servedRender + servedStart, "web/static/index.html": "<html></html>", "web/static/a.html": "a",
		"shop/main.go": "package main", "shop/Dockerfile": "FROM golang\n",
	} {
		out[p] = []byte(c)
	}
	for p, c := range change {
		if c == "" {
			delete(out, p)
		} else {
			out[p] = []byte(c)
		}
	}
	return out
}

func webGateway(t *testing.T, sources map[string][]byte) contract.Node {
	t.Helper()
	nodes, _ := identity.Link(identity.Input{Sources: sources})
	for _, n := range nodes {
		if n.Kind == identity.KindGateway && n.Attributes["service"] == "web" {
			return n
		}
	}
	t.Fatal("no gateway record")
	return contract.Node{}
}

func attr(t *testing.T, n contract.Node, key string) map[string]any {
	t.Helper()
	data, err := json.Marshal(n.Attributes[key])
	if err != nil {
		t.Fatal(err)
	}
	var out map[string]any
	if err := json.Unmarshal(data, &out); err != nil {
		t.Fatal(err)
	}
	return out
}

// TestEntrypointScripts reads synthetic entrypoint scripts (rows EP): the
// accepted statements give the gateway its routing, every other one
// refuses it with its line.
func TestEntrypointScripts(t *testing.T) {
	reached := map[string]bool{}
	identity.SetClaimTag(func(row string) { reached[row] = true })
	defer identity.SetClaimTag(nil)
	script := func(lines string) string { return "#!/usr/bin/env bash\n" + lines + servedRender + servedStart }
	for _, c := range []struct {
		name, script, unread string
		change               map[string]string
	}{
		{name: "plain", script: script("")},
		{name: "set", script: script("set -eu\nset -f\n"), unread: "`set`"},
		{name: "options", script: script("set -euo pipefail\n")},
		{name: "argument", script: script("if [ -n \"$1\" ]\nthen\n exec \"$@\"\nfi\n")},
		{name: "argument given", script: script("if [ -n \"$1\" ]; then exec \"$@\"; fi\n"), change: map[string]string{"web/Dockerfile": servedDockerfile + "CMD [\"/bin/other\"]\n"}, unread: "the command that starts nginx"},
		{name: "argument nginx", script: "#!/bin/sh\n" + servedRender + "exec \"$@\"\n", change: map[string]string{"web/Dockerfile": servedDockerfile + "CMD [\"nginx\", \"-g\", \"daemon off;\"]\n"}},
		{name: "argument without quotes", script: "#!/bin/sh\n" + servedRender + "if [ -n $1 ]; then\n cp /usr/share/nginx/html/a.html /etc/nginx/conf.d/default.conf\nfi\n" + servedStart, unread: "its branches leave different configurations"},
		{name: "argument without quotes, [[ ]]", script: "#!/bin/bash\n" + servedRender + "if [[ -n $1 ]]; then\n cp /usr/share/nginx/html/a.html /etc/nginx/conf.d/default.conf\nfi\n" + servedStart},
		{name: "assign", script: script("BASE=/usr/share/nginx/html\nexport NAME=x OTHER\n")},
		{name: "substitution", script: script("r=$(curl -ks \"$URL\" 2>&1 | grep \"301 Moved\")\n")},
		{name: "substitution writes", script: script("r=$(curl -o /etc/nginx/x \"$URL\")\n"), unread: "a command substitution"},
		{name: "echo", script: script("echo hello > /tmp/note\n")},
		{name: "echo into nginx", script: script("echo 'server {}' > /etc/nginx/conf.d/b.conf\n"), unread: "the content of /etc/nginx/conf.d/b.conf"},
		{name: "append", script: script("echo x >> /tmp/note\n"), unread: "shell syntax"},
		{name: "copy", script: script("cp /usr/share/nginx/html/a.html /usr/share/nginx/html/b.html\nchmod 644 /usr/share/nginx/html/b.html\nmkdir -p /tmp/x\n")},
		{name: "copy unknown", script: script("cp /opt/a.conf /etc/nginx/conf.d/a.conf\n"), unread: "`cp` of a file the repository does not hold"},
		{name: "patched", script: script("sed -i \"s|KEY|$KEY|\" /usr/share/nginx/html/a.html\n")},
		{name: "sed configuration", script: script("") + "", change: map[string]string{"web/run.sh": "#!/bin/sh\n" + servedRender + "sed -i 's/shop/other/' /etc/nginx/conf.d/default.conf\n" + servedStart}, unread: "`sed`"},
		{name: "sed routing line", change: map[string]string{"web/run.sh": "#!/bin/sh\n" + servedRender + "sed -i '6d' /etc/nginx/conf.d/default.conf\n" + servedStart}, unread: "`sed` on a routing line"},
		{name: "both ways", script: script("if [ -f /tmp/x.so ]; then\n mv /tmp/x.so /usr/lib/nginx/modules\n cat - /etc/nginx/nginx.conf << END > /tmp/n.conf\n# more\nload_module modules/x.so;\nenv NAME;\nEND\n mv /tmp/n.conf /etc/nginx/nginx.conf\nelse\n echo none\nfi\n")},
		{name: "ways differ", script: "#!/bin/sh\n" + servedRender + "if [ -f /tmp/x ]; then\n mv /etc/nginx/conf.d/default.conf /tmp/gone\nfi\n" + servedStart, unread: "its branches leave different configurations"},
		{name: "a way without nginx", script: "#!/bin/sh\n" + servedRender + "if [ -f /tmp/x ]; then\n" + servedStart + "fi\n", unread: "a way through it does not start nginx"},
		{name: "prepended server", script: script("cat - /etc/nginx/nginx.conf << END > /tmp/n.conf\ninclude /tmp/x;\nEND\n"), unread: "the line `include /tmp/x;` before the configuration"},
		{name: "template variable set", script: script("SHOP_HOST=other\n"), unread: "it sets the template variable SHOP_HOST"},
		{name: "loop", script: script("for f in a b; do echo $f; done\n"), unread: "`for`"},
		{name: "function", script: script("f() { echo x; }\n"), unread: "shell syntax"},
		{name: "source", script: script(". /root/other.sh\n"), unread: "`.`"},
		{name: "eval", script: script("eval \"$X\"\n"), unread: "`eval`"},
		{name: "background", script: script("echo x &\n"), unread: "shell syntax"},
		{name: "other configuration", script: "#!/bin/sh\n" + servedRender + "exec nginx -c /tmp/n.conf -g \"daemon off;\"\n", unread: "the command that starts nginx"},
		{name: "python", script: "#!/usr/bin/python3\nprint()\n", unread: "its first line names no shell"},
	} {
		t.Run(c.name, func(t *testing.T) {
			change := map[string]string{}
			if c.script != "" {
				change["web/run.sh"] = c.script
			}
			for k, v := range c.change {
				change[k] = v
			}
			n := webGateway(t, servedSources(change))
			unread, _ := attr(t, n, "table")["unread"].(string)
			if c.unread == "" && (unread != "" || n.Attributes["entrypoint"] != "web/run.sh") || !strings.Contains(unread, c.unread) || c.unread != "" && unread == "" {
				t.Fatalf("unread %q, want %q", unread, c.unread)
			}
			m := identity.NewModel([]contract.Node{n})
			if servers := m.PageServers(); len(servers) != 1 || !strings.Contains(servers[0].Unread, c.unread) || (servers[0].Unread == "") != (c.unread == "") || c.unread != "" && !servers[0].MayHold("web/static/index.html") {
				t.Errorf("page servers %+v", servers)
			}
		})
	}
	for _, r := range identity.ReadRows {
		if strings.HasPrefix(r.ID, "EP-") && !reached[r.ID] {
			t.Errorf("no script reaches %s", r.ID)
		}
	}
}

// TestServedFiles reads which repository files an nginx service serves
// (rows NG-S): copies and mounts as committed, or the form that stops it.
func TestServedFiles(t *testing.T) {
	reached := map[string]bool{}
	identity.SetClaimTag(func(row string) { reached[row] = true })
	defer identity.SetClaimTag(nil)
	docker := func(lines string) map[string]string {
		return map[string]string{"web/Dockerfile": servedDockerfile + lines}
	}
	compose := func(lines string) map[string]string {
		return map[string]string{"compose.yml": strings.Replace(servedCompose, "    build: web\n", lines, 1)}
	}
	folder := []any{map[string]any{"from": "web/static", "to": "/usr/share/nginx/html"}}
	for _, c := range []struct {
		name   string
		change map[string]string
		unread string
		copies []any
	}{
		{name: "copied", copies: folder},
		{name: "modes", change: docker("RUN chmod 755 /root/run.sh && mkdir -p /x/y\n"), copies: folder},
		{name: "a later file", change: docker("COPY static/a.html /usr/share/nginx/html/index.html\n"), copies: append(append([]any{}, folder...), map[string]any{"from": "web/static/a.html", "to": "/usr/share/nginx/html/index.html"})},
		{name: "a command", change: docker("RUN sed -i s/a/b/ /usr/share/nginx/html/index.html\n"), unread: "RUN sed"},
		{name: "built files", change: docker("COPY --from=module /out /usr/share/nginx/html\n"), unread: "COPY --from=module"},
		{name: "a pattern", change: docker("COPY static/*.html /usr/share/nginx/html/\n"), unread: "COPY static/*.html"},
		{name: "a missing source", change: docker("COPY dist /usr/share/nginx/html\n"), unread: "COPY dist"},
		{name: "a later trigger", change: docker("ONBUILD COPY x /usr/share/nginx/html\n"), unread: "ONBUILD"},
		{name: "an ignore file", change: map[string]string{"web/.dockerignore": "static/a.html\n"}, unread: ".dockerignore"},
		{name: "a target", change: compose("    build:\n      context: web\n      target: module\n"), unread: "a build target"},
		{name: "a mount over it", change: compose("    build: web\n    volumes: [\"./shop:/usr/share/nginx/html\"]\n"), copies: []any{map[string]any{"from": "shop", "to": "/usr/share/nginx/html"}}},
		{name: "a mount inside it", change: compose("    build: web\n    volumes: [\"./shop:/usr/share/nginx/html/js\"]\n"), unread: "the mount at /usr/share/nginx/html/js"},
		{name: "a config over it", change: compose("    build: web\n    configs: [{source: x, target: /usr/share/nginx/html/index.html}]\n"), unread: "the mount at /usr/share/nginx/html/index.html"},
		{name: "a secret elsewhere", change: compose("    build: web\n    secrets: [key]\n    tmpfs: /run\n"), copies: folder},
		{name: "a tmpfs over it", change: compose("    build: web\n    tmpfs: [\"/usr/share:size=1m\"]\n"), unread: "the mount at /usr/share"},
		{name: "a config over the configuration", change: compose("    build: web\n    configs: [{source: x, target: /etc/nginx/conf.d/default.conf}]\n"), unread: "the mount at /etc/nginx/conf.d/default.conf"},
		{name: "a secret over the configuration", change: compose("    build: web\n    secrets: [{source: x, target: /etc/nginx/nginx.conf}]\n"), unread: "the mount at /etc/nginx/nginx.conf"},
		{name: "a tmpfs volume above the configuration", change: compose("    build: web\n    volumes: [{type: tmpfs, target: /etc}]\n"), unread: "the mount at /etc"},
		{name: "another container's mounts", change: compose("    build: web\n    volumes_from: [shop]\n"), unread: "volumes_from"},
		{name: "a named volume", change: compose("    build: web\n    volumes: [\"pages:/usr/share/nginx/html\"]\n"), unread: "the mount at /usr/share/nginx/html"},
	} {
		t.Run(c.name, func(t *testing.T) {
			n := webGateway(t, servedSources(c.change))
			table, static := attr(t, n, "table"), attr(t, n, "static")
			unread, _ := static["unread"].(string)
			if tableUnread, _ := table["unread"].(string); tableUnread != "" {
				// The entrypoint needs the image's files too.
				unread = tableUnread
			}
			if c.unread != "" && !strings.Contains(unread, c.unread) || c.unread == "" && unread != "" {
				t.Fatalf("unread %q, want %q", unread, c.unread)
			}
			if copies, _ := static["copies"].([]any); !reflect.DeepEqual(copies, c.copies) {
				t.Errorf("copies %v, want %v", copies, c.copies)
			}
		})
	}
	// Without a script of its own the image serves the mounted folder.
	plain := servedSources(map[string]string{"web/Dockerfile": "FROM nginx\nCOPY site.conf /etc/nginx/conf.d/default.conf\nRUN apt-get update\n", "web/site.conf": "server { listen 8080; location / { root /srv; } location /old/ { alias /srv/; } }",
		"compose.yml": strings.Replace(servedCompose, "    build: web\n", "    build: web\n    volumes: [\"./web/static:/srv\"]\n", 1)})
	if got, _ := attr(t, webGateway(t, plain), "static")["unread"].(string); !strings.Contains(got, "RUN apt-get update") {
		t.Errorf("unread %q", got)
	}
	// A written page names the files it comes from.
	written := servedSources(map[string]string{"web/run.sh": "#!/bin/sh\ncp /usr/share/nginx/html/a.html /usr/share/nginx/html/b.html\n" + servedRender + servedStart})
	want := []any{map[string]any{"path": "/usr/share/nginx/html/b.html", "from": []any{"web/static/a.html"}, "unknown": false}}
	if got := attr(t, webGateway(t, written), "static")["written"]; !reflect.DeepEqual(got, want) {
		t.Errorf("written %v", got)
	}
	for _, r := range identity.ReadRows {
		if strings.HasPrefix(r.ID, "NG-S") && !reached[r.ID] {
			t.Errorf("nothing reaches %s", r.ID)
		}
	}
}

// TestPublishedPort reads the container port of a `ports` entry in each of
// Compose's forms.
func TestPublishedPort(t *testing.T) {
	for _, c := range []struct {
		ports, unread string
		published     bool
	}{
		{ports: `["8080:8080"]`, published: true}, {ports: `["${PORT:-80}:8080"]`, published: true}, {ports: `["8080"]`, published: true}, {ports: `[8080]`, published: true},
		{ports: `["8000-8001:8079-8080"]`, published: true}, {ports: `["127.0.0.1:80:8080/tcp"]`, published: true}, {ports: `["[::1]:80:8080"]`, published: true},
		{ports: `[{target: 8080, published: "80"}]`, published: true}, {ports: `[{target: 8080}]`, published: true},
		{ports: `["8080:80"]`}, {ports: `["80:8080/udp"]`}, {ports: `["80:8078-8079"]`},
		{ports: `["80:${INNER:-8080}"]`, unread: "${INNER:-8080}"}, {ports: `["${PORTS}"]`, unread: "${PORTS}"}, {ports: `["${PORTS}", "8080"]`, published: true},
	} {
		sources := servedSources(map[string]string{"compose.yml": strings.Replace(servedCompose, `["8080:8080"]`, c.ports, 1)})
		static := attr(t, webGateway(t, sources), "static")
		if static["published"] != c.published || static["port_unread"] != c.unread {
			t.Errorf("%s: published %v, unread %v", c.ports, static["published"], static["port_unread"])
		}
	}
}

// TestInheritedStage reads the files and commands a last stage takes from
// the stage it is built from.
func TestInheritedStage(t *testing.T) {
	n := webGateway(t, servedSources(map[string]string{"web/site.conf": "server { listen 8080; location / { root /usr/share/nginx/html; } location /api/ { proxy_pass http://shop:8080/; } }",
		"web/Dockerfile": "FROM nginx AS base\nCOPY site.conf /etc/nginx/conf.d/default.conf\nFROM base\nCOPY static /usr/share/nginx/html\n"}))
	data, _ := json.Marshal(n.Attributes["table"])
	if !strings.Contains(string(data), `"config":"web/site.conf:1"`) || attr(t, n, "static")["port"] != "8080" {
		t.Errorf("table %s, static %v", data, n.Attributes["static"])
	}
}

// TestPageHop follows a page's request to the service behind its server
// (row SI-P1).
func TestPageHop(t *testing.T) {
	nodes, _ := identity.Link(identity.Input{Sources: servedSources(nil)})
	m := identity.NewModel(nodes)
	servers := m.PageServers()
	if len(servers) != 1 || !servers[0].Published || servers[0].Port != "8080" {
		t.Fatalf("servers %+v", servers)
	}
	s := servers[0]
	if l, _, ok := s.Answers("/js/app.js"); !ok || l.Root != "/usr/share/nginx/html" {
		t.Errorf("static answer %+v %v", l, ok)
	}
	if _, _, ok := s.Answers("/api/shop/x"); ok {
		t.Error("a forwarded URL is answered with a file")
	}
	p := m.Hop(m.Page(s, "web/static/index.html", "web/static"), "/api/shop/orders/{id}")
	var sets []string
	for _, a := range p.Assumptions {
		sets = append(sets, a.ID)
	}
	if p.Row != outbound.RowGatewayNginx || p.Service != "shop" || p.GatewayPath != "/orders/{id}" || p.Confidence != 0.3 ||
		strings.Join(sets, " ") != "SI-V21 SI-V9 SI-V20 SI-V1 SI-V2" {
		t.Errorf("placement %+v %v", p, sets)
	}
	if p = m.Hop(m.Page(s, "web/static/index.html", "web/static"), "/other"); p.Row != outbound.RowGatewayNotRead || !strings.Contains(p.GatewayForm, "answered by web") {
		t.Errorf("a static answer %+v", p)
	}
	if got := m.Fronted(s); got != "" {
		t.Errorf("fronted by %q", got)
	}
	front := servedCompose + "  edge:\n    image: haproxy\n"
	nodes, _ = identity.Link(identity.Input{Sources: servedSources(map[string]string{"compose.yml": front})})
	m = identity.NewModel(nodes)
	if got := m.Fronted(m.PageServers()[0]); got != "edge" {
		t.Errorf("fronted by %q", got)
	}
}
