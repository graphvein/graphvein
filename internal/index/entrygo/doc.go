// Package entrygo holds the tests of the Go entry point family (T104:
// cobra and the Go MCP SDKs) that index whole fixtures: round 0, the
// fixture goldens and the oracle checks. They run in a package of their
// own so that no test package runs near go test's default time limit.
package entrygo
