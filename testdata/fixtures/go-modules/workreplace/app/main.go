package main

import "example.test/workreplace/lib"

type server struct{ store *lib.Store }

func main() {
	s := server{store: lib.New()}
	s.store.Load()
	s.store.Ping()
	lib.Default.Load()
	func() { lib.New() }()
}
