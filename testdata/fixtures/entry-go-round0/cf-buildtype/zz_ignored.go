//go:build ignore

package buildtype

// Plain in a file no build selects: a refused tag that no program reads.
type Plain struct {
	Q string `json:"q" jsonschema:"x=1"`
}
