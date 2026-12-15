package gateway

import "strings"

// IngressPath is one path of a Kubernetes Ingress rule (networking.k8s.io/v1).
type IngressPath struct {
	Path    string `json:"path"`
	Type    string `json:"type"`
	Service string `json:"service,omitempty"`
	Port    string `json:"port,omitempty"`
	// Unread names a backend form not read (a named port, a resource).
	Unread string `json:"unread,omitempty"`
	Config string `json:"config"`
}

// ingressSegments splits a path into its elements, ignoring a trailing
// slash (the API's Prefix rule).
func ingressSegments(p string) []string {
	var out []string
	for _, s := range strings.Split(p, "/") {
		if s != "" {
			out = append(out, s)
		}
	}
	return out
}

func paramSegment(s string) bool { return strings.ContainsAny(s, "{*") }

// ingressMatch answers whether path template p matches one Ingress path
// by its type: Exact (case-sensitive, the whole path) or Prefix (element
// by element, a trailing slash ignored). ImplementationSpecific is up to
// the controller: maybe.
func ingressMatch(ip IngressPath, p string) tri {
	switch ip.Type {
	case "Exact":
		return equals(p, ip.Path, false)
	case "Prefix":
		want, got := ingressSegments(ip.Path), ingressSegments(p)
		if len(want) > len(got) {
			for _, g := range got {
				if paramSegment(g) {
					return maybe
				}
			}
			return no
		}
		for i, w := range want {
			if paramSegment(got[i]) {
				return maybe
			}
			if got[i] != w {
				return no
			}
		}
		return yes
	}
	return maybe
}

// IngressRoute is the path of paths that takes p (the Ingress API's
// precedence: the longest matching path, Exact before Prefix for the same
// path); NotRead when a path's answer depends on the controller
// (ImplementationSpecific) or on a parameter, Answered when none matches.
func IngressRoute(paths []IngressPath, p string) (int, Result) {
	best := -1
	for i, ip := range paths {
		switch ingressMatch(ip, p) {
		case maybe:
			if ip.Type != "Exact" && ip.Type != "Prefix" {
				return -1, notRead("KS-18", "pathType "+ip.Type+" (matching is up to the IngressClass) at "+ip.Config)
			}
			return -1, notRead("KS-18", "path "+ip.Path+" depends on a path parameter")
		case yes:
			if best < 0 {
				best = i
				continue
			}
			b := paths[best]
			lb, li := len(ingressSegments(b.Path)), len(ingressSegments(ip.Path))
			if li > lb || li == lb && ip.Type == "Exact" && b.Type != "Exact" {
				best = i
			} else if li == lb && ip.Type == b.Type {
				return -1, notRead("KS-18", "two paths "+ip.Path+" of the same type")
			}
		}
	}
	if best < 0 {
		return -1, answered([]string{"KS-18"}, "no Ingress path matches", "", "")
	}
	ip := paths[best]
	if ip.Unread != "" {
		return -1, notRead("KS-18", ip.Unread+" at "+ip.Config)
	}
	return best, Result{Kind: Forward, Rows: []string{"KS-18"}, Path: p, Route: "Ingress path " + ip.Path + " (" + ip.Type + ")", Config: ip.Config,
		Upstream: Upstream{Service: ip.Service, Port: ip.Port, Scheme: "http"}}
}

// IngressHostMatch is the API's host rule: an exact name, or `*.d`
// matching exactly one more label.
func IngressHostMatch(rule, host string) bool {
	rule, host = strings.ToLower(rule), strings.ToLower(host)
	if strings.HasPrefix(rule, "*.") {
		d := rule[1:]
		return strings.HasSuffix(host, d) && len(host) > len(d) && !strings.Contains(host[:len(host)-len(d)], ".")
	}
	return rule == host
}
