package mb4

import sdk "github.com/modelcontextprotocol/go-sdk/mcp"

func wrap(g *sdk.Server) {
	g.AddReceivingMiddleware(func(next sdk.MethodHandler) sdk.MethodHandler { return next })
}
