package main

import (
	"net/http"
	"os"
	"strings"
)

func publish() error {
	resp, err := http.Post(os.Getenv("EVENTS_API")+"/events", "application/json", strings.NewReader("{}"))
	if err != nil {
		return err
	}
	return resp.Body.Close()
}

func main() {
	http.HandleFunc("POST /notify", func(w http.ResponseWriter, r *http.Request) { _ = publish() })
	_ = http.ListenAndServe(":4007", nil)
}
