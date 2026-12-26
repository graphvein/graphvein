module example.com/liblib

go 1.24

require (
	example.com/libshared v0.1.0
	github.com/gorilla/mux v1.8.1
)

replace example.com/libshared => ../shared
