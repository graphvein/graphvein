package main

import "net/http"

func main() {
	http.HandleFunc("/docs/search", handleSearch)
	_ = http.ListenAndServe("127.0.0.1:8080", nil)
}

// handleSearch is the HTTP route's handler.
func handleSearch(w http.ResponseWriter, r *http.Request) {
	_, _ = w.Write([]byte(search(r.URL.Query().Get("q"))))
}

// runSearch handles the command "docs search" (synthetic record).
func runSearch() {
	println(search("cli"))
}

// toolSearch handles the MCP tool "search_docs" (synthetic record).
func toolSearch() string {
	return search("tool")
}

// runFind handles the inferred command "docs find" (synthetic record).
func runFind() {
	println(search("find"))
}

// search is the service function every entry point shares.
func search(q string) string {
	return load(q)
}

func load(q string) string {
	return q
}
