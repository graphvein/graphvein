// Package config holds constants other packages read.
package config

// GitHubAPI is a literal public origin.
const GitHubAPI = "https://api.github.com"

// Settings is a configuration object (row OB-A7).
type Settings struct {
	BaseURL string
}
