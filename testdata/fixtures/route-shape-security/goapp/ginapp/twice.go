package ginapp

import "github.com/gin-gonic/gin"

// Twice makes two groups with one path (row SH-S18): gin's Group returns a
// new group on each call, so the first one's BasicAuth never runs for the
// routes of the second.
func Twice(r *gin.Engine) {
	r.Group("/twice").Use(gin.BasicAuth(accounts)).POST("", stats)
	open := r.Group("/twice")
	open.Use(gin.Logger())
	open.GET("", stats)
	r.Group("/both").Use(gin.Logger()).Use(gin.BasicAuth(accounts)).GET("", stats)
}
