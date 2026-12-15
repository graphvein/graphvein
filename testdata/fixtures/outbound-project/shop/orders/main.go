// Package main is the orders service: one call per row the fixture
// covers (README.md).
package main

import (
	"net/http"
	"os"
)

func h(w http.ResponseWriter, r *http.Request) {}

func main() {
	mux := http.NewServeMux()
	// The caller's own /health: the call to inventory's never takes it.
	mux.HandleFunc("GET /health", h)
	http.ListenAndServe(":8081", mux)
}

// Items: SI-2, the Compose environment of the caller's service.
func Items(id string) (*http.Response, error) {
	return http.Get(os.Getenv("INVENTORY_URL") + "/items/" + id)
}

// Health: SI-1, a literal host naming a Compose service directly (no
// gateway).
func Health() (*http.Response, error) {
	return http.Get("http://inventory:8080/health")
}

// Prices: SI-3, an environment default naming a service.
func Prices() (*http.Response, error) {
	u := os.Getenv("PRICING_URL")
	if u == "" {
		u = "http://inventory:8080"
	}
	return http.Get(u + "/prices")
}

// Things: SI-2 to an endpoint with two tied routes (ambiguous inside the
// endpoint).
func Things(id string) (*http.Response, error) {
	return http.Get(os.Getenv("INVENTORY_URL") + "/things/" + id)
}

// Stock: SI-5, a Kubernetes env value naming a Service.
func Stock() (*http.Response, error) {
	return http.Get(os.Getenv("STOCK_URL") + "/items/1")
}

// StockDirect: SI-16, a literal host naming a Kubernetes Service.
func StockDirect() (*http.Response, error) {
	return http.Get("http://stock.shop.svc/items/2")
}

// Charge: SI-E2, a Compose value naming an external host.
func Charge() (*http.Response, error) {
	return http.Post(os.Getenv("PAYMENTS_URL")+"/charges", "application/json", nil)
}

// Releases: SI-E1, a literal public host.
func Releases() (*http.Response, error) {
	return http.Get("https://api.github.com/repos/acme/shop/releases")
}

// ThroughGateway: SI-G4, a base naming the nginx gateway.
func ThroughGateway() (*http.Response, error) {
	return http.Get(os.Getenv("GATEWAY_URL") + "/api/items")
}

// Invoices: SI-6 (no value anywhere); its path matches one route of the
// project (billing), the suggested target.
func Invoices() (*http.Response, error) {
	return http.Get(os.Getenv("BILLING_URL") + "/invoices")
}

// Ledger: SI-6 inside the repository; a consumes entry naming LEDGER_URL
// places it on billing in the project (SI-4).
func Ledger() (*http.Response, error) {
	return http.Get(os.Getenv("LEDGER_URL") + "/ledger")
}

// Example: a placeholder host (RFC 2606) in application code.
func Example() (*http.Response, error) {
	return http.Get("https://api.example.com/v1/items")
}

// Token: a secret-looking variable; its value never appears.
func Token() (*http.Response, error) {
	return http.Get(os.Getenv("ORDERS_API_TOKEN") + "/x")
}
