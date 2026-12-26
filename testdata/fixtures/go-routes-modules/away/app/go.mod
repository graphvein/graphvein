module example.com/awayapp

go 1.24

require (
	github.com/gorilla/mux v1.8.1
	example.com/awayshared v0.1.0
)

replace example.com/awayshared => ../fork
