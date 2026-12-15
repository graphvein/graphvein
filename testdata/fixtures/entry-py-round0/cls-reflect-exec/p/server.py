from fastmcp import FastMCP

import p.util  # noqa: F401

mcp = FastMCP("p")


@mcp.tool
def a() -> str:
    print("ran a")
    return "a"
