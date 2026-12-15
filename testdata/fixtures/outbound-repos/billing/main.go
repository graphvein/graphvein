// Package main is the billing service: it calls the ledger service, a
// sibling repository its own Compose file builds.
package main

import (
	"net/http"
	"os"
)

// Entries is PL-L8 across members: LEDGER_URL names the service ledger,
// built from ../ledger, the member ledger.
func Entries() (*http.Response, error) {
	return http.Get(os.Getenv("LEDGER_URL") + "/entries")
}

func main() {
	mux := http.NewServeMux()
	http.ListenAndServe(":8080", mux)
}
