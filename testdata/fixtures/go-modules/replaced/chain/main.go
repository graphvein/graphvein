package main

import . "example.test/replaced/mid"

func main() {
	Open().Load()
	Holder{}.Ping()
	h := Holder{}
	h.Store.Load()
}
