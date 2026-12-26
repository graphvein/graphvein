// Package web holds the built pages.
package web

import "embed"

//go:embed pages
var Files embed.FS
