module example.com/libapp

go 1.24

require (
	example.com/liblib v0.1.0
	example.com/libshared v0.1.0
)

replace example.com/liblib => ../lib

replace example.com/libshared => ../fork
