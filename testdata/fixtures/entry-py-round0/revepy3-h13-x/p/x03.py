import p.extra03  # noqa: F401
from mcp.server.fastmcp import FastMCP

mcp = FastMCP("p")


@mcp.tool()
def fine(x: int = 0) -> str:
    print("ran fine")
    return "fine"


if __name__ == "__main__":
    mcp.run()
