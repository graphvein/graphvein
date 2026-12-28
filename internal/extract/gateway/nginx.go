package gateway

import (
	"fmt"
	"path"
	"regexp"
	"sort"
	"strconv"
	"strings"
)

// NginxFile is one configuration file as nginx sees it: its path in the
// repository (Repo, "" for a file the image ships) and its content.
type NginxFile struct {
	Repo    string
	Content []byte
	// Vars are the template variables substituted on each line (a file
	// rendered before nginx starts, row NG-16).
	Vars map[int][]string
}

// The official image's own files (nginx:1.2x, nginx.org packaging): the
// main file includes every conf.d/*.conf in http, and default.conf serves
// static files on port 80. A mounted or copied file replaces them.
const (
	nginxMain         = "/etc/nginx/nginx.conf"
	nginxDefaultConf  = "/etc/nginx/conf.d/default.conf"
	imageMainContent  = "events { worker_connections 1024; }\nhttp {\n include /etc/nginx/mime.types;\n default_type application/octet-stream;\n include /etc/nginx/conf.d/*.conf;\n}\n"
	imageDefaultFmt   = "server {\n listen %s;\n server_name localhost;\n location / { root /usr/share/nginx/html; index index.html index.htm; }\n error_page 500 502 503 504 /50x.html;\n location = /50x.html { root /usr/share/nginx/html; }\n}\n"
	imageFileNotation = "(the image's default)"
)

// NginxConfig is a read nginx configuration: its servers and upstream
// groups, in file order.
type NginxConfig struct {
	Servers   []NginxServer       `json:"servers"`
	Upstreams map[string][]string `json:"upstreams,omitempty"`
}

// NginxServer is one `server` block.
type NginxServer struct {
	Config    string          `json:"config"`
	Listen    []NginxListen   `json:"listen"`
	Names     []string        `json:"names"`
	Locations []NginxLocation `json:"locations"`
	// Unread names a server-level directive that changes routing before
	// any location is chosen (rewrite, if, return).
	Unread    string `json:"unread,omitempty"`
	UnreadRow string `json:"unread_row,omitempty"`
}

// NginxListen is one `listen` directive.
type NginxListen struct {
	Port    string `json:"port"`
	Default bool   `json:"default,omitempty"`
	SSL     bool   `json:"ssl,omitempty"`
}

// NginxLocation is one `location` block.
type NginxLocation struct {
	Modifier string `json:"modifier"`
	Pattern  string `json:"pattern"`
	Config   string `json:"config"`
	// Proxy is set for a location whose handler is proxy_pass.
	Proxy *NginxProxy `json:"proxy,omitempty"`
	// Answer names a local handler (static files, return).
	Answer string `json:"answer,omitempty"`
	// Unread names a directive no audit row reads in this location.
	Unread    string   `json:"unread,omitempty"`
	UnreadRow string   `json:"unread_row,omitempty"`
	Nested    bool     `json:"nested,omitempty"`
	Vars      []string `json:"vars,omitempty"`
	// Checks are the login checks a proxied request passes (row NG-19).
	Checks []NginxCheck `json:"checks,omitempty"`
	// Internal is set for a location that serves nginx's own requests alone
	// and is read but for that: auth_request may ask it.
	Internal bool `json:"internal,omitempty"`
	// OwnLogin names a header of a login that the location sets to something
	// else than what the request sent.
	OwnLogin string `json:"own_login,omitempty"`
}

// NginxProxy is a literal proxy_pass URL.
type NginxProxy struct {
	Scheme string  `json:"scheme"`
	Host   string  `json:"host"`
	Port   string  `json:"port,omitempty"`
	URI    *string `json:"uri,omitempty"`
}

type ngDirective struct {
	name     string
	args     []string
	file     string
	line     int
	block    []*ngDirective
	hasBlock bool
}

type ngToken struct {
	text   string
	quoted bool
	line   int
}

