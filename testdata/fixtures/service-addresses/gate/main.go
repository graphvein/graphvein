package main

import "net/http"

func main() {
	http.Get("http://billing:8080/invoices/7")
	http.Get("http://web/billing/invoices/8")
	http.Get("http://ledger:7000/entries/9")
}
