package main

import (
	"fmt"
	"net/http"
	"net/url"
	"os"
)

func concatenated() {
	http.Post(os.Getenv("BILLING_URL")+"/charge", "application/json", nil)
}

func formatted() {
	http.Post(fmt.Sprintf("%s/refund", os.Getenv("API_URL")), "application/json", nil)
}

func plain() {
	http.Post(os.Getenv("PLAIN_URL")+"/charge", "application/json", nil)
}

func joined() {
	u, _ := url.JoinPath(os.Getenv("API_URL"), "/refund")
	http.Post(u, "application/json", nil)
}

func main() {
	concatenated()
	formatted()
	plain()
	joined()
}
