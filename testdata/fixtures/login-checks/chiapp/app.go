// Package chiapp holds the chi routes of the fixture.
package chiapp

import (
	"context"
	"encoding/json"
	"log"
	"net/http"
	"strings"

	"acme/auth"
	"example.com/logins/chiapp/conf"
	"github.com/go-chi/chi/v5"
	"github.com/go-chi/chi/v5/middleware"
)

type contextKey string

const userKey contextKey = "user"

type user struct{ Admin bool }

func userFrom(ctx context.Context) *user {
	u, ok := ctx.Value(userKey).(*user)
	if !ok {
		return nil
	}
	return u
}

// readUser stores the user of the session cookie and refuses nobody.
func readUser(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		cookie, err := r.Cookie("session")
		if err != nil {
			next.ServeHTTP(w, r)
			return
		}
		ctx := context.WithValue(r.Context(), userKey, find(cookie.Value))
		next.ServeHTTP(w, r.WithContext(ctx))
	})
}

func find(session string) *user { return &user{Admin: session == "admin"} }

func requireUser(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if userFrom(r.Context()) == nil {
			http.Error(w, "login", http.StatusUnauthorized)
			return
		}
		next.ServeHTTP(w, r)
	})
}

// toLogin sends a visitor to the login page.
func toLogin(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if userFrom(r.Context()) == nil {
			http.Redirect(w, r, "/login", http.StatusFound)
			return
		}
		next.ServeHTTP(w, r)
	})
}

// gate keeps the next handler in a field.
type gate struct{ next http.Handler }

func (g *gate) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	cookie, err := r.Cookie("session")
	if err != nil {
		g.next.ServeHTTP(w, r)
		return
	}
	if find(cookie.Value) == nil {
		http.Error(w, "login", http.StatusUnauthorized)
		return
	}
	g.next.ServeHTTP(w, r)
}

func gated(next http.Handler) http.Handler { return &gate{next: next} }

// recovered answers in the function that takes the panic.
func recovered(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		defer log.Println("done")
		defer func() {
			if err := recover(); err != nil {
				http.Error(w, "login", http.StatusUnauthorized)
			}
		}()
		if _, err := r.Cookie("session"); err != nil {
			panic("login")
		}
		next.ServeHTTP(w, r)
	})
}

// swallowed takes the panic and answers nothing.
func swallowed(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		defer func() { recover() }()
		if _, err := r.Cookie("session"); err != nil {
			panic("login")
		}
		next.ServeHTTP(w, r)
	})
}

// remote asks another service whether the login is valid.
func remote(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		ask, err := http.NewRequest(http.MethodGet, "http://users:8000/verify", nil)
		if err != nil {
			http.Error(w, "ask", http.StatusInternalServerError)
			return
		}
		ask.Header.Set("Authorization", r.Header.Get("Authorization"))
		answer, err := http.DefaultClient.Do(ask)
		if err != nil {
			http.Error(w, "ask", http.StatusBadGateway)
			return
		}
		defer answer.Body.Close()
		if answer.StatusCode != http.StatusOK {
			http.Error(w, "login", http.StatusUnauthorized)
			return
		}
		next.ServeHTTP(w, r)
	})
}

// sent is what a request says of its login.
type sent struct {
	Client, Token string
	Left          left
}

type left struct{ Token string }

func parseAuth(header string) (sent, bool) {
	var s sent
	scheme, rest, found := strings.Cut(header, " ")
	if !found || scheme != "Company" {
		return s, false
	}
	for _, part := range strings.Split(rest, ",") {
		s.Token = part
	}
	return s, true
}

func tokenOf(r *http.Request) string {
	s, _ := parseAuth(r.Header.Get("Authorization"))
	if s.Token != "" {
		return s.Token
	}
	if s.Left.Token != "" {
		return s.Left.Token
	}
	return r.URL.Query().Get("api_key")
}

// withToken refuses every request without a token: an empty struct holds none.
func withToken(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if tokenOf(r) == "" {
			http.Error(w, "login", http.StatusUnauthorized)
			return
		}
		next.ServeHTTP(w, r)
	})
}

// level is no struct: its zero value has no fields.
type level string