func ngTokens(src []byte) ([]ngToken, error) {
	var out []ngToken
	s := string(src)
	line := 1
	for i := 0; i < len(s); {
		c := s[i]
		switch {
		case c == '\n':
			line++
			i++
		case c == ' ' || c == '\t' || c == '\r':
			i++
		case c == '#':
			for i < len(s) && s[i] != '\n' {
				i++
			}
		case c == '{' || c == '}' || c == ';':
			out = append(out, ngToken{text: string(c), line: line})
			i++
		case c == '"' || c == '\'':
			j := i + 1
			var b strings.Builder
			for j < len(s) && s[j] != c {
				if s[j] == '\\' && j+1 < len(s) {
					j++
				}
				if s[j] == '\n' {
					line++
				}
				b.WriteByte(s[j])
				j++
			}
			if j >= len(s) {
				return nil, fmt.Errorf("unterminated quote at line %d", line)
			}
			out = append(out, ngToken{text: b.String(), quoted: true, line: line})
			i = j + 1
		default:
			j := i
			for j < len(s) && !strings.ContainsRune(" \t\r\n;{}#", rune(s[j])) {
				if s[j] == '\\' && j+1 < len(s) {
					j++
				}
				j++
			}
			out = append(out, ngToken{text: s[i:j], line: line})
			i = j
		}
	}
	return out, nil
}

func ngParse(file string, src []byte) ([]*ngDirective, error) {
	toks, err := ngTokens(src)
	if err != nil {
		return nil, err
	}
	pos := 0
	var block func(depth int) ([]*ngDirective, error)
	block = func(depth int) ([]*ngDirective, error) {
		var out []*ngDirective
		var cur *ngDirective
		for pos < len(toks) {
			t := toks[pos]
			pos++
			switch {
			case t.text == "}" && !t.quoted:
				if cur != nil || depth == 0 {
					return nil, fmt.Errorf("unexpected } at line %d", t.line)
				}
				return out, nil
			case t.text == ";" && !t.quoted:
				if cur == nil {
					return nil, fmt.Errorf("unexpected ; at line %d", t.line)
				}
				out = append(out, cur)
				cur = nil
			case t.text == "{" && !t.quoted:
				if cur == nil {
					return nil, fmt.Errorf("unexpected { at line %d", t.line)
				}
				children, err := block(depth + 1)
				if err != nil {
					return nil, err
				}
				cur.block, cur.hasBlock = children, true
				out = append(out, cur)
				cur = nil
			default:
				if cur == nil {
					cur = &ngDirective{name: t.text, file: file, line: t.line}
				} else {
					cur.args = append(cur.args, t.text)
				}
			}
		}
		if cur != nil || depth > 0 {
			return nil, fmt.Errorf("unexpected end of file")
		}
		return out, nil
	}
	return block(0)
}

// standardInclude reports the files the image ships that hold no routing
// (MIME types, FastCGI and uwsgi parameters, charset maps).
func standardInclude(pattern string) bool {
	base := path.Base(pattern)
	return strings.HasSuffix(base, ".types") || strings.HasSuffix(base, "_params") || base == "koi-utf" || base == "koi-win" || base == "win-utf"
}

