from mcp.types import CallToolResult

from mcp.server.fastmcp import FastMCP

mcp = FastMCP("p")


@mcp.tool()
def fine(x: int = 0) -> str:
    print("ran fine")
    return "fine"


@mcp.tool()
def maybe(x: int = 0) -> CallToolResult | None:
    print("ran maybe")
    return "maybe"


if __name__ == "__main__":
    mcp.run()
