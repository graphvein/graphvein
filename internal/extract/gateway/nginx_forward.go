package gateway

import (
	"regexp"
	"strings"
)

// The directives of a location with proxy_pass, and of the server and http
// blocks around it, that keep an ordinary request on its way to the
// upstream with its method and path (row NG-18). They set connections,
// headers, bodies, responses, logs, limits on rate and size, or variables,
// or belong to handlers proxy_pass replaces. A directive outside the lists
// may answer, refuse or change the request (`return`, `deny`,
// `limit_except`, `try_files`, `internal`, `proxy_method`, `proxy_cache`),
// or is a module's that no audit reads: the location is not read. A login
// check (row NG-19, loginDirective) refuses a request or lets it through as
// it is: the route names it. TestNginxForwardOracle runs each against nginx
// itself.
var (
	forwardCommon = names(`location root alias index autoindex autoindex_exact_size autoindex_format autoindex_localtime charset charset_types override_charset
		access_log error_log log_not_found log_subrequest open_log_file_cache open_file_cache open_file_cache_errors open_file_cache_min_uses open_file_cache_valid
		error_page recursive_error_pages expires add_header add_trailer etag if_modified_since default_type types types_hash_max_size types_hash_bucket_size
		sendfile sendfile_max_chunk tcp_nopush tcp_nodelay aio directio directio_alignment output_buffers postpone_output read_ahead
		keepalive_timeout keepalive_requests keepalive_time keepalive_disable lingering_close lingering_time lingering_timeout reset_timedout_connection
		send_timeout send_lowat server_tokens port_in_redirect absolute_redirect server_name_in_redirect chunked_transfer_encoding max_ranges msie_padding msie_refresh
		gzip gzip_static gzip_types gzip_vary gzip_min_length gzip_proxied gzip_comp_level gzip_buffers gzip_http_version gzip_disable gunzip gunzip_buffers
		brotli brotli_static brotli_types brotli_comp_level brotli_min_length
		ssi ssi_silent_errors ssi_types ssi_last_modified ssi_min_file_chunk ssi_value_length
		sub_filter sub_filter_once sub_filter_types sub_filter_last_modified add_before_body add_after_body addition_types
		client_max_body_size client_body_buffer_size client_body_timeout client_body_temp_path client_body_in_file_only client_body_in_single_buffer
		limit_rate limit_rate_after limit_req limit_req_status limit_req_log_level limit_req_dry_run limit_conn limit_conn_status limit_conn_log_level limit_conn_dry_run
		allow resolver resolver_timeout set set_real_ip_from real_ip_header real_ip_recursive valid_referers mirror mirror_request_body
		more_set_headers more_clear_headers opentracing opentracing_propagate_context opentracing_operation_name opentracing_tag opentracing_trace_locations opentelemetry
		proxy_http_version proxy_set_header proxy_set_body proxy_pass_request_headers proxy_pass_request_body proxy_pass_header proxy_hide_header proxy_ignore_headers
		proxy_ignore_client_abort proxy_read_timeout proxy_connect_timeout proxy_send_timeout proxy_send_lowat proxy_socket_keepalive proxy_bind
		proxy_buffering proxy_buffer_size proxy_buffers proxy_busy_buffers_size proxy_request_buffering proxy_limit_rate proxy_force_ranges
		proxy_max_temp_file_size proxy_temp_file_write_size proxy_temp_path proxy_store proxy_store_access proxy_headers_hash_max_size proxy_headers_hash_bucket_size
		proxy_redirect proxy_cookie_domain proxy_cookie_path proxy_cookie_flags proxy_intercept_errors
		proxy_next_upstream proxy_next_upstream_timeout proxy_next_upstream_tries
		proxy_cache_bypass proxy_cache_key proxy_cache_valid proxy_cache_use_stale proxy_cache_lock proxy_cache_lock_timeout proxy_cache_lock_age proxy_cache_min_uses
		proxy_cache_methods proxy_cache_revalidate proxy_cache_background_update proxy_cache_convert_head proxy_cache_max_range_offset proxy_no_cache
		proxy_ssl_certificate proxy_ssl_certificate_key proxy_ssl_ciphers proxy_ssl_conf_command proxy_ssl_crl proxy_ssl_name proxy_ssl_password_file proxy_ssl_protocols
		proxy_ssl_server_name proxy_ssl_session_reuse proxy_ssl_trusted_certificate proxy_ssl_verify proxy_ssl_verify_depth`)
	forwardLocation = names(`proxy_pass`)
	// forwardInternal joins them for a location that auth_request asks.
	forwardInternal = names(`internal`)
	// A try_files of the server block serves only what no location matches.
	forwardServer = names(`listen server_name try_files http2 http2_max_concurrent_streams http2_chunk_size http2_body_preread_size http3 http3_hq http3_max_concurrent_streams quic_retry quic_gso
		ssl_certificate ssl_certificate_key ssl_protocols ssl_ciphers ssl_prefer_server_ciphers ssl_session_cache ssl_session_timeout ssl_session_tickets ssl_session_ticket_key
		ssl_dhparam ssl_ecdh_curve ssl_buffer_size ssl_early_data ssl_password_file ssl_conf_command ssl_stapling ssl_stapling_verify ssl_stapling_file ssl_stapling_responder
		ssl_trusted_certificate client_header_timeout client_header_buffer_size large_client_header_buffers connection_pool_size request_pool_size
		ignore_invalid_headers underscores_in_headers`)
	forwardHTTP = names(`server upstream map geo geoip_country geoip_city geoip_org geoip_proxy split_clients log_format limit_req_zone limit_conn_zone proxy_cache_path
		server_names_hash_bucket_size server_names_hash_max_size variables_hash_max_size variables_hash_bucket_size map_hash_max_size map_hash_bucket_size
		opentracing_load_tracer`)
)

