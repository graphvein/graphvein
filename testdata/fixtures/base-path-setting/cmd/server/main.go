// Command server runs the shop with its pages.
package main

import (
	"net/http"

	"example.com/shop/api"
	"example.com/shop/config"
	"example.com/shop/portal"
	"example.com/shop/shop"
	"example.com/shop/web"
)

func main() {
	cfg := config.Load()
	go http.ListenAndServe(":9100", http.FileServerFS(web.Files))
	go api.Serve(cfg)
	go portal.Serve(cfg)
	shop.Serve(cfg)
}
