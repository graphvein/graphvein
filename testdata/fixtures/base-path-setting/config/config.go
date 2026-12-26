// Package config holds the settings of the servers.
package config

import "os"

// Config is read when the program starts.
type Config struct {
	BaseURL string
	Second  string
	Third   string
	Token   string

	WebhookSecret string
}

// Load reads the environment.
func Load() Config {
	return Config{
		BaseURL: os.Getenv("BASE_URL"), Second: os.Getenv("SECOND_URL"), Third: os.Getenv("THIRD_URL"),
		Token: os.Getenv("TOKEN"), WebhookSecret: os.Getenv("WEBHOOK_SECRET"),
	}
}
