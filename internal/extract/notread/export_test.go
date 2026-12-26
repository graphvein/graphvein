package notread

import "github.com/graphvein/graphvein/internal/extract/javabuild"

// SetClaimTag installs the claim-branch hook for the external tests, which
// index the fixture through internal/index (an import cycle for an
// in-package test).
func SetClaimTag(f func(row string)) { claimTag = f }

// GradleNames is buildFile for the external tests, on one script.
func GradleNames(source string, kotlin bool) ([]string, *Partial) {
	file := "build.gradle"
	if kotlin {
		file += ".kts"
	}
	return buildFile(javabuild.Read(map[string][]byte{file: []byte(source)}).Modules[file])
}
