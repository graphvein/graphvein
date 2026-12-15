package gateway

import "testing"

// TestIngressExamples checks the matcher against the examples table of
// the Kubernetes Ingress page (kubernetes.io/docs/concepts/services-
// networking/ingress, "Examples"). No outside run exists for Ingress (the
// controller image could not be pulled), so these documented cases are
// the fixture.
func TestIngressExamples(t *testing.T) {
	px := func(ps ...string) []IngressPath {
		var out []IngressPath
		for _, p := range ps {
			out = append(out, IngressPath{Path: p, Type: "Prefix", Service: p})
		}
		return out
	}
	ex := func(p string) []IngressPath { return []IngressPath{{Path: p, Type: "Exact", Service: p}} }
	cases := []struct {
		paths []IngressPath
		req   string
		want  string // the matched path's service, "" for no match
	}{
		{px("/"), "/anything/here", "/"},
		{ex("/foo"), "/foo", "/foo"},
		{ex("/foo"), "/bar", ""},
		{ex("/foo"), "/foo/", ""},
		{ex("/foo/"), "/foo", ""},
		{px("/foo"), "/foo", "/foo"},
		{px("/foo"), "/foo/", "/foo"},
		{px("/foo/"), "/foo", "/foo/"},
		{px("/foo/"), "/foo/", "/foo/"},
		{px("/aaa/bb"), "/aaa/bbb", ""},
		{px("/aaa/bbb"), "/aaa/bbb", "/aaa/bbb"},
		{px("/aaa/bbb/"), "/aaa/bbb", "/aaa/bbb/"},
		{px("/aaa/bbb"), "/aaa/bbb/", "/aaa/bbb"},
		{px("/aaa/bbb"), "/aaa/bbb/ccc", "/aaa/bbb"},
		{px("/aaa/bbb"), "/aaa/bbbxyz", ""},
		{px("/", "/aaa"), "/aaa/ccc", "/aaa"},
		{px("/", "/aaa", "/aaa/bbb"), "/aaa/bbb", "/aaa/bbb"},
		{px("/", "/aaa", "/aaa/bbb"), "/ccc", "/"},
		{px("/aaa"), "/ccc", ""},
		{[]IngressPath{{Path: "/foo", Type: "Prefix", Service: "prefix"}, {Path: "/foo", Type: "Exact", Service: "exact"}}, "/foo", "exact"},
	}
	for _, c := range cases {
		_, r := IngressRoute(c.paths, c.req)
		got := ""
		if r.Kind == Forward {
			got = r.Upstream.Service
		}
		if r.Kind == NotRead || got != c.want {
			t.Errorf("%v %s: got %q (%s %s), want %q", c.paths, c.req, got, r.Kind, r.Form, c.want)
		}
	}
	if _, r := IngressRoute([]IngressPath{{Path: "/x", Type: "ImplementationSpecific"}}, "/x"); r.Kind != NotRead {
		t.Errorf("ImplementationSpecific is read: %+v", r)
	}
	if !IngressHostMatch("*.foo.com", "bar.foo.com") || IngressHostMatch("*.foo.com", "baz.bar.foo.com") || IngressHostMatch("*.foo.com", "foo.com") {
		t.Error("wildcard host rule")
	}
}
