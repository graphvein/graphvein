// Command jobs is another server of the repository, with a setting of its own.
package main

import (
	"net/http"
	"os"
)

func h(w http.ResponseWriter, r *http.Request) {}

func main() {
	prefix := os.Getenv("JOBS_PREFIX")
	m := http.NewServeMux()
	m.HandleFunc("GET "+prefix+"/jobs/finished", h)
	http.ListenAndServe(":9400", m)
}