// ReadNginx reads the configuration nginx loads from files (keyed by
// their path in the container), starting at /etc/nginx/nginx.conf. The
// image's own nginx.conf and conf.d/default.conf stand in where no file
// replaces them and no mount (hidden) covers them (defaultPort is the
// image's default.conf port: 80, or 8080 for the unprivileged image).
func ReadNginx(files map[string]NginxFile, defaultPort string, hidden []string) *Table {
	t := &Table{Family: Nginx}
	all := imageFiles(files, defaultPort, hidden)
	if _, ok := all[nginxMain]; !ok {
		t.Unread, t.UnreadRow = "no nginx.conf under the mounted /etc/nginx", "NG-U"
		return t
	}
	r := &ngReader{files: all, cfg: &NginxConfig{Upstreams: map[string][]string{}}, vars: map[string]map[int][]string{}}
	for _, f := range all {
		if f.Repo != "" && f.Vars != nil {
			r.vars[f.Repo] = f.Vars
		}
	}
	main, err := r.load(nginxMain, 0)
	if err != nil {
		t.Unread, t.UnreadRow = err.Error(), "NG-U"
		return t
	}
	for _, d := range main {
		if d.name == "http" && d.hasBlock {
			if err := r.http(d.block); err != nil {
				t.Unread, t.UnreadRow = err.Error(), "NG-U"
				return t
			}
		}
	}
	if len(r.cfg.Upstreams) == 0 {
		r.cfg.Upstreams = nil
	}
	t.Nginx = r.cfg
	return t
}

// imageFiles are the files nginx may load: files, and the image's own
// nginx.conf and conf.d/default.conf where nothing replaces or hides them.
func imageFiles(files map[string]NginxFile, defaultPort string, hidden []string) map[string]NginxFile {
	all := map[string]NginxFile{}
	for k, v := range files {
		all[k] = v
	}
	shadowed := func(p string) bool {
		for _, h := range hidden {
			if p == h || strings.HasPrefix(p, strings.TrimSuffix(h, "/")+"/") {
				return true
			}
		}
		return false
	}
	if _, ok := all[nginxMain]; !ok && !shadowed(nginxMain) {
		all[nginxMain] = NginxFile{Content: []byte(imageMainContent)}
	}
	if _, ok := all[nginxDefaultConf]; !ok && !shadowed(nginxDefaultConf) {
		all[nginxDefaultConf] = NginxFile{Content: []byte(fmt.Sprintf(imageDefaultFmt, defaultPort))}
	}
	return all
}

type ngReader struct {
	files map[string]NginxFile
	cfg   *NginxConfig
	vars  map[string]map[int][]string
	// around names the directive of the enclosing blocks that may keep a
	// proxied request from its upstream (row NG-18).
	around string
	// outer are the server and http blocks around a location, for the
	// login checks it inherits (row NG-19).
	outer [][]*ngDirective
}

func (r *ngReader) cite(d *ngDirective) string {
	if d.file == "" {
		return imageFileNotation
	}
	return d.file + ":" + strconv.Itoa(d.line)
}

// load parses a file and expands its includes.
func (r *ngReader) load(name string, depth int) ([]*ngDirective, error) {
	if depth > 8 {
		return nil, fmt.Errorf("include nesting too deep")
	}
	f := r.files[name]
	ds, err := ngParse(f.Repo, f.Content)
	if err != nil {
		where := f.Repo
		if where == "" {
			where = name
		}
		return nil, fmt.Errorf("configuration %s not parsed: %v", where, err)
	}
	return r.expand(ds, depth)
}

func (r *ngReader) expand(ds []*ngDirective, depth int) ([]*ngDirective, error) {
	var out []*ngDirective
	for _, d := range ds {
		if d.name == "include" && !d.hasBlock && len(d.args) == 1 {
			pattern := d.args[0]
			if !strings.HasPrefix(pattern, "/") {
				pattern = path.Join("/etc/nginx", pattern)
			}
			var matched []string
			for p := range r.files {
				if ok, _ := path.Match(pattern, p); ok {
					matched = append(matched, p)
				}
			}
			sort.Strings(matched)
			if len(matched) == 0 {
				if standardInclude(pattern) || strings.ContainsAny(pattern, "*?[") {
					continue
				}
				return nil, fmt.Errorf("include %s not read", d.args[0])
			}
			for _, m := range matched {
				inner, err := r.load(m, depth+1)
				if err != nil {
					return nil, err
				}
				out = append(out, inner...)
			}
			continue
		}
		if d.hasBlock {
			inner, err := r.expand(d.block, depth)
			if err != nil {
				return nil, err
			}
			d.block = inner
		}
		out = append(out, d)
	}
	return out, nil
}

