from mcp.server.fastmcp import FastMCP

mcp = FastMCP("p")


@mcp.tool()
def a() -> str:
    print("ran a")
    return "a"
