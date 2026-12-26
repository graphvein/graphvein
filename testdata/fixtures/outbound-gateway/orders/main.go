// Package main is the orders service: each function calls through a
// gateway (rows SI-G1 to SI-G4 of the outbound HTTP claim contract).
package main

import (
	"net/http"
	"os"
)

// ViaNginx: SI-G1, location /api/catalog/ with a URI part.
func ViaNginx() (*http.Response, error) {
	return http.Get(os.Getenv("EDGE_URL") + "/api/catalog/items/42")
}

// NginxUpstream: SI-G1, an upstream group of one service.
func NginxUpstream() (*http.Response, error) {
	return http.Get(os.Getenv("EDGE_URL") + "/bill/invoices")
}

// NginxStatic: SI-G4, nginx serves the path itself.
func NginxStatic() (*http.Response, error) {
	return http.Get(os.Getenv("EDGE_URL") + "/index.html")
}

// NginxRewrite: SI-G4, a rewrite in the matched location.
func NginxRewrite() (*http.Response, error) {
	return http.Get(os.Getenv("EDGE_URL") + "/legacy/items/1")
}

// Chain: SI-G1 then SI-G3, nginx forwards to Envoy, which forwards to
// catalog.
func Chain() (*http.Response, error) {
	return http.Get(os.Getenv("EDGE_URL") + "/mesh/catalog/items/3")
}

// ViaTraefik: SI-G2, a PathPrefix router with a stripPrefix middleware.
func ViaTraefik() (*http.Response, error) {
	return http.Get(os.Getenv("PROXY_URL") + "/shop/items/7")
}

// TraefikRegex: SI-G4, a PathRegexp router may take the path.
func TraefikRegex() (*http.Response, error) {
	return http.Get(os.Getenv("PROXY_URL") + "/re/x")
}

// ViaEnvoy: SI-G3, prefix_rewrite and a cluster rendered from the
// template with values from .env (SI-V20).
func ViaEnvoy() (*http.Response, error) {
	return http.Get(os.Getenv("MESH_URL") + "/catalog/items/9")
}

// EnvoyRedirect: SI-G4, Envoy answers with a redirect.
func EnvoyRedirect() (*http.Response, error) {
	return http.Get(os.Getenv("MESH_URL") + "/docs")
}

// ViaCaddy: SI-G4, nginx forwards to a Caddy gateway, which no audit
// reads: the chain is not read.
func ViaCaddy() (*http.Response, error) {
	return http.Get(os.Getenv("EDGE_URL") + "/old/items/2")
}

// ViaIngress: SI-G5, the host rule of Ingress shop, a Prefix path.
func ViaIngress() (*http.Response, error) {
	return http.Get("http://shop.acme-fixture.net/api/items/4")
}

// IngressImpl: SI-G4, pathType ImplementationSpecific.
func IngressImpl() (*http.Response, error) {
	return http.Get("http://impl.acme-fixture.net/impl/x")
}

// IngressRewrite: SI-G4, a controller's rewrite annotation.
func IngressRewrite() (*http.Response, error) {
	return http.Get("http://legacy.acme-fixture.net/old/x")
}

// BehindLogin: SI-G1 with SI-V22, a location under auth_basic.
func BehindLogin() (*http.Response, error) {
	return http.Get(os.Getenv("EDGE_URL") + "/private/items/5")
}

// BehindCheck: SI-G1 with SI-V22, a location under auth_request.
func BehindCheck() (*http.Response, error) {
	return http.Get(os.Getenv("EDGE_URL") + "/checked/items/6")
}

// CheckChooses: SI-G4, the check's answer names the upstream.
func CheckChooses() (*http.Response, error) {
	return http.Get(os.Getenv("EDGE_URL") + "/moved/items/7")
}

func main() {}
