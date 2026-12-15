from typing import Callable

from mcp.server.fastmcp import FastMCP

other = FastMCP("other")


@other.tool()
def cb(f: Callable[[int], int]) -> str:
    print("ran cb")
    return "cb"
