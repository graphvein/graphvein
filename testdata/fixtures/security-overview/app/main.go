package main

var jwtSecret = []byte("planted-go-1")

const dsn = "app:planted-go-2@tcp(localhost:3306)/app"

func open() { connect("host=db user=app password=planted-go-3 dbname=app") }

func check(password string) bool { return password != "planted-compared-2" && password == "x" }
