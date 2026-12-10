package lite

import (
	"os"
	"strings"
)

// prefix returns a name prefix.
func prefix() string {
	return strings.ToUpper("p")
}

// stop ends the program.
func stop() {
	os.Exit(4)
}
