module example.com/replapp

go 1.24

require (
	github.com/gorilla/mux v1.8.1
	example.com/replshared v0.1.0
)

replace example.com/replshared => ../shared
