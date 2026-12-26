package main

import "example.test/inner/app/part"

type server struct{ store *part.Store }

func main() {
	s := server{store: part.New()}
	s.store.Load()
	s.store.Ping()
	part.Default.Load()
	func() { part.New() }()
}
