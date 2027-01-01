package main

import "net/http"

var billing = "http://billing:8080"

func main() {
	http.Get(billing + "/invoices")
}