func (r *ngReader) http(ds []*ngDirective) error {
	stop := r.stops(ds, forwardServer, forwardHTTP)
	for _, d := range ds {
		switch d.name {
		case "upstream":
			if len(d.args) != 1 {
				return fmt.Errorf("upstream at %s not read", r.cite(d))
			}
			var servers []string
			for _, s := range d.block {
				if s.name == "server" && len(s.args) >= 1 {
					servers = append(servers, s.args[0])
				}
			}
			r.cfg.Upstreams[d.args[0]] = servers
		case "server":
			if d.hasBlock {
				if r.around = stop; stop == "" {
					r.around = r.stops(d.block, forwardServer)
				}
				r.outer = [][]*ngDirective{d.block, ds}
				r.cfg.Servers = append(r.cfg.Servers, r.server(d))
			}
		}
	}
	return nil
}

func (r *ngReader) server(d *ngDirective) NginxServer {
	s := NginxServer{Config: r.cite(d)}
	for _, c := range d.block {
		switch c.name {
		case "listen":
			if l, ok := ngListen(c.args); ok {
				s.Listen = append(s.Listen, l)
			}
		case "server_name":
			for _, n := range c.args {
				s.Names = append(s.Names, strings.ToLower(n))
			}
		case "location":
			s.Locations = append(s.Locations, r.location(c))
		case "rewrite", "if", "return", "set":
			if c.name == "set" {
				continue
			}
			if s.Unread == "" {
				s.Unread, s.UnreadRow = "server-level "+c.name+" at "+r.cite(c), rowFor(c.name)
			}
		}
		if strings.HasSuffix(c.name, "_by_lua") || strings.HasSuffix(c.name, "_by_lua_block") || strings.HasSuffix(c.name, "_by_lua_file") || strings.HasPrefix(c.name, "js_") || c.name == "perl" {
			if s.Unread == "" {
				s.Unread, s.UnreadRow = c.name+" at "+r.cite(c), "NG-U"
			}
		}
	}
	if len(s.Listen) == 0 {
		s.Listen = []NginxListen{{Port: "80"}}
	}
	return s
}

func rowFor(directive string) string {
	if directive == "rewrite" {
		return "NG-13"
	}
	return "NG-U"
}

func ngListen(args []string) (NginxListen, bool) {
	if len(args) == 0 || strings.HasPrefix(args[0], "unix:") {
		return NginxListen{}, false
	}
	addr := args[0]
	port := addr
	if i := strings.LastIndex(addr, ":"); i >= 0 && !strings.HasSuffix(addr, "]") {
		port = addr[i+1:]
	} else if _, err := strconv.Atoi(addr); err != nil {
		port = "80"
	}
	l := NginxListen{Port: port}
	for _, a := range args[1:] {
		switch a {
		case "default_server", "default":
			l.Default = true
		case "ssl":
			l.SSL = true
		}
	}
	return l, true
}

