package main

import (
	"log"
	"net/http"
)

func main() {
	http.HandleFunc("GET /payments", payments)
	log.Fatal(http.ListenAndServeTLS(
		":8443", "cert.pem", "key.pem", nil))
}

func payments(w http.ResponseWriter, r *http.Request) {}
