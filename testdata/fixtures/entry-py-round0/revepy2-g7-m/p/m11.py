from typing import Callable

from mcp.server.fastmcp import FastMCP

mcp = FastMCP("p")


@mcp.tool()
def fine(x: int = 0) -> str:
    print("ran fine")
    return "fine"


@mcp.tool()
def cb(f: Callable[[int], int]) -> str:
    print("ran cb")
    return "cb"


if __name__ == "__main__":
    mcp.run()