func (r *ngReader) location(d *ngDirective) NginxLocation {
	l := NginxLocation{Config: r.cite(d)}
	args := d.args
	switch {
	case len(args) == 2:
		l.Modifier, l.Pattern = args[0], args[1]
	case len(args) == 1:
		a := args[0]
		switch {
		case strings.HasPrefix(a, "^~"):
			l.Modifier, l.Pattern = "^~", a[2:]
		case strings.HasPrefix(a, "~*"):
			l.Modifier, l.Pattern = "~*", a[2:]
		case strings.HasPrefix(a, "="):
			l.Modifier, l.Pattern = "=", a[1:]
		case strings.HasPrefix(a, "~"):
			l.Modifier, l.Pattern = "~", a[1:]
		case strings.HasPrefix(a, "@"):
			l.Modifier, l.Pattern = "@", a[1:]
		case strings.HasPrefix(a, "$"):
			l.Modifier, l.Pattern = "$", a
		default:
			l.Pattern = a
		}
	default:
		l.Unread, l.UnreadRow = "location form at "+l.Config, "NG-U"
		return l
	}
	unread := func(form, row string) {
		if l.Unread == "" {
			l.Unread, l.UnreadRow = form, row
		}
	}
	for _, c := range d.block {
		switch {
		case c.name == "location":
			l.Nested = true
		case c.name == "proxy_pass":
			if len(c.args) != 1 {
				unread("proxy_pass at "+r.cite(c), "NG-U")
				continue
			}
			if strings.Contains(c.args[0], "$") {
				unread("proxy_pass with a variable at "+r.cite(c), "NG-14")
				continue
			}
			p, ok := ngProxy(c.args[0])
			if !ok {
				unread("proxy_pass "+c.args[0]+" at "+r.cite(c), "NG-U")
				continue
			}
			l.Proxy = p
			l.Vars = r.vars[c.file][c.line]
		case c.name == "rewrite":
			unread("rewrite at "+r.cite(c), "NG-13")
		case c.name == "if":
			unread("if at "+r.cite(c), "NG-U")
		case c.name == "return":
			if l.Answer == "" {
				l.Answer = "return at " + r.cite(c)
			}
		case c.name == "try_files" || c.name == "error_page":
			for _, a := range c.args {
				if strings.HasPrefix(a, "@") {
					unread(c.name+" to "+a+" at "+r.cite(c), "NG-U")
				}
			}
			if c.name == "try_files" && l.Answer == "" {
				l.Answer = "try_files at " + r.cite(c)
			}
		case c.name == "internal":
			if l.Answer == "" {
				l.Answer = "internal location"
			}
		case strings.HasSuffix(c.name, "_pass") && c.name != "proxy_pass":
			unread(c.name+" at "+r.cite(c), "NG-U")
		case strings.Contains(c.name, "_by_lua") || strings.HasPrefix(c.name, "js_") || c.name == "perl":
			unread(c.name+" at "+r.cite(c), "NG-U")
		case c.name == "root" || c.name == "alias" || c.name == "index" || c.name == "stub_status" || c.name == "autoindex":
			if l.Answer == "" {
				l.Answer = "static files at " + r.cite(c)
			}
		}
	}
	if l.Proxy != nil {
		if l.Unread == "" && r.around == "" && r.stops(d.block, forwardLocation, forwardInternal) == "" {
			l.Internal = slicesHas(d.block, "internal")
		}
		l.OwnLogin = ownLogin(append([][]*ngDirective{d.block}, r.outer...)...)
		stop := r.stops(d.block, forwardLocation)
		if stop == "" {
			stop = r.around
		}
		if stop != "" {
			unread(stop, "NG-18")
		}
		l.Checks = r.checks(append([][]*ngDirective{d.block}, r.outer...)...)
	}
	if l.Proxy != nil && l.URIInRegexOrNamed() {
		unread("proxy_pass with a URI in a regex or named location at "+l.Config, "NG-12")
	}
	return l
}

// URIInRegexOrNamed reports the form nginx itself refuses (NG-12).
func (l NginxLocation) URIInRegexOrNamed() bool {
	return l.Proxy != nil && l.Proxy.URI != nil && (l.Modifier == "~" || l.Modifier == "~*" || l.Modifier == "@")
}

func ngProxy(raw string) (*NginxProxy, bool) {
	scheme, rest, ok := strings.Cut(raw, "://")
	if !ok || (scheme != "http" && scheme != "https") || rest == "" {
		return nil, false
	}
	p := &NginxProxy{Scheme: scheme}
	hostport := rest
	if i := strings.Index(rest, "/"); i >= 0 {
		hostport = rest[:i]
		uri := rest[i:]
		p.URI = &uri
	}
	if strings.HasPrefix(hostport, "unix:") || hostport == "" {
		return nil, false
	}
	if i := strings.LastIndex(hostport, ":"); i >= 0 && !strings.HasSuffix(hostport, "]") {
		p.Host, p.Port = strings.ToLower(hostport[:i]), hostport[i+1:]
	} else {
		p.Host = strings.ToLower(hostport)
	}
	return p, true
}

