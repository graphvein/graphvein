module example.com/gate/a2dep

go 1.24

require (
	example.com/gate/dep v0.0.0
	github.com/gin-gonic/gin v1.12.0
)

replace example.com/gate/dep => ./dep
