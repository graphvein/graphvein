// Package rpc holds the vocabulary of remote procedures (ADR 0104): one
// rpc_procedure node per procedure a server defines and one rpc_call node
// per call of one, whatever framework defines them. The reader of a
// framework writes the nodes; the attributes framework and transport say
// which it is, and every view names the framework from them.
package rpc

import (
	"slices"

	"github.com/graphvein/graphvein/internal/contract"
	"github.com/graphvein/graphvein/internal/extract/clients"
)

const (
	// Transport is the API transport that lists the procedures of every
	// framework.
	Transport = "rpc"
	// KindProcedure and KindCall are the node kinds.
	KindProcedure = "rpc_procedure"
	KindCall      = "rpc_call"
	// EdgeCalls joins a call to its procedure, EdgeExposes the function
	// that implements a procedure to it.
	EdgeCalls   = "calls_procedure"
	EdgeExposes = "exposes_procedure"
)

// Statuses of an rpc_call (attribute status). Only a linked call has a
// calls_procedure edge.
const (
	// StatusLinked: the path names a procedure and the call fits its type.
	StatusLinked = "linked"
	// StatusTypeMismatch: the path names a procedure of another type
	// (attribute declared_type).
	StatusTypeMismatch = "type_mismatch"
	// StatusUnmatched: the server's definition was read and has no
	// procedure at the path.
	StatusUnmatched = "unmatched"
	// StatusServerUnproven: the part of the server's definition the path
	// leads to was not read.
	StatusServerUnproven = "server_unproven"
	// StatusClientUnproven: the definition the client was made for was not
	// found.
	StatusClientUnproven = "client_unproven"
	// StatusDynamic: the path is computed when the code runs.
	StatusDynamic = "dynamic"
)

// Statuses lists every status.
var Statuses = []string{StatusLinked, StatusTypeMismatch, StatusUnmatched, StatusServerUnproven, StatusClientUnproven, StatusDynamic}

// Statuses of an rpc_procedure (attribute status).
const (
	// Rooted: a client, a caller or an adapter serves the procedure;
	// attribute paths lists its paths there.
	Rooted = "rooted"
	// Unrooted: none was found; path is the path where it is defined.
	Unrooted = "unrooted"
)

// PathsOf are the paths a procedure is called under, and the one it is
// defined at.
func PathsOf(n contract.Node) []string {
	out := stringValues(n.Attributes["paths"])
	if path, _ := n.Attributes["path"].(string); path != "" && !slices.Contains(out, path) {
		out = append(slices.Clone(out), path)
	}
	return out
}

// Assumptions are what a record rests on: its attributes assumes (ids) and
// assumption_texts (their texts, at the same places).
func Assumptions(attrs map[string]any) []clients.LinkAssumption {
	ids, texts := stringValues(attrs["assumes"]), stringValues(attrs["assumption_texts"])
	var out []clients.LinkAssumption
	for i, id := range ids {
		if i < len(texts) {
			out = append(out, clients.LinkAssumption{ID: id, Text: texts[i]})
		}
	}
	return out
}

func stringValues(v any) []string {
	switch list := v.(type) {
	case []string:
		return list
	case []any:
		out := make([]string, 0, len(list))
		for _, x := range list {
			if s, ok := x.(string); ok {
				out = append(out, s)
			}
		}
		return out
	}
	return nil
}