// Route answers where nginx sends r: the server by port and Host (NG-17),
// the location by nginx's matching order (NG-1 to NG-8) and the URI
// proxy_pass sends (NG-10, NG-11, NG-15).
func (c *NginxConfig) Route(r Request) Result {
	port := r.Port
	if port == "" {
		port = defaultPortOf(r.Scheme)
	}
	https := strings.EqualFold(r.Scheme, "https")
	var on []int
	var defaults []int
	for i, s := range c.Servers {
		for _, l := range s.Listen {
			if l.Port == port && l.SSL == https {
				on = append(on, i)
				if l.Default {
					defaults = append(defaults, i)
				}
				break
			}
		}
	}
	if len(on) == 0 {
		return answered([]string{"NG-17"}, "no server listens on port "+port, "", "")
	}
	idx, res := c.chooseServer(on, defaults, strings.ToLower(r.Host))
	if res != nil {
		return *res
	}
	s := c.Servers[idx]
	if s.Unread != "" {
		return notRead(s.UnreadRow, s.Unread)
	}
	return c.checked(s, c.location(s, r.Path))
}

func defaultPortOf(scheme string) string {
	if strings.EqualFold(scheme, "https") {
		return "443"
	}
	return "80"
}

// chooseServer applies N4's order: the exact name, the longest wildcard
// starting with an asterisk, the longest ending with one, the first
// matching regular expression; else the default server of the port.
func (c *NginxConfig) chooseServer(on, defaults []int, host string) (int, *Result) {
	if host != "" {
		for _, i := range on {
			for _, n := range c.Servers[i].Names {
				if n == host {
					return i, nil
				}
			}
		}
		best, bestLen := -1, 0
		for _, i := range on {
			for _, n := range c.Servers[i].Names {
				var suffix string
				switch {
				case strings.HasPrefix(n, "*."):
					suffix = n[1:]
				case strings.HasPrefix(n, ".") && len(n) > 1:
					if host == n[1:] {
						suffix = n
						if len(n) > bestLen {
							best, bestLen = i, len(n)
						}
						continue
					}
					suffix = n
				default:
					continue
				}
				if strings.HasSuffix(host, suffix) && len(host) > len(suffix) && len(n) > bestLen {
					best, bestLen = i, len(n)
				}
			}
		}
		if best >= 0 {
			return best, nil
		}
		for _, i := range on {
			for _, n := range c.Servers[i].Names {
				if strings.HasSuffix(n, ".*") && strings.HasPrefix(host, n[:len(n)-1]) && len(host) > len(n)-1 && len(n) > bestLen {
					best, bestLen = i, len(n)
				}
			}
		}
		if best >= 0 {
			return best, nil
		}
		for _, i := range on {
			for _, n := range c.Servers[i].Names {
				if !strings.HasPrefix(n, "~") {
					continue
				}
				re, err := regexp.Compile(n[1:])
				if err != nil {
					res := notRead("NG-17", "server_name "+n+" not read")
					return 0, &res
				}
				if re.MatchString(host) {
					return i, nil
				}
			}
		}
	}
	if len(defaults) > 0 {
		return defaults[0], nil
	}
	return on[0], nil
}

