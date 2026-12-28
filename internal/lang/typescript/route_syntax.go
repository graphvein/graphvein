package typescript

import (
	"github.com/graphvein/graphvein/internal/lang/facts"
	"github.com/graphvein/graphvein/internal/parse"
)

// RouteSyntax is the detached syntax of an expression as RouteFacts keeps it,
// without the type assertions around it, for a link pass that reads a tree
// again (row SB-K4 of docs/extract/supabase.md).
func RouteSyntax(n *parse.Node) facts.RouteExpr { return routeExpr(peelExpression(n)) }
