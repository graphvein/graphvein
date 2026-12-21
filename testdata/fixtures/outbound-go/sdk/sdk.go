// Package sdk is a service's own client (row OB-GO5, T126 class 4): its
// methods do and stream send to c.base.JoinPath(path), its exported
// methods pass literal paths, and generate forwards its path to stream.
package sdk

import (
	"bytes"
	"context"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
)

// Client is the service's client.
type Client struct {
	base *url.URL
	http *http.Client
}

// FromEnvironment reads the base from SVC_HOST.
func FromEnvironment() (*Client, error) {
	u, err := url.Parse(os.Getenv("SVC_HOST"))
	if err != nil {
		return nil, err
	}
	return &Client{base: u, http: http.DefaultClient}, nil
}

func (c *Client) do(ctx context.Context, method, path string, body io.Reader) error {
	requestURL := c.base.JoinPath(path)
	if c.base.Hostname() == "local" {
		q := requestURL.Query()
		q.Set("ts", "1")
		requestURL.RawQuery = q.Encode()
	}
	request, err := http.NewRequestWithContext(ctx, method, requestURL.String(), body)
	if err != nil {
		return err
	}
	resp, err := c.http.Do(request)
	if err != nil {
		return err
	}
	return resp.Body.Close()
}

func (c *Client) stream(ctx context.Context, path string) error {
	request, err := http.NewRequestWithContext(ctx, http.MethodPost, c.base.JoinPath(path).String(), nil)
	if err != nil {
		return err
	}
	resp, err := c.http.Do(request)
	if err != nil {
		return err
	}
	return resp.Body.Close()
}

func (c *Client) generate(ctx context.Context, path string) error {
	return c.stream(ctx, path)
}

// List reads the list.
func (c *Client) List(ctx context.Context) error {
	return c.do(ctx, http.MethodGet, "/api/tags", nil)
}

// Delete deletes a blob.
func (c *Client) Delete(ctx context.Context, digest string) error {
	return c.do(ctx, http.MethodDelete, fmt.Sprintf("/api/blobs/%s", digest), nil)
}

// Pull streams a pull.
func (c *Client) Pull(ctx context.Context) error {
	return c.stream(ctx, "/api/pull")
}

// Chat streams a chat through generate.
func (c *Client) Chat(ctx context.Context) error {
	return c.generate(ctx, "/api/chat")
}

// Climb passes a path with a dot segment: below an unread base it is not
// joined (OB-A6).
func (c *Client) Climb(ctx context.Context) error {
	return c.do(ctx, http.MethodGet, "../admin", nil)
}

// Rewrite writes its path parameter before sending: no wrapper.
func (c *Client) rewrite(ctx context.Context, path string) error {
	path = "/v2" + path
	request, err := http.NewRequestWithContext(ctx, http.MethodGet, c.base.JoinPath(path).String(), nil)
	if err != nil {
		return err
	}
	resp, err := c.http.Do(request)
	if err != nil {
		return err
	}
	return resp.Body.Close()
}

// Version reads the version through rewrite (no wrapper: one dynamic call
// inside rewrite).
func (c *Client) Version(ctx context.Context) error {
	return c.rewrite(ctx, "/version")
}

func encode(s string) []byte { return []byte(s) }

// Upload builds its body with a call of a package function: the request
// is still the one stored to request (an argument's call comes after the
// request's own site).
func (c *Client) Upload(ctx context.Context, body string) error {
	request, err := http.NewRequestWithContext(ctx, http.MethodPut, "https://uploads.internal.test/v1/blob", bytes.NewReader(encode(body)))
	if err != nil {
		return err
	}
	resp, err := c.http.Do(request)
	if err != nil {
		return err
	}
	return resp.Body.Close()
}

// replaced stores a whole url.URL through its local's pointer (T126
// review 2, V5): net/url then sends /star, so it is no wrapper and Star's
// call states no path below the base.
func (c *Client) replaced(ctx context.Context, path string) error {
	u := c.base.JoinPath(path)
	*u = url.URL{Scheme: c.base.Scheme, Host: c.base.Host, Path: "/star"}
	request, err := http.NewRequestWithContext(ctx, http.MethodGet, u.String(), nil)
	if err != nil {
		return err
	}
	resp, err := c.http.Do(request)
	if err != nil {
		return err
	}
	return resp.Body.Close()
}

// Star calls replaced.
func (c *Client) Star(ctx context.Context) error { return c.replaced(ctx, "/s") }

// pointed writes the path through a field's address (V5): no wrapper.
func (c *Client) pointed(ctx context.Context, path string) error {
	u := c.base.JoinPath(path)
	p := &u.Path
	*p = "/ptr"
	request, err := http.NewRequestWithContext(ctx, http.MethodGet, u.String(), nil)
	if err != nil {
		return err
	}
	resp, err := c.http.Do(request)
	if err != nil {
		return err
	}
	return resp.Body.Close()
}

// Pointer calls pointed.
func (c *Client) Pointer(ctx context.Context) error { return c.pointed(ctx, "/p") }
