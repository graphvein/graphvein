// Package entrygo holds the tests of the Go entry point family (T104:
// cobra and the Go MCP SDKs) that index whole fixtures: the fixture
// goldens and the oracle checks in its own test package, and round 0
// (Round0), which runs in Shards parts, one test package each
// (entrygo/shard1 to shard3). They run apart from internal/index so that
// no test package runs near go test's default time limit; the package
// itself (Round0, Records) is imported by tests only.
package entrygo
