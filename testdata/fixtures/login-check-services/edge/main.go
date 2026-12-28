// Package main asks another service before it serves a route.
package main

import (
	"encoding/json"
	"net/http"
	"os"
	"time"
)

var (
	usersURL   = os.Getenv("USERS_URL")
	serviceKey = os.Getenv("SERVICE_KEY")
)

func byDefaultClient(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		req, err := http.NewRequest("GET", usersURL+"/seen/verify", nil)
		if err != nil {
			http.Error(w, "error", http.StatusInternalServerError)
			return
		}
		req.Header.Set("Authorization", r.Header.Get("Authorization"))
		resp, err := http.DefaultClient.Do(req)
		if err != nil {
			http.Error(w, "error", http.StatusBadGateway)
			return
		}
		defer resp.Body.Close()
		if resp.StatusCode != http.StatusOK {
			http.Error(w, "unauthorized", http.StatusUnauthorized)
			return
		}
		next.ServeHTTP(w, r)
	})
}

func byOwnClient(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		client := &http.Client{Timeout: 5 * time.Second}
		req, _ := http.NewRequestWithContext(r.Context(), http.MethodGet, usersURL+"/seen/verify", nil)
		req.Header.Set("Authorization", r.Header.Get("Authorization"))
		resp, err := client.Do(req)
		if err != nil || resp.StatusCode != http.StatusOK {
			http.Error(w, "unauthorized", http.StatusUnauthorized)
			return
		}
		next.ServeHTTP(w, r)
	})
}

func open(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		req, _ := http.NewRequest("GET", usersURL+"/seen/verify", nil)
		req.Header.Set("Authorization", r.Header.Get("Authorization"))
		resp, err := http.DefaultClient.Do(req)
		if err == nil && resp.StatusCode == http.StatusUnauthorized {
			http.Error(w, "unauthorized", http.StatusUnauthorized)
			return
		}
		next.ServeHTTP(w, r)
	})
}

func ownKey(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		req, _ := http.NewRequest("GET", usersURL+"/seen/verify", nil)
		req.Header.Set("Authorization", r.Header.Get("Authorization"))
		req.Header.Set("X-Service-Key", serviceKey)
		resp, err := http.DefaultClient.Do(req)
		if err != nil || resp.StatusCode != http.StatusOK {
			http.Error(w, "unauthorized", http.StatusUnauthorized)
			return
		}
		next.ServeHTTP(w, r)
	})
}

func anotherRequest(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		asked, _ := http.NewRequest("GET", usersURL+"/none/profile", nil)
		other, _ := http.NewRequest("GET", usersURL+"/seen/verify", nil)
		other.Header.Set("Authorization", r.Header.Get("Authorization"))
		resp, err := http.DefaultClient.Do(asked)
		if err != nil || resp.StatusCode != http.StatusOK {
			http.Error(w, "unauthorized", http.StatusUnauthorized)
			return
		}
		next.ServeHTTP(w, r)
	})
}

type gate struct{ client *http.Client }

func (g gate) unreadClient(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		req, _ := http.NewRequest("GET", usersURL+"/seen/verify", nil)
		req.Header.Set("Authorization", r.Header.Get("Authorization"))
		resp, err := g.client.Do(req)
		if err != nil || resp.StatusCode != http.StatusOK {
			http.Error(w, "unauthorized", http.StatusUnauthorized)
			return
		}
		next.ServeHTTP(w, r)
	})
}

func body(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		req, _ := http.NewRequest("GET", usersURL+"/seen/verify", nil)
		req.Header.Set("Authorization", r.Header.Get("Authorization"))
		resp, err := http.DefaultClient.Do(req)
		if err != nil {
			http.Error(w, "error", http.StatusBadGateway)
			return
		}
		var answer struct{ User string }
		_ = json.NewDecoder(resp.Body).Decode(&answer)
		if answer.User == "" {
			http.Error(w, "unauthorized", http.StatusUnauthorized)
			return
		}
		next.ServeHTTP(w, r)
	})
}

func hello(w http.ResponseWriter, _ *http.Request) { w.WriteHeader(http.StatusNoContent) }

func main() {
	g := gate{client: newClient()}
	mux := http.NewServeMux()
	mux.Handle("GET /seen/default-client", byDefaultClient(http.HandlerFunc(hello)))
	mux.Handle("GET /seen/own-client", byOwnClient(http.HandlerFunc(hello)))
	mux.Handle("GET /unknown/open", open(http.HandlerFunc(hello)))
	mux.Handle("GET /unknown/own-key", ownKey(http.HandlerFunc(hello)))
	mux.Handle("GET /unknown/another-request", anotherRequest(http.HandlerFunc(hello)))
	mux.Handle("GET /unknown/unread-client", g.unreadClient(http.HandlerFunc(hello)))
	mux.Handle("GET /unknown/body", body(http.HandlerFunc(hello)))
	_ = http.ListenAndServe(":8080", mux)
}
