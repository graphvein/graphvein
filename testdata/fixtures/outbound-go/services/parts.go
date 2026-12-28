package services

import (
	"fmt"
	"net/http"
	"net/url"
)

// Lookup is OB-GO4 `+=`: the host is written before anything is added, and
// what is added is not read.
func Lookup(ip string) (*http.Response, error) {
	u := "https://ip.planted-lookup.com/"
	if ip != "" {
		u += ip
	}
	return http.Get(u)
}

// Search adds to the query only: the path is read in full, on any host.
func Search(term string) (*http.Response, error) {
	u := "http://inventory:9000/search?term="
	u = u + url.QueryEscape(term)
	return http.Get(u)
}

// Update is OB-GO4 with a url.URL literal whose query is stored later.
func Update(token string) error {
	u := url.URL{Scheme: "https", Host: "www.planted-dns.org", Path: "/update"}
	values := url.Values{}
	values.Set("token", token)
	u.RawQuery = values.Encode()
	req, err := http.NewRequest(http.MethodGet, u.String(), nil)
	if err != nil {
		return err
	}
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		return err
	}
	return resp.Body.Close()
}

// Zone builds the literal in place, its path from a parameter.
func Zone(name string) (*http.Response, error) {
	return http.Get((&url.URL{Scheme: "https", Host: "www.planted-dns.org", Path: "/zones/" + name}).String())
}

// Rerouted stores the path again: only the host stays read.
func Rerouted(name string) (*http.Response, error) {
	u := &url.URL{Scheme: "https", Host: "www.planted-dns.org", Path: "/a"}
	u.Path = name
	return http.Get(u.String())
}

// OpenHost adds behind a text that does not end the host: not read.
func OpenHost(domain string) (*http.Response, error) {
	u := "https://api"
	u += domain
	return http.Get(u)
}

// Replaced stores another address after the first one: not read.
func Replaced(other string) (*http.Response, error) {
	u := "https://ip.planted-lookup.com/"
	u += "a"
	if other != "" {
		u = other
	}
	return http.Get(u)
}

// OwnService adds a path to a host that is not public: not read, because the path
// decides which route of that service is called.
func OwnService(name string) (*http.Response, error) {
	u := "http://inventory:9000/"
	u += name
	return http.Get(u)
}

// Moved stores the host again: not read.
func Moved(host string) (*http.Response, error) {
	u := url.URL{Scheme: "https", Host: "www.planted-dns.org"}
	u.Host = host
	return http.Get(u.String())
}

// Shared hands the address to a function that may change it: not read.
func Shared() (*http.Response, error) {
	u := &url.URL{Scheme: "https", Host: "www.planted-dns.org"}
	reroute(u)
	return http.Get(u.String())
}

func reroute(u *url.URL) { u.Host = "127.0.0.1" }

// Unwritten takes the host from a parameter: not read.
func Unwritten(host string) (*http.Response, error) {
	u := url.URL{Scheme: "https", Host: host, Path: "/update"}
	return http.Get(u.String())
}

// Notify is OB-GO4 with a written text before a value inside one part of the
// path.
func Notify(token string) (*http.Response, error) {
	return http.Post(fmt.Sprintf("https://chat.planted-relay.com/bot%s/sendMessage", token), "application/json", nil)
}

// Worker asks this machine on a port that is not read. Named goes on behind the
// name without a colon, so its host is not known.
func Worker(port int) (*http.Response, error) {
	return http.Get(fmt.Sprintf("http://localhost:%d/jobs", port))
}

func Named(rest string) (*http.Response, error) {
	return http.Get("http://localhost" + rest)
}
