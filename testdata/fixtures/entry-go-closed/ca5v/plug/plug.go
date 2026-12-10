// Package plug hides the app's exported command.
package plug

import "example.com/ca5v/app"

// Hide hides it.
func Hide() { app.FCmd.Hidden = true }
