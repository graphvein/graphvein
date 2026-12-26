package clients

// SetAuthTag installs the DA-H claim-branch hook for the external tests,
// which index the fixture through internal/index (an import cycle for an
// in-package test).
func SetAuthTag(f func(row string)) { authTag = f }

// SetTextRead installs the hook told of every reading of a text in the link.
func SetTextRead(f func(kind, text string)) { textRead = f }
