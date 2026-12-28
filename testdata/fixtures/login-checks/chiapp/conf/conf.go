// Package conf holds the settings of the program.
package conf

import "github.com/spf13/viper"

// Options are the settings.
type Options struct {
	AutoLoginUser string
	GuestUser     string
}

func init() {
	viper.SetDefault("autologinuser", "")
}

// Server is the current configuration.
func Server() Options {
	var o Options
	_ = viper.Unmarshal(&o)
	return o
}
