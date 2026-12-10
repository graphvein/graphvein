// Package plug changes a command through a field.
package plug

import "example.com/ca5/app"

// Rename renames and hides the app's subcommand.
func Rename(a *app.App) {
	a.Sub.Use = "renamed"
	a.Sub.Hidden = true
}
