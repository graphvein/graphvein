// Package entryts holds round 0 of the TypeScript entry point family
// (T104: commander, yargs and the MCP TypeScript SDKs), which indexes
// whole fixtures (Round0). The check runs in Shards parts, one test
// package each (entryts/shard1 to shard4), so that no test package runs
// near go test's default time limit; imported by tests only.
package entryts
