package main

import "example.test/longer/lib/sub"

type server struct{ store *sub.Store }

func main() {
	s := server{store: sub.New()}
	s.store.Load()
	s.store.Ping()
	sub.Default.Load()
	func() { sub.New() }()
}
