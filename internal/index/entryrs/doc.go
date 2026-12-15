// Package entryrs holds round 0 of the Rust entry point family (T104:
// clap derive and builder, rmcp), which indexes whole fixtures (Round0).
// The check runs in Shards parts, one test package each (entryrs/shard1
// and shard2), so that no test package runs near go test's default time
// limit; imported by tests only.
package entryrs
