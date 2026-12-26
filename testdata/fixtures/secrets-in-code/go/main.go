package main

import (
	"database/sql"
	"net/http"
	"net/url"
	"os"

	"github.com/gin-gonic/gin"
	"gorm.io/driver/mysql"
	"gorm.io/driver/postgres"
	"gorm.io/gorm"
)

const apiToken = "{{P:go-const-token}}"
const plain = "{{R:go-const-plain}}"
const base = "https://svc:{{P:go-const-base}}@api.example.net"

// User is a model.
type User struct {
	ID       uint
	Password string `gorm:"default:'{{P:gorm-secret-column}}'"`
	Callback string `gorm:"default:'https://svc:{{P:gorm-default}}@h.example.net'"`
}

type config struct{ URL, Password string }

var defaults = config{URL: "https://svc:{{P:go-struct-url}}@api.example.net", Password: "{{P:go-struct-password}}"}

func env(name, fallback string) string {
	if v := os.Getenv(name); v != "" {
		return v
	}
	return fallback
}

func main() {
	r := gin.Default()
	r.POST("/hooks/{{K:gin-path}}", hook)
	db, _ := gorm.Open(postgres.Open("host=db user=svc password={{P:gorm-dsn}} dbname=app"), &gorm.Config{})
	db2, _ := gorm.Open(mysql.Open("svc:{{P:gorm-mysql}}@tcp(db:3306)/app"), &gorm.Config{})
	db3, _ := sql.Open("postgres", "postgres://svc:{{P:go-sql-open}}@db:5432/app?sslmode=disable&password={{P:go-sql-query}}")
	_ = db3
	db.AutoMigrate(&User{})
	db2.AutoMigrate(&User{})
	r.Run(":8080")
}

func hook(c *gin.Context) {
	http.Get("https://svc:{{P:go-user}}@api.example.net/api/items?page=1&token={{P:go-query}}")
	http.Get("https://api.example.net/hooks/{{R:go-path-token}}/run")
	http.Get(base + "/api/items?token=" + apiToken)
	http.Get(base + "/api/items?q=" + plain)
	http.Get(env("ORDERS_URL", "https://svc:{{P:go-env-default}}@orders:8000") + "/orders")
	http.Get("https://svc:" + "{{P:go-concat-split}}" + "@api.example.net/api/split")
	http.Get(defaults.URL + "/api/struct")
	req, _ := http.NewRequest("GET", "https://svc:{{P:go-request-user}}@api.example.net/api/items?key={{P:go-request-query}}", nil)
	req.Header.Set("Authorization", "Bearer {{R:go-header}}")
	req.SetBasicAuth("svc", "{{P:go-basic-auth}}")
	http.DefaultClient.Do(req)
	q := url.Values{}
	q.Set("token", "{{P:go-values}}")
	http.Get("https://api.example.net/api/values?" + q.Encode())
	c.JSON(200, gin.H{"url": "https://svc:{{P:gin-body}}@h.example.net"})
	token := c.DefaultQuery("token", "{{P:gin-query-default}}")
	_ = token
}
