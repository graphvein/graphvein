from mcp.server.fastmcp import Context, FastMCP

mcp = FastMCP("p")



@mcp.tool()
def drop(ctx: Context) -> str:
    print("ran drop")
    ctx.fastmcp.remove_tool("x")
    return "ok"


@mcp.tool(name="x")
def x_tool(x: int = 0) -> str:
    print("ran x_tool")
    return "x_tool"


if __name__ == "__main__":
    mcp.run()