// filled gives the struct a value that is not read.
func filled(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var s sent
		var l level
		_ = json.NewDecoder(r.Body).Decode(&s)
		if s.Token == "" && l == level(r.Header.Get("Authorization")) {
			http.Error(w, "login", http.StatusUnauthorized)
			return
		}
		next.ServeHTTP(w, r)
	})
}

// mode is what the program reads from its settings.
type mode struct{ Open bool }

func (m *mode) load() { m.Open = conf.Server().AutoLoginUser != "x" }

// loaded asks the struct after a method has set it.
func loaded(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var m mode
		m.load()
		if !m.Open && r.Header.Get("Authorization") == "" {
			http.Error(w, "login", http.StatusUnauthorized)
			return
		}
		next.ServeHTTP(w, r)
	})
}

// pointed sets the struct through its address.
func pointed(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var m mode
		p := &m
		p.Open = r.Header.Get("X-Open") != ""
		if !m.Open && r.Header.Get("Authorization") == "" {
			http.Error(w, "login", http.StatusUnauthorized)
			return
		}
		next.ServeHTTP(w, r)
	})
}

// autoLogin signs in the user of a setting that is empty by default.
func autoLogin(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if conf.Server().AutoLoginUser == "" && r.Header.Get("Authorization") == "" {
			http.Error(w, "login", http.StatusUnauthorized)
			return
		}
		next.ServeHTTP(w, r)
	})
}

// guestLogin does so with a setting that has no default.
func guestLogin(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if conf.Server().GuestUser == "" && r.Header.Get("Authorization") == "" {
			http.Error(w, "login", http.StatusUnauthorized)
			return
		}
		next.ServeHTTP(w, r)
	})
}

// private asks a module whose path has no dot.
func private(w http.ResponseWriter, r *http.Request) {
	auth.Require(w, r)
	w.WriteHeader(http.StatusOK)
}

// loose passes the request on in a function of its own.
func loose(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("Authorization") == "" {
			passOn[0](next, w, r)
			return
		}
		http.Error(w, "login", http.StatusUnauthorized)
	})
}

var passOn = []func(http.Handler, http.ResponseWriter, *http.Request){
	func(next http.Handler, w http.ResponseWriter, r *http.Request) { next.ServeHTTP(w, r) },
}

// Routes registers everything; login says whether a login is configured.
func Routes(base string, login bool) http.Handler {
	r := chi.NewRouter()
	r.Use(middleware.RequestID, readUser)
	r.Get("/none/open", list)
	r.With(requireUser).Get("/seen/with", list)
	r.With(gated).Get("/unknown/gate", list)
	r.With(remote).Get("/unknown/remote", list)
	r.With(autoLogin).Get("/seen/auto-login", list)
	r.With(guestLogin).Get("/unknown/guest-login", list)
	r.With(recovered).Get("/seen/recovered", list)
	r.With(swallowed).Get("/unknown/swallowed", list)
	r.Get("/unknown/private", private)
	r.With(loose).Get("/unknown/passed", list)
	r.With(toLogin).Get("/seen/page", list)
	r.Group(func(r chi.Router) {
		r.Use(requireUser)
		r.Get("/seen/group", list)
	})
	r.Route(base, func(r chi.Router) {
		r.Group(func(r chi.Router) {
			r.Use(requireUser)
			r.Get("/seen/below", list)
		})
		r.Group(func(r chi.Router) {
			if login {
				r.Use(requireUser)
			}
			r.Get("/unknown/condition", list)
			r.With(withToken).Get("/seen/zero", list)
			r.With(loaded).Get("/unknown/method", list)
			r.With(pointed).Get("/unknown/pointer", list)
			r.With(filled).Get("/unknown/filled", list)
		})
	})
	return r
}

// Mounted is served below a router with a check of its own.
func Mounted() http.Handler {
	inner := chi.NewRouter()
	inner.Get("/inner", list)
	outer := chi.NewRouter()
	outer.Use(requireUser)
	outer.Mount("/seen/mounted", inner)
	return outer
}

func list(w http.ResponseWriter, r *http.Request) {
	found := false
	each(func() { found = true })
	if !found {
		http.Error(w, "nothing", http.StatusNotFound)
		return
	}
	w.WriteHeader(http.StatusOK)
}

func each(f func()) { f() }

// Run serves the routes.
func Run() error {
	go func() { _ = http.ListenAndServe(":8082", Mounted()) }()
	return http.ListenAndServe(":8081", Routes("/base", true))
}
