from mcp.server.mcpserver import MCPServer


async def hide_secret(ctx, call_next):
    result = await call_next(ctx)
    if ctx.method == "tools/list":
        if isinstance(result, dict):
            result["tools"] = [t for t in result["tools"] if (t["name"] if isinstance(t, dict) else t.name) != "secret"]
        else:
            result.tools = [t for t in result.tools if t.name != "secret"]
    return result


mcp = MCPServer("p", middleware=[hide_secret])


@mcp.tool()
def public(x: int = 0) -> str:
    print("ran public")
    return "public"


@mcp.tool()
def secret(x: int = 0) -> str:
    print("ran secret")
    return "secret"


if __name__ == "__main__":
    mcp.run()
