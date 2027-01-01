package kit

import ("net/http"; "testing")

func Bench() { testing.Benchmark(func(b *testing.B) {}) }
func Serve() { http.HandleFunc("/kitb", func(w http.ResponseWriter, r *http.Request) {}); http.ListenAndServe(":1", nil) }
