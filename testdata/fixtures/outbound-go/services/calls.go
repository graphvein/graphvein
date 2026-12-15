// Package services makes the fixture's outbound calls, one per row.
package services

import (
	"bytes"
	"context"
	"fmt"
	"net/http"
	"net/url"
	"os"

	"example.com/outbound/internal/config"
	"example.com/outbound/internal/httpx"
)

const ordersPath = "/v1/orders"

const releases = config.GitHubAPI + "/repos/acme/app/releases"

// Client sends requests through a field of type *http.Client.
type Client struct {
	http     *http.Client
	doer     httpx.Doer
	settings config.Settings
}

// Releases is OB-GO1 with a module constant: SI-E1 api.github.com.
func Releases() (*http.Response, error) {
	return http.Get(releases)
}

// Orders is OB-GO1 on an environment base with the OB-E3 default flow.
func Orders(body []byte) (*http.Response, error) {
	base := os.Getenv("ORDERS_URL")
	if base == "" {
		base = "http://orders:8080"
	}
	return http.Post(base+ordersPath, "application/json", bytes.NewReader(body))
}

// Ship is OB-GO2 with fmt.Sprintf and a client from a module function.
func Ship(ctx context.Context, id int) error {
	shipping, ok := os.LookupEnv("SHIPPING_ADDR")
	if !ok {
		shipping = "http://shipping:7000"
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, fmt.Sprintf("%s/ship/%d", shipping, id), nil)
	if err != nil {
		return err
	}
	client := httpx.New()
	resp, err := client.Do(req)
	if err != nil {
		return err
	}
	return resp.Body.Close()
}

// Inventory is OB-GO2 through the receiver's field (a literal host that
// is no public host).
func (c *Client) Inventory(sku string) error {
	req, err := http.NewRequest("GET", "http://inventory:9000/stock/"+sku, nil)
	if err != nil {
		return err
	}
	resp, err := c.http.Do(req)
	if err != nil {
		return err
	}
	return resp.Body.Close()
}

// Status is OB-A7: a configuration object base.
func (c *Client) Status() (*http.Response, error) {
	return http.Get(c.settings.BaseURL + "/v1/status")
}

// Items is url.JoinPath on a literal base (OB-GO4), sent by
// http.DefaultClient.
func Items() error {
	u, err := url.JoinPath("https://api.github.com/api/", "v2", "items")
	if err != nil {
		return err
	}
	resp, err := http.DefaultClient.Get(u)
	if err != nil {
		return err
	}
	return resp.Body.Close()
}

// Health is a loopback literal (no public host).
func Health() (*http.Response, error) {
	return http.Head("http://localhost:8080/health")
}

// Withheld is a literal with credentials: the user information is
// stored as {redacted}, the host and path stay.
func Withheld() (*http.Response, error) {
	return http.Get("https://user:hunter2-planted@api.example.net/private")
}

// Webhook is a webhook URL carrying its token in the path (planted,
// synthetic): the token segment is stored as {redacted} (SEC-4 on a path
// segment), the host is an external system.
func Webhook() (*http.Response, error) {
	return http.Post("https://hooks.chat-relay.net/services/T0PLANT03/B0PLANT04/Zr4LmT2vXw9KpN3sYc7HdEq8", "application/json", nil)
}

// Payment is OB-A5: an authority composed from an environment host.
func Payment() (*http.Response, error) {
	return http.Get("http://" + os.Getenv("PAYMENT_HOST") + ":8080/pay")
}

// Fetch is OB-A6: the URL is a parameter.
func Fetch(u string) (*http.Response, error) {
	return http.Get(u)
}

// Quoted is OB-A6: %q is no verb the evaluator reads.
func Quoted(name string) (*http.Response, error) {
	return http.Get(fmt.Sprintf("https://api.github.com/users/%q", name))
}

// Build returns the request it builds: not sent here (OB-U).
func Build() (*http.Request, error) {
	return http.NewRequest(http.MethodGet, "https://api.github.com/zen", nil)
}

// ThroughDoer sends through an interface: the receiver is not proven
// (OB-U).
func (c *Client) ThroughDoer() error {
	req, err := http.NewRequest(http.MethodDelete, "https://api.github.com/x", nil)
	if err != nil {
		return err
	}
	_, err = c.doer.Do(req)
	return err
}

// Secret reads a secret-looking variable whose default is withheld.
func Secret() (*http.Response, error) {
	key := os.Getenv("SERVICE_API_KEY")
	if key == "" {
		key = "https://s3cr3t-planted.example.com"
	}
	return http.Get(key + "/v1/ping")
}

// Credentials reads a base whose default holds credentials (withheld).
func Credentials() (*http.Response, error) {
	db := os.Getenv("ADMIN_URL")
	if db == "" {
		db = "http://admin:pa55-planted@admin:9000"
	}
	return http.Get(db + "/v1/admin")
}

// Shadowed calls a local named http: not net/http.
func Shadowed(http fakeClient) {
	http.Get("https://api.github.com/shadowed")
}

type fakeClient struct{}

func (fakeClient) Get(string) {}

// Local is OB-GO3 on a local client literal; its host is a reserved
// documentation name (RFC 2606), never an external system.
func Local() error {
	c := &http.Client{}
	resp, err := c.Post("https://hooks.example.com/notify", "text/plain", nil)
	if err != nil {
		return err
	}
	return resp.Body.Close()
}

// Late sets its default after the call: the call reads no default.
func Late() (*http.Response, error) {
	base := os.Getenv("LATE_URL")
	resp, err := http.Get(base + "/v1/late")
	if base == "" {
		base = "http://late:8080"
	}
	return resp, err
}

// Mirror picks its URL in an if/else (the branch rule): one alternative
// per arm, each conditional under SI-V19.
func Mirror(fast bool) (*http.Response, error) {
	var u string
	if fast {
		u = "https://api.github.com/fast"
	} else {
		u = os.Getenv("MIRROR_URL") + "/slow"
	}
	return http.Get(u)
}

// Region builds its request in each arm of a switch over literal cases and
// sends it after the switch: one call per arm, each conditional.
func Region(r string) error {
	var req *http.Request
	var err error
	switch r {
	case "eu":
		req, err = http.NewRequest(http.MethodGet, "https://eu.api.github.com/x", nil)
	default:
		req, err = http.NewRequest(http.MethodGet, os.Getenv("REGION_URL")+"/x", nil)
	}
	if err != nil {
		return err
	}
	_, err = http.DefaultClient.Do(req)
	return err
}

// Handoff passes its request to a helper of the package: unplaced with
// reason request_passed_to_helper.
func Handoff() error {
	req, err := http.NewRequest(http.MethodPost, "https://api.github.com/handoff", nil)
	if err != nil {
		return err
	}
	return send(req)
}

func send(r *http.Request) error {
	_, err := http.DefaultClient.Do(r)
	return err
}