// forwards reports a directive that leaves a proxied request alone. The
// switches that are off count too.
func forwards(d *ngDirective, block map[string]bool) bool {
	if forwardCommon[d.name] || block[d.name] || loginDirective(d) {
		return true
	}
	switch d.name {
	case "proxy_cache", "modsecurity", "ssl_verify_client", "satisfy":
		return len(d.args) == 1 && (d.args[0] == "off" || d.name == "satisfy" && d.args[0] == "all")
	}
	return false
}

// NginxCheck is a login check of a location (row NG-19): the file and line
// of its auth_basic or auth_request, and the URI auth_request asks.
type NginxCheck struct {
	Config string `json:"config"`
	URI    string `json:"uri,omitempty"`
	// ErrorPage is the file and line of an error_page for 401 or 403: nginx
	// then answers a refused request with that page.
	ErrorPage string `json:"error_page,omitempty"`
}

// loginDirective reports a login directive of the forms row NG-19 reads:
// `auth_basic` with a written realm, `auth_request` with a literal path of
// the same server, both also `off`, and the settings beside them. A
// variable auth_request_set fills may change the request only through a
// proxy_pass, rewrite or if that uses it, which are not read themselves;
// the query ($args) is the request's own and is refused here.
func loginDirective(d *ngDirective) bool {
	for _, a := range d.args {
		if strings.Contains(a, UnreadValue) {
			return false
		}
	}
	switch d.name {
	case "auth_basic":
		return len(d.args) == 1 && d.args[0] != "" && !strings.Contains(d.args[0], "$")
	case "auth_request":
		return len(d.args) == 1 && (d.args[0] == "off" || Normalised(d.args[0]) && !strings.ContainsAny(d.args[0], "${*"))
	case "auth_request_set":
		return len(d.args) == 2 && len(d.args[0]) > 1 && d.args[0][0] == '$' && d.args[0] != "$args" && d.args[0] != "$limit_rate"
	case "auth_basic_user_file", "auth_delay":
		return len(d.args) == 1
	}
	return false
}

// checks are the login checks a location runs, by nginx's inheritance: for
// each kind the innermost of levels (location, server, http) that sets it.
func (r *ngReader) checks(levels ...[]*ngDirective) []NginxCheck {
	var out []NginxCheck
	for _, name := range []string{"auth_basic", "auth_request"} {
		set := false
		for _, level := range levels {
			for _, d := range level {
				if set || d.name != name || !loginDirective(d) {
					continue
				}
				set = true
				if d.args[0] == "off" {
					continue
				}
				c := NginxCheck{Config: r.cite(d)}
				if name == "auth_request" {
					c.URI = d.args[0]
				}
				c.ErrorPage = r.errorPage(levels)
				out = append(out, c)
			}
		}
	}
	return out
}

