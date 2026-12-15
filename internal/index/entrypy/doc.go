// Package entrypy holds the tests of the Python entry point family
// (T104: click, typer, the MCP Python SDK and fastmcp) that index whole
// fixtures: the program tests, the audit programs, the recovery rows and
// round 0 (Round0), which runs in Shards parts, one test package each
// (entrypy/shard1, entrypy/shard2). They run in packages of their own so
// that no test package runs near go test's default time limit; imported
// by tests only.
package entrypy
