package main

import (
	"fmt"
	"net/http"
	"net/url"

	"github.com/gin-gonic/gin"
)

const pemBlock = `-----BEGIN PRIVATE KEY-----
MIIE{{R:go-pem}}
-----END PRIVATE KEY-----`

const dsnLines = `host=db
 user=svc
 password={{P:go-multi-line-dsn}}`

func forms(r *gin.Engine) {
	r.GET("/forms", gin.BasicAuth(gin.Accounts{"admin": "{{P:go-middleware}}"}), hook)
	r.GET("/forms/accounts", gin.BasicAuth(gin.Accounts{"svc": "{{P:go-account}}", "b": "{{P:go-account-second}}"}), hook)
	r.GET("/forms/key", middleware.KeyAuth(func(k string) bool { return k == "{{P:go-key-function}}" }), hook)
	http.Get("https://h.example.net/q?token=" + url.QueryEscape("{{P:go-query-escape}}"))
	http.Get((&url.URL{Scheme: "https", User: url.UserPassword("svc", "{{P:go-user-password}}"), Host: "h.example.net"}).String())
	http.Get("https://h.example.net/a?token=" + string([]byte("{{P:go-conversion}}")))
	http.Get(fmt.Sprintf("https://%s:%s@h.example.net/b", "svc", "{{P:go-both-formatted}}"))
	http.Get("https://h.example.net/hook/{{H:go-path-hex64}}")
}
