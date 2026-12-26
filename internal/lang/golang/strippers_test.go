package golang

import (
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"slices"
	"strings"
	"testing"
)

// The functions below are the cases of TestGoStrippers, which parses this
// file and also runs them: what row RW-strip accepts must hand a request for
// prefix + path to the handler as path.

func stripDirect(prefix string, h http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		r.URL.Path = strings.TrimPrefix(r.URL.Path, prefix)
		h.ServeHTTP(w, r)
	})
}

func stripClone(next http.Handler, base string) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if base == "" {
			next.ServeHTTP(w, r)
			return
		}
		if r.URL.Path == base {
			http.Redirect(w, r, base+"/", http.StatusFound)
			return
		}
		if !strings.HasPrefix(r.URL.Path, base) {
			w.WriteHeader(http.StatusNotFound)
			return
		}
		r2 := r.Clone(r.Context())
		r2.URL.Path = strings.TrimPrefix(r.URL.Path, base)
		next.ServeHTTP(w, r2)
	})
}

func stripRedirect(prefix string, h http.Handler) http.Handler {
	if prefix == "" || prefix == "/" {
		return h
	}

	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		p := strings.TrimPrefix(r.URL.Path, prefix)
		rp := strings.TrimPrefix(r.URL.RawPath, prefix)
		if p == "" {
			http.Redirect(w, r, prefix+"/", http.StatusMovedPermanently)
			return
		}
		r2 := new(http.Request)
		*r2 = *r
		r2.URL = new(url.URL)
		*r2.URL = *r.URL
		r2.URL.Path = p
		r2.URL.RawPath = rp
		h.ServeHTTP(w, r2)
	})
}

func stripKeepSlash(prefix string, h http.Handler) http.Handler {
	if prefix == "" {
		return h
	}
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		p := strings.TrimPrefix(r.URL.Path, prefix)
		if p == "" {
			p = "/"
		}
		rp := strings.TrimPrefix(r.URL.RawPath, prefix)
		if len(p) < len(r.URL.Path) && (r.URL.RawPath == "" || len(rp) < len(r.URL.RawPath)) {
			r2 := new(http.Request)
			*r2 = *r
			r2.URL = new(url.URL)
			*r2.URL = *r.URL
			r2.URL.Path = p
			r2.URL.RawPath = rp
			h.ServeHTTP(w, r2)
		} else {
			http.NotFound(w, r)
		}
	})
}

// The next ones do something else as well, or not only that.

func otherAdds(prefix string, h http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		r.URL.Path = prefix + r.URL.Path
		h.ServeHTTP(w, r)
	})
}

func otherAnswers(prefix string, h http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/health" {
			return
		}
		r.URL.Path = strings.TrimPrefix(r.URL.Path, prefix)
		h.ServeHTTP(w, r)
	})
}

func otherMethod(prefix string, h http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		r.Method = "GET"
		r.URL.Path = strings.TrimPrefix(r.URL.Path, prefix)
		h.ServeHTTP(w, r)
	})
}

func otherTwice(prefix string, h http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		r.URL.Path = strings.TrimPrefix(r.URL.Path, prefix)
		r.URL.Path = strings.TrimPrefix(r.URL.Path, prefix)
		h.ServeHTTP(w, r)
	})
}

func otherUnstripped(prefix string, h http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		r2 := r.Clone(r.Context())
		r2.URL.Path = strings.TrimPrefix(r.URL.Path, prefix)
		h.ServeHTTP(w, r)
	})
}

func otherShared(prefix string, h http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		r2 := new(http.Request)
		*r2 = *r
		r2.URL.Path = strings.TrimPrefix(r.URL.Path, prefix)
		h.ServeHTTP(w, r2)
	})
}

func otherSuffix(suffix string, h http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		r.URL.Path = strings.TrimSuffix(r.URL.Path, suffix)
		h.ServeHTTP(w, r)
	})
}

func otherParameter(prefix string, h http.Handler, on bool) http.Handler {
	if !on {
		return h
	}
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		r.URL.Path = strings.TrimPrefix(r.URL.Path, prefix)
		h.ServeHTTP(w, r)
	})
}

// TestGoStrippers reads this file (row RW-strip) and sends requests through
// every function it accepts and through net/http's own StripPrefix.
func TestGoStrippers(t *testing.T) {
	source, err := os.ReadFile("strippers_test.go")
	if err != nil {
		t.Fatal(err)
	}
	accepted := map[string]func(string, http.Handler) http.Handler{
		"stripDirect":    stripDirect,
		"stripClone":     func(p string, h http.Handler) http.Handler { return stripClone(h, p) },
		"stripRedirect":  stripRedirect,
		"stripKeepSlash": stripKeepSlash,
	}
	_ = []any{otherAdds, otherAnswers, otherMethod, otherTwice, otherUnstripped, otherShared, otherSuffix, otherParameter}
	var got []string
	for _, s := range parseGo(t, "strip.go", string(source)).Go.Strippers {
		got = append(got, s.Name)
		if accepted[s.Name] == nil {
			t.Errorf("%s is read as a function that only strips a prefix", s.Name)
		}
		if first := s.Name == "stripClone"; first != (s.Param == 0) {
			t.Errorf("%s: handler parameter %d", s.Name, s.Param)
		}
	}
	for name := range accepted {
		if !slices.Contains(got, name) {
			t.Errorf("%s is not read", name)
		}
	}
	for name, strip := range accepted {
		for _, prefix := range []string{"/app", "/a/b"} {
			for _, path := range []string{"/", "/api/items", "/api/items/", "/a%2Fb/x"} {
				for _, method := range []string{"GET", "POST"} {
					seen := ""
					inner := http.HandlerFunc(func(_ http.ResponseWriter, r *http.Request) { seen += r.Method + " " + r.URL.Path + ";" })
					request := func() *http.Request { return httptest.NewRequest(method, prefix+path+"?q=1", nil) }
					http.StripPrefix(prefix, inner).ServeHTTP(httptest.NewRecorder(), request())
					want := seen
					seen = ""
					strip(prefix, inner).ServeHTTP(httptest.NewRecorder(), request())
					if seen != want || seen == "" {
						t.Errorf("%s(%q): %s %s%s reaches the handler as %q, StripPrefix %q", name, prefix, method, prefix, path, seen, want)
					}
				}
			}
		}
	}
}
