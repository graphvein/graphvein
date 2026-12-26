package gateway

import (
	"path"
	"strings"
)

// NginxStatic is what an nginx service serves from its own files (rows
// NG-S1 to NG-S3 of docs/extract/service-identity.md): the port of its one
// server and the locations that answer with a file of a folder, as the
// file is. Unread names the form that stops the reading.
type NginxStatic struct {
	Port      string                `json:"port"`
	Locations []NginxStaticLocation `json:"locations"`
	Unread    string                `json:"unread,omitempty"`
}

// NginxStaticLocation is one location whose URLs are files under Root.
type NginxStaticLocation struct {
	Location string `json:"location"`
	Config   string `json:"config"`
	Root     string `json:"root"`
	// Index are the files a URL ending in a slash is answered with.
	Index []string `json:"index"`
}

func names(list string) map[string]bool {
	out := map[string]bool{}
	for _, n := range strings.Fields(list) {
		out[n] = true
	}
	return out
}

// The directives that leave the bytes and the choice of a static file
// alone, by context (row NG-S2). A login check (row NG-19) keeps a file from
// a visitor or serves it as it is. A directive outside the lists stops the
// reading.
var (
	staticCommon = names(`root index charset access_log error_log log_not_found error_page expires add_header etag if_modified_since default_type types
		sendfile sendfile_max_chunk tcp_nopush tcp_nodelay keepalive_timeout keepalive_requests gzip gzip_static gzip_types gzip_vary gzip_min_length
		gzip_proxied gzip_comp_level gzip_buffers gzip_http_version gzip_disable ssi ssi_silent_errors ssi_types autoindex client_max_body_size
		client_body_buffer_size server_tokens send_timeout proxy_http_version proxy_set_header proxy_read_timeout proxy_connect_timeout
		proxy_send_timeout proxy_buffering proxy_buffer_size proxy_buffers proxy_busy_buffers_size`)
	staticHTTP = names(`server upstream map log_format types_hash_max_size types_hash_bucket_size server_names_hash_bucket_size
		server_names_hash_max_size client_header_timeout client_body_timeout client_header_buffer_size large_client_header_buffers
		opentracing_load_tracer opentracing_propagate_context`)
	staticServer = names(`listen server_name location set`)
	staticMain   = names(`user worker_processes worker_rlimit_nofile error_log pid events http load_module env daemon`)
)

// ReadNginxStatic reads the static files side of the configuration
// ReadNginx reads.
func ReadNginxStatic(files map[string]NginxFile, defaultPort string, hidden []string) NginxStatic {
	out := NginxStatic{Locations: []NginxStaticLocation{}}
	stop := func(form string) NginxStatic {
		return NginxStatic{Locations: []NginxStaticLocation{}, Unread: form}
	}
	r := &ngReader{files: imageFiles(files, defaultPort, hidden), cfg: &NginxConfig{}}
	if _, ok := r.files[nginxMain]; !ok {
		return stop("no nginx.conf")
	}
	main, err := r.load(nginxMain, 0)
	if err != nil {
		return stop(err.Error())
	}
	// The values a server and its locations inherit.
	type inherited struct {
		root  string
		index []string
	}
	outer := inherited{index: []string{"index.html"}}
	read := func(in inherited, ds []*ngDirective) inherited {
		for _, d := range ds {
			switch {
			case d.name == "root" && len(d.args) == 1:
				in.root = d.args[0]
			case d.name == "index":
				in.index = d.args
			}
		}
		return in
	}
	var server *ngDirective
	for _, d := range main {
		if !staticMain[d.name] {
			return stop(d.name + " at " + r.cite(d))
		}
		if d.name != "http" {
			continue
		}
		outer = read(outer, d.block)
		for _, h := range d.block {
			if !staticHTTP[h.name] && !staticCommon[h.name] && !loginDirective(h) {
				return stop(h.name + " at " + r.cite(h))
			}
			if h.name != "server" {
				continue
			}
			if server != nil {
				return stop("more than one server block")
			}
			server = h
		}
	}
	if server == nil {
		return stop("no server block")
	}
	outer = read(outer, server.block)
	for _, d := range server.block {
		if !staticServer[d.name] && !staticCommon[d.name] && !loginDirective(d) {
			return stop(d.name + " at " + r.cite(d))
		}
		if d.name == "listen" {
			l, ok := ngListen(d.args)
			if !ok || l.SSL || out.Port != "" && out.Port != l.Port {
				return stop("listen at " + r.cite(d))
			}
			out.Port = l.Port
		}
	}
	if out.Port == "" {
		out.Port = "80"
	}
	for _, d := range server.block {
		if d.name != "location" {
			continue
		}
		l := r.location(d)
		if l.Proxy != nil || l.Unread != "" || l.Nested || l.Modifier != "" && l.Modifier != "^~" && l.Modifier != "=" {
			continue
		}
		plain := true
		for _, c := range d.block {
			plain = plain && (staticCommon[c.name] || loginDirective(c) || c.name == "try_files" && fileFirst(c.args))
		}
		in := read(outer, d.block)
		if !plain || !strings.HasPrefix(in.root, "/") || strings.Contains(in.root, "$") {
			// A relative root is under nginx's own prefix.
			continue
		}
		out.Locations = append(out.Locations, NginxStaticLocation{Location: strings.TrimSpace(l.Modifier + " " + l.Pattern), Config: l.Config,
			Root: path.Clean(in.root), Index: in.index})
	}
	return out
}

// fileFirst reports a try_files that answers with the URL's own file when
// there is one.
func fileFirst(args []string) bool {
	return len(args) > 1 && args[0] == "$uri"
}

// ImageNginxConf is the main file the official nginx image ships, as the
// reader reads it, for a script that adds lines before it.
const ImageNginxConf = imageMainContent
