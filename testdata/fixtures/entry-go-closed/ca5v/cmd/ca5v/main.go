// Command ca5v hides, then runs.
package main

import (
	"example.com/ca5v/app"
	"example.com/ca5v/plug"
)

func main() {
	plug.Hide()
	_ = app.Execute()
}
