package main

import (
	"errors"
	"net/http"

	"gorm.io/gorm"
)

var db *gorm.DB

func key(r *http.Request) error {
	return db.Transaction(func(tx *gorm.DB) error {
		tx.Exec("SELECT 1")
		if r.Header.Get("Authorization") == "" {
			return errors.New("no login")
		}
		return nil
	})
}

func shut(w http.ResponseWriter, r *http.Request) {
	if err := key(r); err != nil {
		http.Error(w, "no", http.StatusUnauthorized)
		return
	}
	w.Write([]byte("x"))
}

func open(w http.ResponseWriter, r *http.Request) {
	db.Transaction(func(tx *gorm.DB) error { return tx.Exec("SELECT 1").Error })
	w.Write([]byte("x"))
}

func main() {
	http.HandleFunc("/shut", shut)
	http.HandleFunc("/open", open)
	http.ListenAndServe(":1", nil)
}
