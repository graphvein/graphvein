package kit

import (
	"net/http"
	"testing"
)

func Serve(t *testing.T) { http.HandleFunc("/a", func(w http.ResponseWriter, r *http.Request) {}); http.ListenAndServe(":1", nil) }
