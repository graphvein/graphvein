module example.com/tagsapp

go 1.24

require (
	github.com/gorilla/mux v1.8.1
	example.com/tagsshared v0.1.0
)

replace example.com/tagsshared => ../shared
