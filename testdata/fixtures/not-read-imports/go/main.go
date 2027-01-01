package main

import (
	"github.com/go-co-op/gocron/v2"
	"xorm.io/xorm"
	"xorm.io/xorm/schemas"
)

func main() {
	gocron.NewScheduler()
	xorm.NewEngine("sqlite3", "")
	_ = schemas.SQLITE
}
