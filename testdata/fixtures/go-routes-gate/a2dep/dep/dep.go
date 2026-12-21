// Package dep is a dependency outside the indexed module that links the
// standard library packages registering on the DefaultServeMux and calls
// net/rpc's HandleHTTP (review rcg-A2).
package dep

import (
	_ "expvar"
	_ "net/http/pprof"
	"net/rpc"
)

func init() { rpc.HandleHTTP() }