// errorPage is the first error_page of the levels that names 401 or 403.
func (r *ngReader) errorPage(levels [][]*ngDirective) string {
	for _, level := range levels {
		for _, d := range level {
			if d.name != "error_page" {
				continue
			}
			for _, a := range d.args {
				if a == "401" || a == "403" {
					return r.cite(d)
				}
			}
		}
	}
	return ""
}

func slicesHas(ds []*ngDirective, name string) bool {
	for _, d := range ds {
		if d.name == name {
			return true
		}
	}
	return false
}

// loginHeader matches the headers that carry a login.
var loginHeader = regexp.MustCompile(`(?i)(auth|token|api[-_]?key|[-_]key$|secret|session|cookie|credential)`)

// ownLogin is a header of a login that a location gives another value than
// the request's own, or keeps back. nginx takes the proxy_set_header lines of
// the innermost level that has one.
func ownLogin(levels ...[]*ngDirective) string {
	set := false
	for _, level := range levels {
		if set {
			break
		}
		for _, d := range level {
			if d.name != "proxy_set_header" || len(d.args) != 2 {
				continue
			}
			set = true
			own := "$http_" + strings.ReplaceAll(strings.ToLower(d.args[0]), "-", "_")
			if loginHeader.MatchString(d.args[0]) && d.args[1] != own {
				return d.args[0]
			}
		}
	}
	for _, level := range levels {
		for _, d := range level {
			if d.name == "proxy_pass_request_headers" {
				if len(d.args) == 1 && d.args[0] == "off" {
					return "all headers"
				}
				return ""
			}
		}
	}
	return ""
}

// Forwarded answers where the server at i sends a request for a path, with
// the login checks of its location.
func (c *NginxConfig) Forwarded(i int, path string) (Result, []NginxCheck) {
	if i < 0 || i >= len(c.Servers) {
		return notRead("NG-17", "no server"), nil
	}
	s := c.Servers[i]
	if s.Unread != "" {
		return notRead(s.UnreadRow, s.Unread), nil
	}
	res := c.location(s, path)
	return res, res.checks
}

// Asked answers where auth_request sends its question: the address uri of
// the same server, also in a location for nginx's own requests. own is
// NginxLocation.OwnLogin.
func (c *NginxConfig) Asked(i int, uri string) (res Result, own string) {
	if i < 0 || i >= len(c.Servers) {
		return notRead("NG-17", "no server"), ""
	}
	s := c.Servers[i]
	s.Locations = append([]NginxLocation(nil), s.Locations...)
	for j := range s.Locations {
		if s.Locations[j].Internal {
			s.Locations[j].Unread, s.Locations[j].UnreadRow = "", ""
		}
	}
	res = c.location(s, uri)
	for _, l := range s.Locations {
		if l.Config == res.Config {
			own = l.OwnLogin
		}
	}
	return res, own
}

// checked is a forwarded request after its location's login checks: they
// are named, and an auth_request whose path no location of the server
// serves lets nothing through. nginx runs no check on the check's own
// request.
func (c *NginxConfig) checked(s NginxServer, res Result) Result {
	if res.Kind != Forward || len(res.checks) == 0 {
		return res
	}
	for _, k := range res.checks {
		if k.URI != "" {
			if a := c.location(s, k.URI); a.Kind == Answered && (a.Route == "" || a.Rows[0] == "NG-8") {
				return notRead("NG-19", "auth_request to "+k.URI+" at "+k.Config+": "+a.Form)
			}
		}
		res.Checks = append(res.Checks, k.Config)
	}
	res.Rows = append(res.Rows, "NG-19")
	return res
}

// stops names the first directive of a block, or of its parts lists allow,
// that may keep a proxied request from the upstream.
func (r *ngReader) stops(ds []*ngDirective, blocks ...map[string]bool) string {
	allowed := map[string]bool{}
	for _, b := range blocks {
		for n := range b {
			allowed[n] = true
		}
	}
	for _, d := range ds {
		if !forwards(d, allowed) {
			return strings.TrimSpace(d.name+" "+strings.Join(d.args, " ")) + " at " + r.cite(d)
		}
	}
	return ""
}
