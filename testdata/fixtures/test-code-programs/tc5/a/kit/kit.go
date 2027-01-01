package kit

import ("net/http"; "testing")

func Bench() { testing.Benchmark(func(b *testing.B) {}) }
func Serve() { http.HandleFunc("/kita", func(w http.ResponseWriter, r *http.Request) {}); http.ListenAndServe(":1", nil) }
