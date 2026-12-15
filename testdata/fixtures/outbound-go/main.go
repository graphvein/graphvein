package main

import (
	"log"
	"net/http"

	"example.com/outbound/proxy"
)

func main() {
	log.Fatal(http.ListenAndServe(":8080", proxy.Routes()))
}
