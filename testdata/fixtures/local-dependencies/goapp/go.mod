module example.com/goapp

go 1.24

require (
	example.com/x v1.0.0
	example.com/y v1.0.0
	example.com/z v1.0.0
)

replace example.com/x => ./vendored/x

replace example.com/y => ./vendor/y

replace example.com/w => ./libs/w

require example.com/w v0.0.0