func (c *NginxConfig) location(s NginxServer, p string) Result {
	var regex bool
	for _, l := range s.Locations {
		if l.Modifier == "~" || l.Modifier == "~*" || l.Modifier == "$" {
			regex = true
		}
	}
	// Exact matches end the search (NG-1).
	for _, l := range s.Locations {
		if l.Modifier != "=" {
			continue
		}
		switch equals(p, l.Pattern, false) {
		case yes:
			return c.handle(s, l, p, "NG-1")
		case maybe:
			return notRead("NG-1", "exact location = "+l.Pattern+" depends on a path parameter")
		}
	}
	// The trailing-slash redirect (NG-8): a proxying prefix location equal
	// to the path plus a slash.
	if head, whole := literalHead(p); whole && !prefixNamed(s, head) {
		for _, l := range s.Locations {
			if (l.Modifier == "" || l.Modifier == "^~") && l.Proxy != nil && l.Pattern == head+"/" {
				return answered([]string{"NG-8"}, "301 redirect to "+l.Pattern, "location "+l.Pattern, l.Config)
			}
		}
	}
	best := -1
	for i, l := range s.Locations {
		if l.Modifier != "" && l.Modifier != "^~" {
			continue
		}
		switch hasPrefix(p, l.Pattern, false) {
		case yes:
			if best < 0 || len(l.Pattern) > len(s.Locations[best].Pattern) {
				best = i
			}
		case maybe:
			return notRead("NG-2", "prefix location "+l.Pattern+" depends on a path parameter")
		}
	}
	if best >= 0 && s.Locations[best].Modifier == "^~" {
		return c.handle(s, s.Locations[best], p, "NG-3")
	}
	if regex {
		return notRead("NG-4", "regular expression locations in the server at "+s.Config)
	}
	if best < 0 {
		return answered([]string{"NG-2"}, "no location matches (404)", "", s.Config)
	}
	return c.handle(s, s.Locations[best], p, "NG-2")
}

func (c *NginxConfig) handle(s NginxServer, l NginxLocation, p, row string) Result {
	route := "location " + strings.TrimSpace(l.Modifier+" "+l.Pattern)
	if l.Unread != "" {
		return notRead(l.UnreadRow, l.Unread)
	}
	if l.Nested {
		return notRead("NG-7", "nested locations in "+route)
	}
	if l.Proxy == nil {
		form := l.Answer
		if form == "" {
			form = "no proxy_pass"
		}
		return answered([]string{"NG-17", row}, form, route, l.Config)
	}
	out := Result{Kind: Forward, Rows: []string{"NG-17", row}, Route: route, Config: l.Config, Vars: l.Vars, checks: l.Checks}
	if l.Proxy.URI == nil {
		out.Path = p
		out.Rows = append(out.Rows, "NG-10")
	} else {
		rest := ""
		if l.Modifier != "=" {
			rest = p[len(l.Pattern):]
		}
		out.Path = *l.Proxy.URI + rest
		out.Rows = append(out.Rows, "NG-11")
		if strings.Contains(out.Path, "//") {
			return notRead("NG-11", "the replaced URI holds // ("+out.Path+"); whether the upstream merges slashes is its own setting")
		}
	}
	up := Upstream{Host: l.Proxy.Host, Port: l.Proxy.Port, Scheme: l.Proxy.Scheme}
	if servers, ok := c.Upstreams[l.Proxy.Host]; ok {
		if len(servers) == 0 {
			return notRead("NG-15", "upstream "+l.Proxy.Host+" without servers")
		}
		up = Upstream{Scheme: l.Proxy.Scheme}
		for _, sv := range servers {
			up.Hosts = append(up.Hosts, sv)
		}
		out.Rows = append(out.Rows, "NG-15")
	}
	if up.Port == "" && len(up.Hosts) == 0 {
		up.Port = defaultPortOf(up.Scheme)
	}
	out.Upstream = up
	return out
}

// prefixNamed reports a prefix location equal to the path itself, which
// takes the request before the trailing-slash redirect applies.
func prefixNamed(s NginxServer, p string) bool {
	for _, l := range s.Locations {
		if (l.Modifier == "" || l.Modifier == "^~") && l.Pattern == p {
			return true
		}
	}
	return false
}
