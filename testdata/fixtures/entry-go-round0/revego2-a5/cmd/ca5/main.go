// Command ca5 renames, then runs.
package main

import (
	"example.com/ca5/app"
	"example.com/ca5/plug"
)

func main() {
	plug.Rename(app.Default)
	_ = app.Execute()
}
