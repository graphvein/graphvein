// Package client has methods with the same names that register nothing.
package client

import "net/http"

// Client sends requests.
type Client struct {
	http *http.Client
	base string
	on   map[string]func(string)
}

// New makes a client.
func New(base string) *Client { return &Client{http: &http.Client{}, base: base} }

// Get sends a request; out is no handler.
func (c *Client) Get(path string, out any) error {
	_, err := c.http.Get(c.base + path)
	return err
}

// On keeps a callback under a name.
func (c *Client) On(name string, f func(string)) { c.on[name] = f }
