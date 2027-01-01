package main

import (
	"net/http"

	"example.com/t212/user/api"
)

func main() {
	http.ListenAndServe(":8084", api.Handler())
}
